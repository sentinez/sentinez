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

package recapsrepo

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
	"google.golang.org/protobuf/types/known/timestamppb"
)

func recapOf(tenantId string, start time.Time) *pb.Recap {
	return &pb.Recap{
		TenantId:    tenantId,
		PeriodStart: timestamppb.New(start),
		PeriodEnd:   timestamppb.New(start.AddDate(0, 1, 0)),
		Summary: &pb.RecapSummary{Traffic: &pb.RecapTraffic{
			Requests: 1 << 40,
			TopHosts: []*pb.FieldValue{{Value: "a.com", Total: 3}},
			Days:     []*pb.RecapDay{{Day: timestamppb.New(start)}},
		}},
	}
}

func TestLiveRecaps(t *testing.T) {
	ctx := context.Background()
	repo, err := New(ctx, postgres.New(dbxtest.LiveConfig(t)))
	require.NoError(t, err)

	tenantId := fmt.Sprintf("tnt_%d", time.Now().UnixNano())
	december := time.Date(2025, time.December, 1, 0, 0, 0, 0, time.UTC)
	january := december.AddDate(0, 1, 0)
	created, err := repo.Create(ctx, recapOf(tenantId, december))
	require.NoError(t, err)
	_, err = repo.Create(ctx, recapOf(tenantId, january))
	require.NoError(t, err)

	_, err = repo.Create(ctx, recapOf(tenantId, december))
	require.True(t, szerror.IsAlreadyExists(err), "%v", err)

	got, err := repo.Get(ctx, created.GetId())
	require.NoError(t, err)
	assert.Equal(t, december, got.GetPeriodStart().AsTime())
	assert.Equal(t, january, got.GetPeriodEnd().AsTime())
	assert.True(t, proto.Equal(
		recapOf(tenantId, december).GetSummary(), got.GetSummary()))

	got, err = repo.GetByPeriod(ctx, tenantId, december)
	require.NoError(t, err)
	assert.Equal(t, created.GetId(), got.GetId())
	_, err = repo.GetByPeriod(ctx, tenantId, december.AddDate(0, -1, 0))
	assert.True(t, szerror.IsNotFound(err))

	assertRecapped(t, repo, tenantId, december)
	assertListed(t, repo, tenantId)
}

// assertRecapped only the tenant has a recap of the month starting at start.
func assertRecapped(t *testing.T, repo analyticrepos.IRecap,
	tenantId string, start time.Time) {
	t.Helper()

	recapped, err := repo.Recapped(t.Context(),
		[]string{tenantId, "tnt_without"}, start)
	require.NoError(t, err)
	assert.Equal(t, []string{tenantId}, recapped)

	recapped, err = repo.Recapped(t.Context(), nil, start)
	require.NoError(t, err)
	assert.Empty(t, recapped)
}

// assertListed the recaps of December 2025 and January 2026 of the tenant
// are listed by year, the latest first.
func assertListed(t *testing.T, repo analyticrepos.IRecap, tenantId string) {
	t.Helper()

	for year, want := range map[int32]int{0: 2, 2024: 0, 2025: 1, 2026: 1} {
		listed, total, err := repo.List(t.Context(), &pb.ListRecapsRequest{
			TenantIds: []string{tenantId}, Year: year,
			Page: &typepb.Pages{Index: 1, Size: 10, Total: true}})
		require.NoError(t, err)
		assert.Len(t, listed, want, "year %d", year)
		assert.EqualValues(t, want, total, "year %d", year)
		if year == 0 {
			assert.Equal(t, time.January,
				listed[0].GetPeriodStart().AsTime().Month())
		}
	}
}
