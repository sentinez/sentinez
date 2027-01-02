// Copyright 2025 Duc-Hung Ho.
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
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szruntime/queue"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/envhandlers"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/rooms"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/space"
	"github.com/sentinez/sentinez/pkg/pools/waitingroom"
)

// WaitingRoomId is the chain stage name of WaitingRoom.
const WaitingRoomId = "waitingroom"

// The waiting room outcomes.
const (
	_admitted = deliveryrulepb.WaitingRoomOutcome_WAITING_ROOM_OUTCOME_ADMITTED
	_queued   = deliveryrulepb.WaitingRoomOutcome_WAITING_ROOM_OUTCOME_QUEUED
)

var (
	_ chains.Plugin                        = (*WaitingRoom)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*WaitingRoom)(nil)
)

// WaitingRoom admits the visitors of the waiting room a request matches up
// to its limit, and lines up the others behind the waiting page. It logs a
// waiting room event for each visitor it admits with a new ticket and each
// waiting page it serves.
type WaitingRoom struct {
	log szlog.LogCloser
	// now the clock of the queues
	now func() time.Time
}

func (*WaitingRoom) ID() string { return WaitingRoomId }

func (w *WaitingRoom) Provision(env *envhandlers.Env) error {
	w.log = env.Logger(typepb.LogType_LOG_TYPE_WAITINGROOM)
	w.now = time.Now

	return nil
}

// Handle passes the request that matches no waiting room, and the one of
// an admitted visitor; it answers the others with the waiting page,
// their position in it. A visitor given a new ticket gets its cookie.
func (w *WaitingRoom) Handle(ctx szhttp.Context, next chains.Handler) error {
	room := space.Of(ctx).Rooms.Match(ctx)
	if room == nil {
		return next.Handle(ctx)
	}

	ticket, renew := room.Admit(ctx, w.now())
	// an admitted visitor on the ticket it holds is not logged
	if !ticket.Admitted || renew {
		w.logVisit(ctx, room, ticket)
	}

	if ticket.Admitted && renew {
		cookie := room.Cookie(ctx, ticket.Number)
		return chains.BeforeResponse(ctx, next, func(int) {
			addCookie(ctx, cookie)
		})
	}

	if ticket.Admitted {
		return next.Handle(ctx)
	}

	if renew {
		addCookie(ctx, room.Cookie(ctx, ticket.Number))
	}

	return szhttp.WaitingRoom(ctx, room.Message(), int(ticket.Position),
		room.RefreshSeconds())
}

// logVisit emits a waiting room event for the visitor of ctx, admitted or
// queued as ticket tells.
func (w *WaitingRoom) logVisit(
	ctx szhttp.Context, room *rooms.Room, ticket queue.Ticket,
) {
	event := waitingroom.Acquire()

	event.Outcome = _queued
	if ticket.Admitted {
		event.Outcome = _admitted
	}

	event.MatchedWaitingroomId = room.Id()
	event.Message = room.Name()
	event.Position, event.Ticket = ticket.Position, ticket.Number

	req := econtext.RuleRequestOf(ctx)
	event.MatchedTime = req.MatchedTime
	event.RequestId, event.RequestIp = req.Id, req.Ip
	event.RequestDomain, event.RequestScheme = req.Domain, req.Scheme
	event.RequestPath, event.RequestQuery = req.Path, req.Query
	event.ResourceId, event.TenantId = req.ResourceId, req.TenantId

	// Info releases the event back to the pool.
	w.log.Info("waitingroom: visit", event, event)
}

// addCookie adds cookie to the response of ctx.
func addCookie(ctx szhttp.Context, cookie *http.Cookie) {
	ctx.AddResponseHeader(szbytestr.HeaderSetCookie,
		[]byte(cookie.String()))
}
