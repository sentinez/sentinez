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

// Package secratelimits builds the rate limiters of a namespace.
package secratelimits

import (
	"errors"
	"fmt"
	"time"

	"github.com/sentinez/defense/szlimiter"
	"github.com/sentinez/defense/szrule"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/rulechain"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/scripts"
)

// errNoExpr a limiter that says nothing it counts.
var errNoExpr = errors.New("missing ingress expr or script")

// The durations a limiter cannot run with.
var (
	errNotPositive = errors.New("must be greater than 0")
	errNegative    = errors.New("must not be negative")
)

// OnBlock is told each client a limiter starts to block, a key of
// szlimiter.ClientKey, and until when.
type OnBlock func(clientKey string, until time.Time)

// Entry is a rate limiter applied to the requests matching Eval, counted
// under the client IP.
type Entry struct {
	Eval    szrule.EvalFunc
	Rule    *secpb.SecRule
	Limiter *szlimiter.RateLimiter
	// Transport the limiter counts every request: the clients it blocks
	// are turned away in the TLS handshake too
	Transport bool
}

// Build the active limiters of limiters, ordered by priority like the
// secrules (rulechain.Build). A limiter of prev, the ones the namespace
// runs, with the same settings is kept, with its counters: a reload of the
// namespace does not unblock the limited clients. onBlock is told the
// clients the Transport ones block.
func Build(prev []Entry, limiters []*secpb.RateLimit, onBlock OnBlock,
) ([]Entry, error) {
	for i, l := range limiters {
		if err := check(l); err != nil {
			return nil, fmt.Errorf("rate limiter %d: %w", i, err)
		}
	}

	entries, err := rulechain.Build(limiters,
		func(l *secpb.RateLimit) (Entry, error) {
			return newEntry(prev, l, onBlock)
		})
	if err != nil {
		return nil, fmt.Errorf("rate limiter: parse: %w", err)
	}

	return entries, nil
}

// check a limiter must say what it counts: an expr, a nil one would match
// every request, or a script (scripts.KeyRule rejects both).
func check(l *secpb.RateLimit) error {
	if len(l.GetExpr().GetOrCondition()) == 0 && l.GetScript() == "" {
		return errNoExpr
	}

	return nil
}

// newEntry the entry of l, with the limiter of prev of the same settings if
// there is one. A limiter of every request tells onBlock the clients it
// blocks.
func newEntry(prev []Entry, l *secpb.RateLimit, onBlock OnBlock,
) (Entry, error) {
	size, timeout, err := durations(l)
	if err != nil {
		return Entry{}, err
	}

	rule, err := scripts.KeyRule(ruleOf(l))
	if err != nil {
		return Entry{}, err
	}

	e := Entry{
		Eval:      szrule.NewUntaggedEval(rule.GetId(), rule.GetExpr()),
		Rule:      rule,
		Transport: szrule.MatchesAll(rule.GetExpr()),
	}

	e.Limiter = reuse(prev, e, timeout, size, l.GetMaxRequests())
	if e.Limiter != nil {
		return e, nil
	}

	var opts []szlimiter.Option
	if e.Transport {
		opts = append(opts, szlimiter.WithOnBlock(onBlock))
	}

	e.Limiter = szlimiter.NewRateLimiter(timeout, size, l.GetMaxRequests(),
		opts...)

	return e, nil
}

// durations the time window and the timeout of l. A window has to
// last: the limiter divides by it. A timeout of 0 is no block, the requests
// over the limit are still rejected.
func durations(l *secpb.RateLimit,
) (size, timeout time.Duration, err error) {
	size, err = time.ParseDuration(l.GetTimeWindow())
	if err != nil {
		return 0, 0, fmt.Errorf("time window: %w", err)
	}

	if size <= 0 {
		return 0, 0, fmt.Errorf("time window %s: %w", size, errNotPositive)
	}

	timeout, err = time.ParseDuration(l.GetTimeout())
	if err != nil {
		return 0, 0, fmt.Errorf("timeout: %w", err)
	}

	if timeout < 0 {
		return 0, 0, fmt.Errorf("timeout %s: %w", timeout, errNegative)
	}

	return size, timeout, nil
}

// ruleOf the rule of limiter l: what it matches, or counts under.
func ruleOf(l *secpb.RateLimit) *secpb.SecRule {
	return &secpb.SecRule{
		Id:          l.GetId(),
		Name:        l.GetName(),
		Description: l.GetDescription(),
		Expr:        l.GetExpr(),
		Action:      l.GetAction(),
		Status:      l.GetStatus(),
		Priority:    l.GetPriority(),
		ExprPreview: l.GetExprPreview(),
		Script:      l.GetScript(),
	}
}

// reuse returns the limiter of the rule of want in prev if it has the same
// settings, otherwise nil.
func reuse(prev []Entry, want Entry, timeout, size time.Duration,
	limit int64) *szlimiter.RateLimiter {
	id := want.Rule.GetId()
	for _, e := range prev {
		lim := e.Limiter
		if id != "" && e.Rule.GetId() == id &&
			e.Transport == want.Transport && lim.Timeout() == timeout &&
			lim.Size() == size && lim.Limit() == limit {
			return lim
		}
	}

	return nil
}
