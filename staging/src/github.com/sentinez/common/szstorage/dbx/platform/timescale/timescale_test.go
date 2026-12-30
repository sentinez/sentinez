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

package timescale

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _ dbx.Conn = (*fakeClient)(nil)

// fakeClient records the statements of each Exec, failing with err; its
// rows hold exists.
type fakeClient struct {
	execs  [][]string
	err    error
	exists bool
}

func (c *fakeClient) Exec(_ context.Context, sql string,
	_ ...any) (dbx.ExecResult, error) {

	var stmts []string
	for _, stmt := range strings.Split(sql, ";") {
		stmts = append(stmts, strings.Join(strings.Fields(stmt), " "))
	}
	c.execs = append(c.execs, stmts)

	return nil, c.err
}

func (c *fakeClient) Query(context.Context, string,
	...any) (dbx.Cursor, error) {
	return nil, errors.New("unexpected query")
}

func (c *fakeClient) QueryRow(context.Context, string, ...any) dbx.Row {
	return fakeRow{exists: c.exists}
}

// fakeRow scans exists into its single destination, a *bool.
type fakeRow struct {
	exists bool
}

func (r fakeRow) Scan(dest ...any) error {
	if len(dest) != 1 {
		return errors.New("unexpected destinations")
	}

	exists, ok := dest[0].(*bool)
	if !ok {
		return errors.New("unexpected destination")
	}
	*exists = r.exists

	return nil
}

func eventsHypertable() Hypertable {
	return Hypertable{
		Schema: dbx.Schema{
			Columns: []dbx.Column{
				{Name: "resource_id", Type: dbx.Text},
				{Name: "ts", Type: dbx.Int8},
			},
			Indexes: []dbx.Index{{Column: "resource_id", Method: dbx.BTree}},
		},
		TimeColumn:    "ts",
		ChunkInterval: time.Hour,
		Retention:     24 * time.Hour,
	}
}

func normalized(t *testing.T, ht Hypertable) Hypertable {
	ht, err := ht.Normalized()
	require.NoError(t, err)

	return ht
}

func TestOnConflictDoNothing(t *testing.T) {
	assert.Equal(t, "ON CONFLICT (id, ts) DO NOTHING",
		eventsHypertable().OnConflictDoNothing())
	assert.Equal(t, "ON CONFLICT (id, created_at) DO NOTHING",
		Hypertable{}.OnConflictDoNothing())
}

func TestNormalized(t *testing.T) {
	tests := []struct {
		name      string
		give      Hypertable
		wantTime  string
		wantKind  timeKind
		wantChunk time.Duration
	}{
		{
			name:      "created_at by default",
			wantTime:  "created_at",
			wantKind:  timestampTime,
			wantChunk: _defaultChunkInterval,
		},
		{
			name:      "bigint milliseconds",
			give:      eventsHypertable(),
			wantTime:  "ts",
			wantKind:  millisTime,
			wantChunk: time.Hour,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ht, err := tt.give.Normalized()

			require.NoError(t, err)
			assert.Equal(t, tt.wantTime, ht.TimeColumn)
			assert.Equal(t, tt.wantKind, ht.kind)
			assert.Equal(t, tt.wantChunk, ht.ChunkInterval)
		})
	}
}

