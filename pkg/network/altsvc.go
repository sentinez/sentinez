// Copyright 2026 Sentinéz Labs.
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

package network

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
)

const (
	// _altSvcDefaultMaxAge is the freshness of an entry without "ma"
	// (RFC 7838 section 3.1).
	_altSvcDefaultMaxAge = 24 * time.Hour
	// _h3BrokenFor keeps a failing upstream on TCP before retrying HTTP/3.
	_h3BrokenFor = 5 * time.Minute
	// _h3HandshakeTimeout bounds the QUIC handshake, so an upstream whose
	// UDP port is filtered falls back to TCP quickly instead of hanging.
	_h3HandshakeTimeout = 3 * time.Second
	// _h3SessionCacheSize lets redials resume TLS (and use 0-RTT).
	_h3SessionCacheSize = 16
)

var _ http.RoundTripper = (*AltSvcTransport)(nil)

// AltSvcTransport sends requests over TCP until the upstream advertises
// HTTP/3 through Alt-Svc, then switches to HTTP/3. It is meant for a single
// upstream (one per reverse proxy target).
type AltSvcTransport struct {
	tcp http.RoundTripper
	h3  http.RoundTripper
	// guard refuses the addresses HTTP/3 may not dial, and places are the
	// ones its connections hold; tcp has its own
	guard  szhttp.UpstreamGuard
	places *quicPlaces

	mu          sync.Mutex
	altAddr     string
	expires     time.Time
	brokenUntil time.Time
}

// NewAltSvcTransport returns an [AltSvcTransport] dialing TCP with
// [StandardTransporter], which bounds the TCP connections; opts.TLS, when
// not nil, is the TLS config of both TCP and HTTP/3 (which needs TLS 1.3
// at least). HTTP/3 multiplexes the requests on one QUIC connection, which
// takes a place of opts.Conns as a TCP one does.
func NewAltSvcTransport(opts szhttp.ReverseOptions) *AltSvcTransport {
	t := &AltSvcTransport{tcp: StandardTransporter(opts), guard: opts.Guard,
		places: newQuicPlaces(opts.Conns)}
	t.h3 = &http3.Transport{
		TLSClientConfig: h3TLSConfig(opts.TLS),
		QUICConfig: &quic.Config{
			HandshakeIdleTimeout: _h3HandshakeTimeout,
		},
		Dial: t.dialH3,
	}

	return t
}

// h3TLSConfig the TLS config of HTTP/3 out of conf: TLS 1.3, resuming
// sessions.
func h3TLSConfig(conf *tls.Config) *tls.Config {
	h3 := &tls.Config{}
	if conf != nil {
		h3 = conf.Clone()
	}

	h3.MinVersion = tls.VersionTLS13
	h3.ClientSessionCache = tls.NewLRUClientSessionCache(_h3SessionCacheSize)

	return h3
}

// RoundTrip implements [http.RoundTripper]. An upgrade (a websocket)
// stays on TCP: HTTP/3 has no Upgrade, its transport drops the header.
// A request that fails over HTTP/3 is sent again over TCP, unless the
// upstream may already have handled it (see h3Attempt.replay).
func (t *AltSvcTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.overH3(req) {
		try := newH3Attempt(req)
		resp, err := t.h3.RoundTrip(try.req)
		if err == nil {
			return t.learn(resp), nil
		}

		// the client gave up: that says nothing of the upstream
		if try.aborted() {
			return nil, err
		}

		// nor does a connection refused before it was dialed
		if !errors.Is(err, szhttp.ErrConnQuota) {
			t.markBroken()
		}

		if req, err = try.replay(req, err); err != nil {
			return nil, err
		}
	}

	resp, err := t.tcp.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	return t.learn(resp), nil
}

// CloseIdleConnections closes the idle connections of both transports.
func (t *AltSvcTransport) CloseIdleConnections() {
	for _, rt := range []http.RoundTripper{t.tcp, t.h3} {
		if c, ok := rt.(interface{ CloseIdleConnections() }); ok {
			c.CloseIdleConnections()
		}
	}

	t.places.sweep()
}

