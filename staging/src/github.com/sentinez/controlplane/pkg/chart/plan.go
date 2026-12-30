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

// Package chart holds what a chart of the events is: the queries one can be
// made of, and the series its rows make. It knows no storage: a Reader
// computes the rows of a Plan.
package chart

import (
	"errors"
	"fmt"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// ErrInvalid a query no chart is made of.
var ErrInvalid = errors.New("invalid chart")

// The number of series of a grouped chart, besides the other values.
const (
	_defaultLimit = 5
	_maxLimit     = 10
)

// Measure is a number of the events a chart aggregates.
type Measure struct {
	Name string
	Unit pb.ChartUnit
	// Percentiles whether the measure has buckets: the percentile metrics
	// apply to it.
	Percentiles bool
}

// Catalog is what a chart of a kind of events can name.
type Catalog struct {
	// Dimensions the fields a chart filters and groups by.
	Dimensions []eventfilter.Field
	Measures   []Measure
}

// Plan is a query a chart can be made of (Catalog.Plan).
type Plan struct {
	Metric pb.ChartMetric
	// Field the measure aggregated, or the dimension of a distinct count;
	// none for a count.
	Field string
	// GroupBy the dimension of the series, none for a single one.
	GroupBy string
	// Limit the most series, besides the other values.
	Limit   int
	Matches []eventfilter.Match
	Unit    pb.ChartUnit
}

// Request is a chart of the events of resources, over a time range.
type Request struct {
	Plan *Plan
	// Events the events charted: its Page is not used.
	Events *eventfilter.Filter
	// Window the buckets of the range of Events.
	Window histogram.Window
	// OverTime whether the series have a point per bucket, else one.
	OverTime bool
	// Keys the series, those Reader.ChartKeys found over a range this one
	// is a part of; the ones of the greatest values of Events when nil.
	Keys []string
}

// NewRequest the chart of plan of the events of resourceIds in the buckets of
// window, a point per bucket when overTime.
func NewRequest(plan *Plan, resourceIds []string, window histogram.Window,
	overTime bool) *Request {
	return &Request{
		Plan: plan,
		Events: &eventfilter.Filter{
			ResourceIds: resourceIds,
			From:        window.From,
			To:          window.To,
			Matches:     plan.Matches,
		},
		Window:   window,
		OverTime: overTime,
	}
}

// operand is what a metric is computed of.
type operand int

const (
	_events operand = iota + 1
	_dimension
	_measure
	// _bucketed a measure with Percentiles.
	_bucketed
)

// metric is what a pb.ChartMetric means.
type metric struct {
	of operand
	// zero whether the value of no event is 0, else there is none.
	zero bool
}

var _metrics = map[pb.ChartMetric]metric{
	pb.ChartMetric_CHART_METRIC_COUNT:          {of: _events, zero: true},
	pb.ChartMetric_CHART_METRIC_COUNT_DISTINCT: {of: _dimension, zero: true},
	pb.ChartMetric_CHART_METRIC_SUM:            {of: _measure, zero: true},
	pb.ChartMetric_CHART_METRIC_AVG:            {of: _measure},
	pb.ChartMetric_CHART_METRIC_MIN:            {of: _measure},
	pb.ChartMetric_CHART_METRIC_MAX:            {of: _measure},
	pb.ChartMetric_CHART_METRIC_P50:            {of: _bucketed},
	pb.ChartMetric_CHART_METRIC_P90:            {of: _bucketed},
	pb.ChartMetric_CHART_METRIC_P95:            {of: _bucketed},
	pb.ChartMetric_CHART_METRIC_P99:            {of: _bucketed},
}

// _quantiles the quantile of each percentile metric.
var _quantiles = map[pb.ChartMetric]float64{
	pb.ChartMetric_CHART_METRIC_P50: 0.5,
	pb.ChartMetric_CHART_METRIC_P90: 0.9,
	pb.ChartMetric_CHART_METRIC_P95: 0.95,
	pb.ChartMetric_CHART_METRIC_P99: 0.99,
}

// Quantile the quantile of m, false when it is no percentile.
func Quantile(m pb.ChartMetric) (float64, bool) {
	q, ok := _quantiles[m]
	return q, ok
}

// Plan the chart of q; an ErrInvalid, or an error of eventfilter, when none
// can be made of it.
func (c Catalog) Plan(q *pb.ChartQuery) (*Plan, error) {
	p := &Plan{
		Metric:  q.GetMetric(),
		Field:   q.GetField(),
		GroupBy: q.GetGroupBy(),
		Limit:   limitOf(q.GetLimit()),
	}

	unit, err := c.unitOf(p.Metric, p.Field)
	if err != nil {
		return nil, err
	}
	p.Unit = unit

	if p.GroupBy != "" {
		if _, err = c.dimension(p.GroupBy); err != nil {
			return nil, err
		}
	}

	p.Matches, err = c.matches(q.GetFilters())
	if err != nil {
		return nil, err
	}

	return p, nil
}

// Source the catalog as the clients know it.
func (c Catalog) Source(kind pb.EventKind) *pb.ChartSource {
	src := &pb.ChartSource{Kind: kind}
	for _, d := range c.Dimensions {
		src.Dimensions = append(src.Dimensions,
			&pb.ChartField{Name: d.Name, Array: d.IsArray()})
	}
	for _, m := range c.Measures {
		src.Measures = append(src.Measures,
			&pb.ChartField{Name: m.Name, Unit: m.Unit,
				Percentiles: m.Percentiles})
	}

	return src
}

// unitOf the unit of m of field, an error when it does not apply.
func (c Catalog) unitOf(m pb.ChartMetric,
	field string) (pb.ChartUnit, error) {
	switch _metrics[m].of {
	case _events:
		return pb.ChartUnit_CHART_UNIT_UNSPECIFIED, checkCount(field)
	case _dimension:
		return pb.ChartUnit_CHART_UNIT_UNSPECIFIED, c.checkDistinct(field)
	case _measure:
		return c.measureUnit(field, false)
	case _bucketed:
		return c.measureUnit(field, true)
	default:
		return 0, fmt.Errorf("%w: metric %s", ErrInvalid, m)
	}
}

func checkCount(field string) error {
	if field != "" {
		return fmt.Errorf("%w: a count takes no field", ErrInvalid)
	}

	return nil
}

func (c Catalog) checkDistinct(name string) error {
	field, err := c.dimension(name)
	if err != nil {
		return err
	}
	if field.IsArray() {
		return fmt.Errorf("%w: distinct values of the array %s",
			ErrInvalid, name)
	}

	return nil
}

// measureUnit the unit of the measure name, an error when there is none,
// or when bucketed and it has no Percentiles.
func (c Catalog) measureUnit(name string,
	bucketed bool) (pb.ChartUnit, error) {
	for _, m := range c.Measures {
		if m.Name != name {
			continue
		}
		if bucketed && !m.Percentiles {
			return 0, fmt.Errorf("%w: no percentile of %q",
				ErrInvalid, name)
		}

		return m.Unit, nil
	}

	return 0, fmt.Errorf("%w: no measure %q", ErrInvalid, name)
}

func (c Catalog) dimension(name string) (eventfilter.Field, error) {
	for _, d := range c.Dimensions {
		if d.Name == name {
			return d, nil
		}
	}

	return eventfilter.Field{}, fmt.Errorf("%w %q",
		eventfilter.ErrUnknownField, name)
}

// matches the matches of filters, their values checked.
func (c Catalog) matches(filters []string) ([]eventfilter.Match, error) {
	matches, err := eventfilter.MatchesOf(filters)
	if err != nil {
		return nil, err
	}

	for _, m := range matches {
		field, err := c.dimension(m.Field)
		if err != nil {
			return nil, err
		}
		if _, err = m.ValueOf(field); err != nil {
			return nil, err
		}
	}

	return matches, nil
}

// limitOf the number of series of a query of limit.
func limitOf(limit int32) int {
	if limit <= 0 {
		return _defaultLimit
	}

	return int(min(limit, _maxLimit))
}
