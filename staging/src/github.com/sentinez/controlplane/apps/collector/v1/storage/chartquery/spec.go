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

// Package chartquery computes the charts of an event hypertable: the rows of
// the plans of package chart.
package chartquery

import (
	"fmt"

	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/query"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// Measure is a numeric field of the events a chart aggregates.
type Measure struct {
	Field eventsql.Field
	Unit  analyticpb.ChartUnit
	// Buckets the bounds, ascending, of the cumulative counts the
	// percentiles of the measure are read from; none without percentiles.
	Buckets []int64
}

// Spec describes the events the charts are made of; the Source of a Reader
// holds them.
type Spec struct {
	// Columns those the filters apply to; their Fields are the dimensions.
	Columns  eventsql.Columns
	Measures []Measure
	// Key the column the views of Histogram are keyed by, none when empty.
	Key string
	// Histogram the views of the histogram of the events, the cheapest a
	// chart reads: their Total, per bucket, resource and Key.
	Histogram es.Views
	// Counts the other views of the number of the events alone, read after
	// Histogram.
	Counts []Counts
	// Rollups the views the charts read, the cheapest first.
	Rollups []Rollup
}

// Counts views opened already, of the number of the events per bucket,
// resource and value of Fields: they hold neither the measures nor the key
// of the histogram.
type Counts struct {
	Fields []string
	Views  es.Views
}

// catalog what a chart of s can name, without its SQL.
func (s Spec) catalog() chart.Catalog {
	var c chart.Catalog
	for _, f := range s.Columns.Fields {
		c.Dimensions = append(c.Dimensions, f.Field)
	}
	for _, m := range s.Measures {
		c.Measures = append(c.Measures, chart.Measure{Name: m.Field.Name,
			Unit: m.Unit, Percentiles: len(m.Buckets) > 0})
	}

	return c
}

// statement is a plan, its names looked up: what its queries are made of.
// Only the expressions of the Spec are written in the SQL.
type statement struct {
	metric analyticpb.ChartMetric
	// operand the measure, or the dimension of a distinct count.
	operand eventsql.Field
	// measured whether operand is a measure.
	measured bool
	// buckets those of the measure.
	buckets []int64
	// group the dimension of the series, nil for a single one.
	group *eventsql.Field
	limit int
	// fields the names of the dimensions the plan needs.
	fields []string
}

// statement the statement of p.
func (s Spec) statement(p *chart.Plan) (*statement, error) {
	st := &statement{metric: p.Metric, limit: p.Limit}
	if err := s.setOperand(st, p); err != nil {
		return nil, err
	}

	if p.GroupBy != "" {
		field, err := s.Columns.Field(p.GroupBy)
		if err != nil {
			return nil, err
		}
		st.group = &field
		st.fields = append(st.fields, field.Name)
	}
	for _, m := range p.Matches {
		st.fields = append(st.fields, m.Field)
	}

	return st, nil
}

// setOperand sets what st aggregates: that of p.
func (s Spec) setOperand(st *statement, p *chart.Plan) error {
	switch p.Metric {
	case analyticpb.ChartMetric_CHART_METRIC_COUNT:
		return nil
	case analyticpb.ChartMetric_CHART_METRIC_COUNT_DISTINCT:
		field, err := s.Columns.Field(p.Field)
		if err != nil {
			return err
		}
		st.operand = field
		st.fields = append(st.fields, field.Name)

		return nil
	}

	_, percentile := chart.Quantile(p.Metric)
	for _, m := range s.Measures {
		if m.Field.Name != p.Field || percentile && len(m.Buckets) == 0 {
			continue
		}
		st.operand, st.measured, st.buckets = m.Field, true, m.Buckets

		return nil
	}

	return fmt.Errorf("%w: %s of %q", chart.ErrInvalid, p.Metric, p.Field)
}

// agg the SQL of the value of a group of rows of the table t, in the
// dialect d.
func (st *statement) agg(t es.Table, d es.Dialect) string {
	of, float := t.Read, floatOf(d)
	if q, ok := chart.Quantile(st.metric); ok {
		return st.percentile(q, of, float)
	}

	partOf := func(fn es.AggFn) string {
		return of(part(st.operand, fn))
	}

	switch st.metric {
	case analyticpb.ChartMetric_CHART_METRIC_COUNT:
		return of(es.Total)
	case analyticpb.ChartMetric_CHART_METRIC_COUNT_DISTINCT:
		return query.CountDistinct("(" + st.operand.Expr + ")")
	case analyticpb.ChartMetric_CHART_METRIC_SUM:
		return partOf(es.Sum)
	case analyticpb.ChartMetric_CHART_METRIC_AVG:
		return query.Average(float(partOf(es.Sum)), partOf(es.Count))
	case analyticpb.ChartMetric_CHART_METRIC_MIN:
		return partOf(es.Min)
	default: // CHART_METRIC_MAX: a plan has no other metric
		return partOf(es.Max)
	}
}

// floatOf the cast of an expression to the type every value is read in.
func floatOf(d es.Dialect) func(string) string {
	return func(expr string) string { return d.Cast(expr, dbx.Float8) }
}
