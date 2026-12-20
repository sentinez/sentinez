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
// interval, until the context of Run is done, with the RPC clients of the
// control plane to call, over an in-process conn authorized as on the
// network. A job calls as the cron service (see Name), so only the
// methods whose x_method lists CONTROL_PLANE_SERVICE, e.g.
// Communication.Notify; the others answer PermissionDenied.
package cron

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	"github.com/sentinez/pkg/szlog"
	szcron "github.com/sentinez/pkg/szruntime/cron"
	"github.com/sentinez/sentinez/pkg/apps/controlplane"
	"github.com/sentinez/sentinez/pkg/interceptor"
)

// Name the service the jobs call the RPCs of the control plane as.
const Name = "cron"

var (
	errNoName     = errors.New("cron: job without name")
	errNoRun      = errors.New("cron: job without run")
	errNoInterval = errors.New("cron: job interval must be positive")
)

// Job is a task run every Interval. A run that fails is logged; the next
// one still happens.
type Job struct {
	Name     string
	Interval time.Duration
	Run      func(ctx context.Context, cp *controlplane.Clients) error
}

func (j Job) validate() error {
	switch {
	case j.Name == "":
		return errNoName
	case j.Run == nil:
		return fmt.Errorf("%s: %w", j.Name, errNoRun)
	case j.Interval <= 0:
		return fmt.Errorf("%s: %w", j.Name, errNoInterval)
	}

	return nil
}

// Server schedules its jobs.
type Server struct {
	clients *controlplane.Clients
	conn    *grpcgateway.LocalConn
	jobs    []Job
}

// New returns the Server of jobs, which call the handlers h serves.
func New(h *controlplane.Handlers, jobs ...Job) (*Server, error) {
	for _, j := range jobs {
		if err := j.validate(); err != nil {
			return nil, err
		}
	}

	clients, conn := h.Local(interceptor.LocalOptions()...)

	return &Server{
		clients: clients,
		conn:    conn,
		jobs:    append([]Job(nil), jobs...),
	}, nil
}

// Run runs every job once, then on its interval, until ctx is done; it
// returns once the runs in flight have ended. The first runs of the jobs
// are concurrent.
func (s *Server) Run(ctx context.Context) error {
	szlog.Infof("cron: %d jobs scheduled", len(s.jobs))

	ctx = headers.WithService(ctx, Name)

	var wg sync.WaitGroup
	for _, j := range s.jobs {
		wg.Go(func() {
			<-szcron.Start(ctx, j.Interval, func() {
				runOnce(ctx, s.clients, j)
			})
		})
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
