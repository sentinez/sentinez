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

// Package relay is all a sandbox reaches: one edge, whose certificate and
// address stay in szshell. It reads the gRPC service of the edge and
// carries the TCP connections to its HTTPS port.
package relay

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"

	"github.com/sentinez/core/szgrpc"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/pkg/network"
	"google.golang.org/grpc"
)

const (
	// GRPCPort the port of the gRPC service of the edge, in the sandbox:
	// the default one of szctl.
	GRPCPort = 8443
	// HTTPSPort the port of its HTTPS traffic, in the sandbox.
	HTTPSPort = 7443

	// _maxStreams the most gRPC calls at once on a connection.
	_maxStreams = 16
)

// Target the edge a relay gives access to, and for whom.
type Target struct {
	// Edge the gRPC client of the edge.
	Edge edgepb.SentinezEdgeServiceClient
	// HTTP the address of its HTTPS traffic, "" for none.
	HTTP string
	// Session and User name the shell in the logs.
	Session, User string
}

// Relay listens for one sandbox until Close.
type Relay struct {
	grpc   *grpc.Server
	tunnel *tunnel
	wg     sync.WaitGroup
}

// Listen starts the relay to target on addr, for the clients of subnet
// alone.
func Listen(ctx context.Context, addr netip.Addr, subnet netip.Prefix,
	target Target) (*Relay, error) {
	calls, err := listen(ctx, addr, subnet, GRPCPort)
	if err != nil {
		return nil, err
	}

	r := &Relay{grpc: szgrpc.New(
		grpc.MaxConcurrentStreams(_maxStreams),
		grpc.ChainUnaryInterceptor(logCalls(target))).AsServer()}
	edgepb.RegisterSentinezEdgeServiceServer(r.grpc,
		&reader{edge: target.Edge})

	if target.HTTP != "" {
		ln, err := listen(ctx, addr, subnet, HTTPSPort)
		if err != nil {
			return nil, errors.Join(err, calls.Close())
		}

		r.tunnel = newTunnel(ln, target.HTTP)
		r.wg.Go(r.tunnel.serve)
	}

	r.wg.Go(func() { _ = r.grpc.Serve(calls) })

	return r, nil
}

// Close ends the connections and waits for them.
func (r *Relay) Close() {
	r.grpc.Stop()
	if r.tunnel != nil {
		r.tunnel.close()
	}
	r.wg.Wait()
}

func listen(ctx context.Context, addr netip.Addr, subnet netip.Prefix,
	port uint16) (net.Listener, error) {
	var conf net.ListenConfig

	ln, err := conf.Listen(ctx, "tcp", netip.AddrPortFrom(addr, port).String())
	if err != nil {
		return nil, fmt.Errorf("relay: %w", err)
	}

	return &subnetListener{Listener: ln, subnet: subnet}, nil
}

// subnetListener refuses the clients out of subnet: another sandbox, should
// its packets reach this address.
type subnetListener struct {
	net.Listener
	subnet netip.Prefix
}

func (l *subnetListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}

		from, ok := network.PeerAddr(conn.RemoteAddr())
		if ok && l.subnet.Contains(from.Addr().Unmap()) {
			return conn, nil
		}
		_ = conn.Close()
	}
}
