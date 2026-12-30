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

package chartquery

import (
	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/query"
)

// grouped b, its rows split by the values of field, and the SQL of the
// value of a row, NULL when empty. A row of an Array field is one per
// distinct element.
func grouped(b sq.SelectBuilder, d es.Dialect,
	field eventsql.Field) (sq.SelectBuilder, string) {
	if !field.IsArray() {
		return b, query.NullIfEmpty(d.Cast("("+field.Expr+")", dbx.Text))
	}

	table, value := d.Elements(field.Expr)

	return b.CrossJoin(table), value
}

// topQuery selects the limit values of the group of st of the greatest
// value, the greatest first, among the rows of src.
func topQuery(src *source, st *statement) sq.SelectBuilder {
	b, value := grouped(src.rows, src.dialect, *st.group)

	return b.Columns(value).
		Where(value+" IS NOT NULL").
		GroupBy("1").
		OrderBy(src.agg+" DESC NULLS LAST", "1").
		Limit(uint64(st.limit)) //nolint:gosec // bounded by chart.Plan
}

// seriesQuery selects, per bucket then series, the value of the rows of
// src. The series are
// those of top, then NULL, the other values; just the one of an empty
// value without a group, and no other one for an Array group, whose rows
// count in several of them.
func seriesQuery(src *source, st *statement,
	top []string) sq.SelectBuilder {
	d := src.dialect
	b, value := src.rows, sq.Expr(d.Cast("''", dbx.Text))
	if st.group != nil {
		var expr string
		b, expr = grouped(b, d, *st.group)
		in := d.Has("?", expr)
		value = sq.Expr(query.When(in, expr), top)
		if st.group.IsArray() {
			b = b.Where(sq.Expr(in, top))
		}
	}

	return b.Column(src.bucket).
		Column(value).
		Column(floatOf(d)("("+src.agg+")")).
		GroupBy("1", "2")
}
