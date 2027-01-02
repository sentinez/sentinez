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

package dmzgrpc

import (
	"cmp"
	"context"
	"errors"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/core/szgrpc/validate"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// prepare the setting of req as it is stored, and the one it replaces, nil
// for none; an error when it cannot be stored.
func (e *SentinezEdgeService) prepare(req *edgepb.PutSettingRequest,
	stored []*edgepb.ManagedSetting,
) (next *edgepb.Setting, cur *edgepb.ManagedSetting, err error) {
	next = proto.CloneOf(req.GetSetting())
	if next.GetIngress().GetResource() == nil {
		return nil, nil, status.Error(codes.InvalidArgument,
			"the setting has no ingress.resource")
	}

	if next.GetIngress().GetTls() != nil {
		return nil, nil, status.Error(codes.InvalidArgument,
			"the certificates are not set through szctl")
	}

	normalize.FillIds(next)
	normalize.NormalizeEdgeSetting(next)
	if err = e.checkTenant(next); err != nil {
		return nil, nil, err
	}

	if err = validate.Message(next); err != nil {
		return nil, nil, err
	}

	cur = storedOf(stored, next.GetIngress().GetResource().GetId())
	if err = checkRevision(req, cur, next); err != nil {
		return nil, nil, err
	}

	return next, cur, checkStatus(e.spaces.Check(next, stored))
}

// checkTenant fills the tenant an edge alone lets a setting go without, and
// refuses it in a store shared by edges.
func (e *SentinezEdgeService) checkTenant(s *edgepb.Setting) error {
	id := cmp.Or(s.GetMetadata().GetTenantId(), defaults.TenantId)
	if id == defaults.TenantId && e.spaces.Sources().Store().Shared() {
		return status.Errorf(codes.InvalidArgument,
			"metadata.tenantId is required, other than %s, which is for "+
				"local use", defaults.TenantId)
	}

	if s.Metadata == nil {
		s.Metadata = &edgepb.Metadata{}
	}
	s.Metadata.TenantId = id

	return nil
}

// checkRevision fails unless req replaces cur, the setting stored, with one
// of the same tenant and namespace.
func checkRevision(req *edgepb.PutSettingRequest,
	cur *edgepb.ManagedSetting, next *edgepb.Setting) error {
	if cur.GetRevision() != req.GetExpectedRevision() {
		return status.Errorf(codes.Aborted,
			"the setting is at revision %d, not %d", cur.GetRevision(),
			req.GetExpectedRevision())
	}

	if cur == nil {
		return nil
	}

	was := cur.GetSetting()
	if was.GetMetadata().GetTenantId() != next.GetMetadata().GetTenantId() ||
		was.GetIngress().GetResource().GetNamespace() !=
			next.GetIngress().GetResource().GetNamespace() {
		return status.Error(codes.InvalidArgument,
			"the tenant and the namespace of a resource never change: "+
				"delete its setting first")
	}

	return nil
}

// checkStatus the status of err, of Registry.Check.
func checkStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, space.ErrCentral):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, space.ErrHeld):
		return status.Error(codes.AlreadyExists, err.Error())
	case errors.Is(err, space.ErrQuota):
		return status.Error(codes.ResourceExhausted, err.Error())
	default:
		return status.Error(codes.InvalidArgument, err.Error())
	}
}

func (e *SentinezEdgeService) managedOf(ctx context.Context,
	s *edgepb.Setting) *edgepb.ManagedSetting {
	return &edgepb.ManagedSetting{
		Setting: s, UpdatedAt: timestamppb.Now(), UpdatedBy: e.caller(ctx),
	}
}

// storedOf the setting of the resource id among stored, nil for none.
func storedOf(stored []*edgepb.ManagedSetting,
	id string) *edgepb.ManagedSetting {
	for _, m := range stored {
		if m.GetSetting().GetIngress().GetResource().GetId() == id {
			return m
		}
	}

	return nil
}

func sameSetting(cur *edgepb.ManagedSetting, next *edgepb.Setting) bool {
	return cur != nil && proto.Equal(cur.GetSetting(), next)
}
