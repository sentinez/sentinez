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

package collectorfac

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szmsg/platform/kafka"
	"github.com/sentinez/common/szmsg/topic"
	"github.com/sentinez/common/szsecurity/tls"
	"github.com/sentinez/controlplane/apps/collector/v1/ingest"
	auditlogsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/auditlogs"
	bandwidtheventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/bandwidthevents"
	cdnruleeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/cdnruleevents"
	httpegresseventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpegressevents"
	httpingresseventrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpingressevent"
	secruleeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/secruleevents"
	secruleseteventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/secrulesetevents"
	trafficruleeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/trafficruleevents"
	waitingroomeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/waitingroomevents"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/engines"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// _setupTimeout bounds the sync of the event tables. The first start creates
// some 200 views, 15 to 25 seconds on an empty database, and backfills them:
// a backfill cut short is not resumed by the next start.
const _setupTimeout = 5 * time.Minute

// NewDefaultIngest returns the ingest of the edge events of the Kafka of
// SZ_KAFKA_URI, a disabled one when it is unset.
func NewDefaultIngest(conf *settingpb.Config) (*ingest.Ingest, error) {
	uri := conf.Get(settingpb.Sz_SZ_KAFKA_URI)
	if uri == "" {
		szlog.Warnf("collectorfac: %s unset, ingest disabled",
			settingpb.Sz_SZ_KAFKA_URI)
		return ingest.New(nil, nil), nil
	}

	ep, err := kafka.ParseURI(uri, tls.FilesOf(conf))
	if err != nil {
		return nil, fmt.Errorf("ingest: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), _setupTimeout)
	defer cancel()

	sinks, err := newSinks(ctx, conf)
	if err != nil {
		return nil, fmt.Errorf("ingest sinks: %w", err)
	}

	service := conf.GetMeta().GetServiceKey()
	consumer, err := kafka.NewConsumer(kafka.ConsumerConfig{
		Brokers:     ep.Brokers,
		TLS:         ep.TLS,
		Group:       service,
		Topics:      slices.Collect(maps.Keys(sinks)),
		ServiceName: service,
	})
	if err != nil {
		return nil, fmt.Errorf("ingest consumer: %w", err)
	}

	return ingest.New(consumer, sinks), nil
}

// openFn opens the repo of a topic on engine, its table synced on the way,
// and returns the sink inserting in it.
type openFn func(ctx context.Context,
	engine eventstore.Engine) (ingest.Sink, error)

// _sinks how the sink of each topic of an event table is opened, in this
// order: the edge events and the audit logs of the control plane.
var _sinks = []struct {
	topic topic.Topic
	open  openFn
}{
	{topic.EventHTTPSecRule,
		into(secruleeventsrepo.NewSecRules, ingest.NewSecRuleEventSink)},
	{topic.EventHTTPSecRateLimit,
		into(secruleeventsrepo.NewSecRateLimits, ingest.NewSecRuleEventSink)},
	{topic.EventHTTPSecRuleset,
		into(secruleseteventsrepo.New, ingest.NewSecRulesetEventSink)},
	{topic.EventHTTPTrafficRule,
		into(trafficruleeventsrepo.New, ingest.NewTrafficRuleEventSink)},
	{topic.EventHTTPCDNRule,
		into(cdnruleeventsrepo.New, ingest.NewCDNRuleEventSink)},
	{topic.EventHTTPWaitingRoom,
		into(waitingroomeventsrepo.New, ingest.NewWaitingRoomEventSink)},
	{topic.EventHTTPIngress,
		into(httpingresseventrepo.New, ingest.NewHttpIngressEventSink)},
	{topic.EventHTTPEgress,
		into(httpegresseventsrepo.New, ingest.NewHttpEgressEventSink)},
	{topic.EventNetworkBandwidth,
		into(bandwidtheventsrepo.New, ingest.NewBandwidthEventSink)},
	{topic.EventActivityAuditLog,
		into(auditlogsrepo.New, ingest.NewAuditLogSink)},
}

// creator is a repo of the events E.
type creator[E any] interface {
	Create(ctx context.Context, events ...*E) error
}

// into the openFn of the sink of the repo that open returns.
func into[E any, R creator[E]](
	open func(context.Context, eventstore.Engine) (R, error),
	sink func(ingest.CreateFn[E]) ingest.Sink,
) openFn {
	return func(ctx context.Context,
		engine eventstore.Engine) (ingest.Sink, error) {
		repo, err := open(ctx, engine)
		if err != nil {
			return nil, err
		}

		return sink(repo.Create), nil
	}
}

// newSinks the sink of each topic of _sinks, on the engine of conf.
func newSinks(ctx context.Context,
	conf *settingpb.Config) (map[topic.Topic]ingest.Sink, error) {
	engine, err := engines.Open(conf)
	if err != nil {
		return nil, err
	}

	sinks := make(map[topic.Topic]ingest.Sink, len(_sinks))
	for _, s := range _sinks {
		sinks[s.topic], err = s.open(ctx, engine)
		if err != nil {
			return nil, err
		}
	}

	return sinks, nil
}
