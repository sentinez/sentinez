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

package analyticsvc

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/partcache"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

// The reads of the events kept in memory (partcache). Their keys hold the
// resources the handler scoped the request to: a caller is never given what
// was read for the resources of another.

const (
	// _maxReads the histograms and latencies read at once by the process,
	// apart from the charts.
	_maxReads = 4
	// _readTimeout how long one waits for its turn and is read.
	_readTimeout = 10 * time.Second
)

// _pointBytes the bytes of a point of a histogram or a chart, its strings
// aside.
const _pointBytes = 96

// readError err, a deadline exceeded when the read of what took too long,
// else its filterError.
func readError(err error, what string) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return status.Errorf(codes.DeadlineExceeded, "the %s took too "+
			"long: narrow the time range or the filters", what)
	}

	return filterError(err)
}

// histogram the points of the events of req in the buckets of w, that of
// filter; those of events only when set.
func (srv *AnalyticService) histogram(ctx context.Context,
	req *pb.GetEventHistogramRequest, filter *histogram.Filter,
	w histogram.Window,
	events *eventfilter.Filter) ([]*histogram.Point, error) {
	return srv.points(ctx, srv.reads, filter, w,
		keyOf("histogram", []string{req.GetKind().String()},
			windowParts(w), sorted(filter.ResourceIds),
			sorted(req.GetRequestIds()), sorted(req.GetFilters())),
		func(ctx context.Context,
			part *histogram.Filter) ([]*histogram.Point, error) {
			return srv.events.Histogram(ctx, req.GetKind(), part, events)
		})
}

// uniqueVisitors the visitors of the buckets of w, that of filter.
func (srv *AnalyticService) uniqueVisitors(ctx context.Context,
	filter *histogram.Filter,
	w histogram.Window) ([]*histogram.Point, error) {
	return srv.points(ctx, srv.charts, filter, w,
		keyOf("unique visitors", windowParts(w),
			sorted(filter.ResourceIds)),
		srv.events.HttpIngress.UniqueVisitors)
}

// points those read returns in the buckets of w, that of filter, in turns of
// t, the parts of them not in memory only.
func (srv *AnalyticService) points(ctx context.Context, t *turns,
	filter *histogram.Filter, w histogram.Window, key partcache.Key,
	read func(context.Context, *histogram.Filter) ([]*histogram.Point, error),
) ([]*histogram.Point, error) {
	points, err := partcache.Range(ctx, srv.cache,
		partcache.Series[histogram.Point]{
			Key:  key,
			Kept: w.Retention(),
			Time: func(p *histogram.Point) time.Time { return p.Time },
			Size: pointBytes,
			Load: func(ctx context.Context,
				w histogram.Window) ([]*histogram.Point, error) {
				part := *filter
				part.From, part.To = w.From, w.To

				points, err := inTurn(ctx, t, func(ctx context.Context,
				) ([]*histogram.Point, error) {
					return read(ctx, &part)
				})

				return histogram.Counted(points), err
			},
		}, w)
	if err != nil {
		return nil, err
	}

	return w.Fill(points, filter.ResourceIds), nil
}

// visitors the limit visitors of the most requests in the buckets of w, that
// of filter.
func (srv *AnalyticService) visitors(ctx context.Context,
	filter *histogram.Filter, w histogram.Window,
	limit uint64) (*collectorrepos.Visitors, error) {
	return partcache.Answer(ctx, srv.cache,
		partcache.Query[*collectorrepos.Visitors]{
			Key: keyOf("visitors", windowParts(w), boundParts(w),
				sorted(filter.ResourceIds),
				[]string{strconv.FormatUint(limit, 10)}),
			End:   w.To,
			Fresh: partcache.FreshOf(w.Bucket()),
			Size: func(v *collectorrepos.Visitors) int64 {
				return sizeOf(v.Points, pointBytes)
			},
			Load: func(ctx context.Context) (*collectorrepos.Visitors, error) {
				return inTurn(ctx, srv.charts, func(ctx context.Context,
				) (*collectorrepos.Visitors, error) {
					return srv.events.HttpIngress.Visitors(ctx, filter, limit)
				})
			},
		})
}

// keptChart the rows of req, the chart of q. Over time, its
// series are found over the whole range, then their rows read by part.
func (srv *AnalyticService) keptChart(ctx context.Context,
	q *pb.ChartQuery, reader chart.Reader,
	req *chart.Request) (*chart.Rows, error) {
	parts := [][]string{messageParts(q), windowParts(req.Window),
		boundParts(req.Window), sorted(req.Events.ResourceIds)}
	if srv.cache == nil || !req.OverTime {
		return partcache.Answer(ctx, srv.cache, chartQuery(req,
			keyOf("chart", parts...), rowsBytes,
			func(ctx context.Context) (*chart.Rows, error) {
				return chartRows(ctx, srv.charts, reader, req)
			}))
	}

	keys, err := partcache.Answer(ctx, srv.cache, chartQuery(req,
		keyOf("chart keys", parts...), stringsBytes,
		func(ctx context.Context) ([]string, error) {
			return inTurn(ctx, srv.charts,
				func(ctx context.Context) ([]string, error) {
					return reader.ChartKeys(ctx, req)
				})
		}))
	if err != nil || len(keys) == 0 {
		return &chart.Rows{}, err
	}

	rows, err := srv.seriesRows(ctx, q, reader, req, keys)

	return &chart.Rows{Keys: keys, Rows: rows}, err
}

