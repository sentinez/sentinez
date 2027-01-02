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

package api

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/defense/szscript/exchange"
	"github.com/sentinez/defense/szscript/phase"
	lua "github.com/yuin/gopher-lua"
)

const (
	_ctxType = "sz.scripting.lua.ctx"

	// MaxLogLen is the longest log line of a script, in bytes: the rest is cut.
	MaxLogLen = 1024
	// MaxLogLines is the most log lines of a hook call: the others are dropped.
	MaxLogLines = 16
)

// call the state of one hook call, the Value of the ctx userdata and of
// the context of the Lua state, for the log table.
type call struct {
	ex        exchange.Exchange
	clock     *Clock
	script    string
	phase     phase.Phase
	responded bool
	logged    int
	// bodyRead whether ctx:body() was called.
	bodyRead bool
	// readonly a rule call: ctx reads the request, it may not change or
	// answer it.
	readonly bool
}

// Run calls the global functions funcs of L, the hooks of script at
// phase at, with a ctx on ex, until one answers the request, and reports
// whether one did, even if it failed afterwards. clock bounds the time of
// the calls.
func Run(clock *Clock, L *lua.LState, funcs []string,
	ex exchange.Exchange, script string, at phase.Phase) (bool, error) {

	c := &call{ex: ex, clock: clock, script: script, phase: at}

	ud := bind(L, c)
	defer unbind(L, ud)

	for _, fn := range funcs {
		f, ok := L.GetGlobal(fn).(*lua.LFunction)
		if !ok {
			return false, fmt.Errorf("%s is not a function anymore", fn)
		}

		err := L.CallByParam(lua.P{Fn: f, Protect: true}, ud)
		if err != nil {
			return c.responded, fmt.Errorf("%s: %w", fn, err)
		}

		if c.responded {
			return true, nil
		}
	}

	return false, nil
}

// Invoke calls the global function fn of L, a rule of script, with a
// read-only ctx on ex, and returns its first result. clock bounds the time
// of the call; fn is the name of a function the caller checked.
func Invoke(clock *Clock, L *lua.LState, fn string,
	ex exchange.Exchange, script string) (lua.LValue, error) {

	c := &call{ex: ex, clock: clock, script: script, phase: phase.Request,
		readonly: true}

	ud := bind(L, c)
	defer unbind(L, ud)

	f, ok := L.GetGlobal(fn).(*lua.LFunction)
	if !ok {
		return nil, fmt.Errorf("%s is not a function", fn)
	}

	err := L.CallByParam(lua.P{Fn: f, NRet: 1, Protect: true}, ud)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", fn, err)
	}

	res := L.Get(-1)
	L.Pop(1)

	return res, nil
}

// bind the ctx userdata of c, the call of L until unbind.
func bind(L *lua.LState, c *call) *lua.LUserData {
	ud := L.NewUserData()
	ud.Value = c
	L.SetMetatable(ud, L.GetTypeMetatable(_ctxType))
	L.SetContext(context.WithValue(c.clock, callKey{}, c))

	return ud
}

// unbind ends the call of ud. A script may keep ctx in a global: once the
// call ends, its methods raise an error instead of reaching an exchange
// the host reused.
func unbind(L *lua.LState, ud *lua.LUserData) {
	L.RemoveContext()
	ud.Value = nil
}

// HasFunc reports whether L defines the global function name.
func HasFunc(L *lua.LState, name string) bool {
	_, ok := L.GetGlobal(name).(*lua.LFunction)

	return ok
}

// CtxMethods returns the sorted names of the methods of ctx.
func CtxMethods() []string { return slices.Sorted(maps.Keys(_ctxMethods)) }

// LogFuncs returns the sorted names of the functions of the log table.
func LogFuncs() []string { return slices.Sorted(maps.Keys(_logFuncs)) }

// callKey the key of the call in the context of the Lua state.
type callKey struct{}

// _logFuncs the functions of the log table, one by level, as
// meta/sentinez.lua declares them.
var _logFuncs = map[string]exchange.Level{
	exchange.LevelDebug.String(): exchange.LevelDebug,
	exchange.LevelInfo.String():  exchange.LevelInfo,
}

