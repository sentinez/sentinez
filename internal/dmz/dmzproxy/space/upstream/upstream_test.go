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

package upstream

import (
	"crypto/tls"
	"errors"
	"net/netip"
	"testing"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_server   = "origin.example.com"
	_maxConns = 64

	_unspecified = edgepb.TlsMode_TLS_MODE_UNSPECIFIED
)

// fakeProxy a proxy counting its CloseIdleConnections.
type fakeProxy struct {
	target string
	opts   szhttp.ReverseOptions
	closed int
}

func (*fakeProxy) Serve(szhttp.Context) {}

func (p *fakeProxy) CloseIdleConnections() { p.closed++ }

// engine makes the proxies, kept in made; the ones to refused fail.
type engine struct {
	made    []*fakeProxy
	refused string
}

var errRefused = errors.New("refused")

func (e *engine) reverse(target string, opts szhttp.ReverseOptions,
) (szhttp.ReverseProxy, error) {
	if target == e.refused {
		return nil, errRefused
	}

	p := &fakeProxy{target: target, opts: opts}
	e.made = append(e.made, p)

	return p, nil
}

func (e *engine) targets() []string {
	targets := make([]string, 0, len(e.made))
	for _, p := range e.made {
		targets = append(targets, p.target)
	}

	return targets
}

func newMaker() (Maker, *engine) {
	e := &engine{}

	return Maker{Reverse: e.reverse, MaxConns: _maxConns}, e
}

func httpTo(server string) *edgepb.Upstream {
	return &edgepb.Upstream{Server: server, Protocol: _protocolHTTP}
}

func httpsTo(server string) *edgepb.Upstream {
	return &edgepb.Upstream{Server: server, Protocol: _protocolHTTPS}
}

// resourceOf a resource in mode proxying to upstreams.
func resourceOf(mode edgepb.TlsMode, upstreams ...*edgepb.Upstream,
) *edgepb.Resource {
	return &edgepb.Resource{TlsMode: mode, Locations: []*edgepb.Location{
		{Location: "/", ProxyPass: upstreams},
	}}
}

// build the set of res, which must be valid.
func build(t *testing.T, m Maker, prev *Set, res *edgepb.Resource,
	conf *tls.Config) *Set {
	t.Helper()

	s, err := m.Build(prev, res, Dial{TLS: conf})
	require.NoError(t, err)

	return s
}

func TestBuildTargetOfTlsMode(t *testing.T) {
	const plain, secure = "http://" + _server, "https://" + _server
	tests := []struct {
		name     string
		giveMode edgepb.TlsMode
		give     *edgepb.Upstream
		want     string
	}{
		{"unspecified, http", _unspecified, httpTo(_server), plain},
		{"unspecified, https", _unspecified, httpsTo(_server), secure},
		{"terminate", edgepb.TlsMode_TLS_MODE_TERMINATE, httpsTo(_server),
			plain},
		{"re-encrypt", edgepb.TlsMode_TLS_MODE_REENCRYPT, httpTo(_server),
			secure},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, e := newMaker()

			s := build(t, m, nil, resourceOf(tt.giveMode, tt.give), nil)

			assert.Equal(t, []string{tt.want}, e.targets())
			got, ok := s.Load(KeyOf(tt.give))
			require.True(t, ok)
			assert.Same(t, e.made[0], got)
		})
	}
}

// TestBuildOneProxyByTarget a server used over two protocols has one proxy
// when its TLS mode dials it with the same.
func TestBuildOneProxyByTarget(t *testing.T) {
	m, e := newMaker()

	s := build(t, m, nil, resourceOf(edgepb.TlsMode_TLS_MODE_TERMINATE,
		httpTo(_server), httpsTo(_server)), nil)

	require.Len(t, e.made, 1)
	for _, u := range []*edgepb.Upstream{httpTo(_server), httpsTo(_server)} {
		got, ok := s.Load(KeyOf(u))
		require.True(t, ok)
		assert.Same(t, e.made[0], got)
	}
}

func TestBuildOptions(t *testing.T) {
	guard, err := szhttp.ParseUpstreamGuard("10.0.0.0/8")
	require.NoError(t, err)
	m, e := newMaker()
	m.Guard = guard
	bound := httpTo("bound.example.com")
	bound.MaxConns = 8
	conf := &tls.Config{MinVersion: tls.VersionTLS12}

	build(t, m, nil, resourceOf(_unspecified, httpTo(_server), bound), conf)

	require.Len(t, e.made, 2)
	assert.Equal(t, _maxConns, e.made[0].opts.MaxConns, "edge-wide")
	assert.Equal(t, 8, e.made[1].opts.MaxConns, "of the upstream")
	for _, p := range e.made {
		assert.Same(t, conf, p.opts.TLS)
		assert.ErrorIs(t, p.opts.Guard.Check(
			netip.MustParseAddr("10.0.0.1")), szhttp.ErrUpstreamAddr)
	}
}

