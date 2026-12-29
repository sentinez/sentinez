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

package dataplane

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	szstdtransport "github.com/sentinez/sentinez/internal/szstd/transport"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestHandover(t *testing.T) (handover, *clock) {
	t.Helper()

	c := &clock{at: time.Unix(1000, 0)}

	return handover{now: c.now,
		path: filepath.Join(t.TempDir(), "run", "dataplane.json")}, c
}

// A client moves, the dataplane restarts, then only the edge tells it.
func TestHandoverKeepsMovedClient(t *testing.T) {
	h, _ := newTestHandover(t)
	moved := flowFrom("[2001:db8::2]:2000", szstdtransport.UDP)

	m, table, _ := newTestMeter()
	require.NoError(t, m.track(1, _quic, _shop))
	table.carry(_quic, 10, 100)
	table.carry(moved, 20, 200)

	quic := usageKey{owner: _shop, proto: szstdtransport.UDP}
	assert.EqualValues(t, 100, collect(t, m)[quic].BytesOut)
	require.NoError(t, h.save(table))

	m, table, _ = newTestMeter()
	n, err := h.resume(table)
	require.NoError(t, err)
	assert.Equal(t, 1, n)

	require.NoError(t, m.track(1, moved, _shop))
	assert.Equal(t, map[usageKey]szstdtransport.Stats{quic: {
		BytesIn: 20, BytesOut: 200, PacketsIn: 1, PacketsOut: 1,
	}}, collect(t, m))
}

func TestHandoverIsPrivate(t *testing.T) {
	h, _ := newTestHandover(t)
	require.NoError(t, h.save(newFakeTable()))

	info, err := os.Stat(h.path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestHandoverLeavesOut(t *testing.T) {
	tests := []struct {
		name    string
		give    func(t *testing.T, h handover, c *clock)
		wantErr bool
	}{
		{"dropped", func(t *testing.T, h handover, _ *clock) {
			require.NoError(t, h.drop())
		}, false},
		{"too old", func(_ *testing.T, _ handover, c *clock) {
			c.at = c.at.Add(_idleAfter)
		}, false},
		{"broken", func(t *testing.T, h handover, _ *clock) {
			require.NoError(t, h.write([]byte("{")))
		}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h, c := newTestHandover(t)
			table := newFakeTable()
			table.carry(_quic, 1, 1)
			require.NoError(t, h.save(table))
			tt.give(t, h, c)

			table = newFakeTable()
			n, err := h.resume(table)

			assert.Equal(t, tt.wantErr, err != nil, "%v", err)
			assert.Zero(t, n)
			assert.Empty(t, table.pending)
			assert.NoError(t, h.drop())
		})
	}
}
