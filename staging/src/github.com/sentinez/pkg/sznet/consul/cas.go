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

package consul

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/hashicorp/consul/api"
)

// ErrConflict is returned when a compare-and-swap finds another
// ModifyIndex than the one it expects.
var ErrConflict = errors.New("consul: key changed")

// Pair is a raw value of the KV with its ModifyIndex, which grows with
// each write.
type Pair struct {
	Key   string
	Value []byte
	Index uint64
}

// ListPairs returns the values under prefix, their Key relative to it, and
// the index of the answer. With the index of a former answer as after, it
// waits for a change past it, wait at most (0: the default of Consul). The
// read is consistent.
func (c *Client) ListPairs(ctx context.Context, prefix string,
	after uint64, wait time.Duration) ([]Pair, uint64, error) {
	opts := (&api.QueryOptions{
		RequireConsistent: true, WaitIndex: after, WaitTime: wait,
	}).WithContext(ctx)

	found, meta, err := c.consul.KV().List(prefix, opts)
	if err != nil {
		return nil, 0, fmt.Errorf("list %q: %w", prefix, err)
	}

	pairs := make([]Pair, 0, len(found))
	for _, p := range found {
		if strings.HasSuffix(p.Key, "/") {
			continue
		}

		pairs = append(pairs, Pair{
			Key:   strings.TrimPrefix(p.Key, prefix),
			Value: p.Value,
			Index: p.ModifyIndex,
		})
	}

	return pairs, meta.LastIndex, nil
}

// PutCAS stores raw under key if its ModifyIndex is still index, 0 for a
// key that does not exist, and returns the new one; ErrConflict otherwise.
func (c *Client) PutCAS(ctx context.Context, key string, raw []byte,
	index uint64) (uint64, error) {
	// a transaction, as it alone returns the new ModifyIndex
	ops := api.TxnOps{{KV: &api.KVTxnOp{
		Verb: api.KVCAS, Key: key, Value: raw, Index: index,
	}}}
	opts := (&api.QueryOptions{}).WithContext(ctx)

	ok, resp, _, err := c.consul.Txn().Txn(ops, opts)
	if err != nil {
		return 0, fmt.Errorf("cas %q: %w", key, err)
	}

	if !ok {
		return 0, fmt.Errorf("cas %q: %w", key, ErrConflict)
	}

	if len(resp.Results) != 1 || resp.Results[0].KV == nil {
		return 0, fmt.Errorf("cas %q: unexpected answer", key)
	}

	return resp.Results[0].KV.ModifyIndex, nil
}

// DeleteCAS removes key if its ModifyIndex is still index; ErrConflict
// otherwise.
func (c *Client) DeleteCAS(ctx context.Context, key string,
	index uint64) error {
	opts := (&api.WriteOptions{}).WithContext(ctx)

	ok, _, err := c.consul.KV().DeleteCAS(
		&api.KVPair{Key: key, ModifyIndex: index}, opts)
	if err != nil {
		return fmt.Errorf("delete %q: %w", key, err)
	}

	if !ok {
		return fmt.Errorf("delete %q: %w", key, ErrConflict)
	}

	return nil
}
