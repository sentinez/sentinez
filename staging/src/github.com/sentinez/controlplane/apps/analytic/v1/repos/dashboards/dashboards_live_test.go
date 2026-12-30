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

package dashboardsrepo

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// liveRepo the repo of the database of SZ_TEST_PG_URI, skipped without.
func liveRepo(t *testing.T) analyticrepos.IDashboard {
	t.Helper()

	repo, err := New(context.Background(), postgres.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	return repo
}

func dashboardOf(resourceId string) *pb.Dashboard {
	return &pb.Dashboard{
		Owner: &typepb.Owner{ResourceId: resourceId, TenantId: "tnt_1"},
		Name:  "first",
		Layout: &pb.DashboardLayout{Panels: []*pb.ChartPanel{{
			Id: "p1", Type: pb.ChartType_CHART_TYPE_STAT, Width: 6,
			Query: &pb.ChartQuery{
				Kind:   pb.EventKind_EVENT_KIND_HTTP_INGRESS,
				Metric: pb.ChartMetric_CHART_METRIC_COUNT,
			},
		}}},
	}
}

func TestLiveDashboards(t *testing.T) {
	ctx, repo := context.Background(), liveRepo(t)
	resourceId := fmt.Sprintf("rsrc_%d", time.Now().UnixNano())

	created, err := repo.Create(ctx, dashboardOf(resourceId))
	require.NoError(t, err)

	got, err := repo.Get(ctx, created.GetId())
	require.NoError(t, err)
	assert.True(t, proto.Equal(created.GetLayout(), got.GetLayout()))

	got.Name, got.Layout = "second", nil
	require.NoError(t, repo.Update(ctx, got,
		[]string{pb.Dashboard_Name}))

	listed, total, err := repo.List(ctx, &pb.ListDashboardsRequest{
		ResourceIds: []string{resourceId},
		Page:        &typepb.Pages{Total: true, Size: 10, Index: 1},
	})
	require.NoError(t, err)
	require.Len(t, listed, 1)
	assert.EqualValues(t, 1, total)
	assert.Equal(t, "second", listed[0].GetName())
	assert.Len(t, listed[0].GetLayout().GetPanels(), 1)

	require.NoError(t, repo.Delete(ctx, created.GetId()))
	_, err = repo.Get(ctx, created.GetId())
	assert.True(t, szerror.IsNotFound(err))
}

// TestLiveDashboardTx: what a function writes is kept only when it
// succeeds.
func TestLiveDashboardTx(t *testing.T) {
	repo := liveRepo(t)
	tx := postgres.New(dbxtest.LiveConfig(t))

	tests := []struct {
		name    string
		giveErr error
		wantErr error
	}{
		{"committed", nil, nil},
		{"rolled back", assert.AnError, szerror.ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var id string
			err := tx.Do(t.Context(), func(ctx context.Context) error {
				created, err := repo.Create(ctx, dashboardOf("rsrc_tx"))
				require.NoError(t, err)
				id = created.GetId()

				// the transaction reads its own writes
				_, err = repo.Get(ctx, id)
				require.NoError(t, err)

				return tt.giveErr
			})
			require.ErrorIs(t, err, tt.giveErr)

			_, err = repo.Get(t.Context(), id)
			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}
