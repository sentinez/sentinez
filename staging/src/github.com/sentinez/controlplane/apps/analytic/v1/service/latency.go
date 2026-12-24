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
	"context"
	"time"

	"github.com/sentinez/controlplane/pkg/eventfilter"
	"github.com/sentinez/controlplane/pkg/partcache"
	"github.com/sentinez/controlplane/pkg/retention"
	pb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// _keptRange the range of a latency without from: the day before its end.
const _keptRange = 24 * time.Hour

// GetEgressLatency implements pb.AnalyticServiceServer.
func (srv *AnalyticService) GetEgressLatency(ctx context.Context,
	req *pb.GetEgressLatencyRequest) (*pb.GetEgressLatencyResponse, error) {
	now := time.Now()
	filter, err := keptFilter(req.GetSelection(), now)
	if err != nil {
		return nil, err
	}

	resp, err := partcache.Answer(ctx, srv.cache, eventsQuery(
		"latency", req.GetSelection(), filter, now, latencyBytes,
		func(ctx context.Context) (*pb.GetEgressLatencyResponse, error) {
			rows, err := inTurn(ctx, srv.reads, func(ctx context.Context,
			) ([]*pb.UpstreamLatency, error) {
				return srv.events.HttpEgress.Latency(ctx, filter)
			})

			return latencyResponse(filter, rows), err
		}))
	if err != nil {
		return nil, readError(err, "latency")
	}

	// the one in memory is shared
	return proto.CloneOf(resp), nil
}

func latencyBytes(resp *pb.GetEgressLatencyResponse) int64 {
	return int64(_pointBytes + proto.Size(resp))
}

// keptFilter the events sel selects at now: up to to, else now, from
// from, else _keptRange before; from or to older than the events are
// kept is an invalid argument.
func keptFilter(sel eventfilter.Selection,
	now time.Time) (*eventfilter.Filter, error) {
	filter, err := rangedFilter(sel, now, _keptRange)
	if err != nil {
		return nil, err
	}

	if err := keptSince(now, retention.Events,
		filter.From, filter.To); err != nil {
		return nil, err
	}
	if filter.To.IsZero() {
		filter.To = now
	}

	return filter, nil
}

// latencyResponse the response of rows, the latency over the range of
// filter.
func latencyResponse(filter *eventfilter.Filter,
	rows []*pb.UpstreamLatency) *pb.GetEgressLatencyResponse {
	return &pb.GetEgressLatencyResponse{
		Upstreams: rows,
		From:      timestamppb.New(filter.From),
		To:        timestamppb.New(filter.To),
	}
}