// _ctxMethods the methods of ctx, as meta/sentinez.lua declares them.
var _ctxMethods = map[string]lua.LGFunction{
	"method":              reader(method),
	"path":                reader(path),
	"host":                reader(host),
	"ip":                  reader(ip),
	"header":              keyed(header),
	"query":               keyed(query),
	"header_values":       listed(headerValues),
	"query_values":        listed(queryValues),
	"has_header":          has(hasHeader),
	"has_query":           has(hasQuery),
	"body":                reader(body),
	"ja4":                 ja4,
	"tls":                 tls,
	"tls_group":           tlsGroup,
	"tls_pqc":             tlsPQC,
	"ip_in":               ipIn,
	"set_header":          setter(setHeader),
	"set_response_header": setter(setResponseHeader),
	"respond":             respond,
}

// Register adds the global tables log and re, the action constants and
// the ctx type to L.
func Register(L *lua.LState) {
	registerLog(L)
	registerRe(L)
	registerActions(L)
	registerCtx(L)
}

// registerCtx adds the ctx type to L.
func registerCtx(L *lua.LState) {
	mt := L.NewTypeMetatable(_ctxType)
	L.SetField(mt, "__index", L.SetFuncs(L.NewTable(), _ctxMethods))
}

func method(c *call) []byte { return c.ex.Method() }
func path(c *call) []byte   { return c.ex.Path() }
func host(c *call) []byte   { return szhttp.NormalizeHost(c.ex.Host()) }
func ip(c *call) []byte     { return c.ex.RequestIP() }

func header(c *call, k string) []byte { return c.ex.Header([]byte(k)) }
func query(c *call, k string) []byte  { return c.ex.Query([]byte(k)) }

// body the request body, whose first read may wait for the client: it does
// not count in the time limit, or a client that sends its body slowly would
// have the hook skipped. The engine bounds the wait.
func body(c *call) []byte {
	if c.bodyRead {
		return c.ex.Body()
	}

	c.bodyRead = true

	var b []byte
	c.clock.Exclude(func() { b = c.ex.Body() })

	return b
}

func headerValues(c *call, k string) [][]byte {
	return c.ex.HeaderValues([]byte(k))
}

func queryValues(c *call, k string) [][]byte {
	return c.ex.QueryValues([]byte(k))
}

func hasHeader(c *call, k string) bool { return c.ex.HasHeader([]byte(k)) }
func hasQuery(c *call, k string) bool  { return c.ex.HasQuery([]byte(k)) }

func setHeader(c *call, k, v string)         { c.ex.SetHeader(k, v) }
func setResponseHeader(c *call, k, v string) { c.ex.SetResponseHeader(k, v) }

// registerLog adds the global table log to L: log.debug(...) and
// log.info(...), or log:debug(...) and log:info(...).
func registerLog(L *lua.LState) {
	tbl := L.NewTable()
	for name, level := range _logFuncs {
		L.SetField(tbl, name, L.NewClosure(logAt(level), tbl))
	}

	L.SetGlobal("log", tbl)
}

// logAt a function of the log table: its arguments, as tostring prints
// them, joined by tabs as print does. Called with a colon, the first
// argument is the log table, its upvalue: it is left out. Outside of a
// hook call, while the script body runs, the line is dropped: there is no
// request to log it with.
func logAt(level exchange.Level) lua.LGFunction {
	return func(L *lua.LState) int {
		c := currentCall(L.Context())
		if c == nil || c.logged >= MaxLogLines {
			return 0
		}

		first := 1
		if L.GetTop() > 0 && L.Get(1) == L.Get(lua.UpvalueIndex(1)) {
			first = 2
		}

		c.logged++
		c.ex.Log(level, c.script, logLine(L, first))

		return 0
	}
}

func currentCall(ctx context.Context) *call {
	if ctx == nil {
		return nil
	}

	c, _ := ctx.Value(callKey{}).(*call)

	return c
}

// logLine the arguments of L from first on.
func logLine(L *lua.LState, first int) string {
	var b strings.Builder
	for i := first; i <= L.GetTop(); i++ {
		if i > first {
			b.WriteByte('\t')
		}

		b.WriteString(L.ToStringMeta(L.Get(i)).String())
		if b.Len() > MaxLogLen {
			break
		}
	}

	s := b.String()
	if len(s) > MaxLogLen {
		s = strings.ToValidUTF8(s[:MaxLogLen], "")
	}

	return s
}

