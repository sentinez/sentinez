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

package dmzproxy

import (
	"crypto/tls"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network"
)

// listeners the ones of a Proxy, on one address.
type listeners struct {
	std  *network.StdListener
	quic *network.QuicListener
}

// listen on addr: TCP with tcpOpts, which pass the TLS of the passthrough
// domains through untouched, and QUIC, which terminates it.
func listen(addr string, tlsConf *tls.Config,
	tcpOpts ...network.NetworkOption) (*listeners, error) {
	std, err := network.StdListen(addr,
		append(tcpOpts, network.WithTCP())...)
	if err != nil {
		return nil, err
	}

	quic, err := network.QuicListen(addr, network.WithTLSConfig(tlsConf))
	if err != nil {
		_ = std.Close()

		return nil, err
	}

	return &listeners{std: std, quic: quic}, nil
}

// options serve on the listeners.
func (l *listeners) options() []szhttp.ServerOption {
	return []szhttp.ServerOption{
		szhttp.WithStdListener(l.std),
		szhttp.WithQuicListener(l.quic),
	}
}

func (l *listeners) close() {
	_ = l.std.Close()
	_ = l.quic.Close()
}
