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
	"fmt"
	"os"
	"testing"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _day = 24 * time.Hour

func compressedEvents() dbx.TimeSeries {
	return dbx.TimeSeries{
		Schema: dbx.Schema{
			Table: dbx.Table(fmt.Sprintf("compress_%d",
				time.Now().UnixNano())),
			Columns: []dbx.Column{
				{Name: "id", Type: dbx.Text},
				{Name: "resource_id", Type: dbx.Text},
				{Name: "ts", Type: dbx.Int8},
			},
		},
		TimeColumn:  "ts",
		Partition:   _day,
		Compression: dbx.Compression{After: _day, SegmentBy: "resource_id"},
	}
}

// liveEvents a table of compressedEvents, dropped after t, and the
// connection to its database.
func liveEvents(t *testing.T) (eventstore.Source, dbx.TimeSeries, *pgx.Conn) {
	t.Helper()

	ctx, ts := context.Background(), compressedEvents()
	src, err := New(dbxtest.LiveConfig(t)).Open(ctx, ts)
	require.NoError(t, err)

	conn, err := pgx.Connect(ctx, os.Getenv("SZ_TEST_PG_URI"))
	require.NoError(t, err)
	t.Cleanup(func() {
		table := src.Table().Name.String()
		_, err := conn.Exec(ctx, "DROP TABLE "+table+
			"; DROP FUNCTION "+table+"_now")
		assert.NoError(t, err)
		assert.NoError(t, conn.Close(ctx))
	})

	return src, ts, conn
}

// eventRows the rows of n events of two resources, a second apart from at,
// their ids prefixed by prefix.
func eventRows(prefix string, n int, at time.Time) [][]any {
	rows := make([][]any, 0, n)
	for i := range n {
		rows = append(rows, []any{
			fmt.Sprintf("%s_%d", prefix, i), fmt.Sprintf("rsrc_%d", i%2),
			at.Add(time.Duration(i) * time.Second).UnixMilli(),
		})
	}

	return rows
}

func countOf(t *testing.T, conn *pgx.Conn, query string, args ...any) int {
	t.Helper()

	var n int
	require.NoError(t,
		conn.QueryRow(context.Background(), query, args...).Scan(&n))

	return n
}

// runCompression runs the compression policy of table, whose job may be
// running already, then checks no row is left uncompressed.
func runCompression(t *testing.T, conn *pgx.Conn, table string) {
	t.Helper()

	var job int
	require.NoError(t, conn.QueryRow(context.Background(),
		"SELECT job_id FROM timescaledb_information.jobs "+
			"WHERE hypertable_name = $1 "+
			"AND proc_name = 'policy_compression'", table).Scan(&job))

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		_, err := conn.Exec(context.Background(),
			fmt.Sprintf("CALL run_job(%d)", job))
		assert.NoError(c, err)
		assert.Zero(c, uncompressed(t, conn, table))
	}, time.Minute, 100*time.Millisecond)
}

// uncompressed the rows of the compressible chunks of table that are not.
func uncompressed(t *testing.T, conn *pgx.Conn, table string) int {
	t.Helper()

	rows, err := conn.Query(context.Background(),
		"SELECT show_chunks($1::regclass, older_than => $2::BIGINT)::TEXT",
		table, time.Now().Add(-_day).UnixMilli())
	require.NoError(t, err)
	chunks, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	require.NotEmpty(t, chunks)

	total := 0
	for _, chunk := range chunks {
		// ONLY leaves out the compressed rows
		total += countOf(t, conn, "SELECT count(*) FROM ONLY "+chunk)
	}

	return total
}

// TestLiveCompression: the events of a compressed chunk are read and
// deleted, the late ones are written, once, then compressed too, and the
// table is synced again.
func TestLiveCompression(t *testing.T) {
	ctx := context.Background()
	src, ts, conn := liveEvents(t)
	table := src.Table().Name.String()
	columns := []string{"id", "resource_id", "ts"}
	old := time.Now().Truncate(_day).Add(-5*_day + time.Hour)
	stored, late := eventRows("evt", 3000, old), eventRows("late", 500, old)

	require.NoError(t, src.Insert(ctx, columns, stored))
	runCompression(t, conn, table)

	mixed := append(append([][]any{}, late...), stored[:500]...)
	for range 2 { // the second time is a redelivery
		require.NoError(t, src.Insert(ctx, columns, mixed))
		assert.Equal(t, 3500, countOf(t, conn,
			"SELECT count(*) FROM "+table))
	}
	assert.Equal(t, 500, uncompressed(t, conn, table))

	runCompression(t, conn, table)
	require.NoError(t, src.Insert(ctx, columns, mixed))
	require.NoError(t, src.Delete(ctx, "late_7"))
	assert.Equal(t, 3499, countOf(t, conn, "SELECT count(*) FROM "+table))

	ts.Schema.Columns = append(ts.Schema.Columns,
		dbx.Column{Name: "added", Type: dbx.Text})
	ts.Schema.Indexes = []dbx.Index{{Column: "ts", Method: dbx.BTree}}
	src, err := New(dbxtest.LiveConfig(t)).Open(ctx, ts)
	require.NoError(t, err)

	var resource string
	require.NoError(t, src.Row(ctx, sq.Select("resource_id").From(table).
		Where(sq.Eq{"id": "late_8"}).PlaceholderFormat(sq.Dollar),
		func(row dbx.Row) error { return row.Scan(&resource) }))
	assert.Equal(t, "rsrc_0", resource)
}
