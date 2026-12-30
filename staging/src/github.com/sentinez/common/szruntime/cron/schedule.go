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
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

var (
	errNeverRuns = errors.New("cron: schedule never runs")
	errEvery     = errors.New("cron: @every is an interval, use Start")
	errTimeZone  = errors.New("cron: the location is no part of a schedule")
)

// Schedule tells when a job runs.
type Schedule interface {
	// Next returns the first time to run after t, zero for none.
	Next(t time.Time) time.Time
}

// located a Schedule on the wall clock of loc.
type located struct {
	schedule Schedule
	loc      *time.Location
}

// Next implements Schedule.
func (l located) Next(t time.Time) time.Time {
	return l.schedule.Next(t.In(l.loc))
}

// Parse returns the Schedule of spec on the wall clock of loc, nil for UTC.
// spec is a cron expression of 5 fields (minute, hour, day of month, month,
// day of week) or a descriptor, e.g. @hourly, @daily, @weekly, @monthly.
//
// Where the clocks of loc change, a time they skip does not run that day,
// and one they repeat runs twice.
func Parse(spec string, loc *time.Location) (Schedule, error) {
	switch {
	case strings.HasPrefix(spec, "@every"):
		return nil, errEvery
	case strings.Contains(spec, "TZ="):
		return nil, errTimeZone
	}

	schedule, err := cron.ParseStandard(spec)
	if err != nil {
		return nil, fmt.Errorf("cron: schedule %q: %w", spec, err)
	}

	if loc == nil {
		loc = time.UTC
	}

	l := located{schedule: schedule, loc: loc}
	if l.Next(time.Now()).IsZero() {
		return nil, fmt.Errorf("%w: %q", errNeverRuns, spec)
	}

	return l, nil
}

// StartSchedule runs job at the times of s, not at once as Start does, until
// ctx is done. The times that come while job runs are skipped.
//
// The returned channel is closed once the job has stopped, after ctx is
// done.
func StartSchedule(
	ctx context.Context, s Schedule, job func(),
) <-chan struct{} {
	done := make(chan struct{})

	go func() {
		defer close(done)

		next := s.Next(time.Now())
		for !next.IsZero() && sleepUntil(ctx, next) {
			job()

			// a clock set back must not run the same time again
			after := time.Now()
			if after.Before(next) {
				after = next
			}
			next = s.Next(after)
		}
	}()

	return done
}

// sleepUntil waits for t, false when ctx is done before.
func sleepUntil(ctx context.Context, t time.Time) bool {
	timer := time.NewTimer(time.Until(t))
	defer timer.Stop()

	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
