// Copyright 2025 Duc-Hung Ho.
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

// Package edge provides the implementation of the RevProxyServiceServer
// interface.
package edge

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szsdklog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/apps/edge/engine"
	"github.com/sentinez/sentinez/internal/apps/edge/transport"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/memory"
	edgeyaml "github.com/sentinez/sentinez/pkg/apps/dmz/edge/yaml"
	"github.com/sentinez/sentinez/pkg/cluster/leader"
	"github.com/sentinez/sentinez/pkg/network"
)

//
// Package edge implements the core Edge Server component.
//
// The Edge Server acts as the main HTTP entrypoint of the system,
// handling incoming traffic and routing it through the configured
// proxy, WAF, and routing layers.
//
// This component integrates tightly with the `runner` package for
// controlled startup and graceful shutdown.
//

// NewRevProxyServer initializes and returns a new Edge Server instance.
// The Edge Server is responsible for handling all external HTTP traffic
//
// Parameters:
//   - conf: The configuration of the edge.
//   - elector: Campaigns for the leadership of the zone (Lead).
//
// Returns:
//   - *RevProxyServer: A new Edge Server instance ready to be started.
//   - error: error when create server
func NewRevProxyServer(conf *settingpb.Config, elector *leader.Elector,
) (*RevProxyServer, error) {

	localSetting, err := edgeyaml.LoadSetting(conf)
	if err != nil {
		return nil, err
	}

	mem, err := memory.New(conf)
	if err != nil {
		return nil, err
	}

	logExporter, err := szsdklog.New(conf)
	if err != nil {
		return nil, err
	}

	return &RevProxyServer{
		setting:     localSetting,
		memstore:    mem,
		conf:        conf,
		logExporter: logExporter,
		elector:     elector,
		synced:      make(chan struct{}),
	}, nil
}

// RevProxyServer represents the core Edge RevProxyServer.
// It wraps an `stdhttp.RevProxyServer` for network operations
// and holds the runtime proxy configuration.
//
// The RevProxyServer is the main handler of the edge service —
// all ingress traffic is processed and dispatched here.
type RevProxyServer struct {
	// engine the HTTP server of the flags and the maker of its reverse
	// proxies, set by Start
	engine      engine.Engine
	conf        *settingpb.Config
	setting     *edgepb.Setting
	memstore    *memory.Memory
	chain       *chains.Chain
	logExporter *szsdklog.Exporter
	elector     *leader.Elector
	// synced is closed once the memstore synced with the cluster
	synced chan struct{}

	// leading counts the running Lead; leadClosed stops new ones
	leadMu     sync.Mutex
	leadClosed bool
	leading    sync.WaitGroup
}

// Shutdown gracefully stops the Edge Server.
//
// It ensures all active connections are closed and releases
// underlying resources before the application exits.
//
// This method is automatically invoked by the `runner` package
// during the service shutdown phase.
func (s *RevProxyServer) Shutdown(ctx context.Context) error {
	szlog.Debugf("application is shutting down")
	s.endLead()

	err := s.memstore.Shutdown(ctx)

	// stop serving first, so the logs of the last requests are flushed
	err = errors.Join(err,
		s.logExporter.Shutdown(ctx),
		s.engine.Server.Shutdown(ctx),
	)

	// the chain is unused once the server stopped; nil if never started
	if s.chain != nil {
		err = errors.Join(err, s.chain.Close())
	}

	return err
}

// Start serves the HTTP traffic of the edge, TCP and QUIC on SZ_ADDRESS,
// until the server stops. It is called by the runner lifecycle.
func (s *RevProxyServer) Start() error {
	s.engine = newEngine(s.conf)
	if err := s.initialize(); err != nil {
		return err
	}

	addr := s.conf.GetDefault(settingpb.Sz_SZ_ADDRESS, defaults.HTTPSAddress)

	// read before listening: a bad setting fails without binding addr
	proxyOpts, err := s.proxyOptions()
	if err != nil {
		return err
	}

	tlsOpts, tlsConf, err := s.tlsOptions()
	if err != nil {
		return err
	}

	ln, err := listen(addr, tlsConf, s.memstore.Passthrough)
	if err != nil {
		return err
	}
	defer ln.close()

	opts := slices.Concat(tlsOpts, ln.options(), proxyOpts,
		s.engine.Options)

	return s.engine.Server.ListenAndServe(addr, opts...)
}

// proxyOptions the proxies of SZ_TRUSTED_PROXIES, whose forward headers
// name the client.
func (s *RevProxyServer) proxyOptions() ([]szhttp.ServerOption, error) {
	key := settingpb.Sz_SZ_TRUSTED_PROXIES

	proxies, err := szhttp.ParseTrustedProxies(s.conf.Get(key))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", key, err)
	}

	return []szhttp.ServerOption{szhttp.WithTrustedProxies(proxies)}, nil
}

