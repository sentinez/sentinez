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
package secure

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/secrulesets"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_typeForm      = "application/x-www-form-urlencoded"
	_typeJSON      = "application/json"
	_typeXML       = "application/xml"
	_typeMultipart = "multipart/form-data; boundary=x"
	// _typeNone no Content-Type at all
	_typeNone = "none"
)

const _sqli = "1' union select password from users-- -"

// _sqliPart a multipart field holding an injection, and the end.
const _sqliPart = "--x\r\nContent-Disposition: form-data; name=\"id\"" +
	"\r\n\r\n" + _sqli + "\r\n--x--\r\n"

// postRuleset sends a body through the CRS inspecting the request bodies,
// and reports the status the client gets: 200 from the upstream.
func postRuleset(
	t *testing.T, mode secpb.EngineMode, contentType, body string,
) int {
	t.Helper()

	code, _ := postRulesetLog(t, mode, contentType, body)

	return code
}

// postRulesetLog is postRuleset, with the log of the request.
func postRulesetLog(
	t *testing.T, mode secpb.EngineMode, contentType, body string,
) (int, *eventLog) {
	t.Helper()

	waf, err := secrulesets.Build(&secpb.Setting{
		Status: typepb.Status_STATUS_ACTIVE,
		Crs: &secpb.Crs{
			Mode:       mode,
			Version:    secpb.CRSVersion_CRS_VERSION_V4_17_0,
			Categories: []secpb.Category{secpb.Category_CATEGORY_SQLI},
			Threshold:  &secpb.AnomalyThreshold{Inbound: 5},
			Request:    &secpb.RequestPolicy{BodyAccess: true},
		},
	})
	require.NoError(t, err)

	rec := httptest.NewRecorder()
	req := newTestRequest(http.MethodPost, "/api", body)
	if contentType != _typeNone {
		req.Header.Set("Content-Type", contentType)
	}
	ctx := httpx.NewContext(req, rec, szhttp.TrustedProxies{})

	next := chains.HandlerFunc(func(ctx szhttp.Context) error {
		ctx.SetStatusCode(http.StatusOK)
		return nil
	})
	log := &eventLog{}
	require.NoError(t, (&SecRuleset{log: log}).serve(ctx, waf, next))

	return rec.Code, log
}

// TestSecRulesetRequestBody a body is inspected, or refused when the WAF
// cannot read it.
//
//nolint:funlen
func TestSecRulesetRequestBody(t *testing.T) {
	tests := []struct {
		name     string
		giveType string
		giveBody string
		want     int
	}{
		{
			name:     "multipart",
			giveType: _typeMultipart,
			giveBody: strings.Replace(_sqliPart, _sqli, "1", 1),
			want:     http.StatusOK,
		},
		{
			name:     "multipart, injection",
			giveType: _typeMultipart,
			giveBody: _sqliPart,
			want:     http.StatusForbidden,
		},
		{
			name:     "multipart, malformed part header",
			giveType: _typeMultipart,
			giveBody: "--x\r\nBroken\r\n\r\nz\r\n" + _sqliPart,
			want:     http.StatusBadRequest,
		},
		{
			name:     "multipart, two boundaries",
			giveType: _typeMultipart + "; boundary=y",
			giveBody: _sqliPart,
			want:     http.StatusBadRequest,
		},
		{
			name:     "json",
			giveType: _typeJSON + "; charset=utf-8",
			giveBody: `{"id":[1,"a"]}`,
			want:     http.StatusOK,
		},
		{
			name:     "json, escaped injection",
			giveType: _typeJSON,
			giveBody: `{"id":"1\u0027 \u0075nion \u0073elect ` +
				`\u0070assword from users-- -"}`,
			want: http.StatusForbidden,
		},
		{
			name:     "json, malformed",
			giveType: "application/problem+json",
			giveBody: `{"id":`,
			want:     http.StatusBadRequest,
		},
		{
			name:     "json lines are not json",
			giveType: "application/jsonl",
			giveBody: "{\"id\":1}\n{\"id\":2}\n",
			want:     http.StatusOK,
		},
		{
			name:     "xml",
			giveType: _typeXML,
			giveBody: `<a xmlns="http://a.example.com/ns"><id>1</id></a>`,
			want:     http.StatusOK,
		},
		{
			name:     "xml, injection as entities",
			giveType: _typeXML,
			giveBody: `<a><id>1&#39; &#117;nion &#115;elect ` +
				`&#112;assword from users-- -</id></a>`,
			want: http.StatusForbidden,
		},
		{
			name:     "xml, injection in an attribute",
			giveType: _typeXML,
			giveBody: `<a id="` + _sqli + `"/>`,
			want:     http.StatusForbidden,
		},
		{
			name:     "form, more arguments than inspected",
			giveType: _typeForm,
			giveBody: strings.Repeat("a=1&", 1000) +
				"id=" + _sqli,
			want: http.StatusBadRequest,
		},
		{
			name:     "json, more values than inspected",
			giveType: _typeJSON,
			giveBody: "[" + strings.Repeat("1,", 1000) +
				`"` + _sqli + `"]`,
			want: http.StatusBadRequest,
		},
		{
			name:     "no type, more arguments than inspected",
			giveType: _typeNone,
			giveBody: strings.Repeat("a=1&", 1000) + "id=" + _sqli,
			want:     http.StatusBadRequest,
		},
		{
			name:     "empty type, more arguments than inspected",
			giveType: "",
			giveBody: strings.Repeat("a=1&", 1000) + "id=" + _sqli,
			want:     http.StatusBadRequest,
		},
		{
			name:     "no type",
			giveType: _typeNone,
			giveBody: "a=1&b=2",
			want:     http.StatusOK,
		},
		{
			name:     "not a list of arguments",
			giveType: "application/octet-stream",
			giveBody: strings.Repeat("&\x01", 2000),
			want:     http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			on := postRuleset(t, secpb.EngineMode_ENGINE_MODE_ON,
				tt.giveType, tt.giveBody)
			detect := postRuleset(t,
				secpb.EngineMode_ENGINE_MODE_DETECTION_ONLY,
				tt.giveType, tt.giveBody)

			assert.Equal(t, tt.want, on)
			assert.Equal(t, http.StatusOK, detect)
		})
	}
}
