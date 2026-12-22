// Copyright 2025 Duc-Hung Ho.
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

package brand

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFigure(t *testing.T) {
	t.Setenv("FORCE_COLOR", "")

	want := strings.Join([]string{
		"",
		"▐▌   █   ▐▌   ",
		"▐▌█▗▖█▗▖█▐▌   header",
		"▐▌█▐▌█▐▌█▐▌   footer",
		"▐▌█▐▌█▐▌█▐▌   ",
		"▐▌\x1b[7m▂\x1b[27m▝▘█▝▘\x1b[7m▂\x1b[27m▐▌   ",
		"", "",
	}, "\n")
	assert.Equal(t, want, figure("header", "footer"))
}

func TestFigureForceColor(t *testing.T) {
	t.Setenv("FORCE_COLOR", "1")

	got := figure("header", "footer")
	assert.Equal(t, _height, strings.Count(got, _color))
}

func TestBarCell(t *testing.T) {
	tests := []struct {
		name     string
		giveBar  bar
		giveLine int
		want     string
	}{
		{"above the top", bar{8, 2}, 0, " "},
		{"top", bar{12, 2}, 1, "▄"},
		{"middle", bar{8, 2}, 3, "█"},
		{"foot in reverse video", bar{8, 2}, 4, "\x1b[7m▂\x1b[27m"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.giveBar.cell(tt.giveLine)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestBarAcross(t *testing.T) {
	want := []string{"  ", "▗▖", "▐▌", "▐▌", "▝▘"}
	for l, w := range want {
		assert.Equal(t, w, bar{12, 4}.across(l), "line %d", l)
	}
}
