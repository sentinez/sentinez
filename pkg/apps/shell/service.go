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

package shell

import (
	"context"
	"errors"
	"net"

	"github.com/sentinez/controlplane/pkg/identity"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	"github.com/sentinez/sentinez/pkg/apps/shell/nodes"
	"github.com/sentinez/sentinez/pkg/apps/shell/session"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ shellpb.ShellServiceServer = (*service)(nil)

// Finder finds the edges, e.g. [nodes.Finder].
type Finder interface {
	List(ctx context.Context) ([]nodes.Node, error)
	Find(ctx context.Context, name string) (nodes.Node, error)
}

// service the gRPC service of szshell.
type service struct {
	finder  Finder
	manager *session.Manager
	// url of the WebSocket, for the browsers
	url string
}

// authorizeAPI refuses the calls of any certificate but the one of the API
// server.
func authorizeAPI(ctx context.Context, req any, _ *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler) (any, error) {
	if cn, _ := interceptor.PeerCommonName(ctx); cn != identity.APIServer {
		return nil, status.Errorf(codes.PermissionDenied,
			"the certificate of %q may not open shells", cn)
	}

	return handler(ctx, req)
}

// ListNodes implements [shellpb.ShellServiceServer].
func (s *service) ListNodes(ctx context.Context, _ *shellpb.ListNodesRequest,
) (*shellpb.ListNodesResponse, error) {
	found, err := s.finder.List(ctx)
	if err != nil {
		return nil, statusOf(err)
	}

	resp := &shellpb.ListNodesResponse{}
	for _, n := range found {
		host, _, _ := net.SplitHostPort(n.GRPC)
		resp.Nodes = append(resp.Nodes, &shellpb.Node{
			Name: n.Name, Zone: n.Zone, Ready: n.Ready, Address: host,
		})
	}

	return resp, nil
}

// OpenSession implements [shellpb.ShellServiceServer].
func (s *service) OpenSession(ctx context.Context,
	req *shellpb.OpenSessionRequest) (*shellpb.OpenSessionResponse, error) {
	node, err := s.finder.Find(ctx, req.GetNode())
	if err != nil {
		return nil, statusOf(err)
	}

	ticket, err := s.manager.Book(node, req.GetUserId())
	if err != nil {
		return nil, statusOf(err)
	}

	return &shellpb.OpenSessionResponse{Url: s.url, Ticket: ticket}, nil
}

func statusOf(err error) error {
	switch {
	case errors.Is(err, nodes.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, session.ErrTooMany):
		return status.Error(codes.ResourceExhausted, err.Error())
	default:
		return status.Error(codes.Unavailable, err.Error())
	}
}
