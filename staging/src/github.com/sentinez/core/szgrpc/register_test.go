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

package szgrpc

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// registration what a service registers in consul.
type registration struct {
	Address string
	Port    int
}

// fakeConsul hands the registrations it gets to the channel it returns.
func fakeConsul(t *testing.T) (string, <-chan registration) {
	t.Helper()

	got := make(chan registration, 1)
	srv := httptest.NewServer(http.HandlerFunc(
		func(_ http.ResponseWriter, r *http.Request) {
			var reg registration
			if r.URL.Path == "/v1/agent/service/register" &&
				json.NewDecoder(r.Body).Decode(&reg) == nil {
				got <- reg
			}
		}))
	t.Cleanup(srv.Close)

	return srv.URL, got
}

func TestServe_Advertise(t *testing.T) {
	url, got := fakeConsul(t)
	conf := &settingpb.Config{Env: map[string]string{
		settingpb.Sz_SZ_CONSUL_URI.String(): url,
	}}

	s, done := New(), make(chan error, 1)
	go func() {
		done <- s.Serve(conf, WithAddress("127.0.0.1:0"),
			WithDiscorvery(true), WithAdvertise("edge.01:8443"))
	}()

	select {
	case reg := <-got:
		assert.Equal(t, registration{Address: "edge.01", Port: 8443}, reg)
	case <-time.After(10 * time.Second):
		t.Error("not registered")
	}

	require.NoError(t, s.Shutdown(t.Context()))
	require.NoError(t, <-done)
}
