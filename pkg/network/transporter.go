// Copyright 2026 Sentinéz Labs.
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

package network

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/sentinez/core/szhttp"
)

// _idleConnsUnbounded the idle connections kept to an upstream whose
// connections are not bounded.
const _idleConnsUnbounded = 256

// StandardTransporter the transport of a reverse proxy to one upstream
// over TCP. opts.TLS, when not nil, is the TLS config it dials https with,
// else the default. It opens at most opts.MaxConns connections, and keeps
// them all idle (until the idle timeout), so a burst reuses the ones of
// the last one instead of dialing again: past the bound, a request waits
// for a free connection until its context is done. Past opts.Conns it fails.
// An address opts.Guard refuses is not dialed.
func StandardTransporter(opts szhttp.ReverseOptions) http.RoundTripper {
	base, ok := http.DefaultTransport.(*http.Transport)
	if !ok {
		base = &http.Transport{}
	}
	transport := base.Clone()

	transport.DialContext = dialUpstream(opts)

	idle := _idleConnsUnbounded
	if opts.MaxConns > 0 {
		idle = opts.MaxConns
	}

	// the transport serves one upstream: its idle connections are the
	// ones of that host
	transport.MaxConnsPerHost = opts.MaxConns
	transport.MaxIdleConnsPerHost = idle
	transport.MaxIdleConns = idle

	if opts.TLS != nil {
		// ForceAttemptHTTP2 of the clone keeps h2 with a custom config,
		// which the transport then changes (it adds h2 to NextProtos):
		// a clone keeps conf, shared by several transports, as it is
		transport.TLSClientConfig = opts.TLS.Clone()
	}

	return transport
}

// dialUpstream the dialer of the TCP connections to the upstream of opts.
func dialUpstream(opts szhttp.ReverseOptions,
) func(ctx context.Context, network, addr string) (net.Conn, error) {
	dialer := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   opts.Guard.Control,
	}

	return func(ctx context.Context, network, addr string) (net.Conn,
		error) {
		return szhttp.DialIn(opts.Conns, func() (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		})
	}
}

func GetInterface(name string) (*net.Interface, error) {
	return net.InterfaceByName(name)
}