// overH3 reports whether req goes over HTTP/3: an https request, not an
// upgrade, once the upstream advertised HTTP/3.
func (t *AltSvcTransport) overH3(req *http.Request) bool {
	return req.URL.Scheme == httpconst.SchemeSecure &&
		req.Header.Get(httpconst.HeaderUpgrade) == "" && t.h3Ready()
}

func (t *AltSvcTransport) h3Ready() bool {
	now := time.Now()

	t.mu.Lock()
	defer t.mu.Unlock()

	return t.altAddr != "" && now.Before(t.expires) &&
		!now.Before(t.brokenUntil)
}

func (t *AltSvcTransport) markBroken() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.brokenUntil = time.Now().Add(_h3BrokenFor)
}

// learn records the upstream's HTTP/3 alternative.
func (t *AltSvcTransport) learn(resp *http.Response) *http.Response {
	values := resp.Header.Values(httpconst.HeaderAltSvc)
	if len(values) == 0 {
		return resp
	}

	// No usable h3 entry ("clear", ma=0, other protocols) drops HTTP/3.
	addr, maxAge := parseAltSvc(values)
	expires := time.Now().Add(maxAge)

	t.mu.Lock()
	defer t.mu.Unlock()

	t.altAddr, t.expires = addr, expires

	return resp
}

// dialH3 dials the advertised alternative while keeping the origin as SNI,
// as RFC 7838 requires the alternative to present the origin's certificate.
// The upstream chooses the alternative: its address is checked as resolved
// here, and dialed as is.
// Every request of the origin waits for this dial: it does not end with the
// request that started it, but with _h3HandshakeTimeout.
func (t *AltSvcTransport) dialH3(
	ctx context.Context,
	addr string,
	tlsConf *tls.Config,
	conf *quic.Config,
) (*quic.Conn, error) {
	t.mu.Lock()
	alt := t.altAddr
	t.mu.Unlock()

	return t.places.dial(func() (*quic.Conn, error) {
		resolved, err := net.ResolveUDPAddr("udp", altDialAddr(addr, alt))
		if err != nil {
			return nil, err
		}

		if err = t.guard.CheckAddr(resolved); err != nil {
			return nil, err
		}

		return quic.DialAddrEarly(context.WithoutCancel(ctx),
			resolved.String(), tlsConf, conf)
	})
}

// altDialAddr resolves an alt-authority such as ":8443" against the origin.
func altDialAddr(origin, alt string) string {
	host, port, err := net.SplitHostPort(alt)
	if err != nil {
		return origin
	}

	if host == "" {
		if host, _, err = net.SplitHostPort(origin); err != nil {
			return origin
		}
	}

	return net.JoinHostPort(host, port)
}

// parseAltSvc returns the first h3 alt-authority and its max age, or zero
// values for "clear" or when no h3 entry is usable.
func parseAltSvc(values []string) (string, time.Duration) {
	for _, value := range values {
		for entry := range strings.SplitSeq(value, ",") {
			if addr, maxAge, ok := parseAltSvcEntry(entry); ok {
				return addr, maxAge
			}
		}
	}

	return "", 0
}

func parseAltSvcEntry(entry string) (string, time.Duration, bool) {
	params := strings.Split(entry, ";")

	proto, authority, found := strings.Cut(strings.TrimSpace(params[0]), "=")
	if !found || proto != http3.NextProtoH3 {
		return "", 0, false
	}

	authority, err := strconv.Unquote(authority)
	if err != nil || authority == "" {
		return "", 0, false
	}

	maxAge := _altSvcDefaultMaxAge
	for _, param := range params[1:] {
		key, val, _ := strings.Cut(strings.TrimSpace(param), "=")
		if key != "ma" {
			continue
		}

		secs, err := strconv.ParseUint(strings.Trim(val, `"`), 10, 32)
		if err != nil {
			return "", 0, false
		}

		maxAge = time.Duration(secs) * time.Second
	}

	return authority, maxAge, maxAge > 0
}
