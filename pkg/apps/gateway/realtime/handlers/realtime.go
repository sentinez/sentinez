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

// Package realtimehdl provides the handlers for the realtime server
package realtimehdl

import (
	"fmt"

	"github.com/gorilla/websocket"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szerror"
	"github.com/sentinez/pkg/szlog"
	realtimemnt "github.com/sentinez/sentinez/pkg/apps/gateway/realtime/manager"
	"github.com/sentinez/sentinez/pkg/network/httpx"
)

// New returns the handler of the WebSockets opened by the pages of origins.
func New(origins []string) szhttp.RequestHandler {
	return func(ctx szhttp.Context) error {
		return handle(ctx, origins)
	}
}

func handle(ctx szhttp.Context, origins []string) error {
	hCtx, ok := ctx.Unwrap().(*httpx.Context)
	if !ok {
		szlog.Error("wshandlers.Handler: context protocol not supported")
		return szerror.StatusInternalError
	}

	conn, err := hCtx.Upgrade(origins)
	if err != nil {
		szlog.Errorf("wshandlers.Handler upgrade error: %v", err)
		return err
	}
	defer func() { _ = conn.Close() }()

	szlog.Debugf("wshandlers.Handler full path %q", ctx.Path())

	clientId := ctx.Query([]byte("id"))
	if len(clientId) == 0 {
		szlog.Error("wshandlers.Handler missing client ID")
		return szerror.StatusInvalidData
	}

	// the id names the client in its messages, it does not identify it:
	// two connections may give the same one
	client := realtimemnt.Manager().AddClient(
		bytesconv.B2s(clientId), conn)
	defer realtimemnt.Manager().RemoveClient(client)

	readLoop(conn, clientId)

	return nil
}

// readLoop broadcasts what the client sends, until its connection fails.
func readLoop(conn *websocket.Conn, clientId []byte) {
	for {
		_, msg, err := conn.ReadMessage()
		if err != nil {
			szlog.Errorf("wshandlers.Handler read error from %q: %v",
				clientId, err)
			break
		}

		szlog.Debugf("wshandlers.Handler received from %q: %q", clientId, msg)
		realtimemnt.Manager().
			Broadcast(fmt.Appendf(nil, "From %s: %s", clientId, msg))
	}
}
