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
	"context"
	"time"

	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The buckets narrower than NarrowBucket are kept for NarrowKept only, the
// others as long as the events: they are the most rows, and only the latest
// charts read them.
const (
	NarrowBucket = 5 * time.Minute
	NarrowKept   = 7 * 24 * time.Hour
)

// Reader computes the charts of a kind of events.
type Reader interface {
	// ChartCatalog what a chart of the events can name.
	ChartCatalog() Catalog
	// ChartKeys the series of a chart, those of the greatest values, the
	// greatest first; "" the one of no group, none without event.
	ChartKeys(ctx context.Context, req *Request) ([]string, error)
	// ChartRows the rows of a chart, whose Plan is one of ChartCatalog.
	ChartRows(ctx context.Context, req *Request) (*Rows, error)
}

// Rows is what a chart is drawn of.
type Rows struct {
	// Keys the series, the largest first; "" the one of no group.
	Keys []string
	Rows []*Row
}

// Row is the value of a series, in a bucket when over time.
type Row struct {
	// Millis the start of the bucket, 0 when not over time.
	Millis int64
	// Key the series, that of the other values when nil.
	Key *string
	// Value none when nil.
	Value *float64
}

// Kept how long the buckets of r are kept, as long as the events when 0.
func (r *Request) Kept() time.Duration {
	if r.Window.Bucket() < NarrowBucket {
		return NarrowKept
	}

	return 0
}

// cells the values of a series by the start of their bucket.
type cells map[int64]*float64

// Series the series of rows, the other values last, a point per bucket of r
// when over time: 0, or empty, for a bucket without row.
func (r *Request) Series(rows *Rows) []*pb.ChartSeries {
	byKey := make(map[string]cells, len(rows.Keys))
	other := cells{}
	for _, row := range rows.Rows {
		values := other
		if row.Key != nil {
			values = cellsOf(byKey, *row.Key)
		}
		values[row.Millis] = row.Value
	}

	series := make([]*pb.ChartSeries, 0, len(rows.Keys)+1)
	for _, key := range rows.Keys {
		series = append(series, &pb.ChartSeries{
			Key: key, Points: r.points(byKey[key])})
	}
	if len(other) > 0 {
		series = append(series, &pb.ChartSeries{
			Other: true, Points: r.points(other)})
	}

	return series
}

// cellsOf the cells of key, added when missing.
func cellsOf(byKey map[string]cells, key string) cells {
	values, ok := byKey[key]
	if !ok {
		values = cells{}
		byKey[key] = values
	}

	return values
}

// points the points of values: one per bucket, a single one when r is not
// over time.
func (r *Request) points(values cells) []*pb.ChartPoint {
	if !r.OverTime {
		return []*pb.ChartPoint{r.point(values[0])}
	}

	bucket := r.Window.Bucket()
	filled := make([]*pb.ChartPoint, 0, r.Window.Count())
	for t := r.Window.From; t.Before(r.Window.To); t = t.Add(bucket) {
		pt := r.point(values[t.UnixMilli()])
		pt.Time = timestamppb.New(t)
		filled = append(filled, pt)
	}

	return filled
}

// point the point of value, of no event when nil.
func (r *Request) point(value *float64) *pb.ChartPoint {
	if value == nil {
		return &pb.ChartPoint{Empty: !_metrics[r.Plan.Metric].zero}
	}

	return &pb.ChartPoint{Value: *value}
}
