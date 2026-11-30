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
	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
)

// _noBucket the bucket of the rows of a chart not over time.
const _noBucket = "0::BIGINT"

// _float the type every value is read in.
const _float = "::DOUBLE PRECISION"

// grouped b, its rows split by the values of field, and the SQL of the
// value of a row, NULL when empty. A row of an Array field is one per
// distinct element.
func grouped(b sq.SelectBuilder,
	field eventsql.Field) (sq.SelectBuilder, string) {
	if !field.IsArray() {
		return b, "NULLIF((" + field.Expr + ")::TEXT, '')"
	}

	return b.CrossJoin("LATERAL (SELECT DISTINCT unnest(" + field.Expr +
		")::TEXT AS element) AS elements"), "NULLIF(elements.element, '')"
}

// topQuery selects the limit values of the group of st of the greatest
// value, the greatest first, among the rows of src.
func topQuery(src *source, st *statement) sq.SelectBuilder {
	b, value := grouped(src.rows, *st.group)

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
	b, value := src.rows, sq.Expr("''::TEXT")
	if st.group != nil {
		var expr string
		b, expr = grouped(b, *st.group)
		value = sq.Expr("CASE WHEN "+expr+" = ANY(?) THEN "+expr+" END", top)
		if st.group.IsArray() {
			b = b.Where(sq.Expr(expr+" = ANY(?)", top))
		}
	}

	return b.Column(src.bucket).
		Column(value).
		Column("("+src.agg+")"+_float).
		GroupBy("1", "2")
}
