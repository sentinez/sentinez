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

package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sentinez/core/szhttp"
	integrationmcp "github.com/sentinez/integration/mcp"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	stdhttpx "github.com/sentinez/sentinez/pkg/network/httpx/std"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize",` +
	`"params":{"protocolVersion":"2025-06-18","capabilities":{},` +
	`"clientInfo":{"name":"test","version":"1"}}}`

func post(t *testing.T, path string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, path,
		strings.NewReader(_initialize))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")

	rec := httptest.NewRecorder()
	stdhttpx.Convert(NewServer(&settingpb.Config{}).serve,
		szhttp.TrustedProxies{})(rec, req)

	return rec
}

func TestServiceInitializes(t *testing.T) {
	rec := post(t, Path)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"name":"`+integrationmcp.Name+`"`)
}

func TestServiceOnlyAtPath(t *testing.T) {
	rec := post(t, "/other")

	assert.Equal(t, http.StatusNotFound, rec.Code)
}
