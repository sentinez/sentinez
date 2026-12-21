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

package query

import (
	"fmt"
	"strings"
)

const _unionAll = " UNION ALL "

// The counts of the values of fields are rows of three columns: field, value
// and total. The row whose field is empty holds the number of rows.

// RankValues ranks the rows of counts, queries of such columns: the values
// of each field, the most frequent first, the empty ones left out. Its last
// argument, after those of counts, is the number of values kept per field.
func RankValues(counts []string) string {
	return fmt.Sprintf(`
		SELECT field, value, total
		FROM (
			SELECT field, value, total,
				row_number() OVER (
					PARTITION BY field ORDER BY total DESC, value
				) AS pos
			FROM (%s) AS counts
			WHERE field = '' OR value <> ''
		) AS ranked
		WHERE pos <= ?
		ORDER BY field, pos
	`, strings.Join(counts, _unionAll))
}

// RowCount the columns counting the rows, whatever their values.
func RowCount() []string {
	return []string{"'' AS field", "'' AS value", "count(*) AS total"}
}

// ScalarField a field of one value per row.
type ScalarField struct {
	Name string
	// Expr its value, Text the same cast to text.
	Expr string
	Text string
}

// ScalarCounts the columns counting the values of fields, of rows grouped
// by ScalarSets.
func ScalarCounts(fields []ScalarField) []string {
	names := make([]string, 0, len(fields))
	values := make([]string, 0, len(fields))
	for _, field := range fields {
		names = append(names, fmt.Sprintf("WHEN GROUPING(%s) = 0 THEN '%s'",
			field.Expr, field.Name))
		values = append(values, field.Text)
	}

	return []string{
		fmt.Sprintf("CASE %s ELSE '' END AS field", strings.Join(names, " ")),
		fmt.Sprintf("COALESCE(%s, '') AS value", strings.Join(values, ", ")),
		"count(*) AS total",
	}
}

// ScalarSets the GROUP BY of ScalarCounts, in one scan of the rows: a
// grouping set per field, then the one of every row.
func ScalarSets(fields []ScalarField) string {
	sets := make([]string, 0, len(fields)+1)
	for _, field := range fields {
		sets = append(sets, "("+field.Expr+")")
	}
	sets = append(sets, "()")

	return fmt.Sprintf("GROUPING SETS (%s)", strings.Join(sets, ", "))
}

// ElementCounts the columns counting the elements of rows joined to the
// Lateral of FieldElements, grouped by ElementGroup.
func ElementCounts() []string {
	return []string{
		"elements.field",
		"COALESCE(elements.element, '') AS value",
		"count(*) AS total",
	}
}

// ElementGroup the GROUP BY of ElementCounts.
func ElementGroup() []string {
	return []string{"elements.field", "elements.element"}
}

// FieldElements selects the distinct elements of an array of the row, with
// the name of its field: unnested its elements, a row each, and text the
// column element cast to text.
func FieldElements(name, unnested, text string) string {
	return fmt.Sprintf(
		"SELECT '%s' AS field, %s AS element FROM (%s) AS distinct_elements",
		name, text, DistinctElements(unnested))
}

// DistinctElements selects the distinct values of unnested, the elements of
// an array, as element.
func DistinctElements(unnested string) string {
	return fmt.Sprintf("SELECT DISTINCT %s AS element", unnested)
}

// Lateral the table elements of the rows of selects, for each row it is
// joined to.
func Lateral(selects ...string) string {
	return fmt.Sprintf("LATERAL (%s) AS elements",
		strings.Join(selects, _unionAll))
}
