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
	"strings"
	"time"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	"github.com/sentinez/common/szstorage/dbx/query"
)

// syncHypertable runs the statements of hypertableStmts in one round
// trip, as a single implicit transaction.
func syncHypertable(ctx context.Context, client dbx.Conn,
	tableName dbx.Table, ht Hypertable) error {

	stmts := hypertableStmts(tableName, ht)

	// no arguments: pgx sends it with the simple protocol, which allows
	// several statements.
	if _, err := client.Exec(ctx, strings.Join(stmts, ";")); err != nil {
		return fmt.Errorf("sync hypertable %s: %w", tableName, err)
	}

	return nil
}

// hypertableStmts the statements creating, or migrating, the hypertable
// tableName described by ht, normalized: its table and columns, then the
// hypertable, then its key and indexes, then its compression and retention
// policies.
func hypertableStmts(tableName dbx.Table, ht Hypertable) []string {
	table := tableName.String()
	stmts := make([]string, 0, 13+len(ht.Schema.Columns)+
		len(ht.Schema.Indexes))
	stmts = append(stmts,
		query.CreateTimescale(),
		postgres.CreateKeylessTable(tableName, ht.Schema),
	)

	for _, column := range ht.Schema.Columns {
		stmts = append(stmts, postgres.AddColumn(tableName, column))
	}

	stmts = append(stmts, query.DropPrimaryKey(table))
	stmts = append(stmts, chunkStmts(tableName, ht)...)
	stmts = append(stmts, query.CreateTimeKey(table, ht.TimeColumn))

	for _, index := range ht.Schema.Indexes {
		stmts = append(stmts, postgres.CreateIndex(tableName, index))
	}

	stmts = append(stmts, compressionStmts(tableName, ht)...)

	return append(stmts,
		retentionStmts(tableName, ht.Retention, ht.kind)...)
}

// compressionStmts sets the compression, and its policy, of the hypertable
// tableName: no policy when ht compresses none, its compressed chunks stay.
func compressionStmts(tableName dbx.Table, ht Hypertable) []string {
	table := tableName.String()
	stmts := []string{query.RemoveCompressionPolicy(table)}
	if ht.Compression.After <= 0 {
		return stmts
	}

	return append(stmts,
		query.SetCompression(table, ht.Compression.SegmentBy,
			ht.TimeColumn),
		query.AddCompressionPolicy(table,
			ht.kind.interval(ht.Compression.After)))
}

// chunkStmts turns tableName into a hypertable chunked by the time
// column of ht, with its now function when it is a millisTime one.
func chunkStmts(tableName dbx.Table, ht Hypertable) []string {
	table := tableName.String()
	chunk := ht.kind.interval(ht.ChunkInterval)
	stmts := []string{
		query.CreateHypertable(table, ht.TimeColumn, chunk),
		query.SetChunkInterval(table, chunk),
	}

	if ht.kind != millisTime {
		return stmts
	}

	return append(stmts,
		query.CreateNowFunction(table),
		query.SetNowFunction(table),
	)
}

// retentionStmts sets the retention policy of the hypertable, or the
// continuous aggregate, name: none when retention is zero.
func retentionStmts(name dbx.Table, retention time.Duration,
	kind timeKind) []string {

	stmts := []string{query.RemoveRetentionPolicy(name.String())}
	if retention <= 0 {
		return stmts
	}

	return append(stmts, query.AddRetentionPolicy(
		name.String(), kind.interval(retention)))
}
