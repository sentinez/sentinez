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

	"github.com/sentinez/controlplane/apps/collector/v1/ingest"
	auditlogsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/auditlogs"
	cdnruleeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/cdnruleevents"
	httpegresseventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpegressevents"
	httpingresseventrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/httpingressevent"
	secruleeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/secruleevents"
	secruleseteventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/secrulesetevents"
	trafficruleeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/trafficruleevents"
	waitingroomeventsrepo "github.com/sentinez/controlplane/apps/collector/v1/repos/waitingroomevents"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore/engines"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szmsg/platform/kafka"
	"github.com/sentinez/pkg/szmsg/topic"
	"github.com/sentinez/pkg/szsecurity/tls"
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

// newSinks the sink of each topic of an event table: the edge events and
// the audit logs of the control plane.
func newSinks(ctx context.Context,
	conf *settingpb.Config) (map[topic.Topic]ingest.Sink, error) {
	engine, err := engines.Open(conf)
	if err != nil {
		return nil, err
	}

	sinks, err := newEdgeSinks(ctx, engine)
	if err != nil {
		return nil, err
	}

	auditLogs, err := auditlogsrepo.New(ctx, engine)
	if err != nil {
		return nil, err
	}
	sinks[topic.EventActivityAuditLog] = ingest.NewAuditLogSink(
		auditLogs.Create)

	return sinks, nil
}

// newEdgeSinks the sink of each topic of an edge event table.
func newEdgeSinks(ctx context.Context,
	engine eventstore.Engine) (map[topic.Topic]ingest.Sink, error) {
	sinks, err := newRuleSinks(ctx, engine)
	if err != nil {
		return nil, err
	}

	ingress, err := httpingresseventrepo.New(ctx, engine)
	if err != nil {
		return nil, err
	}
	egress, err := httpegresseventsrepo.New(ctx, engine)
	if err != nil {
		return nil, err
	}

	sinks[topic.EventHTTPIngress] = ingest.NewHttpIngressEventSink(
		ingress.Create)
	sinks[topic.EventHTTPEgress] = ingest.NewHttpEgressEventSink(
		egress.Create)

	return sinks, nil
}

// newRuleSinks the sink of each topic of the events of the edge rules:
// secrules, rate limits and rulesets, and those of newDeliverySinks.
func newRuleSinks(ctx context.Context,
	engine eventstore.Engine) (map[topic.Topic]ingest.Sink, error) {
	secRules, err := secruleeventsrepo.NewSecRules(ctx, engine)
	if err != nil {
		return nil, err
	}
	secRateLimits, err := secruleeventsrepo.NewSecRateLimits(ctx, engine)
	if err != nil {
		return nil, err
	}
	secRulesets, err := secruleseteventsrepo.New(ctx, engine)
	if err != nil {
		return nil, err
	}
	sinks, err := newDeliverySinks(ctx, engine)
	if err != nil {
		return nil, err
	}

	sinks[topic.EventHTTPSecRule] = ingest.NewSecRuleEventSink(
		secRules.Create)
	sinks[topic.EventHTTPSecRateLimit] = ingest.NewSecRuleEventSink(
		secRateLimits.Create)
	sinks[topic.EventHTTPSecRuleset] = ingest.NewSecRulesetEventSink(
		secRulesets.Create)

	return sinks, nil
}

// newDeliverySinks the sink of each topic of the events of the delivery
// rules: traffic rules, CDN rules and waiting rooms.
func newDeliverySinks(ctx context.Context,
	engine eventstore.Engine) (map[topic.Topic]ingest.Sink, error) {
	trafficRules, err := trafficruleeventsrepo.New(ctx, engine)
	if err != nil {
		return nil, err
	}
	cdnRules, err := cdnruleeventsrepo.New(ctx, engine)
	if err != nil {
		return nil, err
	}
	waitingRooms, err := waitingroomeventsrepo.New(ctx, engine)
	if err != nil {
		return nil, err
	}

	return map[topic.Topic]ingest.Sink{
		topic.EventHTTPTrafficRule: ingest.NewTrafficRuleEventSink(
			trafficRules.Create),
		topic.EventHTTPCDNRule: ingest.NewCDNRuleEventSink(
			cdnRules.Create),
		topic.EventHTTPWaitingRoom: ingest.NewWaitingRoomEventSink(
			waitingRooms.Create),
	}, nil
}
