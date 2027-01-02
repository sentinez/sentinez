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

package szscript

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sentinez/defense/szscript/exchange"
	"github.com/sentinez/defense/szscript/internal/api"
	"github.com/sentinez/defense/szscript/internal/hooks"
	"github.com/sentinez/defense/szscript/internal/sandbox"
	"github.com/sentinez/defense/szscript/phase"
	lua "github.com/yuin/gopher-lua"
	"github.com/yuin/gopher-lua/parse"
)

const (
	_defaultLimit  = 50 * time.Millisecond
	_maxIdleStates = 64
)

// Stages returns the ids of the stages a hook may annotate, in chain
// order: the ids Has and Call take.
func Stages() []string { return hooks.Stages() }

// Option configures a Program.
type Option interface{ apply(*Program) }

type optionFunc func(*Program)

func (f optionFunc) apply(p *Program) { f(p) }

// WithTimeout limits the time of each Call, 50ms by default. The wait for
// the request body does not count: the engine bounds it.
func WithTimeout(d time.Duration) Option {
	return optionFunc(func(p *Program) { p.timeout = d })
}

// Program is a compiled script. It is safe for concurrent use: a call
// takes a Lua state of its own.
type Program struct {
	name    string
	source  string
	proto   *lua.FunctionProto
	hooks   hooks.Set
	timeout time.Duration
	idle    chan *lua.LState
}

// Compile parses source, reads the hooks its annotations declare and runs
// it once. A syntax error, a misplaced annotation or an error of the
// script body is returned here, not at the first request.
func Compile(name, source string, opts ...Option) (*Program, error) {
	p, err := compile(name, source)
	if err != nil {
		return nil, fmt.Errorf("script %s: %w", name, err)
	}

	for _, o := range opts {
		o.apply(p)
	}

	L, err := p.fresh()
	if err != nil {
		return nil, fmt.Errorf("script %s: %w", name, err)
	}

	p.release(L)

	return p, nil
}

func compile(name, source string) (*Program, error) {
	chunk, err := parse.Parse(strings.NewReader(source), name)
	if err != nil {
		return nil, err
	}

	set, err := hooks.Parse(source, chunk)
	if err != nil {
		return nil, err
	}

	proto, err := lua.Compile(chunk, name)
	if err != nil {
		return nil, err
	}

	return &Program{
		name:    name,
		source:  source,
		proto:   proto,
		hooks:   set,
		timeout: _defaultLimit,
		idle:    make(chan *lua.LState, _maxIdleStates),
	}, nil
}

// Name returns the name the script was compiled with.
func (p *Program) Name() string { return p.name }

// Source returns the source the script was compiled from.
func (p *Program) Source() string { return p.source }

// Has reports whether a function of the script hooks the stage at
// the given phase.
func (p *Program) Has(at phase.Phase, stage string) bool {
	return p.hooks.Has(at, stage)
}

// Call runs the functions hooking the stage at phase, in source order,
// until one answers the request, and reports whether one did. They share
// the time limit. An error, a timeout included, stops there and discards
// the Lua state; a function may have answered before it failed.
func (p *Program) Call(ctx context.Context, at phase.Phase, stage string,
	ex exchange.Exchange) (bool, error) {

	funcs := p.hooks.Funcs(at, stage)
	if len(funcs) == 0 {
		return false, nil
	}

	L, err := p.acquire()
	if err != nil {
		return false, fmt.Errorf("script %s: %w", p.name, err)
	}

	clock := api.NewClock(ctx, p.timeout)
	defer clock.Stop()

	responded, err := api.Run(clock, L, funcs, ex, p.name, at)
	if err != nil {
		L.Close()

		return responded, fmt.Errorf("script %s: %s/%s: %w",
			p.name, at, stage, err)
	}

	p.release(L)

	return responded, nil
}

// BlockOnError reports whether the script asks, by ---@on_error block, that
// a request a hook of it fails on be blocked. Without, the hook is skipped.
func (p *Program) BlockOnError() bool { return p.hooks.BlockOnError() }

// Hooked reports whether a function of the script hooks a stage.
func (p *Program) Hooked() bool { return p.hooks.Any() }

// HasFunc reports whether the script body defines the global function
// name: a rule checks its entry point at load, not at the first request.
func (p *Program) HasFunc(name string) bool {
	L, err := p.acquire()
	if err != nil {
		return false
	}

	defer p.release(L)

	return api.HasFunc(L, name)
}

// Invoke calls the global function fn, a rule, with a read-only ctx on ex
// and returns its result. An error, a timeout included, discards the Lua
// state.
func (p *Program) Invoke(ctx context.Context, fn string,
	ex exchange.Exchange) (Value, error) {

	L, err := p.acquire()
	if err != nil {
		return Value{}, fmt.Errorf("script %s: %w", p.name, err)
	}

	clock := api.NewClock(ctx, p.timeout)
	defer clock.Stop()

	res, err := api.Invoke(clock, L, fn, ex, p.name)
	if err != nil {
		L.Close()

		return Value{}, fmt.Errorf("script %s: %w", p.name, err)
	}

	// The state is intact when only the result is unsupported.
	p.release(L)

	v, err := convert(res)
	if err != nil {
		return Value{}, fmt.Errorf("script %s: %w", p.name, err)
	}

	return v, nil
}

// fresh a state with the script body run.
func (p *Program) fresh() (*lua.LState, error) {
	L := sandbox.NewState()
	api.Register(L)

	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()

	L.SetContext(ctx)
	L.Push(L.NewFunctionFromProto(p.proto))

	if err := L.PCall(0, 0, nil); err != nil {
		L.Close()

		return nil, err
	}

	L.RemoveContext()

	return L, nil
}

func (p *Program) acquire() (*lua.LState, error) {
	select {
	case L := <-p.idle:
		return L, nil
	default:
		return p.fresh()
	}
}

func (p *Program) release(L *lua.LState) {
	select {
	case p.idle <- L:
	default:
		L.Close()
	}
}
