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

// Package dmzgrpc is the gRPC side of the edge: the service szctl
// manages its settings through, served by pkg/apps/edge.
package dmzgrpc

import (
	"cmp"
	"context"
	"errors"
	"net"
	"strconv"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/settingstore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var _ edgepb.SentinezEdgeServiceServer = (*SentinezEdgeService)(nil)

// NewService returns the service that manages the settings of spaces. caller
// names the client of a call.
func NewService(spaces *space.Registry, conf *settingpb.Config,
	caller func(context.Context) string) *SentinezEdgeService {
	return &SentinezEdgeService{spaces: spaces, conf: conf, caller: caller}
}

// SentinezEdgeService the gRPC service of the edge. It writes the settings
// to their store only: the leader of the zone hands them to the edges.
type SentinezEdgeService struct {
	spaces *space.Registry
	conf   *settingpb.Config
	caller func(context.Context) string
}

// Status implements [edgepb.SentinezEdgeServiceServer].
func (e *SentinezEdgeService) Status(_ context.Context,
	_ *edgepb.StatusRequest) (*edgepb.StatusResponse, error) {
	return &edgepb.StatusResponse{
		Msg:       "OK",
		Node:      e.spaces.Cluster().Node(),
		Zone:      e.conf.Get(settingpb.Sz_SZ_ZONE),
		Clustered: e.conf.Clustered(),
		Ready:     e.ready(),
		HttpPort:  e.httpPort(),
	}, nil
}

// httpPort the port of the HTTP traffic, 0 when SZ_ADDRESS names it.
func (e *SentinezEdgeService) httpPort() uint32 {
	_, port, _ := net.SplitHostPort(e.conf.GetDefault(
		settingpb.Sz_SZ_ADDRESS, defaults.HTTPSAddress))
	n, _ := strconv.ParseUint(port, 10, 16)

	return uint32(n)
}

func (e *SentinezEdgeService) ready() bool {
	select {
	case <-e.spaces.Ready():
		return true
	default:
		return false
	}
}

// ListSettings implements [edgepb.SentinezEdgeServiceServer].
func (e *SentinezEdgeService) ListSettings(ctx context.Context,
	req *edgepb.ListSettingsRequest) (*edgepb.ListSettingsResponse, error) {
	stored, err := e.stored(ctx)
	if err != nil {
		return nil, err
	}

	resp := &edgepb.ListSettingsResponse{}
	for _, entry := range stored.catalog(e.spaces) {
		s := summaryOf(entry)
		if req.GetTenantId() == "" || req.GetTenantId() == s.GetTenantId() {
			resp.Settings = append(resp.Settings, s)
		}
	}

	return resp, nil
}

// GetSetting implements [edgepb.SentinezEdgeServiceServer].
func (e *SentinezEdgeService) GetSetting(ctx context.Context,
	req *edgepb.GetSettingRequest) (*edgepb.GetSettingResponse, error) {
	stored, err := e.stored(ctx)
	if err != nil {
		return nil, err
	}

	entry := find(stored.catalog(e.spaces), req.GetResource())
	if entry == nil {
		return nil, status.Errorf(codes.NotFound, "no setting of %q",
			req.GetResource())
	}

	return &edgepb.GetSettingResponse{
		Managed: entry.Managed, Summary: summaryOf(entry),
	}, nil
}

// PutSetting implements [edgepb.SentinezEdgeServiceServer].
func (e *SentinezEdgeService) PutSetting(ctx context.Context,
	req *edgepb.PutSettingRequest) (*edgepb.PutSettingResponse, error) {
	stored, err := e.stored(ctx)
	if err != nil {
		return nil, err
	}

	next, cur, err := e.prepare(req, stored)
	if err != nil {
		return nil, err
	}

	if sameSetting(cur, next) {
		return &edgepb.PutSettingResponse{Managed: cur, Unchanged: true}, nil
	}

	m := e.managedOf(ctx, next)
	if req.GetDryRun() {
		return &edgepb.PutSettingResponse{Managed: m}, nil
	}

	m.Revision, err = e.spaces.Sources().Store().Put(ctx, m,
		req.GetExpectedRevision())
	if err != nil {
		return nil, storeError(err)
	}

	szlog.Infof("edge: setting of %q stored by %q, revision %d",
		next.GetIngress().GetResource().GetId(), m.GetUpdatedBy(),
		m.GetRevision())

	return &edgepb.PutSettingResponse{Managed: m}, nil
}

// DeleteSetting implements [edgepb.SentinezEdgeServiceServer].
func (e *SentinezEdgeService) DeleteSetting(ctx context.Context,
	req *edgepb.DeleteSettingRequest) (*edgepb.DeleteSettingResponse, error) {
	stored, err := e.stored(ctx)
	if err != nil {
		return nil, err
	}

	if !stored.has(req.GetResourceId()) {
		return nil, status.Errorf(codes.NotFound,
			"szctl stored no setting of %q", req.GetResourceId())
	}

	err = e.spaces.Sources().Store().Delete(ctx, req.GetResourceId(),
		req.GetExpectedRevision())
	if err != nil {
		return nil, storeError(err)
	}

	szlog.Infof("edge: setting of %q deleted by %q", req.GetResourceId(),
		e.caller(ctx))

	return &edgepb.DeleteSettingResponse{}, nil
}

// stored the settings of the store, once the edge is ready.
func (e *SentinezEdgeService) stored(ctx context.Context,
) (*storedSettings, error) {
	if !e.ready() {
		return nil, status.Error(codes.Unavailable,
			"the edge is loading its settings")
	}

	settings, unreadable, err := e.spaces.Sources().Store().List(ctx)
	if err != nil {
		return nil, storeError(err)
	}

	return &storedSettings{settings: settings, unreadable: unreadable}, nil
}

// storeError the status of err, of the store of the settings.
func storeError(err error) error {
	if errors.Is(err, settingstore.ErrConflict) {
		return status.Error(codes.Aborted, err.Error())
	}

	if errors.Is(err, settingstore.ErrInvalid) {
		return status.Error(codes.InvalidArgument, err.Error())
	}

	return status.Errorf(codes.Unavailable, "store of the settings: %v",
		err)
}

// find the entry of the higher source of a resource: the one of that id,
// else of that namespace, else of that domain.
func find(entries []*space.Entry, resource string) *space.Entry {
	keys := []func(*edgepb.Resource) string{
		(*edgepb.Resource).GetId,
		(*edgepb.Resource).GetNamespace,
		(*edgepb.Resource).GetDomain,
	}

	for _, key := range keys {
		var found *space.Entry
		for _, e := range entries {
			if key(e.Resource()) == resource &&
				(found == nil || e.Source > found.Source) {
				found = e
			}
		}

		if found != nil {
			return found
		}
	}

	return nil
}

func summaryOf(e *space.Entry) *edgepb.SettingSummary {
	res, m := e.Resource(), e.Managed

	return &edgepb.SettingSummary{
		ResourceId: res.GetId(),
		TenantId:   m.GetSetting().GetMetadata().GetTenantId(),
		Name:       cmp.Or(res.GetName(), res.GetNamespace()),
		Namespace:  res.GetNamespace(),
		Domain:     res.GetDomain(),
		Source:     e.Source,
		State:      e.State,
		Error:      e.Error,
		Revision:   m.GetRevision(),
		UpdatedAt:  m.GetUpdatedAt(),
		UpdatedBy:  m.GetUpdatedBy(),
	}
}
