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

package chart

import (
	"cmp"
	"slices"
)

// Fold the rows of a series per key, all of them with a value, as those of a
// chart: the limit keys of the greatest totals keep their series, the others
// make the one of the other values.
func Fold(rows []*Row, limit int) *Rows {
	keys := topKeys(rows, limit)
	folded := &Rows{Keys: keys, Rows: make([]*Row, 0, len(rows))}
	others := map[int64]*Row{}

	for _, row := range rows {
		if slices.Contains(keys, *row.Key) {
			folded.Rows = append(folded.Rows, row)
			continue
		}

		other, ok := others[row.Millis]
		if !ok {
			other = &Row{Millis: row.Millis, Value: new(float64)}
			others[row.Millis] = other
			folded.Rows = append(folded.Rows, other)
		}
		*other.Value += *row.Value
	}

	return folded
}

// topKeys the limit keys of the greatest totals of rows, the greatest first.
func topKeys(rows []*Row, limit int) []string {
	totals := map[string]float64{}
	for _, row := range rows {
		totals[*row.Key] += *row.Value
	}

	keys := make([]string, 0, len(totals))
	for key := range totals {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Or(cmp.Compare(totals[b], totals[a]), cmp.Compare(a, b))
	})

	return keys[:min(limit, len(keys))]
}
