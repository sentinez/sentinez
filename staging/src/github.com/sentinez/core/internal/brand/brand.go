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

// Package brand draws the brand of Sentinez on the console: its logo,
// _logo/sz.png, the service and the startup lines beside it.
package brand

import (
	"fmt"
	"os"
	"strings"

	"github.com/sentinez/core"
	"github.com/sentinez/pkg/szcolor"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// _logo the logo of Sentinez, _logo/sz.png at the root of the repo,
// exact: a pixel 40x40 of the image (the gcd of its edges), X filled. A
// cell of the terminal, twice as high as wide, draws 2x4 of it: a quarter
// block for each 1x2, so that the logo stays square at 5 lines.
var _logo = []string{
	"XX.......XX.......XX",
	"XX.......XX.......XX",
	"XX.......XX.......XX",
	"XX.......XX.......XX",
	"XX.XX....XX....XX.XX",
	"XX.XX....XX....XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX.XX.XX.XX.XX.XX",
	"XX.XX....XX....XX.XX",
	"XX.......XX.......XX",
}

// _quadrants the quarter block of each 2x2 bits, indexed by top left, top
// right, bottom left and bottom right, high to low.
var _quadrants = []rune(" ▗▖▄▝▐▞▟▘▚▌▙▀▜▛█")

// _color the blue of sz.png, #0504AA, as a 24-bit ANSI color.
const _color = "\x1b[38;2;5;4;170m"

// INFO prints the logo, the service, its key, the version and msgs beside
// it, each msg after a green >.
func INFO(serviceName string, key string, msgs ...string) {
	gts := szcolor.Green.Add(">") + " "
	lines := []string{"------------", gts + "SENTINEZ " + core.Version}
	for _, msg := range msgs {
		lines = append(lines, gts+msg)
	}

	fmt.Print(figure(serviceName, key, lines...))
}

// Banner returns the ASCII banner of the service described by meta.
func Banner(meta *typepb.XMeta) string {
	service := strings.Replace(meta.GetServiceName(), "_", " // ", 1)
	return figure(service, meta.GetServiceKey())
}

// figure draws the logo of the project, beside it header, a rule,
// footer then more, in the middle of its height; the lines the logo is too
// short for go below, in the same column. The logo is in color unless
// NO_COLOR is set (no-color.org).
func figure(header, footer string, more ...string) string {
	side := append([]string{header, footer}, more...)
	height := len(_logo) / 4
	first := max((height-len(side))/2, 0)
	colored := os.Getenv("NO_COLOR") == ""

	var v strings.Builder
	for l := range max(height, first+len(side)) {
		line := strings.Repeat(" ", len(_logo[0])/2)
		if l < height {
			line = quadrants(_logo[4*l : 4*l+4])
			if colored {
				line = _color + line + "\x1b[0m"
			}
		}

		text := ""
		if j := l - first; j >= 0 && j < len(side) {
			text = side[j]
		}

		fmt.Fprintf(&v, "%s   %s\n", line, text)
	}

	return "\n" + v.String() + "\n"
}

// quadrants the line of four rows of _logo: a quarter block for each
// 2x4 of them, a quarter filled if either pixel of its 1x2 is.
func quadrants(rows []string) string {
	filled := func(r, c int) int {
		if rows[r][c] == 'X' || rows[r+1][c] == 'X' {
			return 1
		}
		return 0
	}

	var b strings.Builder
	for c := 0; c+1 < len(rows[0]); c += 2 {
		b.WriteRune(_quadrants[filled(0, c)<<3|filled(0, c+1)<<2|
			filled(2, c)<<1|filled(2, c+1)])
	}

	return b.String()
}
