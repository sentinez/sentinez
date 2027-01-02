// Copyright 2025 Duc-Hung Ho.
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
	"context"
	"crypto/tls"
	"net"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
)

type Option struct {
	CertFile    string
	CertKeyFile string
	TLSConfig   *tls.Config
	ServerName  []byte

	OnStdConnect func(context.Context, net.Conn) context.Context
	StdListener  net.Listener

	OnQuicConnect func(context.Context, *quic.Conn) context.Context
	QuicListener  http3.QUICListener

	// TrustedProxies the proxies whose forward headers name the client
	// (Context.RequestIP); none by default.
	TrustedProxies TrustedProxies
}

func NewOption(opts ...ServerOption) *Option {
	var option Option
	for _, opt := range opts {
		opt(&option)
	}

	return &option
}

// HasCertificate reports whether there is a certificate to serve over TLS:
// the files, or those the TLS config gives by itself (GetCertificate).
func (o *Option) HasCertificate() bool {
	if o.CertFile != "" && o.CertKeyFile != "" {
		return true
	}

	return o.TLSConfig != nil && (len(o.TLSConfig.Certificates) != 0 ||
		o.TLSConfig.GetCertificate != nil)
}

type ServerOption func(opt *Option)

func WithCertificate(certFile, certKeyFile string) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.CertFile = certFile
		opt.CertKeyFile = certKeyFile
	}
}

func WithTLSConfig(conf *tls.Config) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.TLSConfig = conf
	}
}

func WithServerName(name []byte) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.ServerName = name
	}
}

func WithOnStdConnect(
	fn func(context.Context, net.Conn) context.Context) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.OnStdConnect = fn
	}
}

func WithStdListener(ln net.Listener) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.StdListener = ln
	}
}

func WithOnQuicConnect(
	fn func(context.Context, *quic.Conn) context.Context) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.OnQuicConnect = fn
	}
}

func WithQuicListener(ln http3.QUICListener) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.QuicListener = ln
	}
}

// WithTrustedProxies sets the proxies whose X-Forwarded-For and X-Real-IP
// headers name the client.
func WithTrustedProxies(proxies TrustedProxies) ServerOption {
	return func(opt *Option) {
		if opt == nil {
			return
		}

		opt.TrustedProxies = proxies
	}
}

type Server interface {
	Shutdown(ctx context.Context) error
	ListenAndServe(addr string, opts ...ServerOption) error
	Use(mdw ...func(next RequestHandler) RequestHandler)
	Handle(fn RequestHandler)
}

// ReverseMaker makes a proxy to the upstream target ("http://host" or
// "https://host"), dialing it as opts says: the AcceptReverse of an
// engine.
type ReverseMaker func(target string, opts ReverseOptions) (ReverseProxy, error)

// ReverseOptions how a reverse proxy dials its upstream.
type ReverseOptions struct {
	// TLS, when not nil, is the TLS config an https target is dialed with
	// (CAs, client certificate), else the defaults.
	TLS *tls.Config
	// MaxConns bounds the connections to the upstream, the idle ones kept
	// included: past it a request waits for a free one. 0: unbounded.
	MaxConns int
	// Guard refuses the addresses the upstream may not resolve to; the
	// zero one those no upstream has.
	Guard UpstreamGuard
	// Conns, when not nil, bounds the connections to the upstream with
	// those of every other proxy it is given to: past it a request fails
	// (502).
	Conns ConnQuota
}

type ReverseProxy interface {
	Serve(ctx Context)
	// CloseIdleConnections closes the connections of the proxy to its
	// upstream that no request uses; one in use is not cut. A proxy
	// nothing routes to any more is closed this way.
	CloseIdleConnections()
}
