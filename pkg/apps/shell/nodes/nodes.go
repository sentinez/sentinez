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
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/sznet/consul"
	"github.com/sentinez/controlplane/pkg/identity"
	"github.com/sentinez/core/szgrpc/client/connection"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/grpc"
)

// _statusTimeout how long an edge has to answer.
const _statusTimeout = 3 * time.Second

// ErrNotFound no edge of that name answers.
var ErrNotFound = errors.New("no such edge")

// Registry lists the services registered, e.g. [consul.Client].
type Registry interface {
	Discover(name string) ([]consul.Instance, error)
}

// Node an edge that answers.
type Node struct {
	Name  string
	Zone  string
	Ready bool
	// Address the host it registered at: an IP, or a name.
	Address string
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
	answers, err := f.askAll(ctx)
	if err != nil {
		return nil, err
	}

	var nodes []Node
	for range cap(answers) {
		if a := <-answers; a.err != nil {
			szlog.Warnf("shell: edge at %s: %v", a.node.GRPC, a.err)
		} else {
			nodes = append(nodes, a.node)
		}
	}

	slices.SortFunc(nodes, func(a, b Node) int {
		return cmp.Or(cmp.Compare(a.Zone, b.Zone),
			cmp.Compare(a.Name, b.Name))
	})

	return slices.CompactFunc(nodes, func(a, b Node) bool {
		// registered again before its former registration expired
		return a.Name == b.Name
	}), nil
}

// Find returns the edge called name as soon as it answers, else
// ErrNotFound.
func (f *Finder) Find(ctx context.Context, name string) (Node, error) {
	// ends the calls to the others
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	answers, err := f.askAll(ctx)
	if err != nil {
		return Node{}, err
	}

	var node Node
	for range cap(answers) {
		if a := <-answers; a.err == nil && a.node.Name == name {
			node = a.node
			cancel()
		}
	}

	if node.Name == "" {
		return Node{}, fmt.Errorf("%w: %q", ErrNotFound, name)
	}

	return node, nil
}

// answer of an edge; with err, only its address is known.
type answer struct {
	node Node
	err  error
}

// askAll asks every edge registered who it is. The caller reads the answers,
// as many as the capacity of the channel.
func (f *Finder) askAll(ctx context.Context) (<-chan answer, error) {
	found, err := f.registry.Discover(edgepb.GetMetaEdgeServiceKey())
	if err != nil {
		return nil, fmt.Errorf("discover the edges: %w", err)
	}

	// once: it reads the files of the certificate
	opts, err := f.tls.DialOptions(identity.Edge)
	if err != nil {
		return nil, err
	}

	answers := make(chan answer, len(found))
	for _, instance := range found {
		addr := net.JoinHostPort(instance.Address,
			strconv.Itoa(instance.Port))
		go func() {
			node, err := f.ask(ctx, addr, opts)
			node.Address, node.GRPC = instance.Address, addr
			answers <- answer{node: node, err: err}
		}()
	}

	return answers, nil
}

// Dial connects to the gRPC service of an edge, at addr.
func (f *Finder) Dial(addr string) (*grpc.ClientConn, error) {
	opts, err := f.tls.DialOptions(identity.Edge)
	if err != nil {
		return nil, err
	}

	return f.dial(addr, opts)
}

func (f *Finder) dial(addr string,
	opts []grpc.DialOption) (*grpc.ClientConn, error) {
	if err := f.tls.CheckAddress(addr); err != nil {
		return nil, err
	}

	return connection.ConnWith(addr, opts...)
}

// ask asks the edge at addr who it is.
func (f *Finder) ask(ctx context.Context, addr string,
	opts []grpc.DialOption) (Node, error) {
	conn, err := f.dial(addr, opts)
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

	node := Node{
		Name: st.GetNode(), Zone: st.GetZone(), Ready: st.GetReady(),
	}
	if port := st.GetHttpPort(); port != 0 {
		host, _, _ := net.SplitHostPort(addr)
		node.HTTP = net.JoinHostPort(host, strconv.Itoa(int(port)))
	}

	return node, nil
}
