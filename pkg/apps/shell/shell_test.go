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

package shell

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/client/connection"
	"github.com/sentinez/core/szhttp"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/apps/shell/nodes"
	"github.com/sentinez/sentinez/pkg/apps/shell/sandbox"
	"github.com/sentinez/sentinez/pkg/apps/shell/session"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const _origin = "https://console.test"

// fakes an edge, and sandboxes whose shell prints back what is typed until
// it reads "exit".
type fakes struct{}

func (fakes) List(context.Context) ([]nodes.Node, error) {
	return []nodes.Node{{Name: "edge-1", Zone: "HAN", Ready: true,
		GRPC: "127.0.0.1:1"}}, nil
}

func (f fakes) Find(ctx context.Context, name string) (nodes.Node, error) {
	found, err := f.List(ctx)
	if name != "edge-1" {
		return nodes.Node{}, nodes.ErrNotFound
	}

	return found[0], err
}

func (fakes) Dial(addr string) (*grpc.ClientConn, error) {
	return connection.Conn(addr)
}

func (fakes) Check(context.Context) error                    { return nil }
func (fakes) Sweep(context.Context, func(string) bool) error { return nil }
func (fakes) Close(context.Context) error                    { return nil }
func (f fakes) Prepare(context.Context, string) (sandbox.Sandbox, error) {
	return f, nil
}
func (fakes) Relay() netip.Addr { return netip.MustParseAddr("127.9.8.5") }
func (fakes) Subnet() netip.Prefix {
	return netip.MustParsePrefix("127.0.0.0/8")
}

func (fakes) Start(context.Context, []string) (sandbox.Terminal, error) {
	term, shell := net.Pipe()
	go func() {
		defer func() { _ = shell.Close() }()
		buf := make([]byte, 64)
		for {
			n, err := shell.Read(buf)
			if err != nil || string(buf[:n]) == "exit" {
				return
			}
			_, _ = shell.Write(buf[:n])
		}
	}()

	return terminal{term}, nil
}

type terminal struct{ net.Conn }

func (terminal) Resize(context.Context, uint16, uint16) error { return nil }

func testConf() *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_SHELL_PUBLIC_URL.String(): "wss://shell.test/",
		settingpb.Sz_SZ_CLIENT_ORIGIN.String():    _origin,
	}}
}

// serveShell serves the WebSocket of a Server, and returns its service and
// the URL to dial.
func serveShell(t *testing.T) (*service, string) {
	t.Helper()

	manager := session.NewManager(fakes{}, fakes{})
	s, err := newServer(testConf(), fakes{}, manager)
	require.NoError(t, err)

	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			ctx := httpx.NewContext(r, w, szhttp.TrustedProxies{})
			_ = s.serve(ctx, []string{_origin})
		}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() {
		assert.NoError(t, manager.Shutdown(context.Background()))
	})

	return &service{finder: fakes{}, manager: manager, url: "wss://x"},
		"ws" + strings.TrimPrefix(srv.URL, "http")
}

func dial(t *testing.T, url, origin string) (*websocket.Conn, error) {
	t.Helper()

	conn, resp, err := websocket.DefaultDialer.Dial(url,
		http.Header{"Origin": {origin}})
	if resp != nil {
		_ = resp.Body.Close()
	}
	if err != nil {
		return nil, err
	}
	t.Cleanup(func() { _ = conn.Close() })

	return conn, conn.SetReadDeadline(time.Now().Add(10 * time.Second))
}

func readMessage(t *testing.T, conn *websocket.Conn) message {
	t.Helper()

	var m message
	require.NoError(t, conn.ReadJSON(&m))

	return m
}

