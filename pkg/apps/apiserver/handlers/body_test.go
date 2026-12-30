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

package apiserverhdl

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const _giveLimit = 16

var _bodyLimitTests = []struct {
	name              string
	giveBody          string
	giveContentLength int64
	wantCode          int
	wantNextBody      string
}{
	{
		name:              "within the limit",
		giveBody:          `{"a":"b"}`,
		giveContentLength: 9,
		wantCode:          http.StatusOK,
		wantNextBody:      `{"a":"b"}`,
	},
	{
		name:              "at the limit",
		giveBody:          strings.Repeat("x", _giveLimit),
		giveContentLength: _giveLimit,
		wantCode:          http.StatusOK,
		wantNextBody:      strings.Repeat("x", _giveLimit),
	},
	{
		name:              "content length over the limit",
		giveBody:          strings.Repeat("x", _giveLimit+1),
		giveContentLength: _giveLimit + 1,
		wantCode:          http.StatusRequestEntityTooLarge,
	},
	{
		name:              "chunked over the limit",
		giveBody:          strings.Repeat("x", _giveLimit+1),
		giveContentLength: -1,
		wantCode:          http.StatusRequestEntityTooLarge,
	},
}

func TestBodyLimit(t *testing.T) {
	t.Parallel()

	for _, tt := range _bodyLimitTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got string
			next := http.HandlerFunc(
				func(_ http.ResponseWriter, r *http.Request) {
					body, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					got = string(body)
				})

			req := httptest.NewRequest(http.MethodPost, "/v1/iam/login",
				strings.NewReader(tt.giveBody))
			req.ContentLength = tt.giveContentLength

			rec := httptest.NewRecorder()
			BodyLimit(_giveLimit)(next).ServeHTTP(rec, req)

			assert.Equal(t, tt.wantCode, rec.Code)
			assert.Equal(t, tt.wantNextBody, got)
		})
	}
}

func TestBodyLimit_NoBody(t *testing.T) {
	t.Parallel()

	req := httptest.NewRequest(http.MethodGet, "/v1/iam/user", http.NoBody)
	rec := httptest.NewRecorder()
	BodyLimit(_giveLimit)(okHandler()).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
}
