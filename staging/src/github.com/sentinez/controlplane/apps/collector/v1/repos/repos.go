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

// Package collectorrepos declares what the business logic needs of the
// storage of the events; it imports no database, the packages below it
// implement it. A call given the context of a dbx.Transactor joins its
// transaction. A row that does not exist is szerror.ErrNotFound.
package collectorrepos

import (
	"context"

	"github.com/sentinez/common/szstorage/dbx/histogram"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
)

// VisitorReader reads the visitors of the requests: their client ips.
type VisitorReader interface {
	// UniqueVisitors counts the distinct client ips per bucket and
	// resource.
	UniqueVisitors(ctx context.Context,
		filter *histogram.Filter) ([]*histogram.Point, error)
	// Visitors counts the requests per bucket, resource and client ip
	// (histogram.Point.Value), the most frequent ip first, of the limit
	// client ips of the most requests.
	Visitors(ctx context.Context, filter *histogram.Filter,
		limit uint64) (*Visitors, error)
}

// Visitors the points of the most frequent client ips.
type Visitors struct {
	Points []*histogram.Point
	// Total the distinct client ips, those without points included.
	Total int64
}

// LatencyReader reads the latency of the origins the requests were
// proxied to.
type LatencyReader interface {
	// Latency measures the proxied requests of filter, but its page, per
	// upstream, ordered by upstream. A match on a field the events do not
	// have is an eventfilter.ErrUnknownField.
	Latency(ctx context.Context,
		filter *eventfilter.Filter) ([]*analyticpb.UpstreamLatency, error)
}

// TopValuer counts the most frequent values of the fields of the events.
type TopValuer interface {
	// TopValues counts the limit most frequent values of each field of
	// names, all of them when empty, among the events of filter (but its
	// page), and the events; a name it does not count is an
	// eventfilter.ErrUnknownField, as a match of the filter on one.
	TopValues(ctx context.Context, filter *eventfilter.Filter,
		names []string, limit uint64) (*TopValues, error)
}

// Value the rows holding a value of a field.
type Value struct {
	Value string
	Total int64
}

// FieldValues the most frequent values of a field, the most first.
type FieldValues struct {
	Field  string
	Values []*Value
}

// TopValues the most frequent values of fields and the number of rows
// counted.
type TopValues struct {
	Total int64
	// Fields one per field queried, in its order.
	Fields []*FieldValues
}
