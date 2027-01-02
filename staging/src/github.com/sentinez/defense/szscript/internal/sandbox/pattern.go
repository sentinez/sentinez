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

package sandbox

import (
	"context"
	"errors"
	"strings"
)

const (
	// _maxDepth the deepest a match recurses: once by item of the pattern
	// that has a choice (a repetition, a capture), never by character of
	// the subject.
	_maxDepth = 200
	// _maxCaptures the most captures of a pattern.
	_maxCaptures = 32
	// _checkEvery the characters compared between two looks at the
	// context.
	_checkEvery = 1 << 14

	_noMatch = -1

	// The length of a capture not closed yet, and of a position one.
	_capOpen     = -1
	_capPosition = -2

	// _specials the characters a pattern without is a plain text.
	_specials = "^$*+?.([%-"
)

var (
	errTooComplex = errors.New("pattern too complex")
	errCaptures   = errors.New("too many captures")
	errCapture    = errors.New("invalid pattern capture")
	errCaptureRef = errors.New("invalid capture index")
	errUnfinished = errors.New("unfinished capture")
	errEscape     = errors.New("malformed pattern (ends with '%')")
	errSet        = errors.New("malformed pattern (missing ']')")
	errBalance    = errors.New("malformed pattern (missing arguments " +
		"to '%b')")
	errFrontier = errors.New("malformed pattern (missing '[' after '%f')")
)

// matcher matches a Lua pattern as the reference implementation does
// (lstrlib.c of Lua 5.1, its undocumented %f included).
// The one of gopher-lua recurses on the Go stack
// for each character of the subject, whose overflow ends the process, and
// never looks at the context: a match takes any time.
type matcher struct {
	ctx      context.Context
	src, pat string

	// budget the characters left before the next look at ctx.
	budget int
	depth  int
	// err ends the match: the pattern is malformed, or ctx is done.
	err error

	level int
	caps  [_maxCaptures]capture
}

// capture the start of a capture in the subject, and its length, _capOpen
// or _capPosition.
type capture struct{ start, len int }

// spend counts n characters compared, and reports whether the match goes
// on: ctx is not done.
func (m *matcher) spend(n int) bool {
	m.budget -= n
	if m.budget <= 0 && m.err == nil {
		m.budget = _checkEvery
		m.err = m.ctx.Err()
	}

	return m.err == nil
}

func (m *matcher) fail(err error) int {
	m.err = err

	return _noMatch
}

// match the end of the match at s of the pattern from p on, _noMatch when
// there is none or on an error (err).
func (m *matcher) match(s, p int) int {
	if m.depth >= _maxDepth {
		return m.fail(errTooComplex)
	}

	m.depth++
	end := m.items(s, p)
	m.depth--

	return end
}

// items matches the items of the pattern from p on, in a loop until one
// has a choice.
func (m *matcher) items(s, p int) int {
	for p < len(m.pat) {
		if !m.spend(1) {
			return _noMatch
		}

		switch rest := m.pat[p:]; {
		case strings.HasPrefix(rest, "()"):
			return m.openCapture(s, p+2, _capPosition)
		case rest[0] == '(':
			return m.openCapture(s, p+1, _capOpen)
		case rest[0] == ')':
			return m.closeCapture(s, p+1)
		case rest == "$" && s == len(m.src):
			return s
		case rest == "$":
			return _noMatch
		case strings.HasPrefix(rest, "%b"):
			s, p = m.balance(s, p+2), p+4
		case strings.HasPrefix(rest, "%f"):
			s, p = m.frontier(s, p+2)
		case len(rest) > 1 && rest[0] == '%' && isDigit(rest[1]):
			s, p = m.captured(s, rest[1]), p+2
		default:
			var done bool
			if s, p, done = m.char(s, p); done {
				return s
			}
		}

		if s == _noMatch {
			return _noMatch
		}
	}

	return s
}

// char matches the item at p, a character class and its repetition: done
// when the rest of the pattern was matched too, else s and p go on.
func (m *matcher) char(s, p int) (int, int, bool) {
	end := m.classEnd(p)
	if end == _noMatch {
		return _noMatch, p, true
	}

	var repeat byte
	if end < len(m.pat) {
		repeat = m.pat[end]
	}

	switch repeat {
	case '*':
		return m.longest(s, p, end), p, true
	case '-':
		return m.shortest(s, p, end), p, true
	case '+':
		if !m.single(s, p, end) {
			return _noMatch, p, true
		}

		return m.longest(s+1, p, end), p, true
	case '?':
		e := m.once(s, p, end)
		if e != _noMatch || m.err != nil {
			return e, p, true
		}

		return s, end + 1, false
	}

	if !m.single(s, p, end) {
		return _noMatch, p, true
	}

	return s + 1, end, false
}

// once matches the class at p, ending at end, then the rest of the pattern.
func (m *matcher) once(s, p, end int) int {
	if !m.single(s, p, end) {
		return _noMatch
	}

	return m.match(s+1, end+1)
}

// longest matches the class at p, ending at end, as many times as it can,
// then the rest of the pattern.
func (m *matcher) longest(s, p, end int) int {
	n := 0
	for m.single(s+n, p, end) {
		n++
	}

	if !m.spend(n) {
		return _noMatch
	}

	for ; n >= 0; n-- {
		e := m.match(s+n, end+1)
		if e != _noMatch || m.err != nil {
			return e
		}
	}

	return _noMatch
}

