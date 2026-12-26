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

// Package eventsrepo reads the edge events stored by the collector, and
// their histograms: the read side of the analytic.
package eventsrepo

import (
	"context"
	"fmt"

	analyticrepos "github.com/sentinez/controlplane/apps/analytic/v1/repos"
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

// New returns the Events of the tables of the collector; the tables and
// their histograms are synced on the way, as the collector does.
func New(ctx context.Context,
	appConf *settingpb.Config) (*analyticrepos.Events, error) {
	engine, err := engines.Open(appConf)
	if err != nil {
		return nil, err
	}

	events := &analyticrepos.Events{}

	events.HttpIngress, err = httpingresseventrepo.New(ctx, engine)
	if err != nil {
		return nil, fmt.Errorf("http ingress: %w", err)
	}

	events.HttpEgress, err = httpegresseventsrepo.New(ctx, engine)
	if err != nil {
		return nil, fmt.Errorf("http egress: %w", err)
	}

	if err = newRules(ctx, engine, events); err != nil {
		return nil, err
	}

	events.Bandwidth, err = bandwidtheventsrepo.New(ctx, engine)
	if err != nil {
		return nil, fmt.Errorf("bandwidth: %w", err)
	}

	events.AuditLog, err = auditlogsrepo.New(ctx, engine)
	if err != nil {
		return nil, fmt.Errorf("audit log: %w", err)
	}

	return events, nil
}

// newRules sets the readers of the events of the edge rules in events.
func newRules(ctx context.Context, engine eventstore.Engine,
	events *analyticrepos.Events) error {
	var err error

	events.SecRule, err = secruleeventsrepo.NewSecRules(ctx, engine)
	if err != nil {
		return fmt.Errorf("secrule: %w", err)
	}

	events.SecRateLimit, err = secruleeventsrepo.NewSecRateLimits(ctx, engine)
	if err != nil {
		return fmt.Errorf("rate limit: %w", err)
	}

	events.SecRuleset, err = secruleseteventsrepo.New(ctx, engine)
	if err != nil {
		return fmt.Errorf("ruleset: %w", err)
	}

	events.TrafficRule, err = trafficruleeventsrepo.New(ctx, engine)
	if err != nil {
		return fmt.Errorf("traffic rule: %w", err)
	}

	events.CDNRule, err = cdnruleeventsrepo.New(ctx, engine)
	if err != nil {
		return fmt.Errorf("cdn rule: %w", err)
	}

	events.WaitingRoom, err = waitingroomeventsrepo.New(ctx, engine)
	if err != nil {
		return fmt.Errorf("waiting room: %w", err)
	}

	return nil
}
