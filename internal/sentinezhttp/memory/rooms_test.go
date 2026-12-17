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

package memory

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rooms"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// roomSetting the setting of ns with the waiting rooms of rules.
func roomSetting(ns string,
	rules ...*deliveryrulepb.WaitingRoomRule) *edgepb.Setting {
	st := newSetting("", ns)
	st.Delivery = &edgepb.Delivery{WaitingRooms: rules}

	return st
}

// activeRoom a waiting room of every request admitting max visitors,
// with message.
func activeRoom(maxConcurrent int64,
	message string) *deliveryrulepb.WaitingRoomRule {
	return &deliveryrulepb.WaitingRoomRule{
		Name:          "site",
		Status:        typepb.Status_STATUS_ACTIVE,
		MaxConcurrent: maxConcurrent,
		Message:       message,
	}
}

// onlyRoom the waiting room of namespace ns of m, which must have one.
func onlyRoom(t *testing.T, m *Memory, ns string) *rooms.Room {
	t.Helper()

	loaded := m.rooms.Load(ns)
	require.Len(t, loaded, 1)

	return loaded[0]
}

// newcomer a request carrying no ticket.
func newcomer() szhttp.Request {
	return httpx.NewContext(httptest.NewRequest(http.MethodGet, "/", nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
}

// durationRoom an active room admitting one visitor, with the session
// duration and refresh interval normalization would leave.
func durationRoom(session, refresh string) *deliveryrulepb.WaitingRoomRule {
	return &deliveryrulepb.WaitingRoomRule{
		Status:          typepb.Status_STATUS_ACTIVE,
		MaxConcurrent:   1,
		SessionDuration: session,
		RefreshInterval: refresh,
	}
}

func TestBuildRooms(t *testing.T) {
	tests := []struct {
		name      string
		give      *deliveryrulepb.WaitingRoomRule
		wantEmpty bool
		wantErr   bool
	}{
		{"disabled", &deliveryrulepb.WaitingRoomRule{MaxConcurrent: 1},
			true, false},
		{"active", durationRoom("5m", "10s"), false, false},
		{"no max", &deliveryrulepb.WaitingRoomRule{
			Status:          typepb.Status_STATUS_ACTIVE,
			SessionDuration: "5m",
			RefreshInterval: "10s",
		}, true, true},
		{"bad duration", durationRoom("soon", "10s"), true, true},
		{"zero refresh", durationRoom("5m", "0s"), true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildRooms(roomSetting("x.example", tt.give))

			assert.Equal(t, tt.wantErr, err != nil, "error: %v", err)
			assert.Equal(t, tt.wantEmpty, len(got) == 0)
		})
	}
}

func TestBuildRoomsNone(t *testing.T) {
	got, err := buildRooms(roomSetting("x.example"))

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestLoadRoomKeepsTheQueue(t *testing.T) {
	const ns = "room-reload.example"
	m := newSyncStore()
	m.load("", roomSetting(ns, activeRoom(1, "before")))
	require.Len(t, m.rooms.Load(ns), 1)

	first, _ := onlyRoom(t, m, ns).Admit(newcomer(), time.Now())
	require.True(t, first.Admitted)

	m.load("", roomSetting(ns, activeRoom(1, "after")))

	room := onlyRoom(t, m, ns)
	assert.Equal(t, "after", room.Message())

	second, _ := room.Admit(newcomer(), time.Now())
	assert.False(t, second.Admitted, "the reload kept the admitted one")
	assert.Equal(t, uint64(2), second.Number)
}

// A room of another id is another room: its queue starts empty.
func TestLoadRoomOfAnotherIdStartsAgain(t *testing.T) {
	const ns = "room-renamed.example"
	m := newSyncStore()
	m.load("", roomSetting(ns, activeRoom(1, "")))
	first, _ := onlyRoom(t, m, ns).Admit(newcomer(), time.Now())
	require.True(t, first.Admitted)

	renamed := activeRoom(1, "")
	renamed.Name = "renamed"
	m.load("", roomSetting(ns, renamed))

	got, _ := onlyRoom(t, m, ns).Admit(newcomer(), time.Now())
	assert.True(t, got.Admitted)
}

func TestLoadRoomsByPriority(t *testing.T) {
	const ns = "room-order.example"
	low, high := activeRoom(1, "low"), activeRoom(1, "high")
	low.Name, low.Priority = "low", 1
	high.Name, high.Priority = "high", 9
	m := newSyncStore()

	m.load("", roomSetting(ns, low, high))

	loaded := m.rooms.Load(ns)
	require.Len(t, loaded, 2)
	assert.Equal(t, "high", loaded[0].Message())
	assert.Equal(t, "low", loaded[1].Message())
	assert.NotEqual(t, loaded[0].Id(), loaded[1].Id())
}

func TestLoadRoomRejectsABadRoom(t *testing.T) {
	const ns = "room-bad.example"
	m := newSyncStore()

	m.load("", roomSetting(ns, activeRoom(0, "")))

	assert.False(t, loadedNs(m, ns))
	assert.Empty(t, m.rooms.Load(ns))
}

func TestLoadRoomDisabledRemovesIt(t *testing.T) {
	const ns = "room-off.example"
	m := newSyncStore()
	m.load("", roomSetting(ns, activeRoom(1, "")))

	m.load("", roomSetting(ns))

	assert.Empty(t, m.rooms.Load(ns))
}

func TestUnloadRemovesTheRoom(t *testing.T) {
	const ns = "room-unload.example"
	m := newSyncStore()
	m.load("", roomSetting(ns, activeRoom(1, "")))
	require.Len(t, m.rooms.Load(ns), 1)

	require.True(t, m.unload("", ns))

	assert.Empty(t, m.rooms.Load(ns))
}
