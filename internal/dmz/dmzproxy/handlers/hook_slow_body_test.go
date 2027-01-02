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

package handlers

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// postSlowly posts head then, after wait, tail to the edge at base, and
// returns the status of the answer.
func postSlowly(t *testing.T, base, head, tail string,
	wait time.Duration) int {
	t.Helper()

	conn, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	_, err = fmt.Fprintf(conn, "POST /login HTTP/1.1\r\nHost: %s\r\n"+
		"Content-Length: %d\r\n\r\n%s", _servedHost,
		len(head)+len(tail), head)
	require.NoError(t, err)

	time.Sleep(wait)
	_, err = io.WriteString(conn, tail)
	require.NoError(t, err)

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return resp.StatusCode
}

// TestHookSlowBody a hook checks a body the client sends slowly as one sent
// at once: the wait is not the time of the script, 50 ms at most.
func TestHookSlowBody(t *testing.T) {
	const check = `
---@stage http.request/secrule
function f(ctx)
  if ctx:body():find("<script", 1, true) then ctx:respond(403, "no") end
end`

	tests := []struct {
		name       string
		giveScript string
		giveTail   string
		want       int
	}{
		{"refused", check, "=<script>", http.StatusForbidden},
		{"harmless", "---@on_error block" + check, "=hello",
			http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, _ := serveEdge(t, func(w http.ResponseWriter,
				r *http.Request) {
				_, _ = io.Copy(w, r.Body)
			}, func(st *edgepb.Setting) {
				st.Scripting = &edgepb.Scripting{Scripts: []*edgepb.Script{
					{Id: "s1", Source: tt.giveScript}}}
			})

			for _, wait := range []time.Duration{0, 120 * time.Millisecond} {
				assert.Equal(t, tt.want,
					postSlowly(t, base, "comment", tt.giveTail, wait), wait)
			}
		})
	}
}
