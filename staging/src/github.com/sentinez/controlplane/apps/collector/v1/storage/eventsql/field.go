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

package eventsql

import (
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/eventfilter"
)

// Field a field of the events their top values count and a Match filters.
type Field struct {
	eventfilter.Field
	// Expr the SQL of its value, a column or an expression of the row:
	// written in the query, it must not come from a request. It is of the
	// Type of the field: a Match compares its value in that type, so the
	// index of the column serves.
	Expr string
}

// Column the Field of a TEXT column.
func Column(name string) Field {
	return Expression(name, dbx.Text, name)
}

// TypedColumn the Field of a column of type typ.
func TypedColumn(name string, typ dbx.ColumnType) Field {
	return Expression(name, typ, name)
}

// Expression the Field named name of an expression of type typ.
func Expression(name string, typ dbx.ColumnType, expr string) Field {
	return Field{
		Field: eventfilter.Field{Name: name, Type: typ},
		Expr:  expr,
	}
}

// Field the field of cols named name, an eventfilter.ErrUnknownField when
// none.
func (cols Columns) Field(name string) (Field, error) {
	for _, field := range cols.Fields {
		if field.Name == name {
			return field, nil
		}
	}

	return Field{}, fmt.Errorf("%w %q", eventfilter.ErrUnknownField, name)
}

// _likeEscaper escapes the wildcards of a LIKE pattern, by a backslash.
var _likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// condition the SQL condition of m on field: how its value, typed, compares
// to the one of the column, or is one of its elements.
func condition(m eventfilter.Match, field Field,
	d es.Dialect) (sq.Sqlizer, error) {
	value, err := m.ValueOf(field.Field)
	if err != nil {
		return nil, err
	}

	expr := "(" + field.Expr + ")"
	switch m.Op {
	case eventfilter.OpNe:
		// an event without the field does not hold the value either
		return sq.Expr("COALESCE(NOT ("+
			equals(field, d)+"), TRUE)", value), nil
	case eventfilter.OpGte:
		return sq.Expr(expr+" >= ?", value), nil
	case eventfilter.OpLte:
		return sq.Expr(expr+" <= ?", value), nil
	case eventfilter.OpContains:
		return like(d.Cast(expr, dbx.Text), "%"+likeOf(m.Value)+"%"), nil
	case eventfilter.OpPrefix:
		return like(d.Cast(expr, dbx.Text), likeOf(m.Value)+"%"), nil
	case eventfilter.OpCIDR:
		return sq.Expr(d.InNetwork(d.Cast(expr, dbx.Text), "?"), value), nil
	default:
		return sq.Expr(equals(field, d), value), nil
	}
}

// equals the SQL of field, or one of its elements, being the placeholder.
func equals(field Field, d es.Dialect) string {
	if field.IsArray() {
		return d.Has(field.Expr, "?")
	}

	return "(" + field.Expr + ") = ?"
}

// like the condition of the text expr matching pattern, in lower case.
func like(expr, pattern string) sq.Sqlizer {
	return sq.Expr("LOWER("+expr+") LIKE ?", pattern)
}

// likeOf value in a LIKE pattern: itself, in lower case.
func likeOf(value string) string {
	return _likeEscaper.Replace(strings.ToLower(value))
}
