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

package szruleset

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// addrContext a context of which clientAddr calls RequestIP and
// RemoteAddr only (any other call panics).
type addrContext struct {
	httpContext
	ip     string
	remote string
}

func (c *addrContext) RequestIP() []byte  { return []byte(c.ip) }
func (c *addrContext) RemoteAddr() []byte { return []byte(c.remote) }

//nolint:funlen
func TestClientAddr(t *testing.T) {
	tests := []struct {
		name       string
		giveIP     string
		giveRemote string
		wantClient string
		wantPort   int
	}{
		{
			name:       "peer",
			giveIP:     "203.0.113.9",
			giveRemote: "203.0.113.9:5555",
			wantClient: "203.0.113.9",
			wantPort:   5555,
		},
		{
			name:       "peer ipv6",
			giveIP:     "2001:db8::1",
			giveRemote: "[2001:db8::1]:443",
			wantClient: "2001:db8::1",
			wantPort:   443,
		},
		{
			name:       "forwarded by a trusted proxy",
			giveIP:     "198.51.100.4",
			giveRemote: "10.0.0.2:5555",
			wantClient: "198.51.100.4",
		},
		{
			name:       "remote without port",
			giveIP:     "203.0.113.9",
			giveRemote: "203.0.113.9",
			wantClient: "203.0.113.9",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, port := clientAddr(&addrContext{
				ip: tt.giveIP, remote: tt.giveRemote,
			})

			assert.Equal(t, tt.wantClient, client)
			assert.Equal(t, tt.wantPort, port)
		})
	}
}
