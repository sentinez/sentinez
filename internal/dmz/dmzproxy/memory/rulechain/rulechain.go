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

// Package rulechain holds the rule chains of the namespaces: the rules of a
// kind (secrules, trafficrules), ready to be evaluated, in priority order.
package rulechain

import (
	"cmp"
	"slices"

	"github.com/sentinez/common/szsync"
	"github.com/sentinez/core/szhttp"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
)

// Rule what a chain reads of a rule.
type Rule interface {
	GetStatus() typepb.Status
	GetPriority() int32
}

// Build the chain of the entries of rules. Inactive rules are skipped and
// the rest are ordered by priority: a higher priority value runs first,
// ties keep their given order. A rule entry rejects fails it.
func Build[R Rule, E any](
	rules []R, entry func(R) (E, error),
) ([]E, error) {
	active := make([]R, 0, len(rules))

	for _, r := range rules {
		if r.GetStatus() == typepb.Status_STATUS_ACTIVE {
			active = append(active, r)
		}
	}

	slices.SortStableFunc(active, func(a, b R) int {
		return cmp.Compare(b.GetPriority(), a.GetPriority())
	})

	chain := make([]E, 0, len(active))

	for _, r := range active {
		e, err := entry(r)
		if err != nil {
			return nil, err
		}

		chain = append(chain, e)
	}

	return chain, nil
}

// Store the rule chain of each namespace.
type Store[E any] struct {
	chains *szsync.Map[string, []E]
}

// New an empty store.
func New[E any]() *Store[E] {
	return &Store[E]{chains: szsync.NewMap[string, []E]()}
}

// Swap replaces the chain of namespace with chain, built by Build; an empty
// one removes it.
func (s *Store[E]) Swap(namespace string, chain []E) {
	if len(chain) == 0 {
		s.chains.Delete(namespace)
		return
	}

	s.chains.Store(namespace, chain)
}

// Load returns the priority-ordered chain of namespace. The result is
// shared and must not be modified.
func (s *Store[E]) Load(namespace string) []E {
	chain, _ := s.chains.Load(namespace)
	return chain
}

// LoadContext the chain of the namespace of the request ctx.
func (s *Store[E]) LoadContext(ctx szhttp.Context) []E {
	if s == nil {
		return nil
	}

	return s.Load(econtext.Extra(ctx).GetNamespace())
}

// Delete removes what namespace holds.
func (s *Store[E]) Delete(namespace string) {
	s.chains.Delete(namespace)
}
