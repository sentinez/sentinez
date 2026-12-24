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
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// h3Origin serves handler over HTTP/3 on a loopback port, and returns its
// address.
func h3Origin(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	ts := httptest.NewTLSServer(nil)
	certs := ts.TLS.Certificates
	ts.Close()

	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http3.Server{Handler: handler,
		TLSConfig: http3.ConfigureTLSConfig(
			&tls.Config{Certificates: certs})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(udp)
	}()
	t.Cleanup(func() {
		_ = srv.Close()
		<-done
		_ = udp.Close()
	})

	return udp.LocalAddr().String()
}

// newH3Transport a transport that reaches addr over HTTP/3, and falls back
// to tcp.
func newH3Transport(addr string, tcp http.RoundTripper) *AltSvcTransport {
	tr := NewAltSvcTransport(szhttp.ReverseOptions{
		TLS: &tls.Config{InsecureSkipVerify: true}})
	tr.tcp = tcp
	tr.altAddr, tr.expires = addr, time.Now().Add(time.Hour)

	return tr
}

// closedAddr a UDP address nothing listens on.
func closedAddr(t *testing.T) string {
	t.Helper()
	udp, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, udp.Close())

	return udp.LocalAddr().String()
}

// TestAltSvcTransport_Replay a request the upstream may have handled is not
// sent twice, unless that does no harm.
func TestAltSvcTransport_Replay(t *testing.T) {
	// handles the request, then resets its stream
	handled := h3Origin(t, func(http.ResponseWriter, *http.Request) {
		panic(http.ErrAbortHandler)
	})
	tests := []struct {
		name       string
		giveMethod string
		giveKey    string
		giveAddr   string
		wantTCP    int
	}{
		{"POST handled", http.MethodPost, "", handled, 0},
		{"PATCH handled", http.MethodPatch, "", handled, 0},
		{"DELETE handled", http.MethodDelete, "", handled, 0},
		{"POST with a key", http.MethodPost, "k1", handled, 1},
		{"GET handled", http.MethodGet, "", handled, 1},
		{"POST never sent", http.MethodPost, "", closedAddr(t), 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tcp := &fakeTransport{}
			tr := newH3Transport(tt.giveAddr, tcp)
			req, err := http.NewRequest(tt.giveMethod,
				"https://up.example/", nil)
			require.NoError(t, err)
			req.Header.Set("Idempotency-Key", tt.giveKey)

			_, err = tr.RoundTrip(req)

			assert.Equal(t, tt.wantTCP == 0, err != nil, "err %v", err)
			assert.Equal(t, tt.wantTCP, tcp.calls)
			assert.False(t, tr.h3Ready(), "broken in any case")
		})
	}
}

// TestAltSvcTransport_Abort a client that aborts its request neither sends
// it again nor puts the upstream back on TCP for the others.
func TestAltSvcTransport_Abort(t *testing.T) {
	handling := make(chan struct{}, 1)
	addr := h3Origin(t, func(_ http.ResponseWriter, r *http.Request) {
		handling <- struct{}{}
		<-r.Context().Done()
	})
	tcp := &fakeTransport{}
	tr := newH3Transport(addr, tcp)

	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"https://up.example/", nil)
	require.NoError(t, err)
	go func() {
		<-handling
		cancel()
	}()

	_, err = tr.RoundTrip(req)

	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, tcp.calls)
	assert.True(t, tr.h3Ready())
}

// TestAltSvcTransport_BodyFails as an abort: the body of the client broke.
func TestAltSvcTransport_BodyFails(t *testing.T) {
	addr := h3Origin(t, func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		panic(http.ErrAbortHandler)
	})
	tcp := &fakeTransport{}
	tr := newH3Transport(addr, tcp)
	req := newStreamRequest(t, "")
	req.Body = io.NopCloser(iotest.ErrReader(errors.New("client gone")))

	_, err := tr.RoundTrip(req)

	require.Error(t, err)
	assert.Zero(t, tcp.calls)
	assert.True(t, tr.h3Ready())
}

// TestAltSvcTransport_AbortWhileDialing the dial the others wait for goes
// on without the request that started it.
func TestAltSvcTransport_AbortWhileDialing(t *testing.T) {
	addr := h3Origin(t, func(http.ResponseWriter, *http.Request) {})
	tr := newH3Transport(addr, &fakeTransport{})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	conn, err := tr.dialH3(ctx, "up.example:443",
		http3.ConfigureTLSConfig(&tls.Config{InsecureSkipVerify: true}), nil)

	require.NoError(t, err)
	require.NoError(t, conn.CloseWithError(0, ""))
}

func TestTrackedBody(t *testing.T) {
	b := &trackedBody{body: strings.NewReader("ab")}
	assert.True(t, b.stop(), "unread")
	_, err := b.Read(make([]byte, 1))
	require.ErrorIs(t, err, http.ErrBodyReadAfterClose,
		"no read once it is sent again")

	b = &trackedBody{body: strings.NewReader("ab")}
	_, err = b.Read(make([]byte, 1))
	require.NoError(t, err)
	assert.False(t, b.stop(), "read")

	b = &trackedBody{body: strings.NewReader("")}
	_, err = b.Read(make([]byte, 1))
	require.ErrorIs(t, err, io.EOF)
	assert.False(t, b.failed(), "EOF is no failure")
	assert.True(t, b.stop(), "empty")
}
