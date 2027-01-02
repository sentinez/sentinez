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

package nodes

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sentinez/common/sznet/consul"
	"github.com/sentinez/core/szgrpc/client/connection"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

type registry []consul.Instance

func (r registry) Discover(string) ([]consul.Instance, error) {
	return r, nil
}

type edge struct {
	edgepb.UnimplementedSentinezEdgeServiceServer
	name, zone string
}

func (e edge) Status(context.Context, *edgepb.StatusRequest,
) (*edgepb.StatusResponse, error) {
	return &edgepb.StatusResponse{Node: e.name, Zone: e.zone, Ready: true,
		HttpPort: 7443}, nil
}

// serveEdge serves an edge and returns how it is registered.
func serveEdge(t *testing.T, name, zone string) consul.Instance {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := grpc.NewServer()
	edgepb.RegisterSentinezEdgeServiceServer(srv,
		edge{name: name, zone: zone})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(ln)
	}()
	t.Cleanup(func() { srv.Stop(); <-done })

	addr, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)

	return consul.Instance{Address: "127.0.0.1", Port: addr.Port}
}

func TestList(t *testing.T) {
	again := serveEdge(t, "edge-1", "HAN")
	f := New(registry{
		serveEdge(t, "edge-3", "SGN"), again, again,
		serveEdge(t, "edge-2", "HAN"),
		{Address: "127.0.0.1", Port: 1}, // down
		{Address: "192.0.2.1", Port: 1}, // off loopback without TLS
	}, connection.TLS{})

	got, err := f.List(t.Context())
	require.NoError(t, err)

	names := make([]string, 0, len(got))
	for _, n := range got {
		names = append(names, n.Name)
	}
	assert.Equal(t, []string{"edge-1", "edge-2", "edge-3"}, names)
	assert.Equal(t, "127.0.0.1:7443", got[0].HTTP)
	assert.Equal(t, "127.0.0.1", got[0].Address)

	found, err := f.Find(t.Context(), "edge-3")
	require.NoError(t, err)
	assert.Equal(t, "SGN", found.Zone)

	_, err = f.Find(t.Context(), "edge-4")
	assert.ErrorIs(t, err, ErrNotFound)
}

// TestFind_DoesNotWait finds an edge while another one never answers.
func TestFind_DoesNotWait(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	silent, ok := ln.Addr().(*net.TCPAddr)
	require.True(t, ok)

	f := New(registry{{Address: "127.0.0.1", Port: silent.Port},
		serveEdge(t, "edge-1", "HAN")}, connection.TLS{})

	start := time.Now()
	_, err = f.Find(t.Context(), "edge-1")
	require.NoError(t, err)
	assert.Less(t, time.Since(start), _statusTimeout)
}
