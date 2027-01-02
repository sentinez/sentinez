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

package szconfig

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseInt(t *testing.T) {
	tests := []struct {
		name    string
		give    string
		want    int
		wantErr bool
	}{
		{name: "unset", want: 7},
		{name: "least", give: "1", want: 1},
		{name: "most", give: "9", want: 9},
		{name: "zero", give: "0", wantErr: true},
		{name: "past the most", give: "10", wantErr: true},
		{name: "not a number", give: "3MiB", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseInt("SZ_N", tt.give, 7, 9)

			assert.Equal(t, tt.want, got)
			if tt.wantErr {
				assert.EqualError(t, err, `SZ_N: "`+tt.give+
					`": want 1 to 9`)
				return
			}
			assert.NoError(t, err)
		})
	}
}
