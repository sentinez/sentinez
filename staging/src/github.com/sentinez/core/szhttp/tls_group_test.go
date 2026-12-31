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

package szhttp

import (
	"crypto/tls"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestTLSGroup(t *testing.T) {
	tests := []struct {
		give     tls.CurveID
		wantName string
		wantPQ   bool
	}{
		{0, "", false},
		{tls.X25519MLKEM768, "X25519MLKEM768", true},
		{tls.SecP256r1MLKEM768, "SecP256r1MLKEM768", true},
		{tls.SecP384r1MLKEM1024, "SecP384r1MLKEM1024", true},
		{tls.MLKEM1024, "MLKEM1024", true},
		{tls.X25519, "x25519", false},
		{tls.CurveP256, "secp256r1", false},
		{tls.CurveP384, "secp384r1", false},
		{tls.CurveP521, "secp521r1", false},
		{0x0a0a, "CurveID(2570)", false},
	}

	for _, tt := range tests {
		t.Run(tt.wantName, func(t *testing.T) {
			assert.Equal(t, tt.wantName, TLSGroupName(tt.give))
			assert.Equal(t, tt.wantPQ, IsPostQuantum(tt.give))
		})
	}
}

func TestTLSHybrids(t *testing.T) {
	for _, group := range TLSHybrids() {
		assert.True(t, IsPostQuantum(group), TLSGroupName(group))
	}
}
