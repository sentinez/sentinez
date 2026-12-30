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

package query

import (
	"fmt"
	"strings"
)

// The intervals and times below are SQL literals, of the type of the time
// column.

// CreateTimescale creates the TimescaleDB extension, when missing.
func CreateTimescale() string {
	return `CREATE EXTENSION IF NOT EXISTS timescaledb`
}

// DropPrimaryKey drops the primary key of table: the one of a plain table,
// on id, prevents creating the hypertable; CreateTimeKey replaces it.
func DropPrimaryKey(table string) string {
	return fmt.Sprintf(`
		ALTER TABLE %[1]s
		DROP CONSTRAINT IF EXISTS %[1]s_pkey
	`, table)
}

// CreateTimeKey creates the unique key (id, timeColumn) of table, named
// <table>_id_<timeColumn>_key.
func CreateTimeKey(table, timeColumn string) string {
	return fmt.Sprintf(`
		CREATE UNIQUE INDEX IF NOT EXISTS %[1]s_id_%[2]s_key
		ON %[1]s (id, %[2]s)
	`, table, timeColumn)
}

// CreateHypertable makes table a hypertable, in chunks of chunkInterval of
// timeColumn. migrate_data moves the rows of a plain table into chunks; no
// default index on the time column, the Schema indexes it.
func CreateHypertable(table, timeColumn, chunkInterval string) string {
	return fmt.Sprintf(`
		SELECT create_hypertable('%s', by_range('%s', %s),
			if_not_exists => TRUE,
			migrate_data => TRUE,
			create_default_indexes => FALSE)
	`, table, timeColumn, chunkInterval)
}

// SetChunkInterval sets the interval of the next chunks of table.
func SetChunkInterval(table, chunkInterval string) string {
	return fmt.Sprintf(`SELECT set_chunk_time_interval('%s', %s)`,
		table, chunkInterval)
}

// CreateNowFunction creates <table>_now, the current time in milliseconds:
// the policies of a hypertable of integer time need it.
func CreateNowFunction(table string) string {
	return fmt.Sprintf(`
		CREATE OR REPLACE FUNCTION %s_now() RETURNS BIGINT
		LANGUAGE SQL STABLE
		AS $$ SELECT (EXTRACT(EPOCH FROM now()) * 1000)::BIGINT $$
	`, table)
}

// SetNowFunction makes the policies of table read the time from the
// function of CreateNowFunction.
func SetNowFunction(table string) string {
	return fmt.Sprintf(`
		SELECT set_integer_now_func('%[1]s', '%[1]s_now',
			replace_if_exists => TRUE)
	`, table)
}

// RemoveRetentionPolicy removes the retention policy of relation, a
// hypertable or a view. A policy is removed then added again, so a change
// applies.
func RemoveRetentionPolicy(relation string) string {
	return fmt.Sprintf(`
		SELECT remove_retention_policy('%s', if_exists => TRUE)
	`, relation)
}

// AddRetentionPolicy drops the rows of relation older than dropAfter.
func AddRetentionPolicy(relation, dropAfter string) string {
	return fmt.Sprintf(`SELECT add_retention_policy('%s', %s)`,
		relation, dropAfter)
}

// SetCompression makes the chunks of table compressible: the rows of a
// segmentBy value are stored together, the latest of timeColumn first. The
// chunks compressed already keep theirs.
//
// The id of the unique key is in neither, which TimescaleDB warns of: it
// finds the chunk's rows of an id by a bloom filter then.
func SetCompression(table, segmentBy, timeColumn string) string {
	return fmt.Sprintf(`
		ALTER TABLE %s SET (timescaledb.compress,
			timescaledb.compress_segmentby = '%s',
			timescaledb.compress_orderby = '%s DESC')
	`, table, segmentBy, timeColumn)
}

// RemoveCompressionPolicy removes the compression policy of table. A policy
// is removed then added again, so a change applies.
func RemoveCompressionPolicy(table string) string {
	return fmt.Sprintf(`
		SELECT remove_compression_policy('%s', if_exists => TRUE)
	`, table)
}

// AddCompressionPolicy compresses the chunks of table whose rows are all
// older than compressAfter, again when rows were added to them since.
func AddCompressionPolicy(table, compressAfter string) string {
	return fmt.Sprintf(`SELECT add_compression_policy('%s', %s)`,
		table, compressAfter)
}

// View a continuous aggregate to create.
type View struct {
	Name string
	// Source the hypertable, or the view, it aggregates.
	Source string
	// Columns the selected expressions, with their aliases.
	Columns []string
	// GroupBy the expressions grouped by, the time bucket first.
	GroupBy []string
}

// CreateView creates v, empty: WITH DATA would materialize the bucket in
// progress, hiding its next rows from a real time view until refreshed.
// RefreshView materializes the complete ones.
func CreateView(v View) string {
	return fmt.Sprintf(`
		CREATE MATERIALIZED VIEW %s
		WITH (timescaledb.continuous,
			timescaledb.create_group_indexes = false) AS
		SELECT %s
		FROM %s
		GROUP BY %s
		WITH NO DATA
	`, v.Name, strings.Join(v.Columns, ", "), v.Source,
		strings.Join(v.GroupBy, ", "))
}

// CreateViewIndex indexes view by column, then by bucketColumn.
func CreateViewIndex(view, column, bucketColumn string) string {
	return fmt.Sprintf(`CREATE INDEX ON %s (%s, %s)`,
		view, column, bucketColumn)
}

// SetRealTime sets whether view also aggregates the rows not materialized
// yet, or only shows its refreshed buckets.
func SetRealTime(view string, realTime bool) string {
	return fmt.Sprintf(`
		ALTER MATERIALIZED VIEW %s
		SET (timescaledb.materialized_only = %t)
	`, view, !realTime)
}

// RemoveRefreshPolicy removes the refresh policy of view. A policy is
// removed then added again, so a change applies.
func RemoveRefreshPolicy(view string) string {
	return fmt.Sprintf(`
		SELECT remove_continuous_aggregate_policy('%s',
			if_exists => TRUE)
	`, view)
}

// RefreshPolicy refreshes, every Schedule, the buckets of View from now -
// StartOffset to now - EndOffset.
type RefreshPolicy struct {
	View string
	// StartOffset NULL for all the older buckets.
	StartOffset string
	EndOffset   string
	Schedule    string
}

// AddRefreshPolicy adds p to its view.
func AddRefreshPolicy(p RefreshPolicy) string {
	return fmt.Sprintf(`
		SELECT add_continuous_aggregate_policy('%s',
			start_offset => %s,
			end_offset => %s,
			schedule_interval => %s)
	`, p.View, p.StartOffset, p.EndOffset, p.Schedule)
}

// RefreshView materializes the buckets of view held in [from, to), NULL an
// unbounded end.
func RefreshView(view, from, to string) string {
	return fmt.Sprintf(`CALL refresh_continuous_aggregate('%s', %s, %s)`,
		view, from, to)
}
