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

package szhttp

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNextLoop(t *testing.T) {
	seen := func(n int) []string {
		return slices.Repeat([]string{LoopId}, n)
	}
	tests := []struct {
		name   string
		give   []string
		want   string
		wantOK bool
	}{
		{"first", nil, "sentinez", true},
		{"other proxies", []string{"cdn.example; v=1", "b"},
			"cdn.example; v=1, b, sentinez", true},
		{"prefix of another id", slices.Repeat([]string{"sentinez-x"},
			MaxLoops), "sentinez-x, sentinez-x, sentinez-x, sentinez-x, " +
			"sentinez-x, sentinez", true},
		{"behind an edge", seen(1), "sentinez, sentinez", true},
		{"loop, lines", seen(MaxLoops), "", false},
		{"loop, one line", []string{
			"a, SENTINEZ ;x=1, sentinez,sentinez, sentinez, sentinez"},
			"", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := NextLoop(tt.give)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.wantOK, ok)
		})
	}
}

// TestConnectionWithoutKeepsCDNLoop the client never removes the mark of
// the edge, whatever the edge set.
func TestConnectionWithoutKeepsCDNLoop(t *testing.T) {
	got, ok := ConnectionWithout([]string{"keep-alive, cdn-loop"}, nil)

	assert.True(t, ok)
	assert.Equal(t, "keep-alive", got)
}
