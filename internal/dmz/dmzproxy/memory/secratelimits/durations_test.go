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

package secratelimits

import (
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBuildDurations a limiter that cannot run is refused when it
// is loaded, not by a panic on each request.
//
//nolint:funlen
func TestBuildDurations(t *testing.T) {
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
			l := newRateLimit("a", _active, 1)
			l.TimeWindow, l.Timeout = tt.giveWindow, tt.giveTimeout

			entries, err := Build(nil, []*secpb.RateLimit{l}, ignore)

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
