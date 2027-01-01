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

package relay

import (
	"context"
	"path"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ edgepb.SentinezEdgeServiceServer = (*reader)(nil)

var errReadOnly = status.Error(codes.PermissionDenied,
	"the shell only reads the edge: change the setting in the console")

// logCalls logs each call and whose it is, the refused ones too: the edge only
// knows szshell.
func logCalls(t Target) grpc.UnaryServerInterceptor {
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo,
		next grpc.UnaryHandler) (any, error) {
		resp, err := next(ctx, req)

		log, code := szlog.Infof, status.Code(err)
		if code == codes.PermissionDenied {
			log = szlog.Warnf
		}
		log("shell: session %s: user %q: %s: %s", t.Session, t.User,
			callName(info.FullMethod, req), code)

		return resp, err
	}
}

func callName(fullMethod string, req any) string {
	name := path.Base(fullMethod)
	if put, ok := req.(*edgepb.PutSettingRequest); ok && put.GetDryRun() {
		name += " (dry run)"
	}

	return name
}

// reader passes the calls that change nothing on to the edge, which checks
// them too, and refuses the others.
type reader struct {
	edge edgepb.SentinezEdgeServiceClient
}

// Status implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) Status(ctx context.Context,
	req *edgepb.StatusRequest) (*edgepb.StatusResponse, error) {
	return r.edge.Status(ctx, req)
}

// ListSettings implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) ListSettings(ctx context.Context,
	req *edgepb.ListSettingsRequest) (*edgepb.ListSettingsResponse, error) {
	return r.edge.ListSettings(ctx, req)
}

// GetSetting implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) GetSetting(ctx context.Context,
	req *edgepb.GetSettingRequest) (*edgepb.GetSettingResponse, error) {
	return r.edge.GetSetting(ctx, req)
}

// PutSetting implements [edgepb.SentinezEdgeServiceServer], for the dry
// runs of szctl diff.
func (r *reader) PutSetting(ctx context.Context,
	req *edgepb.PutSettingRequest) (*edgepb.PutSettingResponse, error) {
	if !req.GetDryRun() {
		return nil, errReadOnly
	}

	return r.edge.PutSetting(ctx, req)
}

// DeleteSetting implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) DeleteSetting(context.Context, *edgepb.DeleteSettingRequest,
) (*edgepb.DeleteSettingResponse, error) {
	return nil, errReadOnly
}
