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

// Package nodes finds the edges a shell can be opened on.
package nodes

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/sznet"
	"github.com/sentinez/common/sznet/consul"
	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/client/connection"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/grpc"
)

// _statusTimeout how long an edge has to answer.
const _statusTimeout = 3 * time.Second

var (
	// ErrNotFound no edge of that name answers.
	ErrNotFound = errors.New("no such edge")

	errPlaintext = errors.New("off loopback without SZ_TLS_*")
)

// Registry lists the services registered, e.g. [consul.Client].
type Registry interface {
	Discover(name string) ([]consul.Instance, error)
}

// Node an edge that answers.
type Node struct {
	Name  string
	Zone  string
	Ready bool
	// GRPC the address of its gRPC service.
	GRPC string
	// HTTP the address of its HTTP traffic, "" when it tells none.
	HTTP string
}

// Finder finds the edges of a registry and connects to them.
type Finder struct {
	registry Registry
	tls      connection.TLS
}

// New returns the Finder of registry; tls is the certificate of szshell.
func New(registry Registry, tls connection.TLS) *Finder {
	return &Finder{registry: registry, tls: tls}
}

// List returns the edges that answer, by zone then name.
func (f *Finder) List(ctx context.Context) ([]Node, error) {
	found, err := f.registry.Discover(edgepb.GetMetaEdgeServiceKey())
	if err != nil {
		return nil, fmt.Errorf("discover the edges: %w", err)
	}

	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		nodes []Node
	)
	for _, instance := range found {
		addr := net.JoinHostPort(instance.Address,
			strconv.Itoa(instance.Port))
		wg.Go(func() {
			node, err := f.ask(ctx, addr)
			if err != nil {
				szlog.Warnf("shell: edge at %s: %v", addr, err)
				return
			}

			mu.Lock()
			defer mu.Unlock()
			nodes = append(nodes, node)
		})
	}
	wg.Wait()

	slices.SortFunc(nodes, func(a, b Node) int {
		return cmp.Or(cmp.Compare(a.Zone, b.Zone),
			cmp.Compare(a.Name, b.Name))
	})

	return slices.CompactFunc(nodes, func(a, b Node) bool {
		// registered again before its former registration expired
		return a.Name == b.Name
	}), nil
}

// Find returns the edge called name, else ErrNotFound.
func (f *Finder) Find(ctx context.Context, name string) (Node, error) {
	nodes, err := f.List(ctx)
	if err != nil {
		return Node{}, err
	}

	for _, n := range nodes {
		if n.Name == name {
			return n, nil
		}
	}

	return Node{}, fmt.Errorf("%w: %q", ErrNotFound, name)
}

// Dial connects to the gRPC service of an edge, at addr.
func (f *Finder) Dial(addr string) (*grpc.ClientConn, error) {
	if !f.tls.Enabled() && !isLoopback(addr) {
		return nil, errPlaintext
	}

	opts, err := f.tls.DialOptions(identity.Edge)
	if err != nil {
		return nil, err
	}

	return connection.ConnWith(addr, opts...)
}

func isLoopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)

	return err == nil && sznet.IsLoopback(host)
}

// ask asks the edge at addr who it is.
func (f *Finder) ask(ctx context.Context, addr string) (Node, error) {
	conn, err := f.Dial(addr)
	if err != nil {
		return Node{}, err
	}
	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(ctx, _statusTimeout)
	defer cancel()

	st, err := edgepb.NewSentinezEdgeServiceClient(conn).Status(ctx,
		&edgepb.StatusRequest{})
	if err != nil {
		return Node{}, err
	}

	return Node{
		Name: st.GetNode(), Zone: st.GetZone(), Ready: st.GetReady(),
		GRPC: addr, HTTP: httpAddress(addr, st.GetHttpAddress()),
	}, nil
}

// httpAddress the address of the HTTP traffic of the edge reached at addr:
// its host, as the edge tells the one it listens on, e.g. 0.0.0.0, and the
// port of listen.
func httpAddress(addr, listen string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return ""
	}

	_, port, err := net.SplitHostPort(listen)
	if err != nil {
		return ""
	}

	return net.JoinHostPort(host, port)
}
