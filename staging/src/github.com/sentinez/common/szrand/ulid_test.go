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

package szrand

import (
	"sync"
	"testing"

	"buf.build/go/protovalidate"
	"github.com/oklog/ulid/v2"
	"github.com/sentinez/common/szdef/prefix"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

// eventMsgs builds every event message whose ids NewULID generates.
func eventMsgs() []proto.Message {
	reqId := NewULID(prefix.Request)

	return []proto.Message{
		&httppb.Request{Id: reqId},
		&httppb.RequestEvent{Id: reqId},
		&httppb.IngressEvent{Id: reqId},
		&secpb.SecRuleEvent{
			Id:        NewULID(prefix.SecRuleEvent),
			RequestId: reqId,
		},
		&secpb.SecRulesetEvent{
			Id:        NewULID(prefix.SecRulesetEvent),
			RequestId: reqId,
		},
	}
}

// setZone makes the zone id prefix zone ("" for none) for the test.
func setZone(t *testing.T, zone string) {
	t.Helper()

	prev := _zone
	t.Cleanup(func() { _zone = prev })
	t.Setenv("SZ_ZONE", zone)
	_zone = loadZone
}

func TestULIDMatchesProtoPattern(t *testing.T) {
	tests := []struct {
		name     string
		giveZone string
	}{
		{name: "no zone", giveZone: ""},
		{name: "zone", giveZone: "SGN"},
		{name: "dashed zone", giveZone: "ap-southeast-1a"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setZone(t, tt.giveZone)

			for _, msg := range eventMsgs() {
				assert.NoError(t, protovalidate.Validate(msg), msg)
			}
		})
	}
}

func TestEventIdRejectsWrongFormat(t *testing.T) {
	tests := []struct {
		name   string
		giveId string
	}{
		{name: "xid", giveId: "req_csmqt6lv0bqs73ffrl4g"},
		{name: "wrong prefix", giveId: NewULID(prefix.Event)},
		{name: "no separator", giveId: "req01ARZ3NDEKTSV4RRFFQ69G5FAV"},
		{name: "empty", giveId: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := protovalidate.Validate(&httppb.Request{Id: tt.giveId})
			assert.Error(t, err)
		})
	}
}

// TestULIDUniqueAcrossGoroutines ids made on many goroutines at once, each
// drawing from a ChaCha8 of _entropy, never collide.
func TestULIDUniqueAcrossGoroutines(t *testing.T) {
	const goroutines, perGoroutine = 16, 2000

	ids := make([][]string, goroutines)
	var wg sync.WaitGroup
	for g := range goroutines {
		wg.Go(func() {
			for range perGoroutine {
				ids[g] = append(ids[g], NewULID(prefix.Request))
			}
		})
	}
	wg.Wait()

	seen := make(map[string]struct{}, goroutines*perGoroutine)
	for _, list := range ids {
		for _, id := range list {
			seen[id] = struct{}{}
		}
	}
	assert.Len(t, seen, goroutines*perGoroutine)
}

// TestULIDCarriesTheTime an id parses back to the time it was made at.
func TestULIDCarriesTheTime(t *testing.T) {
	before := ulid.Now()
	got := NewULID(prefix.None)
	after := ulid.Now()

	id, err := ulid.ParseStrict(got[len(_zone()):])
	require.NoError(t, err)
	assert.GreaterOrEqual(t, id.Time(), before)
	assert.LessOrEqual(t, id.Time(), after)
}

// TestNewChaCha8SeedsEach two generators do not draw the same stream: each
// has a seed of its own.
func TestNewChaCha8SeedsEach(t *testing.T) {
	assert.NotEqual(t, newChaCha8().Uint64(), newChaCha8().Uint64())
}

func BenchmarkNewULID(b *testing.B) {
	b.ReportAllocs()

	for b.Loop() {
		_ = NewULID(prefix.Request)
	}
}

func BenchmarkNewULIDParallel(b *testing.B) {
	b.ReportAllocs()

	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_ = NewULID(prefix.Request)
		}
	})
}
