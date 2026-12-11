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

package transport

import (
	"context"
	"crypto/tls"
	"net"

	netstd "github.com/sentinez/contrib/httphz/net/std"
	"github.com/sentinez/core/modules/szcontext"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/sentinez/pkg/network"
)

// OnHertzConnect OnStandardConnect for the TLS conn of hertz.
func OnHertzConnect(ctx context.Context, conn net.Conn) context.Context {
	netTlsConn, ok := conn.(*netstd.TLSConn)
	if !ok {
		szlog.Debugf("transport: type: %T", conn)
		return ctx
	}

	return OnStandardConnect(ctx, netTlsConn.Unwrap())
}

// OnStandardConnect ctx with the Hello of the TLS conn, which the
// handshake fills on its network.StdConn (RememberHello). A QUIC
// connection needs no hook: http3 derives the context of its requests
// from the connection context, which has its Hello.
func OnStandardConnect(ctx context.Context, conn net.Conn) context.Context {
	tlsConn, ok := conn.(*tls.Conn)
	if !ok {
		szlog.Debugf("transport: type: %T", conn)
		return ctx
	}

	netConn, ok := tlsConn.NetConn().(*network.StdConn)
	if !ok {
		szlog.Debugf("transport: type: %T", tlsConn.NetConn())
		return ctx
	}

	szlog.Debugf("transport: connection id: %s", netConn.Id)

	return szcontext.WithHello(ctx, netConn.Hello())
}
