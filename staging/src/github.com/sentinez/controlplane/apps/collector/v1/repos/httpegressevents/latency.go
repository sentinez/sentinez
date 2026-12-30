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

package httpegresseventsrepo

import (
	"context"

	sq "github.com/Masterminds/squirrel"
	"github.com/sentinez/common/szstorage/dbx"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/query"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
)

var _ collectorrepos.LatencyReader = (*HttpEgressEvents)(nil)

// Latency implements LatencyReader.
func (r *HttpEgressEvents) Latency(ctx context.Context,
	filter *eventfilter.Filter) ([]*analyticpb.UpstreamLatency, error) {
	b := sq.Select().From(r.Source().Table().Name.String())
	b, err := eventsql.Where(b, filter, r.Columns())
	if err != nil {
		return nil, err
	}

	return es.Collect(ctx, r.Source(),
		latencyQuery(b, r.Dialect()), scanLatency)
}

// latencyQuery selects, per upstream of the rows b selects, their number
// and the average and maximum of their latency, rounded to a microsecond.
func latencyQuery(b sq.SelectBuilder, d es.Dialect) sq.SelectBuilder {
	const (
		upstream = httppb.EgressEvent_Upstream
		latency  = httppb.EgressEvent_LatencyMicros
	)

	return b.Columns(
		upstream,
		query.CountRows(),
		d.Cast(query.AvgOrZero(latency), dbx.Int8),
		query.MaxOrZero(latency),
	).GroupBy(upstream).OrderBy(upstream)
}

// scanLatency scans the rows of a latencyQuery.
func scanLatency(rows dbx.Rows) ([]*analyticpb.UpstreamLatency, error) {
	return es.ScanEach(rows, func(l *analyticpb.UpstreamLatency) error {
		return rows.Scan(&l.Upstream, &l.Total, &l.AvgMicros, &l.MaxMicros)
	})
}
