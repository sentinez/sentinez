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

package szhttp

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

//nolint:funlen
func TestParseTrustedProxies(t *testing.T) {
	tests := []struct {
		name      string
		give      string
		wantTrust []string
		wantNot   []string
	}{
		{
			name:    "empty",
			give:    "",
			wantNot: []string{"127.0.0.1", "10.0.0.1"},
		},
		{
			name:      "cidr and ip",
			give:      " 10.0.0.0/8 , 192.0.2.7,,",
			wantTrust: []string{"10.1.2.3", "192.0.2.7", "::ffff:10.0.0.1"},
			wantNot:   []string{"192.0.2.8", "11.0.0.1", "garbage", ""},
		},
		{
			name:      "ipv6",
			give:      "2001:db8::/32,::1",
			wantTrust: []string{"2001:db8::5", "::1"},
			wantNot:   []string{"2001:db9::1", "127.0.0.1"},
		},
		{
			name:      "ipv4 mapped cidr",
			give:      "::ffff:10.0.0.0/104",
			wantTrust: []string{"10.9.9.9", "::ffff:10.0.0.1"},
			wantNot:   []string{"11.0.0.1"},
		},
		{
			name:      "unmasked cidr",
			give:      "10.1.2.3/8",
			wantTrust: []string{"10.200.0.1"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxies, err := ParseTrustedProxies(tt.give)
			require.NoError(t, err)

			for _, addr := range tt.wantTrust {
				assert.True(t, proxies.Trusts([]byte(addr)), addr)
			}

			for _, addr := range tt.wantNot {
				assert.False(t, proxies.Trusts([]byte(addr)), addr)
			}
		})
	}
}

func TestParseTrustedProxiesError(t *testing.T) {
	tests := []struct {
		name string
		give string
	}{
		{name: "not an ip", give: "10.0.0.1,proxy"},
		{name: "bad cidr", give: "10.0.0.0/33"},
		{name: "short mapped cidr", give: "::ffff:0.0.0.0/80"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseTrustedProxies(tt.give)
			assert.Error(t, err)
		})
	}
}

//nolint:funlen
func TestTrustedProxiesClientIP(t *testing.T) {
	proxies, err := ParseTrustedProxies("10.0.0.0/8,::1")
	require.NoError(t, err)

	tests := []struct {
		name       string
		giveRemote string
		giveXFF    []string
		giveRealIP string
		want       string
	}{
		{
			name:       "untrusted peer, headers ignored",
			giveRemote: "203.0.113.9:5555",
			giveXFF:    []string{"1.1.1.1"},
			giveRealIP: "1.1.1.1",
			want:       "203.0.113.9",
		},
		{
			name:       "trusted peer, no headers",
			giveRemote: "10.0.0.2:5555",
			want:       "10.0.0.2",
		},
		{
			name:       "trusted peer, one hop",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"198.51.100.4"},
			want:       "198.51.100.4",
		},
		{
			name:       "spoofed left hop skipped",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"1.1.1.1, 198.51.100.4"},
			want:       "198.51.100.4",
		},
		{
			name:       "trusted hops skipped",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"1.1.1.1, 198.51.100.4, 10.0.0.9"},
			want:       "198.51.100.4",
		},
		{
			name:       "several lines, last one first",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"1.1.1.1", "198.51.100.4, 10.0.0.9"},
			want:       "198.51.100.4",
		},
		{
			name:       "only trusted hops",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"10.0.0.7, 10.0.0.9"},
			want:       "10.0.0.7",
		},
		{
			name:       "hop with port",
			giveRemote: "[::1]:5555",
			giveXFF:    []string{"[2001:db8::7]:443"},
			want:       "2001:db8::7",
		},
		{
			name:       "invalid hop stops at last trusted",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"198.51.100.4, unknown, 10.0.0.9"},
			want:       "10.0.0.9",
		},
		{
			name:       "invalid right-most hop",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"unknown"},
			want:       "10.0.0.2",
		},
		{
			name:       "empty hops",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{" , 198.51.100.4 ,, "},
			want:       "198.51.100.4",
		},
		{
			name:       "real ip",
			giveRemote: "10.0.0.2:5555",
			giveRealIP: " 198.51.100.4 ",
			want:       "198.51.100.4",
		},
		{
			name:       "invalid real ip",
			giveRemote: "10.0.0.2:5555",
			giveRealIP: "nope",
			want:       "10.0.0.2",
		},
		{
			name:       "xff before real ip",
			giveRemote: "10.0.0.2:5555",
			giveXFF:    []string{"198.51.100.4"},
			giveRealIP: "1.1.1.1",
			want:       "198.51.100.4",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			xff := make([][]byte, len(tt.giveXFF))
			for i, line := range tt.giveXFF {
				xff[i] = []byte(line)
			}

			got := proxies.ClientIP([]byte(tt.giveRemote), xff,
				[]byte(tt.giveRealIP))
			assert.Equal(t, tt.want, string(got))
		})
	}
}

func TestTrustedProxiesZero(t *testing.T) {
	var proxies TrustedProxies

	got := proxies.ClientIP([]byte("127.0.0.1:80"),
		[][]byte{[]byte("1.1.1.1")}, []byte("1.1.1.1"))

	assert.Equal(t, "127.0.0.1", string(got))
}

func TestTrustedProxiesTrustsAddr(t *testing.T) {
	proxies, err := ParseTrustedProxies("10.0.0.0/8, 2001:db8::1")
	require.NoError(t, err)

	tests := []struct {
		name string
		give string
		want bool
	}{
		{name: "in prefix", give: "10.1.2.3", want: true},
		{name: "ipv4 mapped", give: "::ffff:10.1.2.3", want: true},
		{name: "ipv6", give: "2001:db8::1", want: true},
		{name: "not trusted", give: "192.0.2.1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := netip.MustParseAddr(tt.give)
			assert.Equal(t, tt.want, proxies.TrustsAddr(addr))
		})
	}
}

func TestTrustedProxiesZeroTrustsNoAddr(t *testing.T) {
	var proxies TrustedProxies

	assert.False(t, proxies.TrustsAddr(netip.MustParseAddr("10.1.2.3")))
}
