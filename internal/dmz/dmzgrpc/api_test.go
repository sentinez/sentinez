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
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/sentinez/common/szdef/proxyconfig"
	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/settingstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

type noProxy struct{ szhttp.ReverseProxy }

func (noProxy) CloseIdleConnections() {}

func newNoProxy(string, szhttp.ReverseOptions) (szhttp.ReverseProxy, error) {
	return noProxy{}, nil
}

// sharedStore a store that says other edges read it.
type sharedStore struct{ settingstore.Store }

func (sharedStore) Shared() bool { return true }

// newService the service of an edge alone, and what hands the settings of the
// store to the edge as the leader does.
func newService(t *testing.T) (*SentinezEdgeService, func()) {
	t.Helper()

	conf := &settingpb.Config{Flag: &settingpb.Flag{
		ProxyConfig: filepath.Join(t.TempDir(), "proxy.yaml"),
	}}
	store, err := settingstore.New(conf)
	require.NoError(t, err)

	spaces := space.NewLocalStore(newNoProxy, store)

	return NewService(spaces, conf,
			func(context.Context) string { return "tester" }), func() {
			all, unreadable, err := store.List(t.Context())
			require.NoError(t, err)
			spaces.Sources().ReplaceManaged(t.Context(), all,
				unreadable...)
		}
}

func shippedProxy(t *testing.T) *edgepb.Setting {
	t.Helper()

	data, err := os.ReadFile("../../../cmd/szedge/v1/proxy.yaml")
	require.NoError(t, err)
	s, err := proxyconfig.Parse(data)
	require.NoError(t, err)

	return s
}

func siteSetting(ns string) *edgepb.Setting {
	return &edgepb.Setting{
		Metadata: &edgepb.Metadata{TenantId: "tnt_1"},
		Ingress: &edgepb.Ingress{Resource: &edgepb.Resource{
			Name: ns, Namespace: ns,
		}},
	}
}

func put(t *testing.T, e *SentinezEdgeService, s *edgepb.Setting,
	expected uint64) (*edgepb.PutSettingResponse, error) {
	t.Helper()

	return e.PutSetting(t.Context(), &edgepb.PutSettingRequest{
		Setting: s, ExpectedRevision: expected,
	})
}

func get(t *testing.T, e *SentinezEdgeService,
	resource string) *edgepb.GetSettingResponse {
	t.Helper()

	resp, err := e.GetSetting(t.Context(),
		&edgepb.GetSettingRequest{Resource: resource})
	require.NoError(t, err)

	return resp
}

// TestPutShippedProxy the proxy.yaml the edge ships with is stored, served,
// and given back such that storing it again, or what the edge gives,
// changes nothing.
func TestPutShippedProxy(t *testing.T) {
	e, sync := newService(t)

	first, err := put(t, e, shippedProxy(t), 0)
	require.NoError(t, err)
	assert.Equal(t, "tester", first.GetManaged().GetUpdatedBy())
	sync()

	got := get(t, e, "badcheese")
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_LOADED,
		got.GetSummary().GetState())
	assert.Equal(t, edgepb.SettingSource_SETTING_SOURCE_CTL,
		got.GetSummary().GetSource())

	revision := first.GetManaged().GetRevision()
	for _, s := range []*edgepb.Setting{
		shippedProxy(t), got.GetManaged().GetSetting()} {
		again, err := put(t, e, s, revision)
		require.NoError(t, err)
		assert.True(t, again.GetUnchanged())
		assert.Equal(t, revision, again.GetManaged().GetRevision())
	}
}

func TestPutRevisions(t *testing.T) {
	e, _ := newService(t)
	first, err := put(t, e, siteSetting("shop"), 0)
	require.NoError(t, err)

	changed := siteSetting("shop")
	changed.Ingress.Resource.Name = "renamed"

	_, err = put(t, e, changed, 0)
	assert.Equal(t, codes.Aborted, status.Code(err))

	_, err = put(t, e, changed, first.GetManaged().GetRevision())
	require.NoError(t, err)
	assert.Equal(t, "renamed", get(t, e, "shop").GetSummary().GetName(),
		"read back before the edge loads it")
}

func TestPutDryRun(t *testing.T) {
	e, _ := newService(t)

	resp, err := e.PutSetting(t.Context(), &edgepb.PutSettingRequest{
		Setting: siteSetting("shop"), DryRun: true,
	})
	require.NoError(t, err)
	assert.NotEmpty(t, resp.GetManaged().GetSetting().GetIngress().
		GetResource().GetId())

	list, err := e.ListSettings(t.Context(), &edgepb.ListSettingsRequest{})
	require.NoError(t, err)
	assert.Empty(t, list.GetSettings())
}

