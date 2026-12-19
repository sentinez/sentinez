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

package dbx

// The timestamp columns of a Schema that names none.
const (
	DefaultCreatedAt = "created_at"
	DefaultUpdatedAt = "updated_at"
)

// Schema describes a table. On startup the table is created, then the
// missing columns are added in order, then the indexes are created; the
// id column and the CreatedAt and UpdatedAt timestamp columns are always
// present.
type Schema struct {
	Table   Table
	Columns []Column
	Indexes []Index
	// CreatedAt names the creation time column, DefaultCreatedAt when
	// empty: the generated model constant, e.g. owner_created_at.
	CreatedAt string
	// UpdatedAt names the last update time column, DefaultUpdatedAt when
	// empty.
	UpdatedAt string
}

// CreatedAtColumn the name of the creation time column of s.
func (s Schema) CreatedAtColumn() string {
	if s.CreatedAt == "" {
		return DefaultCreatedAt
	}

	return s.CreatedAt
}

// UpdatedAtColumn the name of the last update time column of s.
func (s Schema) UpdatedAtColumn() string {
	if s.UpdatedAt == "" {
		return DefaultUpdatedAt
	}

	return s.UpdatedAt
}

// ColumnNames the names of the columns of s, in order.
func (s Schema) ColumnNames() []string {
	names := make([]string, len(s.Columns))
	for i, column := range s.Columns {
		names[i] = column.Name
	}

	return names
}

// Column a typed column of a Schema; MemIndex also indexes it in the
// in-memory table of platform/memdb.
type Column struct {
	Name     string
	Type     ColumnType
	MemIndex bool
}

// ColumnType the type of the values of a column, the same on every
// platform: Dialect.SQLType names it in the database.
type ColumnType string

const (
	// Timestamp an instant.
	Timestamp ColumnType = "timestamp"
	// Interval scans into a time.Duration.
	Interval ColumnType = "interval"
	Text     ColumnType = "text"
	TextArr  ColumnType = "text[]"
	IntArr   ColumnType = "int32[]"
	ByteA    ColumnType = "bytes"
	Int4     ColumnType = "int32"
	Int8     ColumnType = "int64"
	Float4   ColumnType = "float32"
	Float8   ColumnType = "float64"
	Bool     ColumnType = "bool"
	// JSONB a JSON document, searched by Dialect.JSONContains.
	JSONB ColumnType = "json"
)

// Index an index of a Schema over Column, or over Columns when set.
type Index struct {
	// Column the indexed column; ignored when Columns is set.
	Column string
	// Columns the indexed columns, in order: a composite index.
	Columns []string
	Method  IndexMethod
	// Unique refuses two rows with the same indexed values: the write gets
	// szerror.ErrAlreadyExists. Named apart from a plain index on the same
	// columns, which an existing table keeps.
	Unique bool
	// Where the SQL predicate of a partial index, the rows it holds;
	// all rows when empty. A constant of the code, never user input,
	// written in SQL every platform reads.
	Where string
}

// ColumnNames the indexed columns of i, in order: Columns, else Column.
func (i Index) ColumnNames() []string {
	if len(i.Columns) > 0 {
		return i.Columns
	}

	return []string{i.Column}
}

// IndexMethod what an index serves; each platform picks its access
// method.
type IndexMethod string

const (
	// BTree serves equality and ranges.
	BTree IndexMethod = "btree"
	// GIN indexes the keys and values of a JSONB column, it serves
	// Dialect.JSONContains.
	GIN IndexMethod = "gin"
)
