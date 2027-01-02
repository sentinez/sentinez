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

package szhttp

import (
	"context"
	"net"
)

// UpstreamDial what bounds the connections to an upstream, however they are
// dialed. The zero one refuses the addresses no upstream has, and counts
// nothing.
type UpstreamDial struct {
	// Guard refuses the addresses the upstream may not resolve to
	Guard UpstreamGuard
	// Conns, when not nil, bounds the connections to the upstream with
	// those of everything else it is given to: past it a dial fails with
	// ErrConnQuota
	Conns ConnQuota
}

// Dialer returns the DialContext of d within the bounds of u: it dials no
// address Guard refuses, and each connection holds a place of Conns until it
// is closed.
func (u UpstreamDial) Dialer(d net.Dialer) func(ctx context.Context,
	network, addr string) (net.Conn, error) {
	d.Control = u.Guard.Control

	return func(ctx context.Context, network, addr string) (net.Conn,
		error) {
		return DialIn(u.Conns, func() (net.Conn, error) {
			return d.DialContext(ctx, network, addr)
		})
	}
}
