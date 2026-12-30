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

package sqlb

import (
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
)

// The conditions and builders of squirrel, so a repository imports sqlb
// alone.
type (
	Eq         = sq.Eq
	And        = sq.And
	Or         = sq.Or
	Lt         = sq.Lt
	GtOrEq     = sq.GtOrEq
	Sqlizer    = sq.Sqlizer
	SelectStmt = sq.SelectBuilder
	InsertStmt = sq.InsertBuilder
	UpdateStmt = sq.UpdateBuilder
	DeleteStmt = sq.DeleteBuilder
)

// Expr an SQL expression with ? placeholders.
func Expr(sql string, args ...any) Sqlizer {
	return sq.Expr(sql, args...)
}

// Select the SELECT of columns.
func Select(columns ...string) SelectStmt {
	return sq.Select(columns...)
}

// Insert the INSERT into table.
func Insert(table dbx.Table) InsertStmt {
	return sq.Insert(table.String())
}

// Delete the DELETE from table.
func Delete(table dbx.Table) DeleteStmt {
	return sq.Delete(table.String())
}

// ContainsFold holds when column contains substring, whatever the case.
func ContainsFold(d dbx.Dialect, column, substring string) Sqlizer {
	sql, args := d.ContainsFold(column, substring)

	return sq.Expr(sql, args...)
}

// JSONContains holds when the JSON column contains document.
func JSONContains(d dbx.Dialect, column, document string) Sqlizer {
	sql, args := d.JSONContains(column, document)

	return sq.Expr(sql, args...)
}

// After the instant ttl from now, by the clock of the database.
func After(d dbx.Dialect, ttl time.Duration) Sqlizer {
	sql, args := d.After(ttl)

	return sq.Expr(sql, args...)
}
