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

package postgres

import (
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/sentinez/common/szstorage/dbx"
)

var _ dbx.Dialect = Dialect{}

// _types the PostgreSQL name of each column type.
var _types = map[dbx.ColumnType]string{
	dbx.Timestamp: "TIMESTAMPTZ",
	dbx.Interval:  "INTERVAL",
	dbx.Text:      "TEXT",
	dbx.TextArr:   "TEXT[]",
	dbx.IntArr:    "INTEGER[]",
	dbx.ByteA:     "BYTEA",
	dbx.Int4:      "INTEGER",
	dbx.Int8:      "BIGINT",
	dbx.Float4:    "REAL",
	dbx.Float8:    "DOUBLE PRECISION",
	dbx.Bool:      "BOOLEAN",
	dbx.JSONB:     "JSONB",
}

// _likeEscaper escapes the wildcards of a LIKE pattern.
var _likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// Dialect the SQL of PostgreSQL.
type Dialect struct{}

// Rebind implements dbx.Dialect: $n placeholders.
func (Dialect) Rebind(sql string) string {
	return sqlx.Rebind(sqlx.DOLLAR, sql)
}

// SQLType implements dbx.Dialect, a type of no name kept as it is.
func (Dialect) SQLType(t dbx.ColumnType) string {
	if name, ok := _types[t]; ok {
		return name
	}

	return string(t)
}

// Value implements dbx.Dialect: the strings are made text PostgreSQL
// accepts (see textValue).
func (Dialect) Value(v any) any {
	return textValue(v)
}

// Returning implements dbx.Dialect.
func (Dialect) Returning(columns ...string) string {
	return "RETURNING " + strings.Join(columns, ", ")
}

// Upsert implements dbx.Dialect.
func (Dialect) Upsert(key string,
	columns []string, updatedAt string) string {

	sets := []string{updatedAt + " = now() AT TIME ZONE 'UTC'"}
	for _, column := range columns {
		if column != key {
			sets = append(sets, column+" = EXCLUDED."+column)
		}
	}

	return "ON CONFLICT (" + key + ") DO UPDATE SET " +
		strings.Join(sets, ", ")
}

// ContainsFold implements dbx.Dialect with ILIKE.
func (Dialect) ContainsFold(column, substring string) (string, []any) {
	return column + " ILIKE ?",
		[]any{"%" + _likeEscaper.Replace(substring) + "%"}
}

// JSONContains implements dbx.Dialect with @>.
func (Dialect) JSONContains(column, document string) (string, []any) {
	return column + " @> ?::jsonb", []any{document}
}

// Now implements dbx.Dialect.
func (Dialect) Now() string {
	return "now()"
}

// After implements dbx.Dialect.
func (Dialect) After(d time.Duration) (string, []any) {
	return "now() + make_interval(secs => ?)", []any{d.Seconds()}
}

// With implements dbx.Dialect: a data modifying CTE.
func (Dialect) With(name string) string {
	return "WITH " + name + " AS (?)"
}
