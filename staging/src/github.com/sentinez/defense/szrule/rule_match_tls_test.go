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

package szrule

import (
	"context"
	"crypto/tls"
	"testing"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/defense/internal/httpreq"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
)

// groupRequest a request on a TLS connection of the key exchange group,
// without TLS when it is 0.
type groupRequest struct {
	szhttp.Request
	group tls.CurveID
}

func (r groupRequest) TLSGroup() tls.CurveID { return r.group }

func newGroupRequest(group tls.CurveID) szhttp.Request {
	return groupRequest{
		Request: httpreq.NewRequestContext(context.Background(),
			&httppb.Request{Method: "GET", Path: []byte("/login")}),
		group: group,
	}
}

// TestTLSKeyExchangeConditions every operator of the two sources, for a
// hybrid client, a classical one and one without TLS.
//
//nolint:funlen
func TestTLSKeyExchangeConditions(t *testing.T) {
	tests := []struct {
		name          string
		give          *secpb.Condition
		wantHybrid    bool
		wantClassical bool
		wantPlain     bool
	}{
		{"pqc eq true", cond(_srcPqc, "", _eq, str("true")),
			true, false, false},
		{"pqc eq false", cond(_srcPqc, "", _eq, str("false")),
			false, true, true},
		{"pqc ne true", cond(_srcPqc, "", _opNe, str("true")),
			false, true, true},
		{"pqc ne false", cond(_srcPqc, "", _opNe, str("false")),
			true, false, false},
		{"pqc in", cond(_srcPqc, "", _opIn, strs("true", "false")),
			false, false, false},
		{"group eq", cond(_srcGroup, "", _eq, str("X25519MLKEM768")),
			true, false, false},
		{"group eq, other case", cond(_srcGroup, "", _eq, str("X25519")),
			false, false, false},
		{"group ne", cond(_srcGroup, "", _opNe, str("X25519MLKEM768")),
			false, true, false},
		{"group in", cond(_srcGroup, "", _opIn,
			strs("secp256r1", "x25519")), false, true, false},
		{"group not in", cond(_srcGroup, "", _notIn,
			strs("secp256r1", "x25519")), true, false, false},
		{"group prefix", cond(_srcGroup, "", _opPrefix, str("X25519")),
			false, false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := func(group tls.CurveID) bool {
				return visit(newGroupRequest(group), tt.give)
			}

			assert.Equal(t, tt.wantHybrid, got(tls.X25519MLKEM768))
			assert.Equal(t, tt.wantClassical, got(tls.X25519))
			assert.Equal(t, tt.wantPlain, got(0))
		})
	}
}

func BenchmarkTLSKeyExchangeConditions(b *testing.B) {
	benchmarks := []struct {
		name string
		give *secpb.Condition
	}{
		{"tls", cond(_srcTls, "", _eq, str("false"))},
		{"pqc", cond(_srcPqc, "", _eq, str("false"))},
		{"group", cond(_srcGroup, "", _opIn, strs("secp256r1", "x25519"))},
	}

	for _, bb := range benchmarks {
		b.Run(bb.name, func(b *testing.B) {
			ctx := newGroupRequest(tls.X25519MLKEM768)
			b.ReportAllocs()

			for b.Loop() {
				visit(ctx, bb.give)
			}
		})
	}
}