// takeOverTest a set built after one of httpTo(_server) with prevConf, which
// is its prev with givePrev; want whether it keeps the proxy.
type takeOverTest struct {
	name     string
	givePrev bool
	give     *edgepb.Upstream
	prevConf *tls.Config
	giveConf *tls.Config
	want     bool
}

func takeOverTests() []takeOverTest {
	bound := httpTo(_server)
	bound.MaxConns = 8
	conf := &tls.Config{MinVersion: tls.VersionTLS12}

	return []takeOverTest{
		{"same", true, httpTo(_server), nil, nil, true},
		{"another namespace", false, httpTo(_server), nil, nil, false},
		{"another bound", true, bound, nil, nil, false},
		{"another target", true, httpsTo(_server), nil, nil, false},
		{"own tls, before", true, httpTo(_server), conf, nil, false},
		{"own tls, now", true, httpTo(_server), nil, conf, false},
		{"own tls, both", true, httpTo(_server), conf, conf, false},
	}
}

// TestBuildTakesOver a reload keeps the proxy to the same target under the
// same bound, with its connections, unless it has TLS settings of its own.
// Another namespace, which has no such prev, has its own.
func TestBuildTakesOver(t *testing.T) {
	for _, tt := range takeOverTests() {
		t.Run(tt.name, func(t *testing.T) {
			m, e := newMaker()
			running := build(t, m, nil,
				resourceOf(_unspecified, httpTo(_server)), tt.prevConf)
			var prev *Set
			if tt.givePrev {
				prev = running
			}

			next := build(t, m, prev, resourceOf(_unspecified, tt.give),
				tt.giveConf)

			assert.Equal(t, tt.want, len(e.made) == 1)

			running.Release(next)
			assert.Equal(t, tt.want, e.made[0].closed == 0,
				"closed unless kept")
			assert.Zero(t, e.made[len(e.made)-1].closed, "the one serving")
		})
	}
}

// TestBuildFailureClosesWhatItMade a set that fails closes its new proxies,
// not the ones of prev, which keeps serving.
func TestBuildFailureClosesWhatItMade(t *testing.T) {
	m, e := newMaker()
	running := build(t, m, nil, resourceOf(_unspecified, httpTo(_server)), nil)
	e.refused = "http://refused.example.com"

	_, err := m.Build(running, resourceOf(_unspecified, httpTo(_server),
		httpTo("new.example.com"), httpTo("refused.example.com"),
		&edgepb.Upstream{Server: "none.example.com"}), Dial{})

	require.ErrorIs(t, err, errRefused)
	require.ErrorContains(t, err, "unsupported protocol")
	require.Len(t, e.made, 2)
	assert.Zero(t, e.made[0].closed, "of the running set")
	assert.Equal(t, 1, e.made[1].closed)
}

// seats a quota with nothing to refuse.
type seats struct{}

func (*seats) Acquire() (func(), error) { return func() {}, nil }

// TestBuildGivesTheQuota every proxy of a set counts on the same one.
func TestBuildGivesTheQuota(t *testing.T) {
	m, e := newMaker()
	quota := &seats{}

	_, err := m.Build(nil, resourceOf(_unspecified, httpTo(_server),
		httpsTo(_server)), Dial{Conns: quota})

	require.NoError(t, err)
	require.Len(t, e.made, 2)
	for _, p := range e.made {
		assert.Same(t, quota, p.opts.Conns)
	}
}

// TestReclaimStopsAtEnough no more connections are closed than needed.
func TestReclaimStopsAtEnough(t *testing.T) {
	m, e := newMaker()
	s := build(t, m, nil, resourceOf(_unspecified, httpTo("a.example.com"),
		httpTo("b.example.com"), httpTo("c.example.com")), nil)
	closed := func() int {
		return e.made[0].closed + e.made[1].closed + e.made[2].closed
	}

	assert.True(t, s.Reclaim(func() bool { return closed() == 2 }))
	assert.Equal(t, 2, closed())

	assert.False(t, s.Reclaim(func() bool { return false }))
	assert.Equal(t, 5, closed(), "every one tried")
}

func TestNilSet(t *testing.T) {
	var s *Set

	_, ok := s.Load(KeyOf(httpTo(_server)))

	assert.False(t, ok)
	assert.NotPanics(t, func() { s.Release(nil) })
	assert.False(t, s.Reclaim(func() bool { return true }))
}

func TestOf(t *testing.T) {
	first := httpTo(_server)
	first.MaxConns = 8
	res := resourceOf(_unspecified, first, httpTo(_server), httpsTo(_server),
		&edgepb.Upstream{})

	got := Of(res)

	require.Len(t, got, 2, "each server once per protocol")
	assert.Equal(t, uint32(8), got[0].GetMaxConns(), "the first one")
	assert.Equal(t, _protocolHTTPS, got[1].GetProtocol())
}
