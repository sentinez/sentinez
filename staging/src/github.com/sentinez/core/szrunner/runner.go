// Copyright 2025 Duc-Hung Ho.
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

// Package szrunner runs one or more apps in the same process and manages
// their lifecycle: start, serve, and graceful shutdown on SIGINT/SIGTERM
// or when any app fails.
package szrunner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/sentinez/common/szlog"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"go.uber.org/fx"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc/grpclog"
)

const (
	// _stopTimeout bounds the stop hooks of all the apps.
	_stopTimeout = 15 * time.Second
	// _drainTimeout bounds the wait for the Serve loops once the apps are
	// stopped.
	_drainTimeout = 5 * time.Second
)

var errServing = errors.New("runner: a serve loop did not return")

// Runner runs a set of Apps sharing the process-wide logging and OTLP
// setup.
type Runner struct {
	opts    []fx.Option
	closers []func(context.Context) error
}

// New sets up logging and OTLP export for the process.
func New(confConstr func() (*settingpb.Config, error),
	scopeName string) (*Runner, error) {
	appConf, err := confConstr()
	if err != nil {
		return nil, err
	}

	logging := szlog.NewConsole(scopeName, szlog.LevelError)
	grpclog.SetLoggerV2(logging)

	level := szlog.ToLevel(appConf.GetFlag().GetLogLevel())
	szlog.SetScopeLogLevel(scopeName, level)

	r := &Runner{}
	if appConf.GetFlag().GetEnvMode() != "dev" {
		r.opts = append(r.opts, fx.NopLogger)
	}

	r.opts = append(r.opts, fx.Provide(confConstr))

	shutdown, err := setupOTLP(appConf)
	if err != nil {
		return nil, err
	}

	r.closers = append(r.closers, shutdown)

	return r, nil
}

// Run starts apps in order, serves them until ctx is done, a signal is
// received or a Serve fails, then stops them in reverse order.
func (r *Runner) Run(ctx context.Context, apps ...*App) error {
	ctx, cancel := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	started, err := r.start(ctx, apps)
	if err == nil {
		err = serve(ctx, apps, func() error {
			return stop(started, _stopTimeout)
		})
	} else {
		err = errors.Join(err, stop(started, _stopTimeout))
	}

	return errors.Join(err, r.close())
}

func (r *Runner) start(ctx context.Context, apps []*App) ([]*fx.App, error) {
	started := make([]*fx.App, 0, len(apps))

	for i, app := range apps {
		fxApp := fx.New(append(r.opts[:len(r.opts):len(r.opts)],
			app.opts...)...)
		if err := fxApp.Start(ctx); err != nil {
			return started, fmt.Errorf("runner: start app %d: %w", i, err)
		}

		started = append(started, fxApp)
	}

	return started, nil
}

// serve runs every Serve loop, calls stop once ctx is done or a loop
// fails, then waits for the loops to return, _drainTimeout at most: the
// process exits next.
func serve(ctx context.Context, apps []*App, stop func() error) error {
	g, gctx := errgroup.WithContext(ctx)

	for _, app := range apps {
		for _, fn := range app.serves {
			g.Go(func() error {
				if err := fn(gctx); !errors.Is(err, http.ErrServerClosed) {
					return err
				}

				return nil
			})
		}
	}

	<-gctx.Done()
	szlog.Infof("[runner] shutting down")

	stopErr := stop()

	return errors.Join(waitFor(g.Wait, _drainTimeout), stopErr)
}

// waitFor returns the error of wait, or errServing after timeout.
func waitFor(wait func() error, timeout time.Duration) error {
	done := make(chan error, 1)
	go func() { done <- wait() }()

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case err := <-done:
		return err
	case <-timer.C:
		return errServing
	}
}

// stop stops apps in reverse order, within timeout. Each one has an equal
// share of the time left, so that one that hangs leaves some to the next.
func stop(apps []*fx.App, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)

	var errs []error
	for i, app := range slices.Backward(apps) {
		share := time.Until(deadline) / time.Duration(i+1)
		if err := stopApp(app, share); err != nil {
			errs = append(errs, fmt.Errorf("runner: stop app %d: %w", i, err))
		}
	}

	return errors.Join(errs...)
}

func stopApp(app *fx.App, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	return app.Stop(ctx)
}

func (r *Runner) close() error {
	ctx, cancel := context.WithTimeout(context.Background(), _stopTimeout)
	defer cancel()

	var errs []error
	for _, closeFn := range r.closers {
		errs = append(errs, closeFn(ctx))
	}

	return errors.Join(errs...)
}

// setupOTLP exports the system logs to SZ_OTLP_INTERNAL_URI. When it is
// unset nothing is exported and the returned closer does nothing.
func setupOTLP(appConf *settingpb.Config,
) (func(context.Context) error, error) {
	uri := appConf.Get(settingpb.Sz_SZ_OTLP_INTERNAL_URI)
	if uri == "" {
		return func(context.Context) error { return nil }, nil
	}

	otlpConf, err := szlog.OTLPConfigOf(uri,
		appConf.GetMeta().GetServiceKey())
	if err != nil {
		return nil, fmt.Errorf("runner: %w", err)
	}

	shutdown, err := szlog.SetupOTLP(context.Background(), otlpConf)
	if err != nil {
		return nil, fmt.Errorf("runner: setup otlp: %w", err)
	}

	// Export fails without a collector; only ensure shutdown does not hang.
	return shutdown, nil
}
