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
	"fmt"
	"testing"
	"time"

	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/histogram"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	_count    = pb.ChartMetric_CHART_METRIC_COUNT
	_distinct = pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT
	_sum      = pb.ChartMetric_CHART_METRIC_SUM
	_p95      = pb.ChartMetric_CHART_METRIC_P95
)

var _catalog = Catalog{
	Dimensions: []eventfilter.Field{
		{Name: "path"},
		{Name: "status", Type: dbx.Int4},
		{Name: "rule_ids", Type: dbx.TextArr},
	},
	Measures: []Measure{{
		Name: "latency",
		Unit: pb.ChartUnit_CHART_UNIT_MICROSECONDS,
	}},
}

// planRejectTest a query no plan is made of.
type planRejectTest struct {
	name    string
	give    *pb.ChartQuery
	wantErr error
}

func TestPlanRejects(t *testing.T) {
	for _, tt := range append(metricRejectTests(), fieldRejectTests()...) {
		t.Run(tt.name, func(t *testing.T) {
			_, err := _catalog.Plan(tt.give)

			assert.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func metricRejectTests() []planRejectTest {
	return []planRejectTest{
		{"no metric", &pb.ChartQuery{}, ErrInvalid},
		{
			"unspecified metric of a measure",
			&pb.ChartQuery{Field: "latency"}, ErrInvalid,
		},
		{
			"count of a field",
			&pb.ChartQuery{Metric: _count, Field: "path"}, ErrInvalid,
		},
		{
			"distinct elements",
			&pb.ChartQuery{Metric: _distinct, Field: "rule_ids"},
			ErrInvalid,
		},
		{
			"sum of a dimension",
			&pb.ChartQuery{Metric: _sum, Field: "status"}, ErrInvalid,
		},
	}
}

func fieldRejectTests() []planRejectTest {
	const evil = "path); DROP TABLE t; --"

	return []planRejectTest{
		{
			"unknown distinct", &pb.ChartQuery{Metric: _distinct, Field: evil},
			eventfilter.ErrUnknownField,
		},
		{
			"unknown group", &pb.ChartQuery{Metric: _count, GroupBy: evil},
			eventfilter.ErrUnknownField,
		},
		{
			"unknown filter",
			&pb.ChartQuery{Metric: _count, Filters: []string{"headers:x"}},
			eventfilter.ErrUnknownField,
		},
		{
			"filter value",
			&pb.ChartQuery{Metric: _count, Filters: []string{"status:abc"}},
			eventfilter.ErrInvalidValue,
		},
	}
}

func TestSeriesFillsBuckets(t *testing.T) {
	one, key := 1.0, "a"
	rows := &Rows{
		Keys: []string{key},
		Rows: []*Row{{Millis: 10_000, Key: &key, Value: &one}},
	}
	window := histogram.Window{
		Interval: typepb.HistogramInterval_HISTOGRAM_INTERVAL_10_SECONDS,
		From:     time.UnixMilli(0), To: time.UnixMilli(20_000),
	}

	tests := []struct {
		name      string
		give      pb.ChartMetric
		wantEmpty bool
	}{
		{"a count is 0", _count, false},
		{"a distinct count is 0", _distinct, false},
		{"a sum is 0", _sum, false},
		{"a percentile is none", _p95, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := &Request{Window: window,
				Plan: &Plan{Metric: tt.give}}

			got := req.Series(rows)

			require.Len(t, got, 1)
			require.Len(t, got[0].GetPoints(), 2)
			assert.Equal(t, tt.wantEmpty, got[0].GetPoints()[0].GetEmpty())
			assert.InDelta(t, 1, got[0].GetPoints()[1].GetValue(), 0)
		})
	}
}

func TestSeriesOtherLast(t *testing.T) {
	one, key := 1.0, "a"
	req := &Request{Plan: &Plan{}}

	got := req.Series(&Rows{
		Keys: []string{key},
		Rows: []*Row{{Value: &one}, {Key: &key, Value: &one}},
	})

	require.Len(t, got, 2)
	assert.Equal(t, key, got[0].GetKey())
	assert.True(t, got[1].GetOther())
}

func TestFold(t *testing.T) {
	row := func(millis int64, key string, value float64) *Row {
		return &Row{Millis: millis, Key: &key, Value: &value}
	}

	got := Fold([]*Row{
		row(0, "200", 5), row(0, "404", 2), row(0, "500", 3),
		row(0, "503", 1), row(10, "404", 1), row(10, "503", 2),
	}, 2)

	// 404, 500 and 503 are tied: the first by name is kept
	assert.Equal(t, []string{"200", "404"}, got.Keys)
	assert.Equal(t, map[string]float64{
		"0 200": 5, "0 404": 2, "0 other": 4, "10 404": 1, "10 other": 2,
	}, valuesOf(got.Rows))
}

// valuesOf the values of rows by their bucket and key.
func valuesOf(rows []*Row) map[string]float64 {
	values := make(map[string]float64, len(rows))
	for _, r := range rows {
		key := "other"
		if r.Key != nil {
			key = *r.Key
		}
		values[fmt.Sprintf("%d %s", r.Millis, key)] = *r.Value
	}

	return values
}

func TestPlanLimit(t *testing.T) {
	tests := []struct {
		name string
		give int32
		want int
	}{
		{"default", 0, _defaultLimit},
		{"asked", 3, 3},
		{"capped", 50, _maxLimit},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := _catalog.Plan(
				&pb.ChartQuery{Metric: _count, Limit: tt.give})

			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Limit)
		})
	}
}
