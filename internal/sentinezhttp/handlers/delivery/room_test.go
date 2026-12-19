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

package delivery

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/modules/szrule"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szruntime/szqueue"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rooms"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_ns = "shop.example.com"
	// _roomId the id of the room of testRoom
	_roomId = "wroom_shop"
	// _cookie the cookie of the room of testRoom
	_cookie = rooms.CookiePrefix + _roomId
)

// visit the result of a request through the stage.
type visit struct {
	rec    *httptest.ResponseRecorder
	passed bool
}

// cookie the room cookie the response sets, "" when it sets none.
func (v visit) cookie() string {
	for _, c := range v.rec.Result().Cookies() {
		if c.Name == _cookie {
			return c.Value
		}
	}

	return ""
}

// testRoom a stage whose namespace _ns has the rooms before, then room
// _roomId, of every request, that admits one visitor, idle for a minute
// at most; its clock is *now.
func testRoom(now *time.Time, before ...rooms.Config) *WaitingRoom {
	rs := rooms.New()
	rs.Swap(_ns, append(before, rooms.Config{
		Id:   _roomId,
		Name: "Shop sale",
		Eval: szrule.NewUntaggedEval(_roomId, nil),
		Limits: szqueue.Limits{
			Max: 1, Idle: time.Minute, Claim: 30 * time.Second,
		},
		Message: "Server is busy",
		Refresh: 5 * time.Second,
	}))

	return &WaitingRoom{
		rooms: rs,
		log: szlog.NewLogCloser("test", typepb.LogType_LOG_TYPE_WAITINGROOM,
			szlog.LevelError),
		now: func() time.Time { return *now },
	}
}

// recorded makes w log to the returned recorder.
func recorded(w *WaitingRoom) *eventRecorder[*deliveryrulepb.WaitingRoomEvent] {
	events := &eventRecorder[*deliveryrulepb.WaitingRoomEvent]{}
	w.log = szlog.NewLogCloser("test", typepb.LogType_LOG_TYPE_WAITINGROOM,
		szlog.LevelInfo, szlog.WithEventExporter(events))

	return events
}

// serve a request of namespace ns, carrying cookie unless it is "".
func serve(t *testing.T, w *WaitingRoom, ns, cookie string) visit {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "https://"+_ns+"/", nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: _cookie, Value: cookie})
	}

	v := visit{rec: httptest.NewRecorder()}
	ctx := httpx.NewContext(req, v.rec, szhttp.TrustedProxies{})
	econtext.Extra(ctx).Namespace = ns

	next := chains.HandlerFunc(func(szhttp.Context) error {
		v.passed = true
		return nil
	})
	require.NoError(t, w.Handle(ctx, next))

	return v
}

func TestWaitingRoomNoRoomPasses(t *testing.T) {
	now := time.Now()
	v := serve(t, testRoom(&now), "other.example.com", "")

	assert.True(t, v.passed)
	assert.Empty(t, v.cookie())
}

// A request goes to the first room that matches it: a full room of the
// POST requests leaves the GET ones to the next.
func TestWaitingRoomTakesTheFirstMatchingRoom(t *testing.T) {
	now := time.Now()
	w := testRoom(&now, rooms.Config{
		Id:     "wroom_post",
		Eval:   szrule.NewUntaggedEval("wroom_post", noMatchExpr()),
		Limits: szqueue.Limits{Max: 1, Idle: time.Minute},
	})

	first := serve(t, w, _ns, "")
	require.True(t, first.passed)
	assert.NotEmpty(t, first.cookie(), "the ticket of room _roomId")

	second := serve(t, w, _ns, "")
	assert.False(t, second.passed)
}

func TestWaitingRoomNoMatchingRoomPasses(t *testing.T) {
	rs := rooms.New()
	rs.Swap(_ns, []rooms.Config{{
		Id:     "wroom_post",
		Eval:   szrule.NewUntaggedEval("wroom_post", noMatchExpr()),
		Limits: szqueue.Limits{Max: 1, Idle: time.Minute},
	}})
	w := &WaitingRoom{rooms: rs, now: time.Now}

	for range 2 {
		v := serve(t, w, _ns, "")
		require.True(t, v.passed)
		assert.Empty(t, v.cookie())
	}
}

