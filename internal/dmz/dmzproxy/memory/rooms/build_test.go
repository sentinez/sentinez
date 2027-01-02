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

package rooms

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _active = typepb.Status_STATUS_ACTIVE

// ruleOf an active waiting room of every request admitting max visitors.
func ruleOf(id string, maxConcurrent int64) *deliveryrulepb.WaitingRoomRule {
	return &deliveryrulepb.WaitingRoomRule{
		Id:              id,
		Status:          _active,
		MaxConcurrent:   maxConcurrent,
		SessionDuration: "5m",
		RefreshInterval: "10s",
	}
}

// build the rooms of rules, taking over prev, which must be valid.
func build(t *testing.T, prev Rooms,
	rules ...*deliveryrulepb.WaitingRoomRule) Rooms {
	t.Helper()

	rs, err := Build(prev, rules)
	require.NoError(t, err)

	return rs
}

// newcomer a request carrying no ticket.
func newcomer() szhttp.Request {
	return httpx.NewContext(httptest.NewRequest(http.MethodGet, "/", nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
}

func admits(room *Room) bool {
	ticket, _ := room.Admit(newcomer(), time.Now())

	return ticket.Admitted
}

//nolint:funlen
func TestBuild(t *testing.T) {
	durations := func(session, refresh string,
	) *deliveryrulepb.WaitingRoomRule {
		r := ruleOf("a", 1)
		r.SessionDuration, r.RefreshInterval = session, refresh

		return r
	}
	disabled := ruleOf("a", 1)
	disabled.Status = typepb.Status_STATUS_DISABLE

	tests := []struct {
		name    string
		give    []*deliveryrulepb.WaitingRoomRule
		wantLen int
		wantErr error
	}{
		{name: "none"},
		{name: "disabled", give: []*deliveryrulepb.WaitingRoomRule{disabled}},
		{
			name:    "active",
			give:    []*deliveryrulepb.WaitingRoomRule{durations("5m", "10s")},
			wantLen: 1,
		},
		{
			name:    "no max",
			give:    []*deliveryrulepb.WaitingRoomRule{ruleOf("a", 0)},
			wantErr: errNoMax,
		},
		{
			name:    "zero refresh",
			give:    []*deliveryrulepb.WaitingRoomRule{durations("5m", "0s")},
			wantErr: errDuration,
		},
		{
			name:    "negative session",
			give:    []*deliveryrulepb.WaitingRoomRule{durations("-1s", "1s")},
			wantErr: errDuration,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Build(nil, tt.give)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Len(t, got, tt.wantLen)
		})
	}
}

func TestBuildRejectsABadDuration(t *testing.T) {
	rule := ruleOf("a", 1)
	rule.SessionDuration = "soon"

	_, err := Build(nil, []*deliveryrulepb.WaitingRoomRule{rule})

	assert.ErrorContains(t, err, "sessionDuration")
}

// TestBuildChangesNothingOfPrev the rooms the namespace runs keep their
// limits until the ones built from a new setting are applied: a setting only
// checked, or refused, changes none.
func TestBuildChangesNothingOfPrev(t *testing.T) {
	running := build(t, nil, ruleOf("a", 1))
	require.True(t, admits(running[0]))

	next := build(t, running, ruleOf("a", 2))
	require.False(t, admits(running[0]), "still one at once")

	next.Apply()

	// the visitor refused above waits before this one
	assert.False(t, admits(next[0]))
	assert.Same(t, running[0].queue, next[0].queue)
	assert.Equal(t, 2, next[0].limits.Max)
}

// TestBuildTakesOverByID another room, or the one of another namespace,
// starts with its own queue and its own key.
func TestBuildTakesOverByID(t *testing.T) {
	running := build(t, nil, ruleOf("a", 1))

	tests := []struct {
		name     string
		givePrev Rooms
		giveId   string
		want     bool
	}{
		{"same room", running, "a", true},
		{"another room", running, "b", false},
		{"another namespace", nil, "a", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := build(t, tt.givePrev, ruleOf(tt.giveId, 1))[0]

			assert.Equal(t, tt.want, got.queue == running[0].queue)
			assert.Equal(t, tt.want, got.signer == running[0].signer)
		})
	}
}
