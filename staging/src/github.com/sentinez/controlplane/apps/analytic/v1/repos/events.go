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

package analyticrepos

import (
	"context"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szstorage/dbx/histogram"
	collectorrepos "github.com/sentinez/controlplane/apps/collector/v1/repos"
	"github.com/sentinez/controlplane/pkg/chart"
	"github.com/sentinez/controlplane/pkg/eventfilter"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	transportpb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/transport/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
)

// Reader the read-only view of the repo of an event table: the collector
// repos satisfy it, the writes of the collector stay out of the analytic.
type Reader[T any] interface {
	// List the events of filter, the latest first.
	List(ctx context.Context, filter *eventfilter.Filter) ([]*T, error)
	kindReader
}

// kindReader what the analytic reads of the table of a kind of events,
// whatever its event type.
type kindReader interface {
	// Histogram counts the events per bucket, resource and key; those
	// of events only when set (see eventreader.Reader).
	Histogram(ctx context.Context, filter *histogram.Filter,
		events *eventfilter.Filter) ([]*histogram.Point, error)
	collectorrepos.TopValuer
	chart.Reader
}

// IngressReader the Reader of the requests received by the edge, and of
// their visitors: the client ips.
type IngressReader interface {
	Reader[httppb.IngressEvent]
	collectorrepos.VisitorReader
}

// EgressReader the Reader of the requests proxied to the origins, and of
// their latency.
type EgressReader interface {
	Reader[httppb.EgressEvent]
	collectorrepos.LatencyReader
}

// Events the readers of every event table.
type Events struct {
	HttpIngress  IngressReader
	HttpEgress   EgressReader
	SecRule      Reader[secpb.SecRuleEvent]
	SecRateLimit Reader[secpb.SecRuleEvent]
	SecRuleset   Reader[secpb.SecRulesetEvent]
	TrafficRule  Reader[deliveryrulepb.TrafficRuleEvent]
	CDNRule      Reader[deliveryrulepb.CDNRuleEvent]
	WaitingRoom  Reader[deliveryrulepb.WaitingRoomEvent]
	// Bandwidth what the connections of the resources carried: charted
	// only.
	Bandwidth Reader[transportpb.BandwidthEvent]
	// AuditLog the audit logs of the control plane calls, listed by
	// tenant: not an EventKind, whose reads are scoped by resource.
	AuditLog Reader[observepb.AuditLog]
}

// Histogram the points of the histogram of kind, split by the key of its
// table: the http status, the status of the origin, the action or the
// behavior; the events of events only when set.
func (e *Events) Histogram(ctx context.Context, kind analyticpb.EventKind,
	filter *histogram.Filter,
	events *eventfilter.Filter) ([]*histogram.Point, error) {
	reader, err := e.reader(kind)
	if err != nil {
		return nil, err
	}

	return reader.Histogram(ctx, filter, events)
}

// TopValues the top values of the fields of names of the events of kind
// (see collectorrepos.TopValuer).
func (e *Events) TopValues(ctx context.Context, kind analyticpb.EventKind,
	filter *eventfilter.Filter, names []string,
	limit uint64) (*collectorrepos.TopValues, error) {
	reader, err := e.reader(kind)
	if err != nil {
		return nil, err
	}

	return reader.TopValues(ctx, filter, names, limit)
}

// kindOf the reader of the events of a kind.
type kindOf struct {
	kind   analyticpb.EventKind
	reader kindReader
}

// kinds the readers of the events of each kind, in the order their charts
// are listed.
func (e *Events) kinds() []kindOf {
	return []kindOf{
		{analyticpb.EventKind_EVENT_KIND_HTTP_INGRESS, e.HttpIngress},
		{analyticpb.EventKind_EVENT_KIND_HTTP_EGRESS, e.HttpEgress},
		{analyticpb.EventKind_EVENT_KIND_SECRULE, e.SecRule},
		{analyticpb.EventKind_EVENT_KIND_SECRATELIMIT, e.SecRateLimit},
		{analyticpb.EventKind_EVENT_KIND_SECRULESET, e.SecRuleset},
		{analyticpb.EventKind_EVENT_KIND_TRAFFICRULE, e.TrafficRule},
		{analyticpb.EventKind_EVENT_KIND_CDNRULE, e.CDNRule},
		{analyticpb.EventKind_EVENT_KIND_WAITINGROOM, e.WaitingRoom},
		{analyticpb.EventKind_EVENT_KIND_BANDWIDTH, e.Bandwidth},
	}
}

// ChartSources what the charts can ask of the events of each kind.
func (e *Events) ChartSources() []*analyticpb.ChartSource {
	kinds := e.kinds()
	sources := make([]*analyticpb.ChartSource, 0, len(kinds))
	for _, k := range kinds {
		sources = append(sources, k.reader.ChartCatalog().Source(k.kind))
	}

	return sources
}

// Charts returns the reader of the charts of the events of kind.
func (e *Events) Charts(kind analyticpb.EventKind) (chart.Reader, error) {
	return e.reader(kind)
}

// reader the reader of the table of kind.
func (e *Events) reader(kind analyticpb.EventKind) (kindReader, error) {
	for _, k := range e.kinds() {
		if k.kind == kind {
			return k.reader, nil
		}
	}

	return nil, szerror.StatusInvalidArgumentF("invalid event kind %s", kind)
}
