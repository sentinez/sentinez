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

package platformsvc

import (
	"context"
	"errors"
	"testing"

	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// fakeShell an szshell with the edge edge-1, which fails with err.
type fakeShell struct {
	err    error
	opened *shellpb.OpenSessionRequest
}

func (f *fakeShell) ListNodes(context.Context, *shellpb.ListNodesRequest,
	...grpc.CallOption) (*shellpb.ListNodesResponse, error) {
	return &shellpb.ListNodesResponse{Nodes: []*shellpb.Node{
		{Name: "edge-1", Zone: "SGN", Ready: true, Address: "192.0.2.1"},
	}}, f.err
}

func (f *fakeShell) OpenSession(_ context.Context,
	req *shellpb.OpenSessionRequest, _ ...grpc.CallOption,
) (*shellpb.OpenSessionResponse, error) {
	f.opened = req

	return &shellpb.OpenSessionResponse{
		Url: "wss://shell.test/shell/ws", Ticket: "ticket",
	}, f.err
}

func shellService(client shellpb.ShellServiceClient) *Service {
	return New(nil, nil, nil, nil, nil, WithShell(client))
}

func TestListEdgeNode(t *testing.T) {
	resp, err := shellService(&fakeShell{}).ListEdgeNode(
		asUser(t, "user_1"), &platformpb.ListEdgeNodeRequest{})

	require.NoError(t, err)
	require.Len(t, resp.GetNodes(), 1)
	node := resp.GetNodes()[0]
	assert.Equal(t, "edge-1", node.GetName())
	assert.Equal(t, "SGN", node.GetZone())
	assert.True(t, node.GetReady())
	assert.Equal(t, "192.0.2.1", node.GetAddress())
}

func TestOpenEdgeShell(t *testing.T) {
	shell := &fakeShell{}
	resp, err := shellService(shell).OpenEdgeShell(asUser(t, "user_1"),
		&platformpb.OpenEdgeShellRequest{Node: "edge-1"})

	require.NoError(t, err)
	assert.Equal(t, "wss://shell.test/shell/ws", resp.GetUrl())
	assert.Equal(t, "ticket", resp.GetTicket())
	assert.Equal(t, "edge-1", shell.opened.GetNode())
	assert.Equal(t, "user_1", shell.opened.GetUserId())
}

func TestEdgeShell_Errors(t *testing.T) {
	tests := []struct {
		name string
		give error
		want codes.Code
	}{
		{"no such edge", status.Error(codes.NotFound, "x"), codes.NotFound},
		{"too many", status.Error(codes.ResourceExhausted, "x"),
			codes.ResourceExhausted},
		{"down", status.Error(codes.Unavailable, "x"), codes.Unavailable},
		{"certificate refused", status.Error(codes.PermissionDenied, "x"),
			codes.Unavailable},
		{"no status", errors.New("x"), codes.Unavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := shellService(&fakeShell{err: tt.give})
			_, err := svc.ListEdgeNode(asUser(t, "user_1"), nil)
			assert.Equal(t, tt.want, status.Code(err))

			_, err = svc.OpenEdgeShell(asUser(t, "user_1"), nil)
			assert.Equal(t, tt.want, status.Code(err))
		})
	}
}

func TestEdgeShell_NotConfigured(t *testing.T) {
	svc := New(nil, nil, nil, nil, nil)

	_, err := svc.ListEdgeNode(asUser(t, "user_1"), nil)
	require.ErrorIs(t, err, errNoShell)
	_, err = svc.OpenEdgeShell(asUser(t, "user_1"), nil)
	require.ErrorIs(t, err, errNoShell)
}

func TestOpenEdgeShell_NoUser(t *testing.T) {
	shell := &fakeShell{}
	_, err := shellService(shell).OpenEdgeShell(asUser(t, ""),
		&platformpb.OpenEdgeShellRequest{Node: "edge-1"})

	assert.Equal(t, codes.Unauthenticated, status.Code(err))
	assert.Nil(t, shell.opened)
}