type refusedPut struct {
	name string
	give *edgepb.Setting
	want codes.Code
}

// edit a setting changed by fn.
func edit(fn func(*edgepb.Setting)) *edgepb.Setting {
	s := siteSetting("shop")
	fn(s)

	return s
}

func refusedPuts() []refusedPut {
	return []refusedPut{
		{"none", nil, codes.InvalidArgument},
		{"no namespace", edit(func(s *edgepb.Setting) {
			s.Ingress.Resource.Namespace = ""
			s.Ingress.Resource.Id = "rsrc_1"
		}), codes.InvalidArgument},
		{"certificates", edit(func(s *edgepb.Setting) {
			s.Ingress.Tls = &edgepb.Tls{}
		}), codes.InvalidArgument},
		{"invalid field", edit(func(s *edgepb.Setting) {
			s.Ingress.Resource.Domain = "not a domain"
		}), codes.InvalidArgument},
		{"unknown field", edit(func(s *edgepb.Setting) {
			s.Ingress.Resource.ProtoReflect().SetUnknown(
				protowire.AppendVarint(protowire.AppendTag(nil, 90,
					protowire.VarintType), 1))
		}), codes.InvalidArgument},
		{"id with a path", edit(func(s *edgepb.Setting) {
			s.Ingress.Resource.Id = "../proxy"
		}), codes.InvalidArgument},
		{"does not build", edit(func(s *edgepb.Setting) {
			s.Scripting = &edgepb.Scripting{Scripts: []*edgepb.Script{
				{Name: "bad", Source: "function ("}}}
		}), codes.InvalidArgument},
		{"namespace of another", edit(func(s *edgepb.Setting) {
			s.Ingress.Resource.Id = "rsrc_other"
			s.Ingress.Resource.Namespace = "held"
		}), codes.AlreadyExists},
	}
}

func TestPutRefused(t *testing.T) {
	e, _ := newService(t)
	_, err := put(t, e, siteSetting("held"), 0)
	require.NoError(t, err)

	for _, tt := range refusedPuts() {
		t.Run(tt.name, func(t *testing.T) {
			_, err := put(t, e, tt.give, 0)
			assert.Equal(t, tt.want, status.Code(err), "%v", err)
		})
	}

	list, err := e.ListSettings(t.Context(), &edgepb.ListSettingsRequest{})
	require.NoError(t, err)
	assert.Len(t, list.GetSettings(), 1, "nothing stored")
}

func TestPutKeepsTheTenantAndNamespace(t *testing.T) {
	e, _ := newService(t)
	first, err := put(t, e, siteSetting("shop"), 0)
	require.NoError(t, err)
	stored := first.GetManaged()

	tenant := proto.CloneOf(stored.GetSetting())
	tenant.Metadata.TenantId = "tnt_2"
	ns := proto.CloneOf(stored.GetSetting())
	ns.Ingress.Resource.Namespace = "other"

	for _, s := range []*edgepb.Setting{tenant, ns} {
		_, err = put(t, e, s, stored.GetRevision())
		assert.Equal(t, codes.InvalidArgument, status.Code(err))
	}
}

func TestPutSharedNeedsATenant(t *testing.T) {
	e, _ := newService(t)
	s := siteSetting("shop")
	s.Metadata = nil

	_, err := put(t, e, s, 0)
	require.NoError(t, err, "an edge alone has the default tenant")

	e.spaces = space.NewLocalStore(newNoProxy,
		sharedStore{e.spaces.Sources().Store()})
	_, err = put(t, e, s, 1)
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestDeleteGivesBackTheFile(t *testing.T) {
	e, sync := newService(t)
	file := siteSetting("shop")
	file.Ingress.Resource.Name = "file"
	e.spaces.LoadFile(file)

	resp, err := put(t, e, siteSetting("shop"), 0)
	require.NoError(t, err)
	sync()

	id := resp.GetManaged().GetSetting().GetIngress().GetResource().GetId()
	del := func(id string, revision uint64) codes.Code {
		_, err := e.DeleteSetting(t.Context(), &edgepb.DeleteSettingRequest{
			ResourceId: id, ExpectedRevision: revision,
		})

		return status.Code(err)
	}

	revision := resp.GetManaged().GetRevision()
	assert.Equal(t, codes.Aborted, del(id, revision+1))
	assert.Equal(t, codes.OK, del(id, revision))
	assert.Equal(t, codes.NotFound, del(id, revision))
	sync()

	got := get(t, e, "shop").GetSummary()
	assert.Equal(t, "file", got.GetName())
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_LOADED, got.GetState())
}

