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

package tenant

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_active   = typepb.Status_STATUS_ACTIVE
	_disabled = typepb.Status_STATUS_DISABLE
)

func roomOf(status typepb.Status, places int64,
) *deliverypb.WaitingRoomRule {
	return &deliverypb.WaitingRoomRule{Status: status, MaxConcurrent: places}
}

func TestSizeOf(t *testing.T) {
	tests := []struct {
		name string
		give *edgepb.Setting
		want Size
	}{
		{"nothing", &edgepb.Setting{}, Size{}},
		{"active only", &edgepb.Setting{
			Delivery: &edgepb.Delivery{
				WaitingRooms: []*deliverypb.WaitingRoomRule{
					roomOf(_active, 5), roomOf(_disabled, 7),
					roomOf(_active, 3)}},
			Security: &edgepb.Security{Limiters: []*secpb.RateLimit{
				{Status: _active}, {Status: _disabled}}},
		}, Size{RoomPlaces: 8, Limiters: 1}},
		{"past an int64, and negative", &edgepb.Setting{
			Delivery: &edgepb.Delivery{
				WaitingRooms: []*deliverypb.WaitingRoomRule{
					roomOf(_active, math.MaxInt64), roomOf(_active, 2),
					roomOf(_active, -9)}},
		}, Size{RoomPlaces: math.MaxInt64}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, SizeOf(tt.give))
		})
	}
}

func TestSizeCheck(t *testing.T) {
	most := Size{RoomPlaces: 10, Limiters: 2}

	require.NoError(t, most.Check(most))
	require.NoError(t, Size{RoomPlaces: 99}.Check(Size{}), "no limit")

	err := Size{RoomPlaces: 11, Limiters: 3}.Check(most)
	require.ErrorIs(t, err, ErrQuota)
	assert.ErrorContains(t, err, "11 waiting room places, at most 10")
	assert.ErrorContains(t, err, "3 rate limiters, at most 2")
}

func TestTenantBoundsItsRequests(t *testing.T) {
	tenant := New("tnt_1", Limits{Requests: 2})

	assert.True(t, tenant.Enter())
	assert.True(t, tenant.Enter())
	assert.False(t, tenant.Enter())
	assert.False(t, tenant.Enter(), "a refused one takes no place")

	tenant.Leave()
	assert.True(t, tenant.Enter())
	assert.False(t, tenant.Enter())
}

func TestTenantWithoutLimit(t *testing.T) {
	for _, tenant := range []*Tenant{nil, New("tnt_1", Limits{})} {
		for range 100 {
			require.True(t, tenant.Enter())
		}
		tenant.Leave()
	}
}

// TestTenantNeverServesMore whatever the order the requests come and go in.
func TestTenantNeverServesMore(t *testing.T) {
	const most, clients, each = 3, 16, 500
	tenant := New("tnt_1", Limits{Requests: most})

	var (
		wg            sync.WaitGroup
		serving, over atomic.Int64
	)
	for range clients {
		wg.Go(func() {
			for range each {
				if !tenant.Enter() {
					continue
				}

				if serving.Add(1) > most {
					over.Add(1)
				}
				serving.Add(-1)
				tenant.Leave()
			}
		})
	}
	wg.Wait()

	assert.Zero(t, over.Load())
	assert.Zero(t, tenant.Usage().Requests)
}