// chartQuery the read of a result over the whole range of req.
func chartQuery[T any](req *chart.Request, key partcache.Key,
	size func(T) int64,
	load func(context.Context) (T, error)) partcache.Query[T] {
	return partcache.Query[T]{Key: key, End: req.Window.To,
		Fresh: partcache.FreshOf(req.Window.Bucket()),
		Size:  size, Load: load}
}

// seriesRows the rows of the series keys of req, over time.
func (srv *AnalyticService) seriesRows(ctx context.Context,
	q *pb.ChartQuery, reader chart.Reader, req *chart.Request,
	keys []string) ([]*chart.Row, error) {
	return partcache.Range(ctx, srv.cache, partcache.Series[chart.Row]{
		Key: keyOf("chart rows", messageParts(q),
			windowParts(req.Window), sorted(req.Events.ResourceIds),
			sorted(keys)),
		Kept: req.Kept(),
		Time: func(r *chart.Row) time.Time { return time.UnixMilli(r.Millis) },
		Size: rowBytes,
		Load: func(ctx context.Context,
			w histogram.Window) ([]*chart.Row, error) {
			part := chart.NewRequest(req.Plan, req.Events.ResourceIds, w,
				true /* overTime */)
			part.Keys = keys

			rows, err := chartRows(ctx, srv.charts, reader, part)
			if err != nil {
				return nil, err
			}

			return rows.Rows, nil
		},
	}, req.Window)
}

// eventsRequest a request whose own fields select the events it reads.
type eventsRequest interface {
	proto.Message
	eventfilter.Selection
}

// eventsQuery the read name of the events req selects, those of filter at
// now. Its key is of req, not of filter, whose range moves on when that of
// req is not set.
func eventsQuery[T any](name string, req eventsRequest,
	filter *eventfilter.Filter, now time.Time, size func(T) int64,
	load func(context.Context) (T, error)) partcache.Query[T] {
	end := eventfilter.TimeOf(req.GetTo())

	return partcache.Query[T]{
		Key:   keyOf(name, messageParts(req)),
		End:   end,
		Fresh: partcache.FreshOfRange(cmp.Or(end, now).Sub(filter.From)),
		Size:  size,
		Load:  load,
	}
}

// keyOf the key of the read name of lists, each apart from the others.
func keyOf(name string, lists ...[]string) partcache.Key {
	parts := []string{name}
	for _, list := range lists {
		parts = append(parts, strconv.Itoa(len(list)))
		parts = append(parts, list...)
	}

	return partcache.KeyOf(parts...)
}

// messageParts the content of m, every field of it: one it is given later
// is in the keys too. One that cannot be written is like no other: what is
// read for it is never given to another request.
func messageParts(m proto.Message) []string {
	content, err := proto.MarshalOptions{Deterministic: true}.Marshal(m)
	if err != nil {
		return []string{"invalid", rand.Text()}
	}

	return []string{string(content)}
}

// windowParts the width of the buckets of w.
func windowParts(w histogram.Window) []string {
	return []string{w.Interval.String()}
}

// boundParts the range of w.
func boundParts(w histogram.Window) []string {
	return []string{w.From.Format(time.RFC3339), w.To.Format(time.RFC3339)}
}

func sorted(values []string) []string {
	return slices.Sorted(slices.Values(values))
}

func pointBytes(p *histogram.Point) int64 {
	return int64(_pointBytes + len(p.ResourceId) + len(p.Value))
}

func rowBytes(r *chart.Row) int64 {
	if r.Key == nil {
		return _pointBytes
	}

	return int64(_pointBytes + len(*r.Key))
}

func rowsBytes(rows *chart.Rows) int64 {
	return stringsBytes(rows.Keys) + sizeOf(rows.Rows, rowBytes)
}

func stringsBytes(values []string) int64 {
	var size int64
	for _, value := range values {
		size += int64(_stringBytes + len(value))
	}

	return size
}

// _stringBytes the bytes of a string, its text aside.
const _stringBytes = 16

// sizeOf the sum of the sizes of items.
func sizeOf[T any](items []*T, size func(*T) int64) int64 {
	var total int64
	for _, item := range items {
		total += size(item)
	}

	return total
}
