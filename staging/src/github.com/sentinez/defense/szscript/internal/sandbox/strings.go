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
	"fmt"
	"strings"

	lua "github.com/yuin/gopher-lua"
)

// _patternFuncs the functions of the string library taking a pattern, in
// place of the ones of gopher-lua (see matcher).
var _patternFuncs = map[string]lua.LGFunction{
	"find":   strFind,
	"match":  strMatch,
	"gmatch": strGmatch,
	"gfind":  strGmatch,
	"gsub":   strGsub,
}

// openPatterns replaces the functions of the string library of L taking a
// pattern: string.find and ("s"):find, which share its table.
func openPatterns(L *lua.LState) {
	lib, ok := L.GetGlobal(lua.StringLibName).(*lua.LTable)
	if ok {
		L.SetFuncs(lib, _patternFuncs)
	}
}

// scanner gives the matches of a pattern in a subject, one after the
// other.
type scanner struct {
	matcher
	// at where the next match is looked for, past the end once done.
	at       int
	anchored bool
	// start and end the last match.
	start, end int
}

// newScanner the matches of pat in src from init on, within the time
// limit of the call of L.
func newScanner(L *lua.LState, src, pat string, init int) *scanner {
	ctx := L.Context()
	if ctx == nil {
		ctx = context.Background()
	}

	pat, anchored := strings.CutPrefix(pat, "^")

	return &scanner{
		matcher: matcher{
			ctx: ctx, src: src, pat: pat, budget: _checkEvery,
		},
		at:       init,
		anchored: anchored,
	}
}

// next finds the next match, and reports whether there is one: an error
// of the pattern or the time limit raises an error of L.
func (s *scanner) next(L *lua.LState) bool {
	for s.at <= len(s.src) {
		start := s.at
		s.level = 0
		end := s.match(start, 0)

		if s.err != nil {
			L.RaiseError("%v", s.err)
		}

		s.at = max(start+1, end)
		if s.anchored {
			s.at = len(s.src) + 1
		}

		if end != _noMatch {
			s.start, s.end = start, end

			return true
		}
	}

	return false
}

// value the capture i of the last match, from 0 on; without any capture,
// the first is the whole match.
func (s *scanner) value(L *lua.LState, i int) lua.LValue {
	if i == 0 && s.level == 0 {
		return lua.LString(s.src[s.start:s.end])
	}

	if i >= s.level {
		L.RaiseError("%v", errCaptureRef)
	}

	c := s.caps[i]
	switch c.len {
	case _capPosition:
		return lua.LNumber(c.start + 1)
	case _capOpen:
		L.RaiseError("%v", errUnfinished)
	}

	return lua.LString(s.src[c.start : c.start+c.len])
}

// push pushes the captures of the last match, the whole match when the
// pattern has none, and returns how many.
func (s *scanner) push(L *lua.LState) int {
	n := max(s.level, 1)
	for i := range n {
		L.Push(s.value(L, i))
	}

	return n
}

// strFind string.find(s, pattern, init, plain)
func strFind(L *lua.LState) int {
	src, pat, init := subject(L)
	if lua.LVAsBool(L.Get(4)) || !strings.ContainsAny(pat, _specials) {
		i := strings.Index(src[init:], pat)
		if i < 0 {
			L.Push(lua.LNil)

			return 1
		}

		L.Push(lua.LNumber(init + i + 1))
		L.Push(lua.LNumber(init + i + len(pat)))

		return 2
	}

	s := newScanner(L, src, pat, init)
	if !s.next(L) {
		L.Push(lua.LNil)

		return 1
	}

	L.Push(lua.LNumber(s.start + 1))
	L.Push(lua.LNumber(s.end))

	if s.level == 0 {
		return 2
	}

	return 2 + s.push(L)
}

// strMatch string.match(s, pattern, init)
func strMatch(L *lua.LState) int {
	s := newScanner(L, L.CheckString(1), L.CheckString(2), initOf(L))
	if !s.next(L) {
		L.Push(lua.LNil)

		return 1
	}

	return s.push(L)
}

// strGmatch string.gmatch(s, pattern)
func strGmatch(L *lua.LState) int {
	s := newScanner(L, L.CheckString(1), L.CheckString(2), 0)

	L.Push(L.NewFunction(func(L *lua.LState) int {
		if !s.next(L) {
			return 0
		}

		return s.push(L)
	}))

	return 1
}

// strGsub string.gsub(s, pattern, repl, n)
func strGsub(L *lua.LState) int {
	src := L.CheckString(1)
	s := newScanner(L, src, L.CheckString(2), 0)
	L.CheckTypes(3, lua.LTString, lua.LTNumber, lua.LTTable,
		lua.LTFunction)
	repl, limit := L.Get(3), L.OptInt(4, -1)

	var b strings.Builder
	copied, n := 0, 0
	for ; n != limit && s.next(L); n++ {
		b.WriteString(src[copied:s.start])
		b.WriteString(s.replacement(L, repl))
		copied = s.end
	}

	b.WriteString(src[copied:])
	L.Push(lua.LString(b.String()))
	L.Push(lua.LNumber(n))

	return 2
}

// replacement what repl makes of the last match: a table and a function
// giving false or nil keep it.
func (s *scanner) replacement(L *lua.LState, repl lua.LValue) string {
	var v lua.LValue
	switch r := repl.(type) {
	case *lua.LTable:
		v = L.GetTable(r, s.value(L, 0))
	case *lua.LFunction:
		L.Push(r)
		L.Call(s.push(L), 1)
		v = L.Get(-1)
		L.Pop(1)
	default:
		return s.expand(L, lua.LVAsString(r))
	}

	if lua.LVIsFalse(v) {
		return s.src[s.start:s.end]
	}

	return lua.LVAsString(v)
}

// expand repl with its %0 to %9 replaced by the match and its captures.
func (s *scanner) expand(L *lua.LState, repl string) string {
	if !strings.Contains(repl, "%") {
		return repl
	}

	var b strings.Builder
	for i := 0; i < len(repl); i++ {
		if repl[i] != '%' || i+1 == len(repl) {
			b.WriteByte(repl[i])

			continue
		}

		i++
		switch c := repl[i]; {
		case c == '0':
			b.WriteString(s.src[s.start:s.end])
		case isDigit(c):
			b.WriteString(lua.LVAsString(s.value(L, int(c-'1'))))
		case c == '%':
			b.WriteByte(c)
		default:
			// as gopher-lua: no escape, the text itself
			fmt.Fprintf(&b, "%%%c", c)
		}
	}

	return b.String()
}

// subject the arguments s, pattern and init of a call.
func subject(L *lua.LState) (string, string, int) {
	return L.CheckString(1), L.CheckString(2), initOf(L)
}

// initOf the argument init of a call, 1 by default, as an offset in its
// subject: a negative one counts from the end.
func initOf(L *lua.LState) int {
	size, init := len(L.CheckString(1)), L.OptInt(3, 1)
	if init < 0 {
		init += size + 1
	}

	return min(max(init-1, 0), size)
}
