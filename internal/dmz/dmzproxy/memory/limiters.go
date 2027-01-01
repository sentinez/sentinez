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

package memory

import (
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/defense/szlimiter"
	"github.com/sentinez/defense/szrule"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/scripts"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/secratelimits"
)

// errLimiterNoExpr a limiter that says nothing it counts.
var errLimiterNoExpr = errors.New("missing ingress expr or script")

// The durations a limiter cannot run with.
var (
	errNotPositive = errors.New("must be greater than 0")
	errNegative    = errors.New("must not be negative")
)

// loadLimiters replaces the limiters of the namespace of s; a limiter
// that fails leaves the previous ones in place.
func (m *Memory) loadLimiters(s *edgepb.Setting) error {
	ns := normalize.ResourceNamespace(s.GetIngress().GetResource())
	entries, err := m.buildLimiters(ns, s)
	if err != nil {
		return err
	}

	m.storeLimiters(ns, entries)

	return nil
}

// storeLimiters puts entries in place of the limiters of namespace ns,
// and unblocks its clients in the handshake if none of entries blocks
// them there.
func (m *Memory) storeLimiters(ns string, entries []secratelimits.Entry) {
	m.limiter.Store(ns, entries)

	for _, e := range entries {
		if e.Transport {
			return
		}
	}

	m.blocklist.UnblockClients(ns)
}

// Blocked reports whether a limiter of namespace ns blocks the client at
// addr, the peer of a TLS handshake.
func (m *Memory) Blocked(ns string, addr netip.Addr) bool {
	return m.blocklist.Blocked(ns, addr, time.Now())
}

// BlocksClassical reports whether a secrule of namespace ns blocks the
// clients without a post-quantum key exchange, in the TLS handshake.
func (m *Memory) BlocksClassical(ns string) bool {
	return m.blocklist.BlocksClassical(ns)
}

// buildLimiters the active limiters of s, the setting of namespace ns,
// stored nowhere; a limiter ns runs with the same settings is kept, with
// its counters.
func (m *Memory) buildLimiters(ns string, s *edgepb.Setting,
) ([]secratelimits.Entry, error) {
	limiters := s.GetSecurity().GetLimiters()
	entries := make([]secratelimits.Entry, 0, len(limiters))
	prev := m.limiter.Load(ns)

	for i, l := range limiters {
		if err := checkLimiter(l); err != nil {
			return nil, fmt.Errorf("rate limiter %d: %w", i, err)
		}

		if l.GetStatus() != typepb.Status_STATUS_ACTIVE {
			szlog.Infof("edge:limiter: ignore '%s'", ns)
			continue
		}

		entry, err := m.newLimiterEntry(ns, l, prev)
		if err != nil {
			return nil, fmt.Errorf("rate limiter: parse: %w", err)
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// checkLimiter a limiter must say what it counts: an expr, a nil one would
// match every request, or a script (scripts.KeyRule rejects both).
func checkLimiter(l *secpb.RateLimit) error {
	if len(l.GetExpr().GetOrCondition()) == 0 && l.GetScript() == "" {
		return errLimiterNoExpr
	}

	return nil
}

// newLimiterEntry builds the entry of l, a limiter of namespace ns,
// keeping the counters of its limiter in prev, the entries loaded before,
// when its settings are the same: a reload of the namespace does not
// unblock the limited clients. A limiter of every request blocks its
// clients in the TLS handshake too.
func (m *Memory) newLimiterEntry(ns string, l *secpb.RateLimit,
	prev []secratelimits.Entry) (secratelimits.Entry, error) {
	size, timeout, err := limiterDurations(l)
	if err != nil {
		return secratelimits.Entry{}, err
	}

	rule, err := scripts.KeyRule(limitRule(l))
	if err != nil {
		return secratelimits.Entry{}, err
	}

	want := secratelimits.Entry{
		Eval:      szrule.NewUntaggedEval(rule.GetId(), rule.GetExpr()),
		Rule:      rule,
		Transport: szrule.MatchesAll(rule.GetExpr()),
	}
	want.Limiter = reuseLimiter(prev, want, timeout, size,
		l.GetMaxRequests())
	if want.Limiter == nil {
		want.Limiter = szlimiter.NewRateLimiter(timeout, size,
			l.GetMaxRequests(), m.blockOption(ns, want.Transport)...)
	}

	return want, nil
}

// limiterDurations the time window and the timeout of l. A window has to
// last: the limiter divides by it. A timeout of 0 is no block, the requests
// over the limit are still rejected.
func limiterDurations(l *secpb.RateLimit,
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

// limitRule the rule of limiter l: what it matches, or counts under.
func limitRule(l *secpb.RateLimit) *secpb.SecRule {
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

// blockOption the options of a limiter of namespace ns: one blocking in
// the handshake when transport.
func (m *Memory) blockOption(ns string, transport bool) []szlimiter.Option {
	if !transport {
		return nil
	}

	return []szlimiter.Option{szlimiter.WithOnBlock(
		func(key string, until time.Time) {
			m.blocklist.Block(ns, key, until)
		})}
}

// reuseLimiter returns the limiter of the rule of want in prev if it has
// the same settings, otherwise nil.
func reuseLimiter(prev []secratelimits.Entry, want secratelimits.Entry,
	timeout, size time.Duration, limit int64) *szlimiter.RateLimiter {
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