func TestListByTenant(t *testing.T) {
	e, _ := newService(t)
	other := siteSetting("other")
	other.Metadata.TenantId = "tnt_2"
	for _, s := range []*edgepb.Setting{siteSetting("shop"), other} {
		_, err := put(t, e, s, 0)
		require.NoError(t, err)
	}

	list, err := e.ListSettings(t.Context(),
		&edgepb.ListSettingsRequest{TenantId: "tnt_2"})
	require.NoError(t, err)
	require.Len(t, list.GetSettings(), 1)
	assert.Equal(t, "other", list.GetSettings()[0].GetNamespace())
}

func TestNotReady(t *testing.T) {
	e, _ := newService(t)
	e.spaces = space.NewLocal(newNoProxy)

	_, err := e.ListSettings(t.Context(), &edgepb.ListSettingsRequest{})
	assert.Equal(t, codes.Unavailable, status.Code(err))

	_, err = e.GetSetting(t.Context(),
		&edgepb.GetSettingRequest{Resource: "shop"})
	assert.Equal(t, codes.Unavailable, status.Code(err))
}

func TestCheckStatus(t *testing.T) {
	tests := []struct {
		name string
		give error
		want codes.Code
	}{
		{"none", nil, codes.OK},
		{"of the console", space.ErrCentral, codes.FailedPrecondition},
		{"held", space.ErrHeld, codes.AlreadyExists},
		{"over the quota", space.ErrQuota, codes.ResourceExhausted},
		{"does not build", io.ErrUnexpectedEOF, codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkStatus(errors.Join(tt.give))
			assert.Equal(t, tt.want, status.Code(err))
		})
	}
}

// TestDeletedStaysUntilApplied a setting deleted from the store is listed as
// long as the edge serves it: szctl delete --wait waits for that.
func TestDeletedStaysUntilApplied(t *testing.T) {
	e, sync := newService(t)
	resp, err := put(t, e, siteSetting("shop"), 0)
	require.NoError(t, err)
	sync()

	id := resp.GetManaged().GetSetting().GetIngress().GetResource().GetId()
	_, err = e.DeleteSetting(t.Context(), &edgepb.DeleteSettingRequest{
		ResourceId:       id,
		ExpectedRevision: resp.GetManaged().GetRevision(),
	})
	require.NoError(t, err)

	got := get(t, e, id).GetSummary()
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_PENDING,
		got.GetState())
	assert.Equal(t, edgepb.SettingSource_SETTING_SOURCE_CTL,
		got.GetSource())
	assert.Zero(t, got.GetRevision(), "a write expects none")

	// neither its id nor its namespace is held
	for _, other := range []string{"", "rsrc_other"} {
		s := siteSetting("shop")
		s.Ingress.Resource.Id = other
		_, err = e.PutSetting(t.Context(), &edgepb.PutSettingRequest{
			Setting: s, DryRun: true,
		})
		require.NoError(t, err)
	}

	sync()
	_, err = e.GetSetting(t.Context(), &edgepb.GetSettingRequest{Resource: id})
	assert.Equal(t, codes.NotFound, status.Code(err))
}

// TestUnreadableSetting a file of the store that cannot be read is told,
// keeps what the edge serves, and can be deleted; the others are managed.
func TestUnreadableSetting(t *testing.T) {
	e, sync := newService(t)
	resp, err := put(t, e, siteSetting("bad"), 0)
	require.NoError(t, err)
	sync()

	id := resp.GetManaged().GetSetting().GetIngress().GetResource().GetId()
	path := filepath.Join(filepath.Dir(e.conf.GetFlag().GetProxyConfig()),
		"settings.d", id+".yaml")
	require.NoError(t, os.WriteFile(path, []byte("a: b: c"), 0o600))

	_, err = put(t, e, siteSetting("other"), 0)
	require.NoError(t, err)
	sync()

	got := get(t, e, "bad").GetSummary()
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_REJECTED,
		got.GetState())
	assert.Contains(t, got.GetError(), "cannot read")
	_, err = e.spaces.Setting("bad")
	require.NoError(t, err, "the one loaded stays")
	assert.Equal(t, edgepb.SettingState_SETTING_STATE_LOADED,
		get(t, e, "other").GetSummary().GetState())

	_, err = e.DeleteSetting(t.Context(), &edgepb.DeleteSettingRequest{
		ResourceId: id, ExpectedRevision: got.GetRevision(),
	})
	require.NoError(t, err)
	sync()
	_, err = e.spaces.Setting("bad")
	require.Error(t, err)
}
