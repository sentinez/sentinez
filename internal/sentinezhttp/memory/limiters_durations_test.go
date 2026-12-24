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

package memory

import (
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/secratelimits"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuildLimitersDurations a limiter that cannot run is refused when it
// is loaded, not by a panic on each request.
//
//nolint:funlen
func TestBuildLimitersDurations(t *testing.T) {
	tests := []struct {
		name        string
		giveWindow  string
		giveTimeout string
		wantErr     bool
	}{
		{name: "valid", giveWindow: "1m", giveTimeout: "1m"},
		{name: "no block", giveWindow: "1m", giveTimeout: "0s"},
		{
			name:        "window of 0",
			giveWindow:  "0s",
			giveTimeout: "1s",
			wantErr:     true,
		},
		{
			name:        "negative window",
			giveWindow:  "-1s",
			giveTimeout: "1s",
			wantErr:     true,
		},
		{
			name:        "negative timeout",
			giveWindow:  "1s",
			giveTimeout: "-1s",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &Memory{limiter: secratelimits.New()}
			l := newRateLimit("a", typepb.Status_STATUS_ACTIVE, 1)
			l.TimeWindow, l.Timeout = tt.giveWindow, tt.giveTimeout

			entries, err := m.buildLimiters("durations", &edgepb.Setting{
				Security: &edgepb.Security{Limiters: []*secpb.RateLimit{l}},
			})

			if tt.wantErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.Len(t, entries, 1)
			assert.True(t, entries[0].Limiter.Allow("1.1.1.1"))
			assert.False(t, entries[0].Limiter.Allow("1.1.1.1"))
		})
	}
}
