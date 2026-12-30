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

	"github.com/sentinez/common/szcolor"
	"github.com/sentinez/core"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
)

// _height the lines of the logo: as many as INFO prints beside it for one
// message.
const _height = 5

// _eighths the parts of a line that a block character can fill.
const _eighths = 8

// _width the columns of the logo: a bar is a column wide and a gap half of
// one, with half a column before the first bar and after the last.
const _width = 11

// bar a bar of the logo: how far its top is below the top of the logo, and
// its foot above the bottom, in eighths of a line.
type bar struct {
	top  int
	foot int
}

// _bars the logo of Sentinez, _logo/sz.png at the root of the repo, exact:
// the top of the inner bars is 20% then 30% of the height down, their foot
// 5% then 10% up, of the 40 eighths of its lines. The odd bars fill a
// column, cut at any eighth; the even ones lie across two, cut at half a
// line only.
var _bars = []bar{{}, {8, 2}, {12, 4}, {}, {12, 4}, {8, 2}, {}}

// _blocks the block that fills the n lower eighths of a cell, by n.
var _blocks = []rune(" ▁▂▃▄▅▆▇█")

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
// short for go below, in the same column. The logo takes the color of the
// text, or its blue if FORCE_COLOR is set (force-color.org).
func figure(header, footer string, more ...string) string {
	side := append([]string{header, footer}, more...)
	first := max((_height-len(side))/2, 0)
	colored := os.Getenv("FORCE_COLOR") != ""

	var v strings.Builder
	for l := range max(_height, first+len(side)) {
		line := strings.Repeat(" ", _width)
		if l < _height {
			line = logoLine(l, colored)
		}

		text := ""
		if j := l - first; j >= 0 && j < len(side) {
			text = side[j]
		}

		fmt.Fprintf(&v, "%s   %s\n", line, text)
	}

	return "\n" + v.String() + "\n"
}

// logoLine the line l of the logo, from the top.
func logoLine(l int, colored bool) string {
	var v strings.Builder
	for i, b := range _bars {
		if i%2 == 0 {
			v.WriteString(b.across(l))
		} else {
			v.WriteString(b.cell(l))
		}
	}

	if colored {
		return _color + v.String() + "\x1b[0m"
	}
	return v.String()
}

// across the line l of a bar lying across two cells: the right half of the
// first and the left half of the second.
func (b bar) across(l int) string {
	bottom := _height*_eighths - b.foot
	start, middle, end := l*_eighths, l*_eighths+_eighths/2, (l+1)*_eighths
	upper := start >= b.top && middle <= bottom
	lower := middle >= b.top && end <= bottom

	switch {
	case upper && lower:
		return "▐▌"
	case upper:
		return "▝▘"
	case lower:
		return "▗▖"
	default:
		return "  "
	}
}

// cell the line l of a bar filling a cell. Blocks fill a cell from its
// bottom only, so a foot is the block of the space under it in reverse
// video.
func (b bar) cell(l int) string {
	above := max(b.top-l*_eighths, 0)
	below := max(b.foot-(_height-1-l)*_eighths, 0)

	switch {
	case above >= _eighths || below >= _eighths:
		return " "
	case below > 0:
		return "\x1b[7m" + string(_blocks[below]) + "\x1b[27m"
	default:
		return string(_blocks[_eighths-above])
	}
}
