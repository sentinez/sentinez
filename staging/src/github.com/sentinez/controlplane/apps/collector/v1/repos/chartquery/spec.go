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

	"github.com/sentinez/controlplane/apps/collector/v1/repos/eventsql"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// Measure is a numeric field of the events a chart aggregates.
type Measure struct {
	Field eventsql.Field
	Unit  analyticpb.ChartUnit
}

// Spec describes the events the charts are made of.
type Spec struct {
	Hypertable timescale.Hypertable
	// Columns those the filters apply to; their Fields are the dimensions.
	Columns  eventsql.Columns
	Measures []Measure
	// Key the column the histogram of the hypertable splits by: a chart
	// grouped by it reads the views.
	Key string
}

// catalog what a chart of s can name, without its SQL.
func (s Spec) catalog() chart.Catalog {
	var c chart.Catalog
	for _, f := range s.Columns.Fields {
		c.Dimensions = append(c.Dimensions, f.Field)
	}
	for _, m := range s.Measures {
		c.Measures = append(c.Measures,
			chart.Measure{Name: m.Field.Name, Unit: m.Unit})
	}

	return c
}

// statement is the SQL of a plan: what its queries are made of.
type statement struct {
	// agg the SQL of the value of a group of rows.
	agg string
	// group the dimension of the series, nil for a single one.
	group *eventsql.Field
	limit int
}

// statement the SQL of p. Only the expressions of s are written in it: the
// names of p are looked up.
func (s Spec) statement(p *chart.Plan) (*statement, error) {
	agg, err := s.aggregate(p)
	if err != nil {
		return nil, err
	}

	st := &statement{agg: agg, limit: p.Limit}
	if p.GroupBy != "" {
		field, err := s.Columns.Field(p.GroupBy)
		if err != nil {
			return nil, err
		}
		st.group = &field
	}

	return st, nil
}

// aggregate the SQL of the value of p.
func (s Spec) aggregate(p *chart.Plan) (string, error) {
	switch p.Metric {
	case analyticpb.ChartMetric_CHART_METRIC_COUNT:
		return "count(*)", nil
	case analyticpb.ChartMetric_CHART_METRIC_COUNT_DISTINCT:
		field, err := s.Columns.Field(p.Field)
		if err != nil {
			return "", err
		}

		return "count(DISTINCT (" + field.Expr + "))", nil
	}

	for _, m := range s.Measures {
		if m.Field.Name != p.Field {
			continue
		}
		if agg, ok := aggregate(p.Metric, m.Field.Expr); ok {
			return agg, nil
		}
	}

	return "", fmt.Errorf("%w: %s of %q", chart.ErrInvalid, p.Metric, p.Field)
}

// aggregate the SQL of metric over expr; false when it is not one of a
// measure.
func aggregate(metric analyticpb.ChartMetric, expr string) (string, bool) {
	switch metric {
	case analyticpb.ChartMetric_CHART_METRIC_SUM:
		return "sum(" + expr + ")", true
	case analyticpb.ChartMetric_CHART_METRIC_AVG:
		return "avg(" + expr + ")", true
	case analyticpb.ChartMetric_CHART_METRIC_MIN:
		return "min(" + expr + ")", true
	case analyticpb.ChartMetric_CHART_METRIC_MAX:
		return "max(" + expr + ")", true
	case analyticpb.ChartMetric_CHART_METRIC_P50:
		return eventsql.Percentile(0.5, expr), true
	case analyticpb.ChartMetric_CHART_METRIC_P95:
		return eventsql.Percentile(0.95, expr), true
	case analyticpb.ChartMetric_CHART_METRIC_P99:
		return eventsql.Percentile(0.99, expr), true
	default:
		return "", false
	}
}
