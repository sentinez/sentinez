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

package realtimehdl

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_readTimeout = 5 * time.Second
	_origin      = "https://console.example.com"
)

// newServer serves Handler, and returns its websocket URL.
func newServer(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			ctx := httpx.NewContext(r, w, szhttp.TrustedProxies{})
			defer func() { _ = ctx.Close() }()
			_ = New([]string{_origin})(ctx)
		}))
	t.Cleanup(srv.Close)

	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

func dial(t *testing.T, url, id string) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(url+"/ws?id="+id, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	return conn
}

// join dials as id, and waits for the server to have added the client.
func join(t *testing.T, url, id string) *websocket.Conn {
	t.Helper()
	conn := dial(t, url, id)
	say(t, conn, "joined")
	waitFor(t, conn, "From "+id+": joined")

	return conn
}

func say(t *testing.T, conn *websocket.Conn, msg string) {
	t.Helper()
	require.NoError(t, conn.WriteMessage(
		websocket.TextMessage, []byte(msg)))
}

// waitFor reads conn until want.
func waitFor(t *testing.T, conn *websocket.Conn, want string) {
	t.Helper()
	require.NoError(t, conn.SetReadDeadline(
		time.Now().Add(_readTimeout)))

	for {
		_, msg, err := conn.ReadMessage()
		require.NoError(t, err, "waiting for %.40q", want)
		if string(msg) == want {
			return
		}
	}
}

// TestHandler_SameId a client that gives the id of another neither takes
// its messages nor is closed when it leaves.
func TestHandler_SameId(t *testing.T) {
	url := newServer(t)
	first, second := join(t, url, "alice"), join(t, url, "alice")
	other := join(t, url, "bob")

	say(t, other, "one")
	waitFor(t, first, "From bob: one")
	waitFor(t, second, "From bob: one")

	require.NoError(t, first.Close())
	// the server has seen it leave
	time.Sleep(100 * time.Millisecond)

	say(t, other, "two")
	waitFor(t, second, "From bob: two")
}

// TestHandler_SlowClient a client that reads nothing delays no other.
func TestHandler_SlowClient(t *testing.T) {
	url := newServer(t)
	dial(t, url, "slow")
	fast := join(t, url, "fast")

	// more than the socket buffers of the slow one hold
	msg := strings.Repeat("a", 60<<10)
	for range 300 {
		say(t, fast, msg)
		waitFor(t, fast, "From fast: "+msg)
	}
}

// TestHandler_ConcurrentBroadcast run with -race: the messages of several
// clients reach one connection.
func TestHandler_ConcurrentBroadcast(t *testing.T) {
	url := newServer(t)
	reader := join(t, url, "reader")

	var wg sync.WaitGroup
	for range 8 {
		conn := join(t, url, "writer")
		wg.Go(func() {
			for range 5 {
				assert.NoError(t, conn.WriteMessage(
					websocket.TextMessage, []byte("hi")))
			}
		})
	}
	wg.Wait()

	for range 40 {
		waitFor(t, reader, "From writer: hi")
	}
}

func TestHandler_MessageTooLarge(t *testing.T) {
	conn := join(t, newServer(t), "alice")
	say(t, conn, strings.Repeat("a", 64<<10+1))

	require.NoError(t, conn.SetReadDeadline(
		time.Now().Add(_readTimeout)))
	_, _, err := conn.ReadMessage()
	assert.True(t, websocket.IsCloseError(err,
		websocket.CloseMessageTooBig), "got %v", err)
}

type originTest struct {
	name       string
	giveHeader http.Header
	wantStatus int
}

var _originTests = []originTest{
	{
		name:       "console",
		giveHeader: http.Header{"Origin": {_origin}},
		wantStatus: http.StatusSwitchingProtocols,
	},
	{
		name:       "other site",
		giveHeader: http.Header{"Origin": {"https://evil.example"}},
		wantStatus: http.StatusForbidden,
	},
	{
		name:       "opaque origin",
		giveHeader: http.Header{"Origin": {"null"}},
		wantStatus: http.StatusForbidden,
	},
	{
		name:       "no origin",
		wantStatus: http.StatusSwitchingProtocols,
	},
	{
		name:       "no origin with cookies",
		giveHeader: http.Header{"Cookie": {"session=1"}},
		wantStatus: http.StatusForbidden,
	},
}

func TestHandler_Origin(t *testing.T) {
	url := newServer(t)
	for _, tt := range _originTests {
		t.Run(tt.name, func(t *testing.T) {
			conn, resp, err := websocket.DefaultDialer.Dial(
				url+"/ws?id=alice", tt.giveHeader)
			if err == nil {
				defer func() { _ = conn.Close() }()
			}

			require.NotNil(t, resp, "%v", err)
			assert.Equal(t, tt.wantStatus, resp.StatusCode)
		})
	}
}
