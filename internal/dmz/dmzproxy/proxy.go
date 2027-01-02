// Copyright 2027 Sentinéz Labs.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package dmzproxy

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/sentinez/common/szlog/sdklog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/sentinez/sentinez/pkg/option"
)

// _syncTimeout bounds the wait for the cluster and the first load of the
// settings it holds.
const _syncTimeout = 30 * time.Second

// Proxy is the data plane of the edge: it accepts the connections, TCP and
// QUIC, decides their TLS handshakes, and serves their requests through the
// chain on the HTTP engine of the flags. Start serves until Shutdown, which
// may run without it or beside it.
type Proxy struct {
	conf     *settingpb.Config
	setting  *edgepb.Setting
	engine   Engine
	spaces   *space.Registry
	exporter *sdklog.Exporter
	// onConn is told each connection as it opens, nil for none (OnConn)
	onConn func(ns string, conn network.ClientConn)
	// refused counts the handshakes refused to blocked clients
	refused *refusals
	// classical counts those refused to clients without a post-quantum
	// key exchange
	classical *refusals

	// ctx ends with Shutdown, which calls cancel
	ctx    context.Context
	cancel context.CancelFunc

	// mu guards what Start makes and Shutdown releases: it is stored only
	// while ctx lasts
	mu    sync.Mutex
	chain *chains.Chain
	ln    *listeners
}

// NewProxy returns the proxy of conf, on space.NewRegistry, which its
// Shutdown stops. setting is the one of the file of this edge, shared with
// the cluster.
func NewProxy(conf *settingpb.Config, setting *edgepb.Setting,
) (*Proxy, error) {
	spaces, err := space.NewRegistry(conf)
	if err != nil {
		return nil, err
	}

	return newProxy(conf, spaces, setting)
}

// newProxy NewProxy on spaces.
func newProxy(conf *settingpb.Config, spaces *space.Registry,
	setting *edgepb.Setting) (*Proxy, error) {
	exporter, err := sdklog.New(conf)
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &Proxy{
		ctx:       ctx,
		cancel:    cancel,
		conf:      conf,
		setting:   setting,
		engine:    NewEngine(conf),
		spaces:    spaces,
		exporter:  exporter,
		refused:   newRefusals(_blockedClients),
		classical: newRefusals(_classicalClients),
	}, nil
}

// Spaces the registry the proxy serves from, which its Shutdown stops.
func (p *Proxy) Spaces() *space.Registry { return p.spaces }

// OnConn has fn told each connection of namespace ns as it opens: its TLS
// terminated by the proxy, or passed through untouched. It is called
// before Start.
func (p *Proxy) OnConn(fn func(ns string, conn network.ClientConn)) {
	p.onConn = fn
}

// Start syncs the settings with the cluster, then serves TCP and QUIC on
// SZ_ADDRESS until the proxy stops. It returns http.ErrServerClosed when
// Shutdown came first. It is called once.
func (p *Proxy) Start() error {
	if err := p.sync(); err != nil {
		return err
	}

	if err := p.buildChain(); err != nil {
		return err
	}

	return p.serve(
		p.conf.GetDefault(settingpb.Sz_SZ_ADDRESS, defaults.HTTPSAddress))
}

// Shutdown gracefully stops the proxy: it lets the requests in flight
// finish, exports their logs, then leaves the cluster.
func (p *Proxy) Shutdown(ctx context.Context) error {
	chain, ln := p.release()

	// one statement each, in this order: the last requests use the chain,
	// the exporter and the stores until the server stopped
	err := p.stopServing(ctx)
	if ln != nil {
		// an engine that was not serving yet when stopped would go on
		ln.close()
	}

	p.refused.close()
	p.classical.close()

	// nil if never started
	if chain != nil {
		err = errors.Join(err, chain.Close())
	}

	err = errors.Join(err, p.exporter.Shutdown(ctx))

	return errors.Join(err, p.spaces.Shutdown(ctx))
}

