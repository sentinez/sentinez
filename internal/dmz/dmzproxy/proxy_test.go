// Copyright 2026 Duc-Hung Ho.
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
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stopped shuts e down, in 5s at most.
func (e *testEdge) stopped(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	require.NoError(t, e.Shutdown(ctx))
}

// returned the error done gets, in 5s at most.
func returned(t *testing.T, done <-chan error) error {
	t.Helper()

	select {
	case err := <-done:
		return err
	case <-time.After(5 * time.Second):
		require.Fail(t, "still running")
		return nil
	}
}

func TestProxyStartAfterShutdown(t *testing.T) {
	for _, engine := range tlsEngines() {
		t.Run(engine.name, func(t *testing.T) {
			e := newTestEdge(t, engine.name)
			e.stopped(t)

			assert.ErrorIs(t, e.Start(), http.ErrServerClosed)
			// the steps Shutdown may come between
			assert.ErrorIs(t, e.buildChain(), http.ErrServerClosed)
			assert.ErrorIs(t, e.serve("127.0.0.1:0"),
				http.ErrServerClosed)
		})
	}
}

// lateServer an engine that Shutdown does not stop, as it comes before the
// engine serves.
type lateServer struct {
	szhttp.Server
	stopped chan struct{}
}

func (*lateServer) Handle(szhttp.RequestHandler) {}

func (s *lateServer) Shutdown(context.Context) error {
	close(s.stopped)

	return nil
}

func (s *lateServer) ListenAndServe(_ string,
	opts ...szhttp.ServerOption) error {
	<-s.stopped
	_, err := szhttp.NewOption(opts...).StdListener.Accept()

	return err
}

// TestProxyShutdownBeforeTheEngineServes the engine finds its listeners
// closed: it does not serve a proxy that was shut down.
func TestProxyShutdownBeforeTheEngineServes(t *testing.T) {
	e := newTestEdge(t, "std")
	e.engine.Server = &lateServer{stopped: make(chan struct{})}

	require.NoError(t, e.buildChain())
	served := make(chan error, 1)
	go func() { served <- e.serve("127.0.0.1:0") }()
	require.Eventually(t, func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()

		return e.Proxy.ln != nil
	}, 5*time.Second, time.Millisecond)
	e.stopped(t)

	assert.ErrorIs(t, returned(t, served), http.ErrServerClosed)
}

// TestProxyShutdownDrains a request in flight is answered, then the proxy
// stops serving and frees its address.
func TestProxyShutdownDrains(t *testing.T) {
	for _, engine := range tlsEngines() {
		t.Run(engine.name, func(t *testing.T) {
			reached := make(chan struct{})
			finish := make(chan struct{})
			up := httptest.NewServer(http.HandlerFunc(
				func(http.ResponseWriter, *http.Request) {
					close(reached)
					<-finish
				}))
			t.Cleanup(up.Close)

			e := newTestEdge(t, engine.name)
			e.origin = up.URL
			e.load(_testDomain)
			served := e.start(t)
			addr := e.ln.std.Addr().String()

			stopped := make(chan error, 1)
			go func() {
				<-reached
				time.AfterFunc(100*time.Millisecond,
					func() { close(finish) })
				stopped <- e.Shutdown(t.Context())
			}()
			e.client(t, _h1, _testDomain).served(t, "/", http.StatusOK)

			require.NoError(t, returned(t, stopped))
			_ = returned(t, served)
			_, err := net.DialTimeout("tcp", addr, time.Second)
			assert.Error(t, err)
		})
	}
}
