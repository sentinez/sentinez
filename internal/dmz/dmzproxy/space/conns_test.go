// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package space

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/tenant"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/upstream"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dialer a proxy of the transport of an engine, by target in made.
type dialer struct {
	http.RoundTripper

	target string
}

func (*dialer) Serve(szhttp.Context) {}

func (d *dialer) CloseIdleConnections() {
	(&http.Client{Transport: d.RoundTripper}).CloseIdleConnections()
}

// get the target of d, reading its answer.
func (d *dialer) get() error {
	resp, err := (&http.Client{Transport: d.RoundTripper}).Get(d.target)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	_, err = io.Copy(io.Discard, resp.Body)

	return err
}

// dialing runs the spaces of a tenant, whose proxies dial for real.
type dialing struct {
	*Registry

	tenant *tenant.Tenant
}

func newDialing(conns int64) *dialing {
	limits := tenant.Limits{Conns: conns}
	r := NewLocal(func(target string, opts szhttp.ReverseOptions,
	) (szhttp.ReverseProxy, error) {
		return &dialer{network.StandardTransporter(opts), target}, nil
	})
	r.tenants = tenant.NewTenants(limits)

	return &dialing{Registry: r, tenant: tenant.New("tnt_1", limits)}
}

// run the Space of a namespace with origins, in place of prev.
func (d *dialing) run(t *testing.T, prev *Space,
	origins ...*httptest.Server) *Space {
	t.Helper()

	st := settingOf("tnt_1")
	pass := make([]*edgepb.Upstream, 0, len(origins))
	for _, o := range origins {
		pass = append(pass, upstreamOf(o))
	}
	st.Ingress.Resource.Locations[0].ProxyPass = pass

	s, err := d.builder.Build(prev, d.tenant, st)
	require.NoError(t, err)

	d.applyMu.Lock()
	defer d.applyMu.Unlock()
	d.tenants.Run(d.tenant, st, s.Upstreams)
	s.Start()
	d.stop(prev, s)

	return s
}

// end s, which its namespace runs no more.
func (d *dialing) end(s *Space) {
	d.applyMu.Lock()
	defer d.applyMu.Unlock()

	d.stop(s, nil)
}

// settles waits for the tenant to have conns connections: a transport keeps or
// closes the one of an answer on its own, right after it was read.
func (d *dialing) settles(t *testing.T, conns int64) {
	t.Helper()

	assert.Eventually(t, func() bool {
		return d.tenant.Usage().Conns == conns
	}, 5*time.Second, time.Millisecond)
}

// serves waits for o to answer d: until the connection of the last answer
// is idle, its place is not given to another one.
func (d *dialer) serves(t *testing.T) {
	t.Helper()

	require.Eventually(t, func() bool { return d.get() == nil },
		5*time.Second, time.Millisecond)
}

func upstreamOf(o *httptest.Server) *edgepb.Upstream {
	return &edgepb.Upstream{
		Server:   strings.TrimPrefix(o.URL, "http://"),
		Protocol: edgepb.ProxyProtocol_PROXY_PROTOCOL_HTTP,
	}
}

// dialerTo the proxy of s to o.
func dialerTo(t *testing.T, s *Space, o *httptest.Server) *dialer {
	t.Helper()

	p, ok := s.Upstreams.Load(upstream.KeyOf(upstreamOf(o)))
	require.True(t, ok)
	d, ok := p.(*dialer)
	require.True(t, ok)

	return d
}

// origins n http origins; the ones of path /hold answer once release is
// closed.
func newOrigins(t *testing.T, n int) []*httptest.Server {
	t.Helper()

	origins := make([]*httptest.Server, n)
	for i := range origins {
		origins[i] = httptest.NewServer(http.NotFoundHandler())
		t.Cleanup(origins[i].Close)
	}

	return origins
}

