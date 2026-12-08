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

package render

import (
	"bytes"
	"context"
	"fmt"

	"github.com/a-h/templ"
)

// Page is a page rendered once, with markers for its values, and cut at
// them: Append writes the page of a request without rendering it again,
// its values escaped as templ does in text and in attributes.
type Page struct {
	// parts the page between the markers: one more than holes
	parts [][]byte
	// holes the index of the value between parts[i] and parts[i+1]
	holes []int
	// size the length of the parts together
	size int
}

// Compile renders c, rendered with markers as its values, and cuts it at
// them: the value i of Append replaces each markers[i]. A marker must
// come out of the rendering as is, at least once, and in no other text
// of the page.
func Compile(c templ.Component, markers ...string) (*Page, error) {
	var buf bytes.Buffer
	if err := c.Render(context.Background(), &buf); err != nil {
		return nil, fmt.Errorf("render: %w", err)
	}

	page := &Page{size: buf.Len() - markersLen(buf.Bytes(), markers)}
	for rest := buf.Bytes(); ; {
		at, hole := nextMarker(rest, markers)
		if hole < 0 {
			page.parts = append(page.parts, rest)
			break
		}

		page.parts = append(page.parts, rest[:at])
		page.holes = append(page.holes, hole)
		rest = rest[at+len(markers[hole]):]
	}

	if err := page.checkHoles(len(markers)); err != nil {
		return nil, err
	}

	return page, nil
}

// MustCompile is Compile, panicking on an error: for the pages known at
// init.
func MustCompile(c templ.Component, markers ...string) *Page {
	page, err := Compile(c, markers...)
	if err != nil {
		panic(fmt.Sprintf("render: compile page: %v", err))
	}

	return page
}

// Append appends the page to dst, values HTML-escaped in its holes, and
// returns the extended buffer.
func (p *Page) Append(dst []byte, values ...string) []byte {
	if n := p.size + valuesLen(p.holes, values); cap(dst)-len(dst) < n {
		dst = append(make([]byte, 0, len(dst)+n+n/8), dst...)
	}

	dst = append(dst, p.parts[0]...)
	for i, hole := range p.holes {
		dst = appendEscaped(dst, values[hole])
		dst = append(dst, p.parts[i+1]...)
	}

	return dst
}

// checkHoles reports a marker missing from the page.
func (p *Page) checkHoles(markers int) error {
	seen := make([]bool, markers)
	for _, hole := range p.holes {
		seen[hole] = true
	}

	for i, ok := range seen {
		if !ok {
			return fmt.Errorf("marker %d not in the page", i)
		}
	}

	return nil
}

// nextMarker returns where the first marker of page is, and its index:
// -1 when there is none.
func nextMarker(page []byte, markers []string) (at, hole int) {
	at, hole = len(page), -1
	for i, marker := range markers {
		j := bytes.Index(page[:at], []byte(marker))
		if j >= 0 && j < at {
			at, hole = j, i
		}
	}

	return at, hole
}

// markersLen is the length of the markers in page.
func markersLen(page []byte, markers []string) int {
	n := 0
	for _, marker := range markers {
		n += bytes.Count(page, []byte(marker)) * len(marker)
	}

	return n
}

// valuesLen is the length of the values in the holes, unescaped.
func valuesLen(holes []int, values []string) int {
	n := 0
	for _, hole := range holes {
		n += len(values[hole])
	}

	return n
}

// appendEscaped appends s to dst escaped as html.EscapeString (which
// templ.EscapeString is), without allocating.
func appendEscaped(dst []byte, s string) []byte {
	last := 0
	for i := 0; i < len(s); i++ {
		var esc string
		switch s[i] {
		case '<':
			esc = "&lt;"
		case '>':
			esc = "&gt;"
		case '&':
			esc = "&amp;"
		case '\'':
			esc = "&#39;"
		case '"':
			esc = "&#34;"
		default:
			continue
		}

		dst = append(dst, s[last:i]...)
		dst = append(dst, esc...)
		last = i + 1
	}

	return append(dst, s[last:]...)
}