func TestNormalizedError(t *testing.T) {
	schema := eventsHypertable().Schema

	tests := []struct {
		name    string
		give    Hypertable
		wantErr string
	}{
		{
			name:    "missing column",
			give:    Hypertable{TimeColumn: "ts"},
			wantErr: "time column ts: not in schema",
		},
		{
			name:    "wrong type",
			give:    Hypertable{TimeColumn: "resource_id", Schema: schema},
			wantErr: "time column resource_id: type text",
		},
		{
			name: "missing segment column",
			give: Hypertable{TimeColumn: "ts", Schema: schema,
				Compression: dbx.Compression{
					After: time.Hour, SegmentBy: "tenant_id"}},
			wantErr: `compression segment column "tenant_id": not in`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.give.Normalized()

			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestTimeBucket(t *testing.T) {
	timestamp, err := Hypertable{}.Normalized()
	require.NoError(t, err)

	tests := []struct {
		name       string
		give       Hypertable
		wantMillis bool
		want       string
	}{
		{
			name:       "millis",
			give:       normalized(t, eventsHypertable()),
			wantMillis: true,
			want:       "time_bucket(60000::BIGINT, ts)",
		},
		{
			name: "timestamp",
			give: timestamp,
			want: "time_bucket(INTERVAL '60000 milliseconds', " +
				"created_at)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantMillis, tt.give.MillisTime())
			assert.Equal(t, tt.want, tt.give.TimeBucket(time.Minute))
		})
	}
}

func TestTimeKindLiterals(t *testing.T) {
	at := time.Date(2026, 11, 6, 1, 2, 3, 0, time.UTC)

	tests := []struct {
		give         timeKind
		wantInterval string
		wantInstant  string
	}{
		{
			give:         timestampTime,
			wantInterval: "INTERVAL '3600000 milliseconds'",
			wantInstant:  "'2026-11-06T01:02:03Z'::TIMESTAMPTZ",
		},
		{
			give:         millisTime,
			wantInterval: "3600000::BIGINT",
			wantInstant:  "1793926923000::BIGINT",
		},
	}

	for _, tt := range tests {
		t.Run(tt.wantInterval, func(t *testing.T) {
			assert.Equal(t, tt.wantInterval, tt.give.interval(time.Hour))
			assert.Equal(t, tt.wantInstant, tt.give.instant(at))
			assert.Equal(t, "NULL", tt.give.instant(time.Time{}))
		})
	}
}

func TestSyncHypertable(t *testing.T) {
	client := &fakeClient{}

	err := syncHypertable(context.Background(), client, "t",
		normalized(t, eventsHypertable()))

	require.NoError(t, err)
	require.Len(t, client.execs, 1)

	stmts := client.execs[0]
	require.Len(t, stmts, 14)
	assert.Equal(t, "CREATE EXTENSION IF NOT EXISTS timescaledb", stmts[0])
	assert.Contains(t, stmts[1],
		"CREATE TABLE IF NOT EXISTS t ( id TEXT NOT NULL,")
	assert.Equal(t, []string{
		"ALTER TABLE t ADD COLUMN IF NOT EXISTS resource_id TEXT",
		"ALTER TABLE t ADD COLUMN IF NOT EXISTS ts BIGINT",
		"ALTER TABLE t DROP CONSTRAINT IF EXISTS t_pkey",
		"SELECT create_hypertable('t', by_range('ts', 3600000::BIGINT), " +
			"if_not_exists => TRUE, migrate_data => TRUE, " +
			"create_default_indexes => FALSE)",
		"SELECT set_chunk_time_interval('t', 3600000::BIGINT)",
	}, stmts[2:7])
	assert.Contains(t, stmts[7], "CREATE OR REPLACE FUNCTION t_now()")
	assert.Equal(t, []string{
		"SELECT set_integer_now_func('t', 't_now', " +
			"replace_if_exists => TRUE)",
		"CREATE UNIQUE INDEX IF NOT EXISTS t_id_ts_key ON t (id, ts)",
		"CREATE INDEX IF NOT EXISTS t_resource_id_btree_idx " +
			"ON t USING BTREE (resource_id)",
		"SELECT remove_compression_policy('t', if_exists => TRUE)",
		"SELECT remove_retention_policy('t', if_exists => TRUE)",
		"SELECT add_retention_policy('t', 86400000::BIGINT)",
	}, stmts[8:])
}

func TestSyncHypertableCompression(t *testing.T) {
	ht := eventsHypertable()
	ht.Compression = dbx.Compression{
		After: 3 * time.Hour, SegmentBy: "resource_id"}
	client := &fakeClient{}

	err := syncHypertable(context.Background(), client, "t",
		normalized(t, ht))

	require.NoError(t, err)
	stmts := client.execs[0]
	require.Len(t, stmts, 16)
	assert.Equal(t, []string{
		"SELECT remove_compression_policy('t', if_exists => TRUE)",
		"ALTER TABLE t SET (timescaledb.compress, " +
			"timescaledb.compress_segmentby = 'resource_id', " +
			"timescaledb.compress_orderby = 'ts DESC')",
		"SELECT add_compression_policy('t', 10800000::BIGINT)",
	}, stmts[11:14])
}

func TestSyncHypertableTimestamp(t *testing.T) {
	client := &fakeClient{}
	err := syncHypertable(context.Background(), client, "t",
		normalized(t, Hypertable{}))

	require.NoError(t, err)
	stmts := client.execs[0]
	assert.NotContains(t, strings.Join(stmts, ";"), "t_now")
	assert.Equal(t, []string{
		"CREATE UNIQUE INDEX IF NOT EXISTS t_id_created_at_key " +
			"ON t (id, created_at)",
		"SELECT remove_compression_policy('t', if_exists => TRUE)",
		"SELECT remove_retention_policy('t', if_exists => TRUE)",
	}, stmts[len(stmts)-3:])
}

func TestSyncHypertableError(t *testing.T) {
	client := &fakeClient{err: errors.New("boom")}

	err := syncHypertable(context.Background(), client, "t",
		normalized(t, eventsHypertable()))

	require.ErrorContains(t, err, "sync hypertable t: boom")
}

func eventsView(t *testing.T) ViewSchema {
	return ViewSchema{
		Source:     normalized(t, eventsHypertable()),
		Bucket:     time.Hour,
		GroupBy:    []string{"resource_id"},
		Aggregates: []Aggregate{{Fn: Count, Expr: "*", As: "total"}},
		Indexes:    []string{"resource_id"},
		Refresh: RefreshPolicy{
			EndOffset: time.Hour,
			Schedule:  30 * time.Minute,
		},
		Retention: 24 * time.Hour,
	}
}

func TestSyncView(t *testing.T) {
	client := &fakeClient{}

	err := syncView(context.Background(), client, "v", "t",
		eventsView(t))

	require.NoError(t, err)
	require.Len(t, client.execs, 4)
	assert.Equal(t, [][]string{
		{
			"CREATE MATERIALIZED VIEW v " +
				"WITH (timescaledb.continuous, " +
				"timescaledb.create_group_indexes = false) AS " +
				"SELECT time_bucket(3600000::BIGINT, ts) AS bucket, " +
				"resource_id, count(*) AS total " +
				"FROM t GROUP BY time_bucket(3600000::BIGINT, ts), " +
				"resource_id WITH NO DATA",
		},
		{
			"ALTER MATERIALIZED VIEW v " +
				"SET (timescaledb.materialized_only = true)",
			"SELECT remove_continuous_aggregate_policy('v', " +
				"if_exists => TRUE)",
			"SELECT add_continuous_aggregate_policy('v', " +
				"start_offset => NULL, end_offset => 3600000::BIGINT, " +
				"schedule_interval => INTERVAL '1800000 milliseconds')",
			"SELECT remove_retention_policy('v', if_exists => TRUE)",
			"SELECT add_retention_policy('v', 86400000::BIGINT)",
		},
	}, [][]string{client.execs[0], client.execs[3]})
	assert.Equal(t, []string{"CREATE INDEX ON v (resource_id, bucket)"},
		client.execs[1])
	assert.Contains(t, client.execs[2][0],
		"CALL refresh_continuous_aggregate('v', ")
}

func TestCreateViewOfParent(t *testing.T) {
	view := eventsView(t)
	view.Parent = "t.5m"

	got := createViewStmt("v", "t_5m", view)

	assert.Equal(t, "CREATE MATERIALIZED VIEW v "+
		"WITH (timescaledb.continuous, "+
		"timescaledb.create_group_indexes = false) AS "+
		"SELECT time_bucket(3600000::BIGINT, bucket) AS bucket, "+
		"resource_id, sum(total)::BIGINT AS total FROM t_5m "+
		"GROUP BY time_bucket(3600000::BIGINT, bucket), resource_id "+
		"WITH NO DATA", strings.Join(strings.Fields(got), " "))
}

func TestSyncViewExisting(t *testing.T) {
	client := &fakeClient{exists: true}

	err := syncView(context.Background(), client, "v", "t",
		eventsView(t))

	require.NoError(t, err)
	require.Len(t, client.execs, 1)
	assert.Contains(t, client.execs[0][0], "ALTER MATERIALIZED VIEW v")
}

func TestSyncViewRealTimeNoPolicies(t *testing.T) {
	client := &fakeClient{}
	view := eventsView(t)
	view.RealTime = true
	view.Refresh = RefreshPolicy{}
	view.Retention = 0

	err := syncView(context.Background(), client, "v", "t", view)

	require.NoError(t, err)
	require.Len(t, client.execs, 4)
	assert.Equal(t, []string{
		"ALTER MATERIALIZED VIEW v " +
			"SET (timescaledb.materialized_only = false)",
		"SELECT remove_continuous_aggregate_policy('v', " +
			"if_exists => TRUE)",
		"SELECT remove_retention_policy('v', if_exists => TRUE)",
	}, client.execs[3])
	assert.Contains(t, client.execs[2][0],
		"CALL refresh_continuous_aggregate('v', NULL, ")
}

func TestSyncViewError(t *testing.T) {
	client := &fakeClient{err: errors.New("boom")}

	err := syncView(context.Background(), client, "v", "t",
		eventsView(t))

	require.ErrorContains(t, err, "create view v: boom")
}

func TestNewViewBucket(t *testing.T) {
	view := eventsView(t)
	view.Bucket = 0

	_, err := NewView[struct{}](context.Background(), nil, view)

	require.ErrorIs(t, err, errBucket)
}
