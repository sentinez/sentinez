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

package szruleset

import (
	"errors"
	"strconv"
	"sync"

	"github.com/corazawaf/coraza/v3"
	"github.com/corazawaf/coraza/v3/experimental/plugins/plugintypes"
	"github.com/corazawaf/coraza/v3/types"
	"github.com/sentinez/core/szhttp"
)

var (
	_poolWAF = sync.Pool{
		New: func() any {
			return newRulesets()
		},
	}
)

// NewRulesets starts a transaction of waf for the request, nil if waf is
// nil. Every method is a no-op on a nil Rulesets.
func NewRulesets(ctx szhttp.Context, waf coraza.WAF) *Rulesets {
	if waf == nil {
		return nil
	}

	rule, ok := _poolWAF.Get().(*Rulesets)
	if !ok {
		rule = newRulesets()
	}
	rule.tx = newTransaction(waf, ctx)
	rule.ctx = ctx

	return rule
}

// newRulesets a Rulesets, its funcs bound once: it outlives the requests
// in the pool, so binding them per request would allocate.
func newRulesets() *Rulesets {
	rs := &Rulesets{}
	rs.decide = rs.decideResponse
	rs.addResponseHeader = func(k, v []byte) {
		rs.tx.AddResponseHeader(string(k), string(v))
	}

	return rs
}

type Rulesets struct {
	tx  types.Transaction
	ctx szhttp.Context
	// decide is decideResponse, the decision on the held response.
	decide func(status int) szhttp.Hold
	// addResponseHeader adds a response header to tx, the visitor of
	// phase 3.
	addResponseHeader func(k, v []byte)
	// headersDone is set once phase 3 ran.
	headersDone bool
}

// ExecIngress runs phases 1 and 2 on the request, then holds its
// response for ExecEgress. An interruption is an InterruptedError: the
// caller answers its status, the request goes no further.
func (rs *Rulesets) ExecIngress() error {
	if rs == nil {
		return nil
	}

	if err := processRequestHandler(rs.ctx, rs.tx); err != nil {
		debugLogger(rs.tx, err, "failed to process request")
		return err
	}

	rs.ctx.HoldResponse(rs.decide)

	return nil
}

// ExecEgress runs phases 3 and 4 on the response, then sends it.
// An interruption drops it and is an InterruptedError, for the caller to
// answer its status; when the response was streamed already (a body too
// large to hold) it is only logged, the error is nil.
func (rs *Rulesets) ExecEgress() error {
	if rs == nil {
		return nil
	}

	it, err := rs.processResponse()
	if err != nil {
		debugLogger(rs.tx, err, "failed to process response")
		return errors.Join(err, rs.ctx.ReleaseResponse())
	}

	if it == nil {
		return rs.ctx.ReleaseResponse()
	}

	if !rs.ctx.DropResponse() {
		return nil
	}

	return interrupted(it)
}

func (rs *Rulesets) Final(callback func()) {
	if rs == nil {
		return
	}

	// final phase
	rs.tx.ProcessLogging()

	callback()

	if err := rs.tx.Close(); err != nil {
		debugLogger(rs.tx, err, "failed to close transaction")
	}
}

// Matched returns the rules the transaction matched, the interruption
// and whether the engine blocked the transaction. In DetectionOnly mode
// nothing is blocked, the interruption is the one the engine would have
// performed were it On (nil = none).
func (rs *Rulesets) Matched() (
	matched []types.MatchedRule, it *types.Interruption, blocked bool,
) {
	if rs == nil {
		return nil, nil, false
	}

	if rs.tx.IsInterrupted() {
		return rs.tx.MatchedRules(), rs.tx.Interruption(), true
	}

	return rs.tx.MatchedRules(), detectionOnlyInterruption(rs.tx), false
}

// TxInt returns the integer value of the TX variable key of the
// transaction, 0 if unset or not a number.
func (rs *Rulesets) TxInt(key string) int {
	if rs == nil {
		return 0
	}

	state, ok := rs.tx.(plugintypes.TransactionState)
	if !ok {
		return 0
	}

	values := state.Variables().TX().Get(key)
	if len(values) == 0 {
		return 0
	}

	n, _ := strconv.Atoi(values[0])

	return n
}

func (rs *Rulesets) GetTxId() string {
	if rs == nil {
		return ""
	}

	return rs.tx.ID()
}

func (rs *Rulesets) Release() {
	if rs == nil {
		return
	}

	rs.tx, rs.ctx, rs.headersDone = nil, nil, false
	_poolWAF.Put(rs)
}

func (rs *Rulesets) IsRuleEngineOff() bool {
	if rs == nil {
		return false
	}

	return rs.tx.IsRuleEngineOff()
}

// detectionOnlyInterruption the interruption a DetectionOnly transaction
// would have performed, nil if none. Coraza does not expose it in
// types.Transaction yet.
func detectionOnlyInterruption(tx types.Transaction) *types.Interruption {
	d, ok := tx.(interface {
		DetectionOnlyInterruption() *types.Interruption
	})
	if !ok {
		return nil
	}

	return d.DetectionOnlyInterruption()
}
