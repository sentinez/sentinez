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

package szruleset

import (
	"fmt"
	"net/http"

	"github.com/corazawaf/coraza/v3/types"
	"github.com/sentinez/core/szhttp"
)

// The response of a request runs through the WAF before the client gets
// it: ExecIngress holds it (szhttp.ResponseWriter.HoldResponse),
// decideResponse runs phase 3 once the upstream wrote its status and
// headers, and keeps holding the body when phase 4 inspects it;
// ExecEgress runs phase 4, then sends the response or drops it for the
// error page.

// InterruptedError the rules interrupted the request or its response:
// the handler answers Status instead.
type InterruptedError struct {
	Status int
}

func (e *InterruptedError) Error() string {
	return fmt.Sprintf("ruleset: interrupted with status %d", e.Status)
}

// interrupted the error of the interruption it.
func interrupted(it *types.Interruption) *InterruptedError {
	return &InterruptedError{Status: interruptionStatus(it)}
}

// interruptionStatus the status of the answer to it: its own, 403 for an
// action without one (deny, drop) or not an error (redirect).
func interruptionStatus(it *types.Interruption) int {
	if it.Status >= http.StatusBadRequest {
		return it.Status
	}

	return http.StatusForbidden
}

// decideResponse what becomes of the held response of status, once its
// headers are written: phase 3 runs on them, an interruption drops it;
// the body is held when phase 4 inspects it, else streamed.
func (rs *Rulesets) decideResponse(status int) szhttp.Hold {
	if it := rs.processResponseHeaders(status); it != nil {
		return szhttp.HoldDrop
	}

	if rs.tx.IsResponseBodyAccessible() && rs.tx.IsResponseBodyProcessable() {
		return szhttp.HoldBody
	}

	return szhttp.HoldRelease
}

// processResponseHeaders runs phase 3 on the response headers of ctx,
// once.
func (rs *Rulesets) processResponseHeaders(status int) *types.Interruption {
	if rs.headersDone {
		return rs.tx.Interruption()
	}

	rs.headersDone = true
	rs.ctx.VisitResponseHeaders(rs.addResponseHeader)

	return rs.tx.ProcessResponseHeaders(status, rs.ctx.Protocol())
}

// processResponse runs the phases of the response not run yet: phase 3
// when its headers were never written through the held response (a
// hijacked connection, a server holding every response), and phase 4 on
// the held body.
func (rs *Rulesets) processResponse() (*types.Interruption, error) {
	if it := rs.processResponseHeaders(rs.ctx.StatusCode()); it != nil {
		return it, nil
	}

	if !rs.tx.IsResponseBodyAccessible() ||
		!rs.tx.IsResponseBodyProcessable() {
		return nil, nil
	}

	// nil when the body outgrew what is held: it was streamed
	if body := rs.ctx.ResponseBody(); len(body) > 0 {
		it, _, err := rs.tx.WriteResponseBody(body)
		if err != nil {
			return nil, fmt.Errorf("write response body: %w", err)
		}

		if it != nil {
			return it, nil
		}
	}

	return rs.tx.ProcessResponseBody()
}
