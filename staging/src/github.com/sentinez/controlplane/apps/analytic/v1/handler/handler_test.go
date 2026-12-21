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

package analytichdl

import (
	"context"
	"testing"

	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// noService is the handler of a caller who sees no resource: the service
// is nil, so a call that reaches it panics.
func noService(t *testing.T) *AnalyticHandler {
	t.Helper()

	members := membermock.NewMockIMember(t)
	members.EXPECT().List(mock.Anything, mock.Anything).
		Return(&platformpb.ListMemberResponse{}, nil).Maybe()
	resources := resourcemock.NewMockIResource(t)

	return &AnalyticHandler{authz: authz.New(members, resources)}
}

func portal(t *testing.T) context.Context {
	t.Helper()

	return headerstest.User(t.Context(), "user_1")
}

var _noResourceCalls = []struct {
	name string
	call func(*AnalyticHandler, context.Context) error
}{
	{"ingress events", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListHttpIngressEvents(c,
			&pb.ListHttpIngressEventsRequest{})
		return err
	}},
	{"egress events", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListHttpEgressEvents(c,
			&pb.ListHttpEgressEventsRequest{})
		return err
	}},
	{"sec rule events", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListSecRuleEvents(c, &pb.ListSecRuleEventsRequest{})
		return err
	}},
	{"traffic rule events", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListTrafficRuleEvents(c,
			&pb.ListTrafficRuleEventsRequest{})
		return err
	}},
	{"cdn rule events", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListCDNRuleEvents(c,
			&pb.ListCDNRuleEventsRequest{})
		return err
	}},
	{"waiting room events", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListWaitingRoomEvents(c,
			&pb.ListWaitingRoomEventsRequest{})
		return err
	}},
	{"histogram", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.GetEventHistogram(c, &pb.GetEventHistogramRequest{})
		return err
	}},
	{"top values", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.GetEventTopValues(c, &pb.GetEventTopValuesRequest{})
		return err
	}},
	{"visitors", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListVisitors(c, &pb.ListVisitorsRequest{})
		return err
	}},
	{"latency", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.GetEgressLatency(c, &pb.GetEgressLatencyRequest{})
		return err
	}},
	{"activities", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListActivities(c, &pb.ListActivitiesRequest{})
		return err
	}},
	{"audit logs", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.ListAuditLogs(c, &pb.ListAuditLogsRequest{})
		return err
	}},
	{"chart", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.QueryChart(c,
			&pb.QueryChartRequest{ResourceIds: []string{"rsrc_1"}})
		return err
	}},
	{"audit log histogram", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.GetAuditLogHistogram(c,
			&pb.GetAuditLogHistogramRequest{})
		return err
	}},
	{"audit log top values", func(h *AnalyticHandler, c context.Context) error {
		_, err := h.GetAuditLogTopValues(c,
			&pb.GetAuditLogTopValuesRequest{})
		return err
	}},
}

func TestCallerWithoutResourcesSeesNothing(t *testing.T) {
	for _, tt := range _noResourceCalls {
		t.Run(tt.name, func(t *testing.T) {
			assert.NoError(t, tt.call(noService(t), portal(t)))
		})
	}
}

func TestCallWithoutCallerFails(t *testing.T) {
	_, err := noService(t).ListHttpIngressEvents(t.Context(),
		&pb.ListHttpIngressEventsRequest{})

	require.Error(t, err)
	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestChartWithoutResourceFails(t *testing.T) {
	_, err := noService(t).QueryChart(headerstest.Admin(t.Context()),
		&pb.QueryChartRequest{})

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}
