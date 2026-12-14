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
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// roomSetting the setting of ns with a waiting room of room.
func roomSetting(ns string, room *edgepb.WaitingRoom) *edgepb.Setting {
	st := newSetting("", ns)
	st.TrafficControl = &edgepb.TrafficControl{WaitingRoom: room}

	return st
}

// activeRoom a waiting room admitting max visitors, with message.
func activeRoom(maxConcurrent int64, message string) *edgepb.WaitingRoom {
	return &edgepb.WaitingRoom{
		Status:        typepb.Status_STATUS_ACTIVE,
		MaxConcurrent: maxConcurrent,
		Message:       message,
	}
}

// newcomer a request carrying no ticket.
func newcomer() szhttp.Request {
	return httpx.NewContext(httptest.NewRequest(http.MethodGet, "/", nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
}

// durationRoom an active room admitting one visitor, with the session
// duration and refresh interval normalization would leave.
func durationRoom(session, refresh string) *edgepb.WaitingRoom {
	return &edgepb.WaitingRoom{
		Status:          typepb.Status_STATUS_ACTIVE,
		MaxConcurrent:   1,
		SessionDuration: session,
		RefreshInterval: refresh,
	}
}

func TestBuildRoom(t *testing.T) {
	tests := []struct {
		name    string
		give    *edgepb.WaitingRoom
		wantNil bool
		wantErr bool
	}{
		{"none", nil, true, false},
		{"disabled", &edgepb.WaitingRoom{MaxConcurrent: 1}, true, false},
		{"active", durationRoom("5m", "10s"), false, false},
		{"no max", &edgepb.WaitingRoom{
			Status:          typepb.Status_STATUS_ACTIVE,
			SessionDuration: "5m",
			RefreshInterval: "10s",
		}, true, true},
		{"bad duration", durationRoom("soon", "10s"), true, true},
		{"zero refresh", durationRoom("5m", "0s"), true, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := buildRoom(roomSetting("x.example", tt.give))

			assert.Equal(t, tt.wantErr, err != nil, "error: %v", err)
			assert.Equal(t, tt.wantNil, got == nil)
		})
	}
}

func TestLoadRoomKeepsTheQueue(t *testing.T) {
	const ns = "room-reload.example"
	m := newSyncStore()
	m.load("", roomSetting(ns, activeRoom(1, "before")))
	require.NotNil(t, m.rooms.Load(ns))

	first, _ := m.rooms.Load(ns).Admit(newcomer(), time.Now())
	require.True(t, first.Admitted)

	m.load("", roomSetting(ns, activeRoom(1, "after")))

	room := m.rooms.Load(ns)
	require.NotNil(t, room)
	assert.Equal(t, "after", room.Message())

	second, _ := room.Admit(newcomer(), time.Now())
	assert.False(t, second.Admitted, "the reload kept the admitted one")
	assert.Equal(t, uint64(2), second.Number)
}

func TestLoadRoomRejectsABadRoom(t *testing.T) {
	const ns = "room-bad.example"
	m := newSyncStore()

	m.load("", roomSetting(ns, activeRoom(0, "")))

	assert.False(t, loadedNs(m, ns))
	assert.Nil(t, m.rooms.Load(ns))
}

func TestLoadRoomDisabledRemovesIt(t *testing.T) {
	const ns = "room-off.example"
	m := newSyncStore()
	m.load("", roomSetting(ns, activeRoom(1, "")))

	m.load("", roomSetting(ns, nil))

	assert.Nil(t, m.rooms.Load(ns))
}

func TestUnloadRemovesTheRoom(t *testing.T) {
	const ns = "room-unload.example"
	m := newSyncStore()
	m.load("", roomSetting(ns, activeRoom(1, "")))
	require.NotNil(t, m.rooms.Load(ns))

	require.True(t, m.unload("", ns))

	assert.Nil(t, m.rooms.Load(ns))
}
