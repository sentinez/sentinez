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

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pprofConf a config whose SZ_PPROF_ADDRESS is addr.
func pprofConf(addr string) *settingpb.Config {
	return &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_PPROF_ADDRESS.String(): addr,
	}}
}

func TestNewPprofServerOffByDefault(t *testing.T) {
	s, err := newPprofServer(pprofConf(""))

	require.NoError(t, err)
	assert.Nil(t, s)
}

func TestNewPprofServerListensOnTheAddress(t *testing.T) {
	tests := []struct {
		name string
		give string
	}{
		{"loopback", "127.0.0.1:6060"},
		{"localhost", "localhost:6060"},
		{"all interfaces", "0.0.0.0:6060"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := newPprofServer(pprofConf(tt.give))

			require.NoError(t, err)
			require.NotNil(t, s)
			assert.Equal(t, tt.give, s.Addr)
		})
	}
}

func TestNewPprofServerRejectsABadAddress(t *testing.T) {
	_, err := newPprofServer(pprofConf("6060"))

	require.Error(t, err)
}

func TestIsLoopback(t *testing.T) {
	tests := []struct {
		give string
		want bool
	}{
		{"127.0.0.1", true},
		{"127.0.0.2", true},
		{"::1", true},
		{"localhost", true},
		{"", false},
		{"0.0.0.0", false},
		{"::", false},
		{"10.0.0.1", false},
		{"example.com", false},
	}

	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			assert.Equal(t, tt.want, isLoopback(tt.give))
		})
	}
}

func TestPprofMux(t *testing.T) {
	tests := []struct {
		give string
		want int
	}{
		{"/debug/pprof/", http.StatusOK},
		{"/debug/pprof/cmdline", http.StatusOK},
		{"/debug/pprof/heap?debug=1", http.StatusOK},
		{"/", http.StatusNotFound},
	}

	mux := pprofMux()

	for _, tt := range tests {
		t.Run(tt.give, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tt.give, nil)

			mux.ServeHTTP(rec, req)

			assert.Equal(t, tt.want, rec.Code)
		})
	}
}