func TestWaitingRoomAdmitsUpToTheLimit(t *testing.T) {
	now := time.Now()
	w := testRoom(&now)

	first := serve(t, w, _ns, "")
	require.True(t, first.passed)
	require.NotEmpty(t, first.cookie())

	second := serve(t, w, _ns, "")
	assert.False(t, second.passed)
	assert.NotEmpty(t, second.cookie())
	assert.Equal(t, http.StatusServiceUnavailable, second.rec.Code)
	assert.Equal(t, "5", second.rec.Header().Get("Retry-After"))
	assert.Equal(t, "1", second.rec.Header().Get("X-Queue-Position"))
	assert.Contains(t, second.rec.Body.String(), "Server is busy")
	assert.Contains(t, second.rec.Body.String(), `id="sz-position">1</strong>`)

	// the admitted visitor keeps its ticket: no new cookie
	again := serve(t, w, _ns, first.cookie())
	assert.True(t, again.passed)
	assert.Empty(t, again.cookie())
}

// TestWaitingRoomLogsTheVisits checks a new ticket is logged as admitted
// or queued with its place, and the admitted visitor coming back is not.
func TestWaitingRoomLogsTheVisits(t *testing.T) {
	now := time.Now()
	w := testRoom(&now)
	events := recorded(w)

	first := serve(t, w, _ns, "")
	serve(t, w, _ns, "")
	serve(t, w, _ns, first.cookie())

	require.Len(t, events.got, 2, "the visit of the ticket is not logged")

	admitted, queued := events.got[0], events.got[1]
	assert.Equal(t, _admitted,
		admitted.GetOutcome())
	assert.Equal(t, _roomId, admitted.GetMatchedWaitingroomId())
	assert.Equal(t, "Shop sale", admitted.GetMessage())
	assert.Equal(t, uint64(1), admitted.GetTicket())
	assert.Zero(t, admitted.GetPosition())
	assert.NotEmpty(t, admitted.GetId())

	assert.Equal(t, _queued,
		queued.GetOutcome())
	assert.Equal(t, uint64(1), queued.GetPosition())
}

// TestWaitingRoomLogsEachWaitingPage checks a queued visitor is logged on
// every refresh of the waiting page.
func TestWaitingRoomLogsEachWaitingPage(t *testing.T) {
	now := time.Now()
	w := testRoom(&now)
	events := recorded(w)

	serve(t, w, _ns, "")
	waiting := serve(t, w, _ns, "")
	serve(t, w, _ns, waiting.cookie())

	require.Len(t, events.got, 3)
	assert.Equal(t, _queued,
		events.got[2].GetOutcome())
}

func TestWaitingRoomNoRoomLogsNothing(t *testing.T) {
	now := time.Now()
	w := testRoom(&now)
	events := recorded(w)

	serve(t, w, "other.example.com", "")

	assert.Empty(t, events.got)
}

func TestWaitingRoomForgedCookieEntersAgain(t *testing.T) {
	now := time.Now()
	w := testRoom(&now)
	first := serve(t, w, _ns, "")

	// the ticket of first, under another MAC
	v := serve(t, w, _ns, "1.00ff")
	assert.False(t, v.passed)
	assert.NotEqual(t, first.cookie(), v.cookie())
}

func TestWaitingRoomCookieOfAnotherRoom(t *testing.T) {
	now := time.Now()
	other := serve(t, testRoom(&now), _ns, "")

	w := testRoom(&now)
	serve(t, w, _ns, "")

	v := serve(t, w, _ns, other.cookie())
	assert.False(t, v.passed)
}

func TestWaitingRoomAdmitsOnceAPlaceFrees(t *testing.T) {
	now := time.Now()
	w := testRoom(&now)
	serve(t, w, _ns, "")
	waiting := serve(t, w, _ns, "")
	require.False(t, waiting.passed)

	now = now.Add(2 * time.Minute)
	v := serve(t, w, _ns, waiting.cookie())
	assert.True(t, v.passed)
	assert.Empty(t, v.cookie())
}

func TestWaitingRoomKeepsTheUpstreamCookies(t *testing.T) {
	now := time.Now()
	w := testRoom(&now)

	rec := httptest.NewRecorder()
	ctx := httpx.NewContext(httptest.NewRequest(http.MethodGet,
		"https://"+_ns+"/", nil), rec, szhttp.TrustedProxies{})
	econtext.Extra(ctx).Namespace = _ns

	next := chains.HandlerFunc(func(c szhttp.Context) error {
		c.AddResponseHeader([]byte("Set-Cookie"), []byte("up=1"))
		return szhttp.String(c, http.StatusOK, []byte("ok"))
	})
	require.NoError(t, w.Handle(ctx, next))

	names := make([]string, 0, 2)
	for _, c := range rec.Result().Cookies() {
		names = append(names, c.Name)
	}
	assert.ElementsMatch(t, []string{"up", _cookie}, names)
}
