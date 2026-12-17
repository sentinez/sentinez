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
	"strings"
	"testing"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const _p95 = pb.ChartMetric_CHART_METRIC_P95

func TestPercentileOfView(t *testing.T) {
	st := statementOf(t, &pb.ChartQuery{Metric: _p95, Field: "latency"})

	const (
		n    = "sum(latency_count)::BIGINT::DOUBLE PRECISION"
		lo   = "min(latency_min)::DOUBLE PRECISION"
		hi   = "max(latency_max)::DOUBLE PRECISION"
		le10 = "sum(latency_le_10)::DOUBLE PRECISION"
		le1h = "sum(latency_le_100)::DOUBLE PRECISION"
		rank = "(0.95 * " + n + ")"
	)
	want := "LEAST(GREATEST(CASE" +
		" WHEN " + n + " = 0 THEN NULL" +
		" WHEN " + le10 + " >= " + rank + " THEN " +
		lo + " + (10 - " + lo + ") * (" + rank + " - 0)" +
		" / NULLIF(" + le10 + " - 0, 0)" +
		" WHEN " + le1h + " >= " + rank + " THEN " +
		"10 + (100 - 10) * (" + rank + " - " + le10 + ")" +
		" / NULLIF(" + le1h + " - " + le10 + ", 0)" +
		" ELSE 100 + (" + hi + " - 100) * (" + rank + " - " + le1h + ")" +
		" / NULLIF(" + n + " - " + le1h + ", 0)" +
		" END, " + lo + "), " + hi + ")"

	assert.Equal(t, want, st.agg(timescale.Aggregate.MergedSQL))
}

func TestPercentileOfEvents(t *testing.T) {
	st := statementOf(t, &pb.ChartQuery{Metric: _p95, Field: "latency"})

	got := st.agg(timescale.Aggregate.SQL)

	assert.Contains(t, got,
		"sum(CASE WHEN (latency) <= 100 THEN 1 ELSE 0 END)")
	assert.True(t, strings.HasPrefix(got, "LEAST(GREATEST(CASE"), got)
}

func TestPercentileNeedsBuckets(t *testing.T) {
	spec := Spec{Measures: []Measure{{
		Field: eventsql.TypedColumn("size", dbx.Int8),
		Unit:  pb.ChartUnit_CHART_UNIT_BYTES,
	}}}

	_, err := spec.statement(&chart.Plan{Metric: _p95, Field: "size"})

	require.ErrorIs(t, err, chart.ErrInvalid)
}