// tlsOptions the TLS of the edge: the certificate of the flags, else the
// ones of the domains. The config is also the one QUIC listens with.
func (s *RevProxyServer) tlsOptions() (
	[]szhttp.ServerOption, *tls.Config, error) {
	certFile := s.conf.GetFlag().GetCertFile()
	keyFile := s.conf.GetFlag().GetCertKeyFile()

	conf, err := newTLSConfig(certFile, keyFile, tlsDomains{
		getCert:    s.memstore.Certificates().GetCertificate,
		terminates: s.memstore.Terminates,
	})
	if err != nil {
		return nil, nil, err
	}

	return []szhttp.ServerOption{
		szhttp.WithCertificate(certFile, keyFile),
		szhttp.WithTLSConfig(conf),
	}, conf, nil
}

type listeners struct {
	std  *network.StdListener
	quic *network.QuicListener
}

// listen on addr: TCP, which passes the TLS of the domains passthrough
// resolves through untouched, and QUIC, which terminates it.
func listen(addr string, tlsConf *tls.Config,
	passthrough network.PassthroughFunc) (*listeners, error) {
	std, err := network.StdListen(addr, network.WithTCP(),
		network.WithPassthrough(passthrough))
	if err != nil {
		return nil, err
	}

	quic, err := network.QuicListen(addr, network.WithTLSConfig(tlsConf))
	if err != nil {
		_ = std.Close()

		return nil, err
	}

	return &listeners{std: std, quic: quic}, nil
}

// options serve on the listeners.
func (l *listeners) options() []szhttp.ServerOption {
	return []szhttp.ServerOption{
		szhttp.WithStdListener(l.std),
		szhttp.WithQuicListener(l.quic),
	}
}

func (l *listeners) close() {
	_ = l.std.Close()
	_ = l.quic.Close()
}

// tlsDomains the domains the edge terminates the TLS of.
type tlsDomains struct {
	// getCert the certificate of a domain, nil when it has none
	getCert func(*tls.ClientHelloInfo) (*tls.Certificate, error)
	// terminates reports whether the edge terminates the TLS of a server
	// name: a domain of a setting, not passed through
	terminates func(serverName string) bool
}

// newTLSConfig serves the certificate getCert gives for the domain the
// client names, else the one of the files. The files are loaded up front:
// the QUIC listener clones the config when it is created, so only getCert,
// called on each handshake, can serve certificates added later.
func newTLSConfig(certFile, keyFile string, d tlsDomains,
) (*tls.Config, error) {
	conf := &tls.Config{
		GetCertificate: d.getCert,
		MinVersion:     tls.VersionTLS13,
	}

	if certFile != "" && keyFile != "" {
		cert, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			return nil, fmt.Errorf("load certificate: %w", err)
		}

		// every domain has a certificate then, the one of the files
		conf.Certificates = []tls.Certificate{cert}
	}

	conf.GetConfigForClient = configForClient(conf, d)

	return conf, nil
}

// configForClient validates the domain the client names before the
// handshake goes on: the edge terminates the TLS of the domains of its
// settings only, so the handshake of another name (none, unknown, removed
// or passed through) fails with unrecognized_name, before a request is
// read and fingerprinted. A served client is fingerprinted
// (transport.FingerprintHello); without the certificate of the files, the
// edge refuses to resume a session for a domain getCert no longer has a
// certificate for: a resumed handshake picks no certificate, so a client
// holding a session ticket would still reach it.
func configForClient(conf *tls.Config, d tlsDomains,
) func(*tls.ClientHelloInfo) (*tls.Config, error) {
	noResume := conf.Clone()
	noResume.SessionTicketsDisabled = true

	// no certificate to pick: the handshake fails with unrecognized_name
	refused := noResume.Clone()
	refused.Certificates = nil
	refused.GetCertificate = nil

	return func(chi *tls.ClientHelloInfo) (*tls.Config, error) {
		if !d.terminates(chi.ServerName) {
			return refused, nil
		}

		if _, err := transport.FingerprintHello(chi); err != nil {
			return nil, err
		}

		if len(conf.Certificates) != 0 {
			return nil, nil
		}

		if cert, err := d.getCert(chi); err == nil && cert != nil {
			return nil, nil
		}

		return noResume, nil
	}
}

func newEngine(conf *settingpb.Config) engine.Engine {

	// set engine for edge server
	switch conf.GetFlag().GetEngine() {
	case "hertz":
		return engine.Hertz(conf)
	case "quic":
		return engine.Quic(conf)
	case "std":
		return engine.Standard(conf)
	default:
		return engine.Standard(conf)
	}
}
