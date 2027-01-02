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
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	lua "github.com/yuin/gopher-lua"
)

// eval the results of the Lua expression give in L, each as tostring
// prints it, with s set to subject.
func eval(L *lua.LState, subject, give string) (string, error) {
	L.SetGlobal("s", lua.LString(subject))

	err := L.DoString(`
		local out = {}
		for _, v in ipairs({` + give + `}) do
			out[#out + 1] = type(v) .. ":" .. tostring(v)
		end
		result = table.concat(out, "|")`)
	if err != nil {
		return "", err
	}

	return L.GetGlobal("result").String(), nil
}

// _all a Lua function collecting the matches of a gmatch.
const _all = `(function(p)
	local out = {}
	for a, b in s:gmatch(p) do
		out[#out + 1] = tostring(a) .. "," .. tostring(b)
	end
	return table.concat(out, ";")
end)`

// TestPatternsAsGopherLua the pattern functions give the results of the
// ones they replace.
//
//nolint:funlen
func TestPatternsAsGopherLua(t *testing.T) {
	subjects := []string{
		"", "a", "hello world", "key = value; k2=v2", "/api/v1/users/42",
		"  padded  ", "f(a(b)c)d)", "THE (quick) fox", "a.b-c_d%e",
		"\"it's\" 'x\"y'", "x\x00y\x7f\xff", "aaaa", "[x]^$",
	}
	calls := []string{
		`s:find("o")`, `s:find("o", 6)`, `s:find("l", -5)`,
		`s:find(".", 1, true)`, `s:find("%.")`,
		`s:find("^%s*(%S+)")`, `s:find("()o()")`, `s:find("%d+$")`,
		`s:find("%b()")`, `s:find("[%a_][%w_]*")`, `s:find("[^%w%s]")`,
		`s:find("[a-c]+")`, `s:find("[]]")`, `s:find("[^]x]")`,
		`s:find("[a-]")`, `s:find("[%-%.]")`, `s:find("a*")`,
		`s:find("a-b")`, `s:find("a?a?a?aaa")`, `s:find("%z")`,
		`s:find("%c")`, `s:find("%x%x")`, `s:find("%p")`, `s:find("%u%l*")`,
		`s:find("$")`, `s:find("^")`, `s:find("x$y")`,
		`s:match("(%w+)%s*=%s*(%w+)")`, `s:match("^/api/(v%d)/(.-)/")`,
		`s:match("(['\"])(.-)%1")`, `s:match("((a)(b))")`,
		`s:match("%w+", 3)`, `s:match(".-")`, `s:match(".*")`,
		`s:gsub("%w+", "<%0>")`, `s:gsub("(%w+)", "%1%1")`,
		`s:gsub("%s", "")`, `s:gsub("a", "b", 2)`, `s:gsub("", "-")`,
		`s:gsub("%w*", "x")`, `s:gsub("%w", {a = "1", b = false})`,
		`s:gsub("%w+", function(w) if #w > 2 then return w:upper() end end)`,
		`s:gsub("(%a)(%w*)", function(a, b) return b .. a end)`,
		`s:gsub("o", "100%%")`, `s:gsub("^%s+", "")`,
		_all + `("%w+")`, _all + `("(%w+)=(%w+)")`, _all + `("()")`,
		_all + `("%a*")`, _all + `("^%w")`,
	}

	want, got := lua.NewState(), NewState()
	defer want.Close()
	defer got.Close()

	for _, call := range calls {
		for _, subject := range subjects {
			w, err := eval(want, subject, call)
			require.NoError(t, err, "%s of %q", call, subject)

			g, err := eval(got, subject, call)
			require.NoError(t, err, "%s of %q", call, subject)
			assert.Equal(t, w, g, "%s of %q", call, subject)
		}
	}
}

