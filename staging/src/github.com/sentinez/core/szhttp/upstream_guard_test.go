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
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUpstreamGuardCheck(t *testing.T) {
	tests := []struct {
		name string
		give string
		// wantDefault and wantPrivate whether the zero guard, and the one
		// of UpstreamPrivate, let the address be dialed
		wantDefault bool
		wantPrivate bool
	}{
		{"public", "198.51.100.7", true, true},
		{"public v6", "2001:db8::1", true, true},
		{"loopback", "127.0.0.1", true, false},
		{"loopback v6", "::1", true, false},
		{"loopback mapped", "::ffff:127.0.0.1", true, false},
		{"private", "10.1.2.3", true, false},
		{"unique local", "fd12::1", true, false},
		{"carrier", "100.64.0.1", true, false},
		{"metadata", "169.254.169.254", false, false},
		{"metadata mapped", "::ffff:169.254.169.254", false, false},
		{"metadata aws v6", "fd00:ec2::254", false, false},
		{"link-local with zone", "fe80::1%eth0", false, false},
		{"unspecified", "0.0.0.0", false, false},
		{"unspecified v6", "::", false, false},
		{"multicast", "224.0.0.1", false, false},
	}
	private, err := ParseUpstreamGuard(UpstreamPrivate)
	require.NoError(t, err)

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			addr := netip.MustParseAddr(tt.give)

			assertGuard(t, tt.wantDefault, UpstreamGuard{}.Check(addr))
			assertGuard(t, tt.wantPrivate, private.Check(addr))
		})
	}
}

func assertGuard(t *testing.T, want bool, err error) {
	t.Helper()

	if want {
		assert.NoError(t, err)
		return
	}

	assert.ErrorIs(t, err, ErrUpstreamAddr)
}

func TestParseUpstreamGuard(t *testing.T) {
	guard, err := ParseUpstreamGuard(" 198.51.100.0/24, 2001:db8::1 ,")
	require.NoError(t, err)

	tests := []struct {
		give string
		want bool
	}{
		{"198.51.100.7:443", false},
		{"[2001:db8::1]:443", false},
		{"[2001:db8::2]:443", true},
		{"127.0.0.1:80", true},
		{"no address", false},
	}

	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			assertGuard(t, tt.want, guard.Control("tcp", tt.give, nil))
		})
	}
}

func TestParseUpstreamGuardRejectsInvalid(t *testing.T) {
	for _, give := range []string{"public", "10.0.0.0/33", "private;::1"} {
		_, err := ParseUpstreamGuard(give)

		assert.Error(t, err, give)
	}
}

func TestUpstreamGuardCheckAddr(t *testing.T) {
	var guard UpstreamGuard

	assert.NoError(t, guard.CheckAddr(
		&net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 80}))
	assert.ErrorIs(t, guard.CheckAddr(
		&net.TCPAddr{IP: net.IPv4(169, 254, 169, 254), Port: 80}),
		ErrUpstreamAddr)
	assert.ErrorIs(t, guard.CheckAddr(nil), ErrUpstreamAddr)
}
