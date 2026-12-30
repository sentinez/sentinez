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

package ctl

import (
	"bytes"
	"context"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sentinez/common/szdef/normalize"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const _loaded = edgepb.SettingState_SETTING_STATE_LOADED

// record a setting of the fake edge.
type record struct {
	setting  *edgepb.Setting
	source   edgepb.SettingSource
	revision uint64
}

// fakeEdge an edge in memory: the ids and the defaults are filled as the
// real one does, by the same functions.
type fakeEdge struct {
	mu      sync.Mutex
	records map[string]*record
	last    uint64
	puts    int
	// down fails every call; onPut runs before a put; state the one of
	// the settings of szctl, lag the reads a write takes to be loaded
	down  bool
	onPut func(*fakeEdge)
	state edgepb.SettingState
	lag   int
}

func newFakeEdge() *fakeEdge {
	return &fakeEdge{records: make(map[string]*record), state: _loaded}
}

func filled(s *edgepb.Setting) *edgepb.Setting {
	s = proto.CloneOf(s)
	normalize.FillIds(s)
	normalize.NormalizeEdgeSetting(s)

	return s
}

// hold puts s in the edge, from source, and returns its resource id.
func (f *fakeEdge) hold(source edgepb.SettingSource,
	s *edgepb.Setting) string {
	s = filled(s)
	r := &record{setting: s, source: source}
	if source == _sourceCtl {
		f.last++
		r.revision = f.last
	}

	id := s.GetIngress().GetResource().GetId()
	f.records[id] = r

	return id
}

// find the record of the higher source ref names.
func (f *fakeEdge) find(ref string) *record {
	var found *record
	for _, r := range f.records {
		res := r.setting.GetIngress().GetResource()
		if (ref == res.GetId() || ref == res.GetNamespace() ||
			ref == res.GetDomain()) &&
			(found == nil || r.source > found.source) {
			found = r
		}
	}

	return found
}

// setting the one find gives of ref, nil for none.
func (f *fakeEdge) setting(ref string) *edgepb.Setting {
	if r := f.find(ref); r != nil {
		return r.setting
	}

	return nil
}

func (f *fakeEdge) summary(r *record) *edgepb.SettingSummary {
	res := r.setting.GetIngress().GetResource()
	s := &edgepb.SettingSummary{
		ResourceId: res.GetId(), Namespace: res.GetNamespace(),
		Domain: res.GetDomain(), Source: r.source, State: _loaded,
		TenantId: r.setting.GetMetadata().GetTenantId(),
		Revision: r.revision,
	}

	if r.source == _sourceCtl {
		s.State = f.state
		if f.lag > 0 {
			f.lag--
			s.State = edgepb.SettingState_SETTING_STATE_PENDING
		}
	}

	return s
}

func (f *fakeEdge) lock() (func(), error) {
	f.mu.Lock()
	if f.down {
		f.mu.Unlock()

		return nil, status.Error(codes.Unavailable, "not ready")
	}

	return f.mu.Unlock, nil
}

func (f *fakeEdge) Status(context.Context, *edgepb.StatusRequest,
) (*edgepb.StatusResponse, error) {
	unlock, err := f.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	return &edgepb.StatusResponse{Node: "edge-1", Zone: "han",
		Ready: true}, nil
}

func (f *fakeEdge) ListSettings(_ context.Context,
	req *edgepb.ListSettingsRequest) (*edgepb.ListSettingsResponse, error) {
	unlock, err := f.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	resp := &edgepb.ListSettingsResponse{}
	for _, r := range f.records {
		s := f.summary(r)
		if req.GetTenantId() == "" || s.GetTenantId() == req.GetTenantId() {
			resp.Settings = append(resp.Settings, s)
		}
	}

	return resp, nil
}

func (f *fakeEdge) GetSetting(_ context.Context,
	req *edgepb.GetSettingRequest) (*edgepb.GetSettingResponse, error) {
	unlock, err := f.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	r := f.find(req.GetResource())
	if r == nil {
		return nil, status.Error(codes.NotFound, "no such setting")
	}

	return &edgepb.GetSettingResponse{
		Managed: &edgepb.ManagedSetting{
			Setting: proto.CloneOf(r.setting), Revision: r.revision,
		},
		Summary: f.summary(r),
	}, nil
}

func (f *fakeEdge) PutSetting(_ context.Context,
	req *edgepb.PutSettingRequest) (*edgepb.PutSettingResponse, error) {
	unlock, err := f.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	f.puts++
	if f.onPut != nil {
		f.onPut(f)
	}

	next := filled(req.GetSetting())
	cur := f.records[next.GetIngress().GetResource().GetId()]
	if cur == nil {
		cur = &record{}
	}

	if cur.revision != req.GetExpectedRevision() {
		return nil, status.Error(codes.Aborted, "changed")
	}

	resp := &edgepb.PutSettingResponse{
		Managed: &edgepb.ManagedSetting{
			Setting: next, Revision: cur.revision,
		},
		Unchanged: cur.source == _sourceCtl &&
			proto.Equal(cur.setting, next),
	}
	if !req.GetDryRun() && !resp.GetUnchanged() {
		f.hold(_sourceCtl, next)
		resp.Managed.Revision = f.last
	}

	return resp, nil
}

func (f *fakeEdge) DeleteSetting(_ context.Context,
	req *edgepb.DeleteSettingRequest) (*edgepb.DeleteSettingResponse,
	error) {
	unlock, err := f.lock()
	if err != nil {
		return nil, err
	}
	defer unlock()

	r := f.records[req.GetResourceId()]
	if r == nil || r.revision != req.GetExpectedRevision() {
		return nil, status.Error(codes.Aborted, "changed")
	}
	delete(f.records, req.GetResourceId())

	return &edgepb.DeleteSettingResponse{}, nil
}

// serve f on loopback and returns its address.
func serve(t *testing.T, f *fakeEdge, opts ...grpc.ServerOption) string {
	t.Helper()

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	srv := grpc.NewServer(opts...)
	edgepb.RegisterSentinezEdgeServiceServer(srv, f)

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = srv.Serve(lis)
	}()
	t.Cleanup(func() { srv.Stop(); <-done })

	return lis.Addr().String()
}

// result what a command wrote.
type result struct {
	out, notes string
	err        error
}

// cli runs commands against the edges of endpoints.
type cli struct {
	t      *testing.T
	config string
	args   []string
	stdin  string
}

func newCLI(t *testing.T, endpoints ...string) *cli {
	t.Helper()

	c := &cli{t: t, config: filepath.Join(t.TempDir(), "sz", "config.yaml")}
	if len(endpoints) > 0 {
		c.args = []string{"--endpoints", strings.Join(endpoints, ",")}
	}

	return c
}

func (c *cli) run(args ...string) result {
	c.t.Helper()

	var out, notes bytes.Buffer
	root := newRoot(&app{
		opts: Options{Version: "test", ServerName: "sentinez.dmz.edge"},
		poll: time.Millisecond,
	})
	root.SetArgs(append(append(args, "--config", c.config), c.args...))
	root.SetIn(strings.NewReader(c.stdin))
	root.SetOut(&out)
	root.SetErr(&notes)

	err := root.ExecuteContext(c.t.Context())

	return result{out: out.String(), notes: notes.String(), err: err}
}

// ok runs args, which must succeed, and returns the output.
func (c *cli) ok(args ...string) string {
	c.t.Helper()

	r := c.run(args...)
	require.NoError(c.t, r.err)

	return r.out
}
