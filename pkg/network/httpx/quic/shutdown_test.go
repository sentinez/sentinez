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

package quichttpx

import (
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/core/szhttp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/network"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// _handling how long the handler of drainServer takes.
	_handling = 300 * time.Millisecond
	// _served what it answers.
	_served = "served"
)

// drainServer an edge server on a loopback port, answering after
// _handling.
type drainServer struct {
	szhttp.Server
	url string
	// handling gets a value when a request reaches the handler.
	handling chan struct{}
	// done gets what ListenAndServe returned.
	done chan error
}

func newDrainServer(t *testing.T) *drainServer {
	t.Helper()
	ts := httptest.NewTLSServer(nil)
	conf := &tls.Config{
		Certificates: ts.TLS.Certificates, MinVersion: tls.VersionTLS13,
	}
	ts.Close()

	std, err := network.StdListen("127.0.0.1:0")
	require.NoError(t, err)
	addr := std.Addr().String()
	quic, err := network.QuicListen(addr, network.WithTLSConfig(conf))
	require.NoError(t, err)

	s := &drainServer{
		Server:   NewServer(&settingpb.Config{}),
		url:      "https://" + addr,
		handling: make(chan struct{}, 1),
		done:     make(chan error, 1),
	}
	s.Handle(func(ctx szhttp.Context) error {
		s.handling <- struct{}{}
		time.Sleep(_handling)

		return szhttp.String(ctx, http.StatusOK, []byte(_served))
	})

	go func() {
		err := s.ListenAndServe(addr, szhttp.WithTLSConfig(conf),
			szhttp.WithStdListener(std), szhttp.WithQuicListener(quic))
		// as the edge does once it returns
		_, _ = std.Close(), quic.Close()
		s.done <- err
	}()

	return s
}

// waitHandling waits until a request reaches the handler.
func (s *drainServer) waitHandling(t *testing.T) {
	t.Helper()
	select {
	case <-s.handling:
	case <-time.After(10 * time.Second):
		require.Fail(t, "no request reached the handler")
	}
}

// get the body of a request sent through rt, "" with an error.
func (s *drainServer) get(rt http.RoundTripper) (string, error) {
	resp, err := (&http.Client{Transport: rt}).Get(s.url)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)

	return string(body), err
}

// transports one client transport per protocol of the server.
func transports(t *testing.T) map[string]http.RoundTripper {
	t.Helper()
	// one each: the HTTP/2 transport adds h2 to the protocols of its own
	conf := &tls.Config{InsecureSkipVerify: true}
	h3 := &http3.Transport{TLSClientConfig: conf.Clone()}
	t.Cleanup(func() { _ = h3.Close() })

	return map[string]http.RoundTripper{
		"http1": &http.Transport{TLSClientConfig: conf.Clone()},
		"http2": &http.Transport{
			TLSClientConfig: conf.Clone(), ForceAttemptHTTP2: true,
		},
		"http3": h3,
	}
}

// TestShutdown_RequestInFlight a request the server is handling when it
// stops gets its answer, on every protocol.
func TestShutdown_RequestInFlight(t *testing.T) {
	for name, rt := range transports(t) {
		t.Run(name, func(t *testing.T) {
			s := newDrainServer(t)

			var body string
			errs := make(chan error, 1)
			go func() {
				var err error
				body, err = s.get(rt)
				errs <- err
			}()
			s.waitHandling(t)

			ctx, cancel := context.WithTimeout(t.Context(),
				10*time.Second)
			defer cancel()

			assert.NoError(t, s.Shutdown(ctx))
			require.NoError(t, <-errs)
			assert.Equal(t, _served, body)
			assert.ErrorIs(t, <-s.done, http.ErrServerClosed)
		})
	}
}

// TestShutdown_Timeout the requests still handled when the context ends
// are cut, and the server returns.
func TestShutdown_Timeout(t *testing.T) {
	for name, rt := range transports(t) {
		t.Run(name, func(t *testing.T) {
			s := newDrainServer(t)
			errs := make(chan error, 1)
			go func() {
				_, err := s.get(rt)
				errs <- err
			}()
			s.waitHandling(t)

			ctx, cancel := context.WithTimeout(t.Context(), _handling/6)
			defer cancel()

			assert.ErrorIs(t, s.Shutdown(ctx), context.DeadlineExceeded)
			assert.Error(t, <-errs)
			assert.ErrorIs(t, <-s.done, http.ErrServerClosed)
		})
	}
}
