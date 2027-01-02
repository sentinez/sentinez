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

package cdnrules

import (
	"testing"

	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildOrdersByPriority(t *testing.T) {
	chain, err := Build([]*deliveryrulepb.CDN{
		cdn("low", typepb.Status_STATUS_ACTIVE, 1),
		cdn("off", typepb.Status_STATUS_DISABLE, 99),
		cdn("high", typepb.Status_STATUS_ACTIVE, 10),
		cdn("low-2", typepb.Status_STATUS_ACTIVE, 1),
	})

	require.NoError(t, err)
	assert.Equal(t, []string{"high", "low", "low-2"}, idsOf(chain))
}

func TestBuildNone(t *testing.T) {
	chain, err := Build([]*deliveryrulepb.CDN{
		cdn("off", typepb.Status_STATUS_DISABLE, 0), {},
	})

	require.NoError(t, err)
	assert.Empty(t, chain)
}

func cdn(id string, status typepb.Status, priority int32) *deliveryrulepb.CDN {
	return &deliveryrulepb.CDN{Rule: &deliveryrulepb.CDNRule{
		Id: id, Status: status, Priority: priority,
	}}
}

func idsOf(chain []Entry) []string {
	var ids []string
	for _, e := range chain {
		ids = append(ids, e.Rule.GetId())
	}

	return ids
}
