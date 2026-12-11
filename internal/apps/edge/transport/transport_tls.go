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
	"crypto/tls"
	"net"

	"github.com/exaring/ja4plus"
	"github.com/sentinez/core/modules/szcontext"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/sentinez/pkg/network"
)

// RememberHello stores on the connection of the client hello chi (a hello
// without one is skipped) its JA4 fingerprint and the namespace ns its
// server name resolved to: the requests of the connection read them
// (szcontext.GetHello, put in their context by the connect hooks).
func RememberHello(chi *tls.ClientHelloInfo, ns string) {
	szlog.Debugf("SNI: %s", chi.ServerName)

	h := network.ConnHello(chi)
	if h == nil {
		return
	}

	fingerprint := ja4plus.JA4(ja4Hello(chi))
	szlog.Debugf("transport: generate fingerprint %s", fingerprint)

	*h = szcontext.Hello{JA4: fingerprint, Namespace: ns}
}

// ja4Hello relabels QUIC handshakes for ja4plus, which reads the protocol
// from LocalAddr().Network(): quic-go reports "udp", read as DTLS ('d'),
// while JA4 marks QUIC with 'q' for "quic". The edge serves no DTLS.
func ja4Hello(chi *tls.ClientHelloInfo) *tls.ClientHelloInfo {
	if chi.Conn == nil || chi.Conn.LocalAddr().Network() != "udp" {
		return chi
	}

	hello := *chi
	hello.Conn = quicConn{chi.Conn}

	return &hello
}

type quicConn struct{ net.Conn }

func (c quicConn) LocalAddr() net.Addr { return quicAddr{c.Conn.LocalAddr()} }

type quicAddr struct{ net.Addr }

func (quicAddr) Network() string { return "quic" }
