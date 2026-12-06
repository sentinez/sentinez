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

package variable

import (
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// httpContext szhttp.Context, under a name that does not clash with its
// Context method once embedded.
type httpContext = szhttp.Context

// fwdContext a context of which proxyAddXForwardedFor calls RequestIP,
// RemoteAddr and VisitRequestHeaders only (any other call panics).
type fwdContext struct {
	httpContext
	ip     string
	remote string
	xff    []string
}

func (c *fwdContext) RequestIP() []byte  { return []byte(c.ip) }
func (c *fwdContext) RemoteAddr() []byte { return []byte(c.remote) }

func (c *fwdContext) VisitRequestHeaders(visit func(k, v []byte)) {
	visit([]byte("Accept"), []byte("*/*"))
	for _, v := range c.xff {
		visit([]byte("X-Forwarded-For"), []byte(v))
	}
}

//nolint:funlen
func TestProxyAddXForwardedFor(t *testing.T) {
	tests := []struct {
		name       string
		giveIP     string
		giveRemote string
		giveXFF    []string
		want       string
	}{
		{
			name:       "no header",
			giveIP:     "203.0.113.9",
			giveRemote: "203.0.113.9:5555",
			want:       "203.0.113.9",
		},
		{
			name:       "untrusted peer, spoofed header dropped",
			giveIP:     "203.0.113.9",
			giveRemote: "203.0.113.9:5555",
			giveXFF:    []string{"1.1.1.1"},
			want:       "203.0.113.9",
		},
		{
			name:       "trusted peer, header kept",
			giveIP:     "198.51.100.4",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"1.1.1.1, 198.51.100.4"},
			want:       "1.1.1.1, 198.51.100.4, 10.0.0.2",
		},
		{
			name:       "trusted peer, several lines",
			giveIP:     "198.51.100.4",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"1.1.1.1", "198.51.100.4"},
			want:       "1.1.1.1, 198.51.100.4, 10.0.0.2",
		},
		{
			name:       "trusted peer, real ip only",
			giveIP:     "198.51.100.4",
			giveRemote: "[::1]:5555",
			want:       "198.51.100.4, ::1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseProxyVal(&fwdContext{
				ip: tt.giveIP, remote: tt.giveRemote, xff: tt.giveXFF,
			}, VarProxyAddXForwardedFor)
			require.NoError(t, err)

			assert.Equal(t, tt.want, got)
		})
	}
}
