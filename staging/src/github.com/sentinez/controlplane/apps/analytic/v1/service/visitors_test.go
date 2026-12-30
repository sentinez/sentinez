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

package analyticsvc

import (
	"context"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// visitorsOf an IngressReader of 7 visitors, holding the limit asked.
type visitorsOf struct {
	analyticrepos.IngressReader
	limit uint64
}

func (v *visitorsOf) UniqueVisitors(context.Context,
	*histogram.Filter) ([]*histogram.Point, error) {
	return nil, nil
}

func (v *visitorsOf) Visitors(_ context.Context, _ *histogram.Filter,
	limit uint64) (*collectorrepos.Visitors, error) {
	v.limit = limit

	return &collectorrepos.Visitors{Total: 7,
		Points: []*histogram.Point{{Value: "192.0.2.1", Total: 3}}}, nil
}

func visitorService(r analyticrepos.IngressReader) *AnalyticService {
	return &AnalyticService{
		events: &analyticrepos.Events{HttpIngress: r},
		charts: newTurns(1, 10*time.Millisecond),
	}
}

func TestListVisitorsLimit(t *testing.T) {
	tests := []struct {
		name string
		give int32
		want uint64
	}{
		{"unset", 0, _visitorLimit},
		{"asked", 3, 3},
		{"too many", 1000, _maxVisitorLimit},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reader := &visitorsOf{}

			resp, err := visitorService(reader).ListVisitors(t.Context(),
				&pb.ListVisitorsRequest{Limit: tt.give})

			require.NoError(t, err)
			assert.Equal(t, tt.want, reader.limit)
			assert.Equal(t, int64(7), resp.GetTotal())
			require.Len(t, resp.GetVisitors(), 1)
			assert.Equal(t, "192.0.2.1", resp.GetVisitors()[0].GetClientIp())
		})
	}
}

func TestVisitorsWaitForTheirTurn(t *testing.T) {
	srv := visitorService(&visitorsOf{})
	require.True(t, srv.charts.sem.TryAcquire(1))

	_, err := srv.ListVisitors(t.Context(), &pb.ListVisitorsRequest{})
	assert.Equal(t, codes.DeadlineExceeded, status.Code(err))

	_, err = srv.GetUniqueVisitorHistogram(t.Context(),
		&pb.GetUniqueVisitorHistogramRequest{})
	assert.Equal(t, codes.DeadlineExceeded, status.Code(err))
}
