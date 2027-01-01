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

package dmzproxy

import (
	"crypto/tls"
	"net/http"
	"strings"
	"testing"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/pkg/option"
	"github.com/stretchr/testify/assert"
)

// The policies on classical clients, as an operator writes them.
const (
	_tagClassical = `function match(ctx)
  if not ctx:tls_pqc() then
    return {type = SZ_SET_TAG, params = {pqc = "no"}}
  end
end`
	_challengeClassical = `function match(ctx)
  if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then
    return SZ_CHALLENGE
  end
end`
	_countClassical = `function key(ctx)
  if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then
    return true
  end
end`
)

// classicalPolicies a setting proxied to the origin at url that tags the
// classical clients, challenges them on /login and counts them there, one
// request allowed. limiter is the id of that limiter: a process keeps the
// counters of one loaded again.
func classicalPolicies(url, limiter string) *edgepb.Setting {
	st := blockAdmin(url)
	st.Security = &edgepb.Security{
		Secrules: []*secpb.SecRule{{
			Id: "srule_tag", Status: typepb.Status_STATUS_ACTIVE,
			Script: _tagClassical,
		}, {
			Id: "srule_challenge", Status: typepb.Status_STATUS_ACTIVE,
			Script: _challengeClassical,
		}},
		Limiters: []*secpb.RateLimit{{
			Id: limiter, Status: typepb.Status_STATUS_ACTIVE,
			Script:     _countClassical,
			TimeWindow: "1h", MaxRequests: 1, Timeout: "1h",
		}},
	}

	return st
}

// matchedEvent the fields these tests read of a secrule event.
type matchedEvent struct {
	Path string            `json:"request_path"`
	Tags map[string]string `json:"tags"`
}

// TestEnginesClassicalPolicies the policies of an edge on the key exchange
// apply to the classical clients of every engine, not to the hybrid ones.
func TestEnginesClassicalPolicies(t *testing.T) {
	up := newOrigin(t)

	for _, engine := range tlsEngines() {
		for _, proto := range engine.protos {
			t.Run(engine.name+"/"+proto, func(t *testing.T) {
				lines := eventLines[matchedEvent]{"secrule: matched",
					make(chan matchedEvent, 8)}
				addr := serveEngine(t, engine.make(&settingpb.Config{}),
					classicalPolicies(up, "srlim_"+t.Name()),
					option.WithLogWriter(lines),
					option.WithLevel(szlog.LevelInfo))

				testClassicalPolicies(t, addr, proto, lines)
			})
		}
	}
}

func testClassicalPolicies(t *testing.T, addr, proto string,
	lines eventLines[matchedEvent]) {
	t.Helper()

	hybrid := groupTransport(t, proto, nil)
	classical := groupTransport(t, proto, []tls.CurveID{tls.X25519})
	get := func(rt http.RoundTripper, path string) int {
		return getPath(t, rt, addr, path).StatusCode
	}

	for range 3 {
		assert.Equal(t, http.StatusOK, get(hybrid, "/login"))
	}

	assert.Equal(t, http.StatusOK, get(classical, "/page"))
	assert.Equal(t, http.StatusForbidden, get(classical, "/login"),
		"challenged")
	assert.Equal(t, http.StatusTooManyRequests, get(classical, "/login"),
		"counted")

	// the hybrid client came first: none of its requests matched
	for _, path := range []string{"/page", "/login"} {
		got := lines.next(t)
		// hertz logs the whole URL
		assert.True(t, strings.HasSuffix(got.Path, path), got.Path)
		assert.Equal(t, map[string]string{"pqc": "no"}, got.Tags)
	}
}
