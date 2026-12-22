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

	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/query"
)

// LatencyBounds the bounds, in micros, of the buckets the percentiles of a
// latency are interpolated in: 1ms to 10s. They name columns of the views,
// which are created once.
var LatencyBounds = []int64{
	1_000, 5_000, 10_000, 25_000, 50_000, 100_000, 250_000, 500_000,
	1_000_000, 2_500_000, 5_000_000, 10_000_000,
}

// The percentiles of a measure with Buckets are read from cumulative counts,
// as the le buckets of Prometheus: the column <field>_le_<bound> counts the
// values of at most bound. Being sums, they merge across the buckets of time
// and the groups of the views, as the other parts do.

// bucketPart the column of the views counting the values of field of at most
// bound.
func bucketPart(field eventsql.Field, bound int64) es.Part {
	return es.Part{
		Fn:   es.Sum,
		Expr: query.IsAtMost(field.Expr, bound),
		As:   field.Name + "_le_" + strconv.FormatInt(bound, 10),
	}
}

// bucketParts the columns of the buckets of m, none without.
func bucketParts(m Measure) []es.Part {
	parts := make([]es.Part, 0, len(m.Buckets))
	for _, bound := range m.Buckets {
		parts = append(parts, bucketPart(m.Field, bound))
	}

	return parts
}

// percentile the SQL of the quantile q of the operand of st, NULL without
// values.
func (st *statement) percentile(q float64, of func(es.Part) string,
	float func(string) string) string {
	partOf := func(fn es.AggFn) string {
		return float(of(part(st.operand, fn)))
	}

	buckets := make([]query.Bucket, 0, len(st.buckets))
	for _, bound := range st.buckets {
		buckets = append(buckets, query.Bucket{
			Bound: bound,
			Count: float(of(bucketPart(st.operand, bound))),
		})
	}

	return query.InterpolateQuantile(query.Quantile{
		Q:       q,
		Count:   partOf(es.Count),
		Min:     partOf(es.Min),
		Max:     partOf(es.Max),
		Buckets: buckets,
	})
}
