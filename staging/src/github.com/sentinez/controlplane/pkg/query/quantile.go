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
	"strconv"
	"strings"
)

// IsAtMost 1 when expr is at most bound, else 0: its sum counts them.
func IsAtMost(expr string, bound int64) string {
	return fmt.Sprintf("CASE WHEN (%s) <= %d THEN 1 ELSE 0 END", expr, bound)
}

// Bucket a cumulative count: Count the SQL of the number of values of at
// most Bound.
type Bucket struct {
	Bound int64
	Count string
}

// Quantile a quantile to read from cumulative counts.
type Quantile struct {
	// Q the quantile, in [0, 1].
	Q float64
	// Count, Min and Max the SQL of those of all the values.
	Count string
	Min   string
	Max   string
	// Buckets by increasing Bound.
	Buckets []Bucket
}

// InterpolateQuantile the value of q, interpolated linearly inside the
// bucket the Q-th value falls in: from the min to the first bound, and from
// the last bound to the max. It is kept between the min and the max, NULL
// without values.
func InterpolateQuantile(q Quantile) string {
	rank := fmt.Sprintf("(%s * %s)",
		strconv.FormatFloat(q.Q, 'f', -1, 64), q.Count)

	whens := make([]string, 0, len(q.Buckets)+2)
	whens = append(whens, fmt.Sprintf("WHEN %s = 0 THEN NULL", q.Count))

	prevBound, prevCount := q.Min, "0"
	for _, b := range q.Buckets {
		bound := strconv.FormatInt(b.Bound, 10)
		whens = append(whens, fmt.Sprintf("WHEN %s >= %s THEN %s",
			b.Count, rank,
			interpolate(prevBound, bound, prevCount, b.Count, rank)))
		prevBound, prevCount = bound, b.Count
	}
	whens = append(whens,
		"ELSE "+interpolate(prevBound, q.Max, prevCount, q.Count, rank))

	return fmt.Sprintf("LEAST(GREATEST(CASE %s END, %s), %s)",
		strings.Join(whens, " "), q.Min, q.Max)
}

// interpolate the value of rank in a bucket from lo to hi, holding the
// values of the ranks from below to upto.
func interpolate(lo, hi, below, upto, rank string) string {
	return fmt.Sprintf(
		"%[1]s + (%[2]s - %[1]s) * (%[5]s - %[3]s) / NULLIF(%[4]s - %[3]s, 0)",
		lo, hi, below, upto, rank)
}
