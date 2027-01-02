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

// Package cron runs the periodic jobs of the platform: each Job on its own
// interval or schedule, until the context of Run is done, with the RPC
// clients of the control plane to call, over an in-process conn authorized
// as on the network. A job calls as the cron service (see Name), so only the
// methods whose x_method is marked internal, e.g. Comms.Notify; the others
// answer PermissionDenied.
package cron

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	szcron "github.com/sentinez/common/szruntime/cron"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	"github.com/sentinez/sentinez/pkg/apps/controlplane"
	"github.com/sentinez/sentinez/pkg/interceptor"
)

// Name the service the jobs call the RPCs of the control plane as.
const Name = "cron"

var (
	errNoName     = errors.New("cron: job without name")
	errNoRun      = errors.New("cron: job without run")
	errNoInterval = errors.New("cron: job interval must be positive")
	errWhen       = errors.New("cron: job needs an interval or a schedule")
	errBoth       = errors.New("cron: job has an interval and a schedule")
)

// Job is a task run either every Interval, the first time at startup, or at
// the times of Schedule only. A run that fails is logged; the next one still
// happens. The times that come during a run are skipped, and those missed
// while the process was down are not caught up. Every replica runs the job.
type Job struct {
	Name     string
	Interval time.Duration
	// Schedule is a cron expression, "0 2 * * *" for every day at 02:00, or
	// a descriptor such as @daily: see szcron.Parse.
	Schedule string
	// Location is that of the times of Schedule, nil for UTC.
	Location *time.Location
	Run      func(ctx context.Context, cp *controlplane.Clients) error
}

func (j Job) validate() error {
	switch {
	case j.Name == "":
		return errNoName
	case j.Run == nil:
		return fmt.Errorf("%s: %w", j.Name, errNoRun)
	case j.Interval == 0 && j.Schedule == "":
		return fmt.Errorf("%s: %w", j.Name, errWhen)
	case j.Interval != 0 && j.Schedule != "":
		return fmt.Errorf("%s: %w", j.Name, errBoth)
	case j.Interval < 0:
		return fmt.Errorf("%s: %w", j.Name, errNoInterval)
	}

	return nil
}

// task is a valid Job.
type task struct {
	Job
	// schedule is nil for a job on an interval.
	schedule szcron.Schedule
}

func newTask(j Job) (task, error) {
	if err := j.validate(); err != nil {
		return task{}, err
	}

	if j.Schedule == "" {
		return task{Job: j}, nil
	}

	schedule, err := szcron.Parse(j.Schedule, j.Location)
	if err != nil {
		return task{}, fmt.Errorf("%s: %w", j.Name, err)
	}

	return task{Job: j, schedule: schedule}, nil
}

// start runs the task until ctx is done, then closes the channel.
func (t task) start(ctx context.Context,
	cp *controlplane.Clients) <-chan struct{} {
	run := func() { runOnce(ctx, cp, t.Job) }
	if t.schedule != nil {
		return szcron.StartSchedule(ctx, t.schedule, run)
	}

	return szcron.Start(ctx, t.Interval, run)
}

// Server schedules its jobs.
type Server struct {
	clients *controlplane.Clients
	conn    *grpcgateway.LocalConn
	tasks   []task
}

// New returns the Server of jobs, which call the handlers h serves.
func New(h *controlplane.Handlers, jobs ...Job) (*Server, error) {
	tasks := make([]task, 0, len(jobs))
	for _, j := range jobs {
		t, err := newTask(j)
		if err != nil {
			return nil, err
		}

		tasks = append(tasks, t)
	}

	clients, conn := h.Local(interceptor.LocalOptions(h.Roles)...)

	return &Server{
		clients: clients,
		conn:    conn,
		tasks:   tasks,
	}, nil
}

// Run runs the jobs until ctx is done: those on an interval once, then every
// interval, the others on their schedule. It returns once the runs in flight
// have ended. The jobs are concurrent.
func (s *Server) Run(ctx context.Context) error {
	szlog.Infof("cron: %d jobs scheduled", len(s.tasks))

	ctx = headers.WithService(ctx, Name)

	var wg sync.WaitGroup
	for _, t := range s.tasks {
		wg.Go(func() { <-t.start(ctx, s.clients) })
	}

	wg.Wait()

	return s.conn.Close()
}

func runOnce(ctx context.Context, cp *controlplane.Clients, j Job) {
	if ctx.Err() != nil {
		return
	}

	start := time.Now()
	if err := j.Run(ctx, cp); err != nil {
		szlog.Errorf("cron: %s: %v", j.Name, err)
		return
	}

	szlog.DebugFn(func() string {
		return fmt.Sprintf("cron: %s done in %s", j.Name, time.Since(start))
	})
}
