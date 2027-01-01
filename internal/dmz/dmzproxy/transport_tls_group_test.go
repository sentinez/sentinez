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
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/sentinez/common/szlog"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// eventLines the writer of the logs of a chain, giving the events, of type
// E, of its lines saying message.
type eventLines[E any] struct {
	message string
	events  chan E
}

// ingressLine the fields these tests read of an ingress event.
type ingressLine struct {
	Protocol string `json:"protocol"`
	TLSGroup string `json:"tls_group"`
}

// Write implements io.Writer: one line, as zap writes it.
func (l eventLines[E]) Write(b []byte) (int, error) {
	var line struct {
		Event   json.RawMessage `json:"event"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal(b, &line); err != nil {
		return 0, err
	}

	if line.Message != l.message {
		return len(b), nil
	}

	var event E
	if err := json.Unmarshal(line.Event, &event); err != nil {
		return 0, err
	}
	l.events <- event

	return len(b), nil
}

// next the next event logged: after the client got its response.
func (l eventLines[E]) next(t *testing.T) E {
	t.Helper()

	select {
	case event := <-l.events:
		return event
	case <-time.After(10 * time.Second):
		require.Fail(t, "no event", l.message)
		var none E
		return none
	}
}

// groupTransport a transport of proto to the edges of these tests, its
// handshakes offering groups (nil: those of Go) and resuming sessions.
func groupTransport(t *testing.T, proto string,
	groups []tls.CurveID) http.RoundTripper {
	t.Helper()

	conf := &tls.Config{
		ServerName:         _engineHost,
		CurvePreferences:   groups,
		ClientSessionCache: tls.NewLRUClientSessionCache(1),
		InsecureSkipVerify: true, //nolint:gosec // self-signed test cert
	}

	if proto == "HTTP/3.0" {
		h3 := &http3.Transport{TLSClientConfig: conf}
		t.Cleanup(func() { _ = h3.Close() })

		return h3
	}

	std := &http.Transport{
		TLSClientConfig:   conf,
		ForceAttemptHTTP2: proto == "HTTP/2.0",
	}
	t.Cleanup(std.CloseIdleConnections)

	return std
}

// getTLS makes a GET to the edge at addr, on a conn of its own, and
// reports whether it resumed a session.
func getTLS(t *testing.T, rt http.RoundTripper, addr string) bool {
	t.Helper()

	resp := getPath(t, rt, addr, "/")
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.NotNil(t, resp.TLS)

	return resp.TLS.DidResume
}

// getPath the response, its body closed, to a GET of path to the edge at
// addr, on a conn of its own.
func getPath(t *testing.T, rt http.RoundTripper, addr,
	path string) *http.Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"https://"+addr+path, nil)
	require.NoError(t, err)
	req.Host = _engineHost

	client := &http.Client{Transport: rt, Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	// the next request makes a handshake
	client.CloseIdleConnections()

	return resp
}

// tlsEngine an engine of the edge and the protocols it serves over TLS.
type tlsEngine struct {
	name   string
	make   func(*settingpb.Config) Engine
	protos []string
}

func tlsEngines() []tlsEngine {
	tcp := []string{"HTTP/1.1", "HTTP/2.0"}

	return []tlsEngine{
		{"std", Standard, tcp},
		{"quic", Quic, append([]string{"HTTP/3.0"}, tcp...)},
		{"hertz", Hertz, tcp},
	}
}

// newOrigin the url of an origin answering 200 to every request.
func newOrigin(t *testing.T) string {
	t.Helper()

	up := httptest.NewServer(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(up.Close)

	return up.URL
}

// TestEnginesLogTLSGroup every engine logs the key exchange group of the
// connection of a request, of a full handshake as of a resumed session.
func TestEnginesLogTLSGroup(t *testing.T) {
	up := newOrigin(t)

	for _, engine := range tlsEngines() {
		lines := eventLines[ingressLine]{"http: request",
			make(chan ingressLine, 1)}
		addr := serveEngine(t, engine.make(&settingpb.Config{}),
			blockAdmin(up), option.WithLogWriter(lines),
			option.WithLevel(szlog.LevelInfo))

		for _, proto := range engine.protos {
			t.Run(engine.name+"/"+proto, func(t *testing.T) {
				testTLSGroup(t, addr, proto, lines)
			})
		}
	}
}

// testTLSGroup checks the events in lines of the edge at addr, for the
// clients of proto.
func testTLSGroup(t *testing.T, addr, proto string,
	lines eventLines[ingressLine]) {
	t.Helper()

	tests := []struct {
		name string
		give []tls.CurveID
		want string
	}{
		{"hybrid", nil, "X25519MLKEM768"},
		{"classical", []tls.CurveID{tls.X25519}, "x25519"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rt := groupTransport(t, proto, tt.give)

			for _, wantResumed := range []bool{false, true} {
				assert.Equal(t, wantResumed, getTLS(t, rt, addr))

				got := lines.next(t)
				assert.Equal(t, proto, got.Protocol)
				assert.Equal(t, tt.want, got.TLSGroup)
			}
		})
	}
}
