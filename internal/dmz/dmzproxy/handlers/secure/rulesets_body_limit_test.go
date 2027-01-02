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
	"strings"
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
)

const (
	// _bodyLimit what the WAF inspects of a request at most, the content
	// of its files aside.
	_bodyLimit = 128 << 10
	// _bodyLimitRule refuses the bodies beyond it, _jsonLimitRule the
	// documents of twice as much once each value has its path.
	_bodyLimitRule = 200022
	_jsonLimitRule = 200023
)

const _typeRaw = "application/octet-stream"

// part a part of a multipart body, disposition its parameters.
func part(disposition, content string) string {
	return "--x\r\nContent-Disposition: form-data; " + disposition +
		"\r\n\r\n" + content + "\r\n"
}

// TestSecRulesetBodyLimit a body of more to inspect than _bodyLimit is
// refused before any rule of the CRS reads it.
//
//nolint:funlen
func TestSecRulesetBodyLimit(t *testing.T) {
	long := strings.Repeat("a", _bodyLimit)
	file := part(`name="f"; filename="a.bin"`, strings.Repeat(long, 8))

	tests := []struct {
		name     string
		giveType string
		giveBody string
		want     int32 // the rule refusing it
	}{
		{
			name:     "form, at the limit",
			giveType: _typeForm,
			giveBody: "a=" + long[2:],
		},
		{
			name:     "form",
			giveType: _typeForm,
			giveBody: "id=" + _sqli + "&a=" + long,
			want:     _bodyLimitRule,
		},
		{
			name:     "json",
			giveType: _typeJSON,
			giveBody: `{"id":"` + _sqli + `","a":"` + long + `"}`,
			want:     _bodyLimitRule,
		},
		{
			name:     "json, nested",
			giveType: _typeJSON,
			giveBody: "[" + strings.Repeat(
				`{"customer":{"address":{"city":"`+long[:80]+`"}}},`, 900,
			) + "1]",
		},
		{
			name:     "json, long path of many values",
			giveType: _typeJSON,
			giveBody: `{"` + long[:_bodyLimit/2] + `":["` + _sqli +
				`",2,3,4]}`,
			want: _jsonLimitRule,
		},
		{
			name:     "xml",
			giveType: _typeXML,
			giveBody: "<a><id>" + _sqli + "</id>" + long + "</a>",
			want:     _bodyLimitRule,
		},
		{
			name:     "malformed xml",
			giveType: _typeXML,
			giveBody: "<a>" + long,
			want:     _bodyLimitRule,
		},
		{
			name:     "neither a form nor a document",
			giveType: _typeRaw,
			giveBody: _sqli + long,
			want:     _bodyLimitRule,
		},
		{
			name:     "multipart, large file",
			giveType: _typeMultipart,
			giveBody: file + part(`name="id"`, "1") + "--x--\r\n",
		},
		{
			name:     "multipart, large field",
			giveType: _typeMultipart,
			giveBody: part(`name="a"`, long) + _sqliPart,
			want:     _bodyLimitRule,
		},
		{
			name:     "multipart, large field after a large file",
			giveType: _typeMultipart,
			giveBody: file + part(`name="a"`, long) + _sqliPart,
			want:     _bodyLimitRule,
		},
		{
			name:     "multipart, large headers",
			giveType: _typeMultipart,
			giveBody: strings.Repeat(
				part(`name="f"; filename="`+long[:150]+`"`, ""), 900,
			) + _sqliPart,
			want: _bodyLimitRule,
		},
		{
			// a file here, a field for the net/http of an upstream
			name:     "multipart, large file read as a field",
			giveType: _typeMultipart,
			giveBody: part(`name="f"; filename*=koi8-r''a`, long) +
				_sqliPart,
			want: _bodyLimitRule,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			on, onLog := postRulesetLog(t,
				secpb.EngineMode_ENGINE_MODE_ON,
				tt.giveType, tt.giveBody)
			detect, detectLog := postRulesetLog(t,
				secpb.EngineMode_ENGINE_MODE_DETECTION_ONLY,
				tt.giveType, tt.giveBody)

			assert.Equal(t, http.StatusOK, detect)

			if tt.want == 0 {
				assert.Equal(t, http.StatusOK, on)
				assert.Empty(t, onLog.rules)
				assert.Empty(t, detectLog.rules)

				return
			}

			assert.Equal(t, http.StatusRequestEntityTooLarge, on)
			assert.Equal(t, []int32{tt.want}, onLog.rules)
			assert.Equal(t, []int32{tt.want}, detectLog.rules)
		})
	}
}

// TestSecRulesetPartsLimit a multipart body of more than 1000 parts is
// refused, its event naming the rule.
func TestSecRulesetPartsLimit(t *testing.T) {
	const partsRule = 200024

	tests := []struct {
		name  string
		give  int
		want  int
		rules []int32
	}{
		{"at the limit", 1000, http.StatusOK, nil},
		{"over the limit", 1001, http.StatusBadRequest,
			[]int32{partsRule}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := strings.Repeat(
				part(`name="f"; filename="a"`, ""), tt.give) + "--x--\r\n"

			on, onLog := postRulesetLog(t,
				secpb.EngineMode_ENGINE_MODE_ON, _typeMultipart, body)
			detect, detectLog := postRulesetLog(t,
				secpb.EngineMode_ENGINE_MODE_DETECTION_ONLY,
				_typeMultipart, body)

			assert.Equal(t, tt.want, on)
			assert.Equal(t, tt.rules, onLog.rules)
			assert.Equal(t, http.StatusOK, detect)
			assert.Equal(t, tt.rules, detectLog.rules)
		})
	}
}
