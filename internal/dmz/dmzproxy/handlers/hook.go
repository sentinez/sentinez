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

package handlers

import (
	"net/http"
	"slices"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/defense/szscript"
	"github.com/sentinez/defense/szscript/phase"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/pkg/pools/exchange"
)

var _ chains.WrapFunc = wrapHooks

// wrapHooks returns next, the handler running the plugin id, with the hooks
// of the stage id around it: those of the Lua scripts of the Space of the
// request. A stage scripts may not hook (szscript.Stages) is returned as is.
//
// The hooks of ---@stage http.request/<stage> run before the plugin: a
// script answering the request ends it there. The ones of
// http.response/<stage> run when the plugin, and the ones after it,
// returned: the response is written, they only observe.
func wrapHooks(id string, next chains.Handler) chains.Handler {
	if !slices.Contains(szscript.Stages(), id) {
		return next
	}

	return &hooked{stage: id, next: next}
}

type hooked struct {
	stage string
	next  chains.Handler
}

func (h *hooked) Handle(ctx szhttp.Context) error {
	programs := space.Of(ctx).Scripts
	if !h.hooks(programs) {
		return h.next.Handle(ctx)
	}

	ex := exchange.Acquire(ctx)
	defer exchange.Release(ex)

	if h.run(ctx, programs, phase.Request, ex) {
		return nil
	}

	err := h.next.Handle(ctx)
	ex.RestoreResponseHeaders()
	h.run(ctx, programs, phase.Response, ex)

	return err
}

// hooks reports whether a script of programs hooks the stage, at either
// phase: the exchange of the hooks is only acquired then.
func (h *hooked) hooks(programs []*szscript.Program) bool {
	for _, p := range programs {
		if p.Has(phase.Request, h.stage) || p.Has(phase.Response, h.stage) {
			return true
		}
	}

	return false
}

// run calls the hooks of each script at phase, and reports whether the
// request was answered: by one of them, or for a script that failed and
// asks to block then (---@on_error block). Another one that fails is
// skipped: the request goes on.
func (h *hooked) run(ctx szhttp.Context, programs []*szscript.Program,
	at phase.Phase, ex *exchange.Exchange) bool {

	for _, p := range programs {
		responded, err := p.Call(ctx.Context(), at, h.stage, ex)
		if err != nil {
			szlog.Warnf("script: request %s: %q", ctx.RequestId(), err)
		}

		if responded {
			return true
		}

		if err != nil && at == phase.Request && p.BlockOnError() {
			unavailable(ctx)

			return true
		}
	}

	return false
}

// unavailable answers the request 503, the status of a check that could not
// be run.
func unavailable(ctx szhttp.Context) {
	err := szhttp.ErrorPage(ctx, http.StatusServiceUnavailable)
	if err != nil {
		szlog.Warnf("script: request %s: answer: %v", ctx.RequestId(), err)
	}
}
