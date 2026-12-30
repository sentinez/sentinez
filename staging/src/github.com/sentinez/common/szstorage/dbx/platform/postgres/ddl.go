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
	"strings"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/query"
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

	return query.CreateTable(query.Table{
		Name:         tableName.String(),
		IdConstraint: idConstraint,
		CreatedAt:    schema.CreatedAtColumn(),
		UpdatedAt:    schema.UpdatedAtColumn(),
	})
}

func AddColumn(tableName dbx.Table, column dbx.Column) string {
	return query.AddColumn(tableName.String(), column.Name,
		Dialect{}.SQLType(column.Type))
}

// CreateIndex creates the index of tableName, named
// <table>_<column>[_<column>...]_<method>_<suffix>, the suffix idx, or key
// for a unique index.
func CreateIndex(tableName dbx.Table, index dbx.Index) string {
	columns := index.ColumnNames()
	method := _methods[index.Method]

	suffix := "idx"
	if index.Unique {
		suffix = "key"
	}

	parts := append([]string{tableName.String()}, columns...)
	parts = append(parts, strings.ToLower(method), suffix)

	return query.CreateIndex(query.Index{
		Name:    strings.Join(parts, "_"),
		Table:   tableName.String(),
		Method:  method,
		Columns: columns,
		Unique:  index.Unique,
		Where:   index.Where,
	})
}
