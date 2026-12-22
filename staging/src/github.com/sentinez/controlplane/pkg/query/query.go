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

// Package query writes the raw SQL of the control plane, a function per
// expression or statement: the repos assemble them with their builders. Their
// arguments are written in the SQL unescaped, so none may come from a
// request; the values are bound to the ? placeholders.
package query

import "fmt"

// CountRows the number of rows.
func CountRows() string {
	return "count(*)"
}

// CountGroups the number of groups of the query, on each of them, whatever
// its LIMIT.
func CountGroups() string {
	return "count(*) OVER ()"
}

// CountDistinct the number of distinct values of expr.
func CountDistinct(expr string) string {
	return fmt.Sprintf("count(DISTINCT %s)", expr)
}

// Average sum divided by count, NULL when count is zero.
func Average(sum, count string) string {
	return fmt.Sprintf("%s / NULLIF(%s, 0)", sum, count)
}

// AvgOrZero the average of column, 0 without rows.
func AvgOrZero(column string) string {
	return fmt.Sprintf("coalesce(avg(%s), 0)", column)
}

// MaxOrZero the maximum of column, 0 without rows.
func MaxOrZero(column string) string {
	return fmt.Sprintf("coalesce(max(%s), 0)", column)
}

// NullIfEmpty the text expr, NULL when empty.
func NullIfEmpty(expr string) string {
	return fmt.Sprintf("NULLIF(%s, '')", expr)
}

// NullIfNegative the number column, NULL when negative.
func NullIfNegative(column string) string {
	return When(column+" >= 0", column)
}

// When expr where condition holds, NULL elsewhere.
func When(condition, expr string) string {
	return fmt.Sprintf("CASE WHEN %s THEN %s END", condition, expr)
}