// TestTenantReclaimsItsIdleConnections an upstream of any namespace of the
// tenant gets the place of an idle connection to another one.
func TestTenantReclaimsItsIdleConnections(t *testing.T) {
	origins, d := newOrigins(t, 3), newDialing(2)
	one := d.run(t, nil, origins[0], origins[1])
	other := d.run(t, nil, origins[2])

	for range 5 {
		dialerTo(t, one, origins[0]).serves(t)
		dialerTo(t, one, origins[1]).serves(t)
		dialerTo(t, other, origins[2]).serves(t)
		assert.LessOrEqual(t, d.tenant.Usage().Conns, int64(2))
	}

	d.end(one)
	d.end(other)
	d.settles(t, 0)
	assert.Zero(t, d.tenant.Usage().Upstreams, "a Space released is not kept")
}

// TestTenantRefusesPastItsConnections none is idle: the next one is refused,
// until one ends. Another tenant is not.
func TestTenantRefusesPastItsConnections(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	busy := httptest.NewServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) {
			entered <- struct{}{}
			<-release
		}))
	t.Cleanup(busy.Close)
	origins, d := newOrigins(t, 1), newDialing(1)
	s := d.run(t, nil, busy, origins[0])
	done := make(chan error)
	go func() { done <- dialerTo(t, s, busy).get() }()
	<-entered

	err := dialerTo(t, s, origins[0]).get()
	require.ErrorIs(t, err, szhttp.ErrConnQuota)
	assert.ErrorContains(t, err, "tnt_1")
	next := newDialing(1)
	assert.NoError(t, dialerTo(t, next.run(t, nil, origins[0]),
		origins[0]).get())

	close(release)
	require.NoError(t, <-done)
	// making room told the transport to keep no connection: it closes this
	// one right after the answer
	d.settles(t, 0)
	assert.NoError(t, dialerTo(t, s, origins[0]).get())
}

// TestReloadKeepsTheCount the connections a reload takes over keep their
// places, and what it drops gives them back.
func TestReloadKeepsTheCount(t *testing.T) {
	origins, d := newOrigins(t, 2), newDialing(5)
	s := d.run(t, nil, origins...)
	require.NoError(t, dialerTo(t, s, origins[0]).get())
	require.NoError(t, dialerTo(t, s, origins[1]).get())
	require.Equal(t, int64(2), d.tenant.Usage().Conns)

	s = d.run(t, s, origins[0])

	d.settles(t, 1)
	assert.Equal(t, 1, d.tenant.Usage().Upstreams)
	d.end(s)
	d.settles(t, 0)
}

// TestTenantNeverDialsMore whatever the order the connections come and go in,
// with the spaces of the tenant loaded and released meanwhile.
func TestTenantNeverDialsMore(t *testing.T) {
	const most, clients, each = 3, 8, 60
	origins, d := newOrigins(t, 4), newDialing(most)
	s := d.run(t, nil, origins...)

	var (
		wg     sync.WaitGroup
		served atomic.Int64
	)
	for c := range clients {
		wg.Go(func() {
			for i := range each {
				p := dialerTo(t, s, origins[(c+i)%len(origins)])
				if err := p.get(); err == nil {
					served.Add(1)
				} else {
					assert.ErrorIs(t, err, szhttp.ErrConnQuota)
				}
				assert.LessOrEqual(t, d.tenant.Usage().Conns,
					int64(most))
			}
		})
	}
	wg.Go(func() {
		for range each {
			d.end(d.run(t, nil, origins[0]))
		}
	})
	wg.Wait()

	assert.Positive(t, served.Load())
	d.end(s)
	d.settles(t, 0)
}

func TestTenantWithoutConnLimit(t *testing.T) {
	var none *tenant.Tenant

	assert.Nil(t, none.Conns())
	assert.Nil(t, tenant.New("tnt_1", tenant.Limits{}).Conns())
	assert.NotNil(t, tenant.New("tnt_1", tenant.Limits{Conns: 1}).Conns())
}
