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
	"encoding/json"
	"net/http"
	"testing"

	"github.com/hashicorp/consul/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// serveTxn runs the cas of a transaction of one operation.
func (f *fakeKV) serveTxn(w http.ResponseWriter, r *http.Request) {
	var ops api.TxnOps
	if err := json.NewDecoder(r.Body).Decode(&ops); err != nil ||
		len(ops) != 1 {
		w.WriteHeader(http.StatusBadRequest)

		return
	}

	op := ops[0].KV
	if op.Index != f.index[op.Key] {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(api.TxnResponse{
			Errors: api.TxnErrors{{What: "index is stale"}},
		})

		return
	}

	f.store(op.Key, op.Value)
	_ = json.NewEncoder(w).Encode(api.TxnResponse{
		Results: api.TxnResults{{KV: &api.KVPair{
			Key: op.Key, ModifyIndex: f.index[op.Key],
		}}},
	})
}

func TestPutCAS(t *testing.T) {
	c := newTestClient(t)

	first, err := c.PutCAS(t.Context(), "s/a", []byte("1"), 0)
	require.NoError(t, err)

	_, err = c.PutCAS(t.Context(), "s/a", []byte("2"), 0)
	require.ErrorIs(t, err, ErrConflict, "the key exists")

	second, err := c.PutCAS(t.Context(), "s/a", []byte("3"), first)
	require.NoError(t, err)
	assert.Greater(t, second, first)

	_, err = c.PutCAS(t.Context(), "s/a", []byte("4"), first)
	require.ErrorIs(t, err, ErrConflict, "a stale index")

	pairs, _, err := c.ListPairs(t.Context(), "s/", 0, 0)
	require.NoError(t, err)
	assert.Equal(t,
		[]Pair{{Key: "a", Value: []byte("3"), Index: second}}, pairs)
}

func TestDeleteCAS(t *testing.T) {
	c := newTestClient(t)
	index, err := c.PutCAS(t.Context(), "s/a", []byte("1"), 0)
	require.NoError(t, err)

	require.ErrorIs(t, c.DeleteCAS(t.Context(), "s/a", index+1), ErrConflict)
	require.NoError(t, c.DeleteCAS(t.Context(), "s/a", index))

	pairs, _, err := c.ListPairs(t.Context(), "s/", 0, 0)
	require.NoError(t, err)
	assert.Empty(t, pairs)
}
