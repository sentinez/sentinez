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

package contents

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/pkg/network/httpx"
	"github.com/stretchr/testify/assert"
)

var _now = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

// _keepForTests the cases of TestKeepFor: a request header, the response
// headers, and how long the response is kept.
var _keepForTests = []struct {
	name        string
	giveReq     map[string]string
	giveHeaders map[string]string
	want        time.Duration
}{
	{"no information", nil, nil, time.Hour},
	{"max-age", nil, h("Cache-Control", "max-age=10"), 10 * time.Second},
	{"s-maxage first", nil,
		h("Cache-Control", "max-age=10, s-maxage=20"), 20 * time.Second},
	{"capped", nil, h("Cache-Control", "max-age=86400"), time.Hour},
	{"huge max-age", nil,
		h("Cache-Control", "max-age=99999999999999999"), time.Hour},
	{"quoted max-age", nil, h("Cache-Control", `max-age="30"`),
		30 * time.Second},
	{"max-age 0", nil, h("Cache-Control", "max-age=0"), 0},
	{"bad max-age", nil, h("Cache-Control", "max-age=soon"), 0},
	{"no-store", nil, h("Cache-Control", "public, NO-STORE"), 0},
	{"no-cache", nil, h("Cache-Control", "no-cache"), 0},
	{"private", nil, h("Cache-Control", `private="X"`), 0},
	{"events", nil, h("Content-Type", "Text/Event-Stream; charset=utf-8"),
		0},
	{"set-cookie", nil, h("Set-Cookie", "a=1"), 0},
	{"expires", nil, h("Expires", "Wed, 09 Dec 2026 10:05:00 GMT"),
		5 * time.Minute},
	{"expires from date", nil, map[string]string{
		"Expires": "Wed, 09 Dec 2026 10:05:00 GMT",
		"Date":    "Wed, 09 Dec 2026 10:04:00 GMT",
	}, time.Minute},
	{"expires past", nil, h("Expires", "Wed, 09 Dec 2026 09:00:00 GMT"),
		0},
	{"bad expires", nil, h("Expires", "0"), 0},
	{"max-age over expires", nil, map[string]string{
		"Cache-Control": "max-age=10",
		"Expires":       "Wed, 09 Dec 2026 10:05:00 GMT",
	}, 10 * time.Second},
	{"vary encoding", nil, h("Vary", "accept-encoding"), time.Hour},
	{"vary language", nil, h("Vary", "Accept-Encoding, Accept-Language"),
		0},
	{"vary star", nil, h("Vary", "*"), 0},
	{"authorization", h("Authorization", "Bearer x"), nil, 0},
	{"cookie", h("Cookie", "sid=1"), nil, 0},
	{"authorization, public", h("Authorization", "Bearer x"),
		h("Cache-Control", "public, max-age=60"), time.Minute},
	{"authorization, s-maxage", h("Authorization", "Bearer x"),
		h("Cache-Control", "s-maxage=60"), time.Minute},
	{"cookie, must-revalidate", h("Cookie", "sid=1"),
		h("Cache-Control", "must-revalidate"), time.Hour},
}

func TestKeepFor(t *testing.T) {
	for _, tt := range _keepForTests {
		t.Run(tt.name, func(t *testing.T) {
			got := keepFor(request(tt.giveReq), headers(tt.giveHeaders), _now)

			assert.Equal(t, tt.want, got)
		})
	}
}

// h one header.
func h(k, v string) map[string]string { return map[string]string{k: v} }

// request a GET carrying hdr.
func request(hdr map[string]string) szhttp.Request {
	req := httptest.NewRequest(http.MethodGet, "https://example.com/", nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}

	return httpx.NewContext(req, httptest.NewRecorder(),
		szhttp.TrustedProxies{})
}

// headers the response headers of hdr.
func headers(hdr map[string]string) map[string][][]byte {
	out := make(map[string][][]byte, len(hdr))
	for k, v := range hdr {
		out[k] = [][]byte{[]byte(v)}
	}

	return out
}