// shortest matches the class at p, ending at end, as few times as it can,
// then the rest of the pattern.
func (m *matcher) shortest(s, p, end int) int {
	for {
		e := m.match(s, end+1)
		if e != _noMatch || m.err != nil {
			return e
		}

		if !m.single(s, p, end) {
			return _noMatch
		}

		s++
	}
}

func (m *matcher) openCapture(s, p, length int) int {
	if m.level >= _maxCaptures {
		return m.fail(errCaptures)
	}

	m.caps[m.level] = capture{start: s, len: length}
	m.level++

	end := m.match(s, p)
	if end == _noMatch {
		m.level--
	}

	return end
}

// closeCapture closes the last capture open.
func (m *matcher) closeCapture(s, p int) int {
	i := m.level - 1
	for i >= 0 && m.caps[i].len != _capOpen {
		i--
	}

	if i < 0 {
		return m.fail(errCapture)
	}

	m.caps[i].len = s - m.caps[i].start

	end := m.match(s, p)
	if end == _noMatch {
		m.caps[i].len = _capOpen
	}

	return end
}

// captured matches the text of the capture digit, as %1.
func (m *matcher) captured(s int, digit byte) int {
	i := int(digit) - '1'
	if i < 0 || i >= m.level || m.caps[i].len == _capOpen {
		return m.fail(errCaptureRef)
	}

	c := m.caps[i]
	if c.len == _capPosition || !m.spend(c.len) ||
		!strings.HasPrefix(m.src[s:], m.src[c.start:c.start+c.len]) {
		return _noMatch
	}

	return s + c.len
}

// balance matches %bxy, its x and y at p: from an x to the y that
// balances it.
func (m *matcher) balance(s, p int) int {
	if p+1 >= len(m.pat) {
		return m.fail(errBalance)
	}

	if s >= len(m.src) || m.src[s] != m.pat[p] {
		return _noMatch
	}

	open := 1
	for i := s + 1; i < len(m.src); i++ {
		switch m.src[i] {
		case m.pat[p+1]:
			open--
		case m.pat[p]:
			open++
		}

		if open == 0 {
			m.spend(i - s)

			return i + 1
		}
	}

	m.spend(len(m.src) - s)

	return _noMatch
}

// frontier matches %f[set], its set at p: no character, where one of the
// set follows one that is not, both ends of the subject being a \0. It
// returns s and the end of the set.
func (m *matcher) frontier(s, p int) (int, int) {
	if p >= len(m.pat) || m.pat[p] != '[' {
		return m.fail(errFrontier), p
	}

	end := m.setEnd(p + 1)
	if end == _noMatch {
		return _noMatch, p
	}

	var prev, next byte
	if s > 0 {
		prev = m.src[s-1]
	}

	if s < len(m.src) {
		next = m.src[s]
	}

	set := m.pat[p+1 : end-1]
	if inSet(prev, set) || !inSet(next, set) {
		return _noMatch, p
	}

	return s, end
}

// classEnd the end of the character class at p.
func (m *matcher) classEnd(p int) int {
	switch m.pat[p] {
	case '%':
		if p+1 == len(m.pat) {
			return m.fail(errEscape)
		}

		return p + 2
	case '[':
		return m.setEnd(p + 1)
	default:
		return p + 1
	}
}

// setEnd the end of the set whose content starts at p: its first
// character is never the closing bracket.
func (m *matcher) setEnd(p int) int {
	if p < len(m.pat) && m.pat[p] == '^' {
		p++
	}

	for first := true; p < len(m.pat); first = false {
		switch c := m.pat[p]; {
		case c == ']' && !first:
			return p + 1
		case c == '%':
			p += 2
		default:
			p++
		}
	}

	return m.fail(errSet)
}

// single whether the character at s is of the class at p, ending at end.
func (m *matcher) single(s, p, end int) bool {
	if s >= len(m.src) {
		return false
	}

	c := m.src[s]
	switch m.pat[p] {
	case '.':
		return true
	case '%':
		return inClass(c, m.pat[p+1])
	case '[':
		return inSet(c, m.pat[p+1:end-1])
	default:
		return m.pat[p] == c
	}
}

// inSet whether c is in the set of this content, as "^%a_-".
func inSet(c byte, set string) bool {
	set, negated := strings.CutPrefix(set, "^")

	for i := 0; i < len(set); i++ {
		found := false
		switch {
		case set[i] == '%':
			i++
			found = inClass(c, set[i])
		case i+2 < len(set) && set[i+1] == '-':
			found = set[i] <= c && c <= set[i+2]
			i += 2
		default:
			found = set[i] == c
		}

		if found {
			return !negated
		}
	}

	return negated
}

// inClass whether c is of the class %class: an upper case letter is the
// complement of the lower case one, another character itself.
func inClass(c, class byte) bool {
	var in bool

	switch class | 0x20 {
	case 'a':
		in = isLower(c | 0x20)
	case 'c':
		in = c < 0x20 || c == 0x7f
	case 'd':
		in = isDigit(c)
	case 'l':
		in = isLower(c)
	case 'p':
		in = c > 0x20 && c < 0x7f && !isDigit(c) && !isLower(c|0x20)
	case 's':
		in = c == ' ' || c >= '\t' && c <= '\r'
	case 'u':
		in = c >= 'A' && c <= 'Z'
	case 'w':
		in = isDigit(c) || isLower(c|0x20)
	case 'x':
		in = isDigit(c) || c|0x20 >= 'a' && c|0x20 <= 'f'
	case 'z':
		in = c == 0
	default:
		return c == class
	}

	return in == isLower(class)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func isLower(c byte) bool { return c >= 'a' && c <= 'z' }
