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
	"strconv"
	"strings"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
)

// The percentiles of a measure with Buckets are read from cumulative counts,
// as the le buckets of Prometheus: the column <field>_le_<bound> counts the
// values of at most bound. Being sums, they merge across the buckets of time
// and the groups of the views, as the other parts do.

// bucketPart the column of the views counting the values of field of at most
// bound.
func bucketPart(field eventsql.Field, bound int64) timescale.Aggregate {
	b := strconv.FormatInt(bound, 10)

	return timescale.Aggregate{
		Fn:   timescale.Sum,
		Expr: "CASE WHEN (" + field.Expr + ") <= " + b + " THEN 1 ELSE 0 END",
		As:   field.Name + "_le_" + b,
	}
}

// bucketParts the columns of the buckets of m, none without.
func bucketParts(m Measure) []timescale.Aggregate {
	parts := make([]timescale.Aggregate, 0, len(m.Buckets))
	for _, bound := range m.Buckets {
		parts = append(parts, bucketPart(m.Field, bound))
	}

	return parts
}

// percentile the SQL of the quantile q of the operand of st, interpolated
// linearly inside the bucket the q-th value falls in: from the min to the
// first bound, and from the last bound to the max. It is kept between the
// min and the max, NULL without values.
func (st *statement) percentile(q float64,
	of func(timescale.Aggregate) string) string {
	partOf := func(fn timescale.AggFn) string {
		return of(part(st.operand, fn)) + _float
	}
	n, lo, hi := partOf(timescale.Count), partOf(timescale.Min),
		partOf(timescale.Max)
	rank := "(" + strconv.FormatFloat(q, 'f', -1, 64) + " * " + n + ")"

	whens := make([]string, 0, len(st.buckets)+2)
	whens = append(whens, "WHEN "+n+" = 0 THEN NULL")
	prevBound, prevCount := lo, "0"
	for _, bound := range st.buckets {
		b := strconv.FormatInt(bound, 10)
		count := of(bucketPart(st.operand, bound)) + _float
		whens = append(whens, "WHEN "+count+" >= "+rank+" THEN "+
			interpolate(prevBound, b, prevCount, count, rank))
		prevBound, prevCount = b, count
	}
	whens = append(whens,
		"ELSE "+interpolate(prevBound, hi, prevCount, n, rank))

	return "LEAST(GREATEST(CASE " + strings.Join(whens, " ") + " END, " +
		lo + "), " + hi + ")"
}

// interpolate the SQL of the value of rank in a bucket from lo to hi, holding
// the values of the ranks from below to upto.
func interpolate(lo, hi, below, upto, rank string) string {
	return lo + " + (" + hi + " - " + lo + ") * (" + rank + " - " + below +
		") / NULLIF(" + upto + " - " + below + ", 0)"
}
