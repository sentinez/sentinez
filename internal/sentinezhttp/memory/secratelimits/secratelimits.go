// Copyright 2025 Sentinéz Labs.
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

package secratelimits

import (
	"sort"

	"github.com/sentinez/core/modules/szlimiter"
	"github.com/sentinez/core/modules/szrule"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szsync"
	secrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/secrule/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
)

var _limiterInst = &Limiter{
	space: szsync.NewMap[string, []Entry](),
}

func New() *Limiter {
	return _limiterInst
}

// Entry is a rate limiter applied to the requests matching Eval, counted
// under the client IP.
type Entry struct {
	Eval    szrule.EvalFunc
	Rule    *secrulepb.SecRule
	Limiter *szlimiter.RateLimiter
	// Transport the limiter counts every request: the clients it blocks
	// are turned away in the TLS handshake too
	Transport bool
}

type Limiter struct {
	space *szsync.Map[string, []Entry]
}

// Store replaces the limiters of serverName, ordered by priority like the
// secrules: a higher priority value runs first, ties keep their order.
func (lim *Limiter) Store(serverName string, entries []Entry) {
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].Rule.GetPriority() > entries[j].Rule.GetPriority()
	})

	if len(entries) == 0 {
		lim.space.Delete(serverName)
		return
	}

	lim.space.Store(serverName, entries)
}

// Load returns the limiters of serverName. The result is shared and must
// not be modified.
func (lim *Limiter) Load(serverName string) []Entry {
	if lim == nil {
		return nil
	}

	entries, _ := lim.space.Load(serverName)
	return entries
}

func (lim *Limiter) LoadContext(ctx szhttp.Context) []Entry {
	if lim == nil {
		return nil
	}

	ns := econtext.Extra(ctx).GetNamespace()
	// checked first: boxing ns allocates, logged or not
	if szlog.Enabled(szlog.LevelDebug) {
		szlog.Debugf("edge: hit limiter cached %s", ns)
	}

	return lim.Load(ns)
}

// Delete removes what serverName holds.
func (lim *Limiter) Delete(serverName string) {
	lim.space.Delete(serverName)
}
