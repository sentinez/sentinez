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

package postgres

import (
	"fmt"
	"strings"

	"github.com/sentinez/pkg/szstorage/dbx"
)

const (
	// the id column, then its constraint, then the timestamp columns.
	_createSchemaStmt = `
		CREATE TABLE IF NOT EXISTS %s (
			id TEXT %s,
			%s TIMESTAMPTZ NOT NULL DEFAULT (now() AT TIME ZONE 'UTC'),
			%s TIMESTAMPTZ NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')
		)
	`

	_addColumnStmt = `
		ALTER TABLE %s
		ADD COLUMN IF NOT EXISTS %s %s
	`

	// index name: <table>_<column>[_<column>...]_<method>_<suffix>, the
	// suffix idx, or key for a unique index
	_createIndexStmt = `
		CREATE %sINDEX IF NOT EXISTS %s_%s_%s_%s
		ON %s USING %s (%s)%s
	`
)

// _methods the access method of each index method.
var _methods = map[dbx.IndexMethod]string{
	dbx.BTree: "BTREE",
	dbx.GIN:   "GIN",
}

// CreateTable creates tableName of schema, id its primary key.
func CreateTable(tableName dbx.Table, schema dbx.Schema) string {
	return createTable(tableName, "PRIMARY KEY", schema)
}

// CreateKeylessTable creates tableName like CreateTable, without primary
// key: a hypertable, whose unique keys must hold its time column.
func CreateKeylessTable(tableName dbx.Table, schema dbx.Schema) string {
	return createTable(tableName, "NOT NULL", schema)
}

func createTable(tableName dbx.Table, idConstraint string,
	schema dbx.Schema) string {

	return fmt.Sprintf(_createSchemaStmt, tableName, idConstraint,
		schema.CreatedAtColumn(), schema.UpdatedAtColumn())
}

func AddColumn(tableName dbx.Table, column dbx.Column) string {
	return fmt.Sprintf(_addColumnStmt,
		tableName, column.Name, Dialect{}.SQLType(column.Type))
}

// CreateIndex creates the index of tableName, named after its columns.
func CreateIndex(tableName dbx.Table, index dbx.Index) string {
	method := _methods[index.Method]
	columns := index.ColumnNames()

	unique, suffix := "", "idx"
	if index.Unique {
		unique, suffix = "UNIQUE ", "key"
	}

	var where string
	if index.Where != "" {
		where = " WHERE " + index.Where
	}

	return fmt.Sprintf(_createIndexStmt, unique,
		tableName, strings.Join(columns, "_"), strings.ToLower(method), suffix,
		tableName, method, strings.Join(columns, ", "), where,
	)
}
