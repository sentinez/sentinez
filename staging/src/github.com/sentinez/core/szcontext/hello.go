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

package szcontext

import "context"

type contextKey string

const _hello contextKey = "sz.hello"

// Hello what the TLS handshake of a connection found. It lives on the
// connection (a field of its net.Conn, a value of the QUIC connection
// context): the handshake fills it, before any request of the
// connection reads it.
type Hello struct {
	// JA4 the fingerprint of the client hello.
	JA4 string
	// Namespace the namespace of the server name, "" when none was
	// resolved.
	Namespace string
}

// WithHello parent with the Hello of its connection.
func WithHello(parent context.Context, value *Hello) context.Context {
	return context.WithValue(parent, _hello, value)
}

// GetHello the Hello of the connection of ctx, nil when it has none.
func GetHello(ctx context.Context) *Hello {
	v, _ := ctx.Value(_hello).(*Hello)

	return v
}