func TestServe(t *testing.T) {
	svc, url := serveShell(t)
	opened, err := svc.OpenSession(t.Context(),
		&shellpb.OpenSessionRequest{Node: "edge-1", UserId: "user"})
	require.NoError(t, err)

	conn, err := dial(t, url, _origin)
	require.NoError(t, err)
	auth := message{Type: _typeAuth, Ticket: opened.GetTicket()}
	require.NoError(t, conn.WriteJSON(auth))
	assert.Equal(t, _typeReady, readMessage(t, conn).Type)

	require.NoError(t, conn.WriteJSON(
		message{Type: _typeResize, Cols: 80, Rows: 24}))
	require.NoError(t, conn.WriteMessage(websocket.BinaryMessage,
		[]byte("ls")))
	kind, got, err := conn.ReadMessage()
	require.NoError(t, err)
	assert.Equal(t, websocket.BinaryMessage, kind)
	assert.Equal(t, "ls", string(got))

	// the ticket works once
	again, err := dial(t, url, _origin)
	require.NoError(t, err)
	require.NoError(t, again.WriteJSON(auth))
	assert.Equal(t, message{Type: _typeExit, Reason: _reasonTicket},
		readMessage(t, again))

	require.NoError(t, conn.WriteMessage(websocket.BinaryMessage,
		[]byte("exit")))
	assert.Equal(t, message{Type: _typeExit, Reason: _reasonExited},
		readMessage(t, conn))
}

func TestServe_Refused(t *testing.T) {
	_, url := serveShell(t)

	_, err := dial(t, url, "https://evil.test")
	require.ErrorIs(t, err, websocket.ErrBadHandshake)

	for _, first := range []message{
		{Type: _typeAuth, Ticket: "wrong"}, {Type: _typeAuth},
		{Type: _typeResize, Cols: 1, Rows: 1},
	} {
		conn, err := dial(t, url, _origin)
		require.NoError(t, err)
		require.NoError(t, conn.WriteJSON(first))
		assert.Equal(t, _reasonTicket, readMessage(t, conn).Reason)
	}
}

func TestService(t *testing.T) {
	svc, _ := serveShell(t)

	list, err := svc.ListNodes(t.Context(), &shellpb.ListNodesRequest{})
	require.NoError(t, err)
	require.Len(t, list.GetNodes(), 1)
	assert.Equal(t, "edge-1", list.GetNodes()[0].GetName())

	open := func(node string) error {
		_, err := svc.OpenSession(t.Context(),
			&shellpb.OpenSessionRequest{Node: node, UserId: "user"})

		return err
	}
	assert.Equal(t, codes.NotFound, status.Code(open("edge-2")))
	require.NoError(t, open("edge-1"))
	require.NoError(t, open("edge-1"))
	assert.Equal(t, codes.ResourceExhausted, status.Code(open("edge-1")))
}

func TestAuthorizeAPI(t *testing.T) {
	tests := []struct {
		name string
		cn   string
		want codes.Code
	}{
		{"api server", identity.APIServer, codes.OK},
		{"szctl", identity.Ctl, codes.PermissionDenied},
		{"an edge", identity.Edge, codes.PermissionDenied},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cert := &x509.Certificate{
				Subject: pkix.Name{CommonName: tt.cn}}
			ctx := peer.NewContext(t.Context(), &peer.Peer{
				AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{
					VerifiedChains: [][]*x509.Certificate{{cert}},
				}},
			})

			_, err := authorizeAPI(ctx, nil, nil,
				func(context.Context, any) (any, error) { return nil, nil })
			assert.Equal(t, tt.want, status.Code(err))
		})
	}
}

func TestPublicURL(t *testing.T) {
	tests := []struct {
		name, give, want string
	}{
		{"wss", "wss://shell.test", "wss://shell.test/shell/ws"},
		{"slash", "ws://localhost:9005/", "ws://localhost:9005/shell/ws"},
		{"unset", "", ""},
		{"https", "https://shell.test", ""},
		{"path", "wss://shell.test/a", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conf := testConf()
			conf.Env[settingpb.Sz_SZ_SHELL_PUBLIC_URL.String()] = tt.give

			got, err := publicURL(conf)
			assert.Equal(t, tt.want == "", err != nil, "%v", err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestGrpcAddress_NeedsTLS(t *testing.T) {
	conf := testConf()
	_, err := grpcAddress(conf)
	require.NoError(t, err)

	conf.Env[settingpb.Sz_SZ_SHELL_GRPC_ADDRESS.String()] = "0.0.0.0:9006"
	_, err = grpcAddress(conf)
	require.ErrorIs(t, err, errNeedsTLS)
}
