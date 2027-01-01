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
	"time"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/controlplane/pkg/headers"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	shellpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/shell/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// _shellTimeout the longest a call to szshell takes: it asks the edges.
const _shellTimeout = 10 * time.Second

var (
	errNoShell = status.Error(codes.Unavailable,
		"the shells of the edges are not configured: SZ_SHELL_URI")
	errShellDown = status.Error(codes.Unavailable,
		"the shell service does not answer")
)

type shellOption struct{ client shellpb.ShellServiceClient }

func (o shellOption) apply(svc *Service) { svc.shell = o.client }

// WithShell opens the shells of the edges through client; a Service
// without it answers Unavailable.
func WithShell(client shellpb.ShellServiceClient) Option {
	return shellOption{client: client}
}

// ListEdgeNode implements platformpb.PlatformServiceServer; super admin
// only.
func (svc *Service) ListEdgeNode(ctx context.Context,
	_ *platformpb.ListEdgeNodeRequest,
) (*platformpb.ListEdgeNodeResponse, error) {

	if svc.shell == nil {
		return nil, errNoShell
	}

	ctx, cancel := context.WithTimeout(ctx, _shellTimeout)
	defer cancel()

	found, err := svc.shell.ListNodes(ctx, &shellpb.ListNodesRequest{})
	if err != nil {
		return nil, shellError(err)
	}

	resp := &platformpb.ListEdgeNodeResponse{}
	for _, n := range found.GetNodes() {
		resp.Nodes = append(resp.Nodes, &platformpb.EdgeNode{
			Name: n.GetName(), Zone: n.GetZone(), Ready: n.GetReady(),
		})
	}

	return resp, nil
}

// OpenEdgeShell implements platformpb.PlatformServiceServer; super admin
// only. The shell is for the caller, whom szshell logs and counts.
func (svc *Service) OpenEdgeShell(ctx context.Context,
	req *platformpb.OpenEdgeShellRequest,
) (*platformpb.OpenEdgeShellResponse, error) {

	if svc.shell == nil {
		return nil, errNoShell
	}

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, err
	}

	if auth.GetUserId() == "" {
		return nil, szerror.StatusUnauthorizedF("token has no user")
	}

	ctx, cancel := context.WithTimeout(ctx, _shellTimeout)
	defer cancel()

	opened, err := svc.shell.OpenSession(ctx, &shellpb.OpenSessionRequest{
		Node: req.GetNode(), UserId: auth.GetUserId(),
	})
	if err != nil {
		return nil, shellError(err)
	}

	return &platformpb.OpenEdgeShellResponse{
		Url: opened.GetUrl(), Ticket: opened.GetTicket(),
	}, nil
}

// shellError what the caller is told of a failure of szshell: what they can
// act on. The rest, such as a certificate szshell refuses, is for the logs,
// not to pass for a refusal of the caller.
func shellError(err error) error {
	switch status.Code(err) {
	case codes.NotFound, codes.ResourceExhausted:
		return err
	default:
		szlog.Errorf("shell service: %v", err)

		return errShellDown
	}
}
