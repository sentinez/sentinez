// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cron

import (
	"context"
	"errors"
	"fmt"
	"time"

	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	"github.com/sentinez/sentinez/pkg/apps/controlplane"
)

// _recapInterval how often the recaps of the last month still missing are
// looked for: those of a new month, or of a run that failed.
const _recapInterval = time.Hour

// recapJob stores the monthly recaps of the tenants, then notifies them.
func recapJob() Job {
	return Job{Name: "recap", Interval: _recapInterval, Run: runRecap}
}

// runRecap generates the missing recaps a page of tenants at a time, and
// notifies the tenants of the new ones. A tenant that cannot be notified does
// not hold back the others; a page that fails ends the run.
func runRecap(ctx context.Context, cp *controlplane.Clients) error {
	var errs error
	for page := int32(1); ; page++ {
		resp, err := cp.Analytic.GenerateRecaps(ctx,
			&analyticpb.GenerateRecapsRequest{Page: page})
		if err != nil {
			return errors.Join(errs,
				fmt.Errorf("generate recaps, page %d: %w", page, err))
		}

		for _, recap := range resp.GetRecaps() {
			errs = errors.Join(errs, notifyRecap(ctx, cp, recap))
		}

		if !resp.GetMore() {
			return errs
		}
	}
}

// notifyRecap tells the tenant of recap it is ready, unless the month had no
// request.
func notifyRecap(ctx context.Context, cp *controlplane.Clients,
	recap *analyticpb.Recap) error {
	if recap.GetSummary().GetTraffic().GetRequests() == 0 {
		return nil
	}

	_, err := cp.Comms.Notify(ctx, &commspb.NotifyRequest{
		TenantId: recap.GetTenantId(),
		Event:    recapEvent(recap),
	})
	if err != nil {
		return fmt.Errorf("notify recap %s: %w", recap.GetId(), err)
	}

	return nil
}

// recapEvent the notification of recap; that of December, the last month of
// its year, also tells of the recap of the year.
func recapEvent(recap *analyticpb.Recap) *observepb.Notification {
	start := recap.GetPeriodStart().AsTime()
	month := start.Format("January 2006")

	message := fmt.Sprintf("The recap of %s is ready in Analytic, Recap.",
		month)
	if start.Month() == time.December {
		message = fmt.Sprintf("The recaps of %s and of the year %d are "+
			"ready in Analytic, Recap.", month, start.Year())
	}

	return &observepb.Notification{
		Title:    "Recap of " + month,
		NotiType: observepb.NotiType_NOTI_TYPE_INFO,
		Message:  message,
	}
}
