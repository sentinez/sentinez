// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cron

import (
	"context"
	"testing"
	"time"

	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	"github.com/sentinez/sentinez/pkg/apps/controlplane"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// recapPages an analytic server generating the recaps of pages, the first
// one 1; a page after them fails.
type recapPages struct {
	analyticpb.UnimplementedAnalyticServiceServer

	pages [][]*analyticpb.Recap
	// more whether the last page claims another one.
	more  bool
	asked []int32
}

func (r *recapPages) GenerateRecaps(_ context.Context,
	req *analyticpb.GenerateRecapsRequest,
) (*analyticpb.GenerateRecapsResponse, error) {
	page := int(req.GetPage())
	r.asked = append(r.asked, req.GetPage())
	if page > len(r.pages) {
		return nil, status.Error(codes.Unavailable, "database down")
	}

	return &analyticpb.GenerateRecapsResponse{
		Recaps: r.pages[page-1],
		More:   r.more || page < len(r.pages),
	}, nil
}

// notified a comms server recording the notifications, failing those of the
// tenant refused.
type notified struct {
	commspb.UnimplementedCommsServiceServer

	refused string
	tenants []string
	events  []*observepb.Notification
}

func (n *notified) Notify(_ context.Context,
	req *commspb.NotifyRequest) (*commspb.NotifyResponse, error) {
	if req.GetTenantId() == n.refused {
		return nil, status.Error(codes.Unavailable, "store down")
	}

	n.tenants = append(n.tenants, req.GetTenantId())
	n.events = append(n.events, req.GetEvent())

	return &commspb.NotifyResponse{}, nil
}

func recapOf(tenantId string, month time.Month,
	requests int64) *analyticpb.Recap {
	return &analyticpb.Recap{
		Id:       "rcp_" + tenantId,
		TenantId: tenantId,
		PeriodStart: timestamppb.New(
			time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC)),
		Summary: &analyticpb.RecapSummary{
			Traffic: &analyticpb.RecapTraffic{Requests: requests},
		},
	}
}

// runRecapTest a run over the pages of give, the notifications of giveRefused
// failing.
type runRecapTest struct {
	name        string
	give        *recapPages
	giveRefused string
	wantTenants []string
	wantPages   []int32
	wantErr     string
}

func runRecapTests() []runRecapTest {
	twoPages := [][]*analyticpb.Recap{
		{recapOf("tnt_a", time.May, 1), recapOf("tnt_quiet", time.May, 0)},
		{recapOf("tnt_b", time.May, 2), recapOf("tnt_c", time.May, 3)},
	}

	return []runRecapTest{
		{
			name:      "nothing new",
			give:      &recapPages{pages: [][]*analyticpb.Recap{nil}},
			wantPages: []int32{1},
		},
		{
			name:        "every page, those with requests",
			give:        &recapPages{pages: twoPages},
			wantTenants: []string{"tnt_a", "tnt_b", "tnt_c"},
			wantPages:   []int32{1, 2},
		},
		{
			name:        "a refused notification",
			give:        &recapPages{pages: twoPages},
			giveRefused: "tnt_a", wantErr: "notify recap rcp_tnt_a",
			wantTenants: []string{"tnt_b", "tnt_c"},
			wantPages:   []int32{1, 2},
		},
		{
			name: "a failed page", wantErr: "generate recaps, page 3",
			give:        &recapPages{pages: twoPages, more: true},
			wantTenants: []string{"tnt_a", "tnt_b", "tnt_c"},
			wantPages:   []int32{1, 2, 3},
		},
	}
}

func TestRunRecap(t *testing.T) {
	for _, tt := range runRecapTests() {
		t.Run(tt.name, func(t *testing.T) {
			noti := &notified{refused: tt.giveRefused}
			cp := clients(t, &controlplane.Handlers{
				Analytic: tt.give, Comms: noti})

			err := runRecap(headers.WithService(t.Context(), Name), cp)

			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.wantErr)
			}
			assert.Equal(t, tt.wantTenants, noti.tenants)
			assert.Equal(t, tt.wantPages, tt.give.asked)
		})
	}
}

func TestRecapEvent(t *testing.T) {
	tests := []struct {
		name        string
		give        time.Month
		wantTitle   string
		wantMessage string
	}{
		{
			name:        "a month",
			give:        time.May,
			wantTitle:   "Recap of May 2026",
			wantMessage: "The recap of May 2026 is ready in Analytic, Recap.",
		},
		{
			name:      "the last month of the year",
			give:      time.December,
			wantTitle: "Recap of December 2026",
			wantMessage: "The recaps of December 2026 and of the year 2026 " +
				"are ready in Analytic, Recap.",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := recapEvent(recapOf("tnt_a", tt.give, 1))

			assert.Equal(t, tt.wantTitle, got.GetTitle())
			assert.Equal(t, tt.wantMessage, got.GetMessage())
			assert.Equal(t, observepb.NotiType_NOTI_TYPE_INFO,
				got.GetNotiType())
		})
	}
}

func TestGenerateRecapsRefusesUsers(t *testing.T) {
	pages := &recapPages{pages: [][]*analyticpb.Recap{nil}}
	cp := clients(t, &controlplane.Handlers{
		Analytic: pages, Comms: comms(t)})

	_, err := cp.Analytic.GenerateRecaps(
		headerstest.User(t.Context(), "user_1"),
		&analyticpb.GenerateRecapsRequest{Page: 1})

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
	assert.Empty(t, pages.asked)
}

func TestJobsAreValid(t *testing.T) {
	for _, j := range Jobs() {
		_, err := newTask(j)
		assert.NoError(t, err, j.Name)
	}
}