func callOf(L *lua.LState) *call {
	ud := L.CheckUserData(1)
	c, ok := ud.Value.(*call)
	if !ok {
		L.ArgError(1, "ctx expected")
	}

	return c
}

// writable the call of L, which a ctx method changing the request
// requires not read-only: a rule only reads.
func writable(L *lua.LState) *call {
	c := callOf(L)
	if c.readonly {
		L.RaiseError("ctx is read-only in a rule")
	}

	return c
}

func reader(get func(c *call) []byte) lua.LGFunction {
	return func(L *lua.LState) int {
		L.Push(lua.LString(get(callOf(L))))

		return 1
	}
}

func keyed(get func(c *call, k string) []byte) lua.LGFunction {
	return func(L *lua.LState) int {
		c := callOf(L)
		L.Push(lua.LString(get(c, L.CheckString(2))))

		return 1
	}
}

// listed a method returning the values of a key in an array, empty when
// the request has none.
func listed(get func(c *call, k string) [][]byte) lua.LGFunction {
	return func(L *lua.LState) int {
		values := get(callOf(L), L.CheckString(2))

		tbl := L.CreateTable(len(values), 0)
		for _, v := range values {
			tbl.Append(lua.LString(v))
		}

		L.Push(tbl)

		return 1
	}
}

func has(get func(c *call, k string) bool) lua.LGFunction {
	return func(L *lua.LState) int {
		c := callOf(L)
		L.Push(lua.LBool(get(c, L.CheckString(2))))

		return 1
	}
}

// ja4 ctx:ja4() the JA4 fingerprint, "" without TLS.
func ja4(L *lua.LState) int {
	L.Push(lua.LString(callOf(L).ex.JA4()))

	return 1
}

// tls ctx:tls() reports whether the request came over TLS.
func tls(L *lua.LState) int {
	L.Push(lua.LBool(callOf(L).ex.TLS()))

	return 1
}

// tlsGroup ctx:tls_group() the IANA name of the key exchange group of the
// connection, "" without TLS.
func tlsGroup(L *lua.LState) int {
	L.Push(lua.LString(szhttp.TLSGroupName(callOf(L).ex.TLSGroup())))

	return 1
}

// tlsPQC ctx:tls_pqc() reports whether that group is post-quantum, false
// without TLS.
func tlsPQC(L *lua.LState) int {
	L.Push(lua.LBool(szhttp.IsPostQuantum(callOf(L).ex.TLSGroup())))

	return 1
}

// ipIn ctx:ip_in(cidr) reports whether the client IP is in the prefix
// cidr, e.g. "10.0.0.0/8". An IPv4-mapped address or prefix is read as
// IPv4.
func ipIn(L *lua.LState) int {
	c := callOf(L)

	cidr := L.CheckString(2)
	prefix, err := szhttp.ParsePrefix(cidr)
	if err != nil || !strings.Contains(cidr, "/") {
		L.ArgError(2, "a CIDR prefix expected")
	}

	// the address as the prefix of itself
	client, err := szhttp.ParsePrefix(string(c.ex.RequestIP()))
	L.Push(lua.LBool(err == nil && prefix.Contains(client.Addr())))

	return 1
}

func setter(set func(c *call, k, v string)) lua.LGFunction {
	return func(L *lua.LState) int {
		c := writable(L)
		set(c, L.CheckString(2), L.CheckString(3))

		return 0
	}
}

// respond ctx:respond(status, body) answers the request. An after hook
// runs once the stage answered: it raises an error.
func respond(L *lua.LState) int {
	c := writable(L)
	if c.phase == phase.Response {
		L.RaiseError("respond: the stage already ran")
	}

	status := L.CheckInt(2)
	if status < 100 || status > 599 {
		L.ArgError(2, "status must be 100 to 599")
	}

	if err := c.ex.String(status, []byte(L.OptString(3, ""))); err != nil {
		L.RaiseError("respond: %v", err)
	}

	c.responded = true

	return 0
}
