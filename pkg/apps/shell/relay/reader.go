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

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ edgepb.SentinezEdgeServiceServer = (*reader)(nil)

var errReadOnly = status.Error(codes.PermissionDenied,
	"the shell only reads the edge: change the setting in the console")

// reader passes the calls that change nothing on to the edge, which checks
// them too, and refuses the others.
type reader struct {
	t Target
}

// pass makes the call method of the edge, and logs whose it is: the edge
// only knows szshell.
func pass[Req, Resp any](ctx context.Context, r *reader, name string,
	method func(context.Context, *Req, ...grpc.CallOption) (*Resp, error),
	req *Req) (*Resp, error) {
	resp, err := method(ctx, req)
	szlog.Infof("shell: session %s: user %q: %s: %s", r.t.Session, r.t.User,
		name, status.Code(err))

	return resp, err
}

// refuse logs the call name, which would change the edge, and its error.
func (r *reader) refuse(name string) error {
	szlog.Warnf("shell: session %s: user %q: %s: refused", r.t.Session,
		r.t.User, name)

	return errReadOnly
}

// Status implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) Status(ctx context.Context,
	req *edgepb.StatusRequest) (*edgepb.StatusResponse, error) {
	return pass(ctx, r, "Status", r.t.Edge.Status, req)
}

// ListSettings implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) ListSettings(ctx context.Context,
	req *edgepb.ListSettingsRequest) (*edgepb.ListSettingsResponse, error) {
	return pass(ctx, r, "ListSettings", r.t.Edge.ListSettings, req)
}

// GetSetting implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) GetSetting(ctx context.Context,
	req *edgepb.GetSettingRequest) (*edgepb.GetSettingResponse, error) {
	return pass(ctx, r, "GetSetting", r.t.Edge.GetSetting, req)
}

// PutSetting implements [edgepb.SentinezEdgeServiceServer], for the dry
// runs of szctl diff.
func (r *reader) PutSetting(ctx context.Context,
	req *edgepb.PutSettingRequest) (*edgepb.PutSettingResponse, error) {
	if !req.GetDryRun() {
		return nil, r.refuse("PutSetting")
	}

	return pass(ctx, r, "PutSetting (dry run)", r.t.Edge.PutSetting, req)
}

// DeleteSetting implements [edgepb.SentinezEdgeServiceServer].
func (r *reader) DeleteSetting(context.Context, *edgepb.DeleteSettingRequest,
) (*edgepb.DeleteSettingResponse, error) {
	return nil, r.refuse("DeleteSetting")
}
