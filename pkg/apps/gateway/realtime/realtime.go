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

// Package realtime provides the realtime server for the apiserver
package realtime

import (
	"context"
	"errors"

	"github.com/sentinez/controlplane/pkg/passkey"
	"github.com/sentinez/pkg/szlog"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	realtimehdl "github.com/sentinez/sentinez/pkg/apps/gateway/realtime/handlers"
	realtimemnt "github.com/sentinez/sentinez/pkg/apps/gateway/realtime/manager"
	"github.com/sentinez/sentinez/pkg/network/wsz"
)

func New(conf *settingpb.Config, ws *wsz.WebSocket) *Realtime {
	return &Realtime{
		core: ws,
		conf: conf,
	}
}

type Realtime struct {
	core *wsz.WebSocket
	conf *settingpb.Config
}

func (r *Realtime) router() error {
	origins := passkey.ClientOrigins(r.conf)
	if len(origins) == 0 {
		szlog.Warnf("no SZ_CLIENT_ORIGIN: browsers are refused")
	}

	return r.core.HandlerFunc("/ws", realtimehdl.New(origins))
}

func (r *Realtime) Start() error {
	// register the route with websocket handler
	if err := r.router(); err != nil {
		return err
	}

	return r.core.ListenAndServe(r.conf.GetDefault(
		settingpb.Sz_SZ_ADDRESS, defaults.RealtimeAddress))
}

// Shutdown stops the server, then closes the WebSockets, which it no longer
// tracks once upgraded.
func (r *Realtime) Shutdown(ctx context.Context) error {
	return errors.Join(r.core.Shutdown(ctx),
		realtimemnt.Manager().Shutdown(ctx))
}
