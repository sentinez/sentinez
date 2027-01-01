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
	"io"
	"net/http"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// betaRule a traffic rule of action for the requests with X-Beta: 1.
func betaRule(t *testing.T, action secpb.TrafficActionType,
	params map[string]any) func(*edgepb.Setting) {
	t.Helper()

	p, err := structpb.NewStruct(params)
	require.NoError(t, err)

	beta := &secpb.Condition{
		Source:   secpb.FieldSource_FIELD_SOURCE_HEADER,
		Key:      "X-Beta",
		Operator: secpb.Operator_OPERATOR_EQ,
		Value:    structpb.NewStringValue("1"),
	}

	return func(st *edgepb.Setting) {
		st.Delivery.TrafficRules = []*deliverypb.TrafficRule{{
			Id:     "trule_beta",
			Status: typepb.Status_STATUS_ACTIVE,
			Expr: &secpb.Expression{OrCondition: []*secpb.AndCondition{
				{Rules: []*secpb.Rule{{Condition: beta}}},
			}},
			Action: &secpb.TrafficAction{Type: action, Params: p},
		}}

		// where ROUTE_TO goes: the same origin, told by a header
		in := st.GetIngress().GetResource()
		in.Locations = append(in.Locations, &edgepb.Location{
			Location:        "/internal",
			ProxyPass:       in.GetLocations()[0].GetProxyPass(),
			ProxySetHeaders: map[string]string{"X-Variant": "internal"},
		})
	}
}

// betaScript a script hooking stage, which runs body for the requests with
// X-Beta: 1.
func betaScript(stage, body string) func(*edgepb.Setting) {
	return func(st *edgepb.Setting) {
		st.Scripting = &edgepb.Scripting{Scripts: []*edgepb.Script{{
			Id: "beta", Source: "---@stage http.request/" + stage +
				"\nfunction beta(ctx)\n" +
				`if ctx:header("X-Beta") == "1" then ` + body +
				" end\nend",
		}}}
	}
}

// getVariant a GET of /page, with X-Beta: 1 when beta: its status, body and
// whether the cache answered, as "200 beta HIT".
func getVariant(t *testing.T, base string, beta bool) string {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		base+"/page", nil)
	require.NoError(t, err)
	req.Host = _servedHost
	if beta {
		req.Header.Set("X-Beta", "1")
	}

	resp, err := http.DefaultTransport.RoundTrip(req)
	require.NoError(t, err)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())

	return http.StatusText(resp.StatusCode) + " " + string(body) + " " +
		resp.Header.Get("X-Cache")
}

// TestCacheKeepsVariantsApart checks the response to a request the edge
// changed is not served to a request it did not change, nor the other way
// round.
//
//nolint:funlen
func TestCacheKeepsVariantsApart(t *testing.T) {
	const (
		modify   = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_MODIFY_HEADER
		routeTo  = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_ROUTE_TO
		redirect = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT
	)

	tests := []struct {
		name      string
		give      func(*edgepb.Setting)
		wantBeta  string
		wantAgain string
	}{
		{"traffic rule header",
			betaRule(t, modify, map[string]any{"X-Variant": "beta"}),
			"OK beta ", "OK beta HIT"},
		{"traffic rule route",
			betaRule(t, routeTo, map[string]any{"location": "/internal"}),
			"OK internal ", "OK internal HIT"},
		{"traffic rule redirect",
			betaRule(t, redirect, map[string]any{"location": "/new"}),
			"Found  ", "Found  "},
		{"script header, in the key",
			betaScript("caching", `ctx:set_header("X-Variant", "beta")`),
			"OK beta ", "OK beta HIT"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, _ := serveEdge(t, variant, tt.give)

			assert.Equal(t, tt.wantBeta, getVariant(t, base, true))
			assert.Equal(t, "OK plain ", getVariant(t, base, false))
			assert.Equal(t, tt.wantAgain, getVariant(t, base, true))
			assert.Equal(t, "OK plain HIT", getVariant(t, base, false))
		})
	}
}

// TestCacheKeepsNoScriptedResponse checks the response to a request a
// script changed or answered past the lookup is not stored: the key does
// not tell it.
func TestCacheKeepsNoScriptedResponse(t *testing.T) {
	tests := []struct {
		name string
		give func(*edgepb.Setting)
	}{
		{"header",
			betaScript("router", `ctx:set_header("X-Variant", "beta")`)},
		{"answer", betaScript("secrule", `ctx:respond(200, "beta")`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, _ := serveEdge(t, variant, tt.give)

			assert.Equal(t, "OK beta ", getVariant(t, base, true))
			assert.Equal(t, "OK beta ", getVariant(t, base, true))
			assert.Equal(t, "OK plain ", getVariant(t, base, false))
			assert.Equal(t, "OK plain HIT", getVariant(t, base, false))
		})
	}
}

// variant an origin answering the X-Variant of the request.
func variant(w http.ResponseWriter, r *http.Request) {
	body := r.Header.Get("X-Variant")
	if body == "" {
		body = "plain"
	}

	_, _ = io.WriteString(w, body)
}
