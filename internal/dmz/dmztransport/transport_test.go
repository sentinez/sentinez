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

package dmztransport

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestPrefixKeyKeepsNetwork(t *testing.T) {
	for _, network := range []string{
		"0.0.0.0/0", "203.0.113.0/24", "203.0.113.2/32", "2001:db8::/32",
		"2001:db8::1/128",
	} {
		t.Run(network, func(t *testing.T) {
			want := netip.MustParsePrefix(network)

			assert.Equal(t, want, networkOf(prefixKeyOf(want)))
		})
	}
}

func TestCoversIPv4(t *testing.T) {
	tests := []struct {
		give string
		want bool
	}{
		{"::/0", true},
		{"::/16", true},
		{"::/64", true},
		{"::/80", true},
		{"::ffff:0:0/95", true},
		{"::ffff:0:0/96", true},
		{"::/96", false},
		{"::1/128", false},
		{"2001:db8::/32", false},
		{"0.0.0.0/0", false},
		{"198.51.100.0/24", false},
	}

	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			assert.Equal(t, tt.want,
				CoversIPv4(netip.MustParsePrefix(tt.give)))
		})
	}
}

func TestSourceOf(t *testing.T) {
	tests := []struct{ give, want string }{
		{"203.0.113.2", "203.0.113.2/32"},
		{"::ffff:203.0.113.2", "203.0.113.2/32"},
		{"2001:db8::1:2:3:4", "2001:db8::/64"},
	}

	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			assert.Equal(t, tt.want,
				SourceOf(netip.MustParseAddr(tt.give)).String())
		})
	}
}

func TestFlowKeyKeepsFlow(t *testing.T) {
	for _, client := range []string{
		"203.0.113.2:51234", "[2001:db8::1]:443",
	} {
		t.Run(client, func(t *testing.T) {
			flow := Flow{Client: netip.MustParseAddrPort(client), Proto: UDP}

			assert.Equal(t, flow, flowOf(keyOf(flow)))
		})
	}
}
