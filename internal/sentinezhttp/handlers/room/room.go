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

// Package room is the waiting room stage of the edge chain.
package room

import (
	"net/http"
	"time"

	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/sentinez/internal/sentinezhttp/envhandlers"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/rooms"
)

// WaitingRoomId is the chain stage name of WaitingRoom.
const WaitingRoomId = "waitingroom"

var (
	_ chains.Plugin                        = (*WaitingRoom)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*WaitingRoom)(nil)
)

// WaitingRoom admits the visitors of a namespace with a waiting room up
// to its limit, and lines up the others behind the waiting page.
type WaitingRoom struct {
	rooms *rooms.Rooms
	// now the clock of the queues
	now func() time.Time
}

func (*WaitingRoom) ID() string { return WaitingRoomId }

func (w *WaitingRoom) Provision(env *envhandlers.Env) error {
	w.rooms = env.Store().Rooms()
	w.now = time.Now

	return nil
}

// Handle passes the request of a namespace without a waiting room, and
// of an admitted visitor; it answers the others with the waiting page,
// their position in it. A visitor given a new ticket gets its cookie.
func (w *WaitingRoom) Handle(ctx szhttp.Context, next chains.Handler) error {
	room := w.rooms.LoadContext(ctx)
	if room == nil {
		return next.Handle(ctx)
	}

	ticket, renew := room.Admit(ctx, w.now())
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

// addCookie adds cookie to the response of ctx.
func addCookie(ctx szhttp.Context, cookie *http.Cookie) {
	ctx.AddResponseHeader(szbytestr.HeaderSetCookie,
		[]byte(cookie.String()))
}
