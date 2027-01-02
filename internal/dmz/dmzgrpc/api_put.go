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
	"slices"
	"strings"

	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/core/szgrpc/validate"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/settingstore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// prepare the setting of req as it is stored, and the one it replaces, nil
// for none; an error when it cannot be stored.
func (e *SentinezEdgeService) prepare(req *edgepb.PutSettingRequest,
	stored *storedSettings,
) (next *edgepb.Setting, cur *edgepb.ManagedSetting, err error) {
	next = proto.CloneOf(req.GetSetting())
	if err = checkContent(next); err != nil {
		return nil, nil, err
	}

	normalize.FillIds(next)
	normalize.NormalizeEdgeSetting(next)
	if err = e.checkTenant(next); err != nil {
		return nil, nil, err
	}

	if err = validate.Message(next); err != nil {
		return nil, nil, err
	}

	id := next.GetIngress().GetResource().GetId()
	cur = stored.of(id)
	if err = checkRevision(req, stored.revision(id)); err != nil {
		return nil, nil, err
	}

	if err = checkIdentity(cur, next); err != nil {
		return nil, nil, err
	}

	return next, cur, checkStatus(e.spaces.Check(next, stored.settings))
}

// checkContent refuses what no setting of szctl has, as it was sent.
func checkContent(s *edgepb.Setting) error {
	if s.GetIngress().GetResource() == nil {
		return status.Error(codes.InvalidArgument,
			"the setting has no ingress.resource")
	}

	if s.GetIngress().GetTls() != nil {
		return status.Error(codes.InvalidArgument,
			"the certificates are not set through szctl")
	}

	// the edges refuse it, and a store would drop what it does not know
	if unknown := protobuf.Unknown(s); len(unknown) > 0 {
		return status.Errorf(codes.InvalidArgument, "the setting "+
			"holds what this edge does not know, upgrade it: %s",
			strings.Join(unknown, ", "))
	}

	return nil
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

// checkRevision fails unless req replaces revision, the one stored.
func checkRevision(req *edgepb.PutSettingRequest, revision uint64) error {
	if revision != req.GetExpectedRevision() {
		return status.Errorf(codes.Aborted,
			"the setting is at revision %d, not %d", revision,
			req.GetExpectedRevision())
	}

	return nil
}

// checkIdentity fails unless next has the tenant and the namespace of cur,
// the setting it replaces, nil for none.
func checkIdentity(cur *edgepb.ManagedSetting,
	next *edgepb.Setting) error {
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

// storedSettings what the store of the settings holds.
type storedSettings struct {
	settings   []*edgepb.ManagedSetting
	unreadable []settingstore.Unreadable
}

// catalog the settings spaces knows, those of the store included.
func (s *storedSettings) catalog(spaces *space.Registry) []*space.Entry {
	return spaces.Catalog(s.settings, s.unreadable...)
}

// of the setting of the resource id, nil for none or one that cannot be
// read.
func (s *storedSettings) of(id string) *edgepb.ManagedSetting {
	for _, m := range s.settings {
		if m.GetSetting().GetIngress().GetResource().GetId() == id {
			return m
		}
	}

	return nil
}

// has reports whether the store holds a setting of the resource id, be it
// one that cannot be read.
func (s *storedSettings) has(id string) bool {
	return s.of(id) != nil || slices.ContainsFunc(s.unreadable,
		func(u settingstore.Unreadable) bool { return u.Id == id })
}

// revision the one a write of the resource id expects, 0 for none stored.
func (s *storedSettings) revision(id string) uint64 {
	for _, u := range s.unreadable {
		if u.Id == id {
			return u.Revision
		}
	}

	return s.of(id).GetRevision()
}

func sameSetting(cur *edgepb.ManagedSetting, next *edgepb.Setting) bool {
	return cur != nil && proto.Equal(cur.GetSetting(), next)
}