func TestPatternErrors(t *testing.T) {
	tests := []struct {
		name    string
		give    string
		wantErr string
	}{
		{"escape at the end", `s:find("a%")`, "ends with '%'"},
		{"open set", `s:find("[a")`, "missing ']'"},
		{"open set, escape at the end", `s:find("[%")`, "missing ']'"},
		{"open capture", `s:find("(a")`, "unfinished capture"},
		{"close alone", `s:find("a?)")`, "invalid pattern capture"},
		{"no such capture", `s:find("a%1")`, "invalid capture index"},
		{"no such replacement", `s:gsub("a", "%2")`,
			"invalid capture index"},
		{"balance", `s:find("%b(")`, "'%b'"},
		{"frontier alone", `s:find("%f")`, "missing '[' after '%f'"},
		{"frontier of a class", `s:find("%f%w")`, "missing '[' after '%f'"},
		{"frontier, open set", `s:find("%f[%w")`, "missing ']'"},
		{"captures", `s:find(("()"):rep(33))`, "too many captures"},
		{"deep", `s:find(("a?"):rep(300) .. "b")`, "too complex"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			L := NewState()
			defer L.Close()

			_, err := eval(L, strings.Repeat("a", 400), tt.give)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

// TestPatternFrontier %f[set], which gopher-lua reads as the letter f, is
// where a character of the set follows one that is not. Both ends of the
// subject are a \0, as in Lua 5.1.
func TestPatternFrontier(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{"word", `s:find("%f[%w]union%f[%W]")`, "number:6|number:10"},
		{"class", `s:match("%f[%a]%a+")`, "string:id"},
		{"from a position", `s:match("%f[%a]%a+", 7)`, "string:select"},
		{"within a word", `s:find("%f[%w]nion") == nil`, "boolean:true"},
		{"end", `s:find("%f[%z]")`, "number:18|number:17"},
		{"start", `s:find("%f[^%z]")`, "number:1|number:0"},
		{"captured", `s:match("%f[%d](%d)%f[%D]")`, "string:1"},
		{"gsub", `s:gsub("%f[%w]%w+", "x")`, "string:x=x x x|number:4"},
		{"gmatch", _all + `("%f[%a]%a+")`,
			"string:id,nil;union,nil;select,nil"},
		{"f in a set", `s:find("[%f]") == nil`, "boolean:true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			L := NewState()
			defer L.Close()

			got, err := eval(L, "id=1 union select", tt.give)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestPatternLargeSubject a repetition over the whole of a large subject
// does not grow the stack: with the matcher of gopher-lua it overflows,
// which ends the process.
func TestPatternLargeSubject(t *testing.T) {
	const size = 4_000_000

	L := NewState()
	defer L.Close()

	for _, pattern := range []string{
		"^%s*<!DOCTYPE", "^%s+<", "^%s-<", "^[^<]*<script", "^(.*)<",
	} {
		got, err := eval(L, strings.Repeat(" ", size),
			`s:find("`+pattern+`") == nil`)
		require.NoError(t, err, pattern)
		assert.Equal(t, "boolean:true", got, pattern)
	}
}

// TestPatternStopsAtTheTimeLimit a match takes a time that grows with a
// power of the subject: it ends with the call.
func TestPatternStopsAtTheTimeLimit(t *testing.T) {
	tests := []struct {
		name string
		give string
	}{
		{"find", `s:find("%s*x")`},
		{"shortest", `s:find("%s-x")`},
		{"captures", `s:match("^(%s*)(%s*)(%s*)x")`},
		{"balance", `s:find("%b x")`},
		{"gsub", `s:gsub("%s*x", "")`},
		{"gmatch", _all + `("%s*x")`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			L := NewState()
			defer L.Close()

			ctx, cancel := context.WithTimeout(
				t.Context(), 20*time.Millisecond)
			defer cancel()
			L.SetContext(ctx)

			start := time.Now()
			_, err := eval(L, strings.Repeat(" ", 1<<20), tt.give)

			assert.ErrorContains(t, err, "deadline exceeded")
			assert.Less(t, time.Since(start), 2*time.Second)
		})
	}
}