// release closes the proxy to Start and returns what it made so far, nil
// for what it did not, now to the caller to close.
func (p *Proxy) release() (*chains.Chain, *listeners) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.cancel()

	chain, ln := p.chain, p.ln
	p.chain, p.ln = nil, nil

	return chain, ln
}

// stopServing stops the HTTP server within two thirds of the time ctx
// leaves: a request that does not end must not cost the logs of the others,
// flushed next.
func (p *Proxy) stopServing(ctx context.Context) error {
	if deadline, ok := ctx.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx,
			time.Until(deadline)*2/3)
		defer cancel()
	}

	return p.engine.Server.Shutdown(ctx)
}

// sync loads the settings of the cluster and shares the one of this edge,
// until Shutdown.
func (p *Proxy) sync() error {
	if p.ctx.Err() != nil {
		return http.ErrServerClosed
	}

	ctx, cancel := context.WithTimeout(p.ctx, _syncTimeout)
	defer cancel()

	err := p.spaces.Sync(ctx, p.engine.Reverse, p.setting)
	if err != nil && p.ctx.Err() != nil {
		return http.ErrServerClosed
	}

	if err != nil {
		return fmt.Errorf("sync settings: %w", err)
	}

	return nil
}

// buildChain has the engine serve the chain reading spaces.
func (p *Proxy) buildChain() error {
	chain, err := NewHandler(p.spaces,
		option.WithNamed(edgepb.GetMetaEdgeServiceKey()),
		option.WithExporter(p.exporter),
		option.WithSecretKey(p.conf.Get(settingpb.Sz_SZ_SECRET_KEY)),
	)
	if err != nil {
		return fmt.Errorf("build chain: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ctx.Err() != nil {
		return errors.Join(http.ErrServerClosed, chain.Close())
	}

	p.chain = chain
	p.engine.Server.Handle(chain.Handle)

	return nil
}

// serve the chain on addr until the server stops.
func (p *Proxy) serve(addr string) error {
	// read before listening: a bad setting fails without binding addr
	proxies, err := p.trustedProxies()
	if err != nil {
		return err
	}

	tlsOpts, tlsConf, err := p.tlsOptions(proxies)
	if err != nil {
		return err
	}

	ln, err := p.listen(addr, tlsConf)
	if err != nil {
		return err
	}
	defer ln.close()

	opts := slices.Concat(tlsOpts, ln.options(),
		[]szhttp.ServerOption{szhttp.WithTrustedProxies(proxies)},
		p.engine.Options)

	err = p.engine.Server.ListenAndServe(addr, opts...)
	// Shutdown closed the listeners before the engine served on them
	if errors.Is(err, net.ErrClosed) && p.ctx.Err() != nil {
		return http.ErrServerClosed
	}

	return err
}

// listen on addr, unless Shutdown ran already.
func (p *Proxy) listen(addr string, tlsConf *tls.Config) (*listeners, error) {
	ln, err := listen(addr, tlsConf,
		network.WithPassthrough(p.spaces.Passthrough),
		network.WithOnPassthrough(p.passed),
		network.WithUpstreamGuard(p.spaces.UpstreamGuard()))
	if err != nil {
		return nil, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ctx.Err() != nil {
		ln.close()

		return nil, http.ErrServerClosed
	}

	p.ln = ln

	return ln, nil
}

// passed tells onConn conn, passed through to serverName.
func (p *Proxy) passed(serverName string, conn *network.StdConn) {
	if p.onConn == nil {
		return
	}

	if ns, ok := p.spaces.Namespace(serverName); ok {
		p.onConn(ns, conn)
	}
}

// trustedProxies the proxies of SZ_TRUSTED_PROXIES, whose forward
// headers name the client.
func (p *Proxy) trustedProxies() (szhttp.TrustedProxies, error) {
	key := settingpb.Sz_SZ_TRUSTED_PROXIES

	proxies, err := szhttp.ParseTrustedProxies(p.conf.Get(key))
	if err != nil {
		return proxies, fmt.Errorf("%s: %w", key, err)
	}

	return proxies, nil
}
