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

package space

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/rooms"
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

// onlyRoom the waiting room of namespace ns of r, which must have one.
func onlyRoom(t *testing.T, r *Registry, ns string) *rooms.Room {
	t.Helper()

	loaded := runs(r, ns).Rooms
	require.Len(t, loaded, 1)

	return loaded[0]
}

// newcomer a request carrying no ticket.
func newcomer() szhttp.Request {
	return httpx.NewContext(httptest.NewRequest(http.MethodGet, "/", nil),
		httptest.NewRecorder(), szhttp.TrustedProxies{})
}

func TestLoadRoomKeepsTheQueue(t *testing.T) {
	const ns = "room-reload.example"
	r := newSyncRegistry()
	r.load("", roomSetting(ns, activeRoom(1, "before")))
	require.Len(t, runs(r, ns).Rooms, 1)

	first, _ := onlyRoom(t, r, ns).Admit(newcomer(), time.Now())
	require.True(t, first.Admitted)

	r.load("", roomSetting(ns, activeRoom(1, "after")))

	room := onlyRoom(t, r, ns)
	assert.Equal(t, "after", room.Message())

	second, _ := room.Admit(newcomer(), time.Now())
	assert.False(t, second.Admitted, "the reload kept the admitted one")
	assert.Equal(t, uint64(2), second.Number)
}

// A room of another id is another room: its queue starts empty.
func TestLoadRoomOfAnotherIdStartsAgain(t *testing.T) {
	const ns = "room-renamed.example"
	r := newSyncRegistry()
	r.load("", roomSetting(ns, activeRoom(1, "")))
	first, _ := onlyRoom(t, r, ns).Admit(newcomer(), time.Now())
	require.True(t, first.Admitted)

	renamed := activeRoom(1, "")
	renamed.Name = "renamed"
	r.load("", roomSetting(ns, renamed))

	got, _ := onlyRoom(t, r, ns).Admit(newcomer(), time.Now())
	assert.True(t, got.Admitted)
}

func TestLoadRoomsByPriority(t *testing.T) {
	const ns = "room-order.example"
	low, high := activeRoom(1, "low"), activeRoom(1, "high")
	low.Name, low.Priority = "low", 1
	high.Name, high.Priority = "high", 9
	r := newSyncRegistry()

	r.load("", roomSetting(ns, low, high))

	loaded := runs(r, ns).Rooms
	require.Len(t, loaded, 2)
	assert.Equal(t, "high", loaded[0].Message())
	assert.Equal(t, "low", loaded[1].Message())
	assert.NotEqual(t, loaded[0].Id(), loaded[1].Id())
}

func TestLoadRoomRejectsABadRoom(t *testing.T) {
	const ns = "room-bad.example"
	r := newSyncRegistry()

	r.load("", roomSetting(ns, activeRoom(0, "")))

	assert.False(t, loadedNs(r, ns))
	assert.Empty(t, runs(r, ns).Rooms)
}

func TestLoadRoomDisabledRemovesIt(t *testing.T) {
	const ns = "room-off.example"
	r := newSyncRegistry()
	r.load("", roomSetting(ns, activeRoom(1, "")))

	r.load("", roomSetting(ns))

	assert.Empty(t, runs(r, ns).Rooms)
}

func TestUnloadRemovesTheRoom(t *testing.T) {
	const ns = "room-unload.example"
	r := newSyncRegistry()
	r.load("", roomSetting(ns, activeRoom(1, "")))
	require.Len(t, runs(r, ns).Rooms, 1)

	require.True(t, r.unload("", ns))

	assert.Empty(t, runs(r, ns).Rooms)
}
