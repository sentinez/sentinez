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

package proxyhz

import (
	"crypto/tls"
	"fmt"
	"time"

	"github.com/sentinez/core/szhttp"
)

// Option to define all options to reverse http proxy.
type Option interface {
	apply(o *buildOption)
}

// buildOption contains all fields those are used in ReverseProxy.
type buildOption struct {

	// debug to open debug mode to log more info to logger
	debug bool

	// openBalance denote whether the balancer is configured or not.
	openBalance bool

	// tlsConfig is pointer to tls.Config, will be used if the upstream.
	// need TLS handshake
	tlsConfig *tls.Config

	// timeout specify the timeout context with each request.
	timeout time.Duration

	// disableVirtualHost disable virtual host.
	disableVirtualHost bool

	// maxResponseBodySize is the maximum response body size in bytes.
	maxResponseBodySize int

	// streamResponseBody denotes whether stream response body or not.
	streamResponseBody bool

	// maxConnDuration of hostClient
	maxConnDuration time.Duration

	// maxConns bounds the connections to the upstream; 0: unbounded
	maxConns int

	// maxConnWait a request waits for a free connection past maxConns,
	// before it fails
	maxConnWait time.Duration

	// guard refuses the addresses the upstream may not resolve to
	guard szhttp.UpstreamGuard

	// conns bounds the connections to the upstream with the ones of other
	// proxies; nil: unbounded
	conns szhttp.ConnQuota
}

func defaultBuildOption() *buildOption {
	return &buildOption{
		debug:              false,
		openBalance:        false,
		tlsConfig:          nil,
		timeout:            0,
		disableVirtualHost: false,
		maxConnDuration:    0,
		maxConnWait:        _maxConnWait,
	}
}

type funcBuildOption struct {
	f func(o *buildOption)
}

func newFuncBuildOption(f func(o *buildOption)) funcBuildOption {
	return funcBuildOption{f: f}
}

func (fb funcBuildOption) apply(o *buildOption) { fb.f(o) }

func WithTLSConfig(config *tls.Config) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.tlsConfig = config
	})
}

// WithTLS build tls.Config with server certFile and keyFile.
// tlsConfig is nil as default
func WithTLS(certFile, keyFile string) (Option, error) {
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("load key pair: %w", err)
	}

	return WithTLSConfig(&tls.Config{
		Certificates: []tls.Certificate{cert},
	}), nil
}

func WithDebug() Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.debug = true
	})
}

// WithTimeout specify the timeout of each request
func WithTimeout(d time.Duration) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.timeout = d
	})
}

// WithDisableVirtualHost sets whether disable virtual host.
func WithDisableVirtualHost(isDisableVirtualHost bool) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.disableVirtualHost = isDisableVirtualHost
	})
}

// WithStreamResponseBody sets whether stream response body or not.
func WithStreamResponseBody(size int) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.streamResponseBody = true
		o.maxResponseBodySize = size
	})
}

// WithMaxConnDuration sets maxConnDuration of hostClient, which
// means keep-alive connections are closed after this duration.
func WithMaxConnDuration(d time.Duration) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.maxConnDuration = d
	})
}

// WithMaxConns bounds the connections to the upstream, the idle ones kept
// included; past it a request waits up to the wait of WithMaxConnWait for
// a free one, then fails (502). n of 0 leaves them unbounded.
func WithMaxConns(n int) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.maxConns = n
	})
}

// WithUpstreamGuard sets the addresses the upstream is not dialed at; the
// ones no upstream has by default.
func WithUpstreamGuard(guard szhttp.UpstreamGuard) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.guard = guard
	})
}

// WithMaxConnWait sets how long a request waits for a free connection
// once the connections reach the bound of WithMaxConns; 5s by default.
func WithMaxConnWait(d time.Duration) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.maxConnWait = d
	})
}

// WithConnQuota bounds the connections to the upstream, the idle ones and the
// websockets included, with those of every proxy quota is given to; past it
// a request fails (502). nil leaves them unbounded.
func WithConnQuota(quota szhttp.ConnQuota) Option {
	return newFuncBuildOption(func(o *buildOption) {
		o.conns = quota
	})
}
