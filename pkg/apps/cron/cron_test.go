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
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sentinez/sentinez/pkg/apps/controlplane"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func noop(context.Context, *controlplane.Clients) error { return nil }

// handlers the Handlers of the jobs that call no RPC.
func handlers(t *testing.T) *controlplane.Handlers {
	t.Helper()

	return &controlplane.Handlers{Comms: comms(t)}
}

type invalidJobTest struct {
	name string
	give Job
	want error
}

func invalidJobTests() []invalidJobTest {
	return []invalidJobTest{
		{
			name: "no name",
			give: Job{Interval: time.Second, Run: noop},
			want: errNoName,
		},
		{
			name: "no run",
			give: Job{Name: "a", Interval: time.Second},
			want: errNoRun,
		},
		{
			name: "neither interval nor schedule",
			give: Job{Name: "a", Run: noop},
			want: errWhen,
		},
		{
			name: "interval and schedule",
			give: Job{Name: "a", Interval: time.Second, Schedule: "@daily",
				Run: noop},
			want: errBoth,
		},
		{
			name: "negative interval",
			give: Job{Name: "a", Interval: -1, Run: noop},
			want: errNoInterval,
		},
	}
}

func TestNewRejectsInvalidJobs(t *testing.T) {
	for _, tt := range invalidJobTests() {
		t.Run(tt.name, func(t *testing.T) {
			_, err := New(handlers(t), tt.give)

			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestRunRepeatsUntilDone(t *testing.T) {
	var runs atomic.Int32
	ctx, cancel := context.WithCancel(context.Background())
	s, err := New(handlers(t), Job{
		Name:     "count",
		Interval: time.Millisecond,
		Run: func(_ context.Context, cp *controlplane.Clients) error {
			assert.NotNil(t, cp)
			if runs.Add(1) == 3 {
				cancel()
			}
			return errors.New("logged, not fatal")
		},
	})
	require.NoError(t, err)
	require.NotNil(t, s)

	require.NoError(t, s.Run(ctx))
	assert.GreaterOrEqual(t, runs.Load(), int32(3))
}

func TestNewNamesJobOfInvalidSchedule(t *testing.T) {
	_, err := New(handlers(t),
		Job{Name: "report", Schedule: "0 25 * * *", Run: noop})

	assert.ErrorContains(t, err, "report: ")
	assert.ErrorContains(t, err, "0 25 * * *")
}

func TestTaskOnSchedule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var runs []time.Time
		tk, err := newTask(Job{
			Name:     "report",
			Schedule: "0 2 * * *",
			Location: time.FixedZone("UTC+7", 7*60*60),
			Run: func(context.Context, *controlplane.Clients) error {
				runs = append(runs, time.Now().UTC())
				return errors.New("logged, not fatal")
			},
		})
		require.NoError(t, err)

		// the fake clock starts at midnight UTC, 2000-01-01
		ctx, cancel := context.WithTimeout(t.Context(), 48*time.Hour)
		defer cancel()
		<-tk.start(ctx, nil)

		assert.Equal(t, []time.Time{
			time.Date(2000, 1, 1, 19, 0, 0, 0, time.UTC),
			time.Date(2000, 1, 2, 19, 0, 0, 0, time.UTC),
		}, runs)
	})
}
