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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestConnectionWithout(t *testing.T) {
	set := map[string]string{
		"X-Edge-Secret": "s", "x-real-ip": "192.0.2.1", "Upgrade": "websocket",
	}
	tests := []struct {
		name   string
		give   []string
		want   string
		wantOK bool
	}{
		{"none", nil, "", false},
		{"of the client", []string{"keep-alive, X-Mine"},
			"keep-alive, X-Mine", false},
		{"of the edge", []string{"X-Edge-Secret"}, "", true},
		{"any case and line", []string{"x-edge-secret,X-Mine", "X-Real-IP"},
			"X-Mine", true},
		{"hop by hop", []string{"Upgrade, X-Edge-Secret"}, "Upgrade", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := ConnectionWithout(tt.give, set)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}
