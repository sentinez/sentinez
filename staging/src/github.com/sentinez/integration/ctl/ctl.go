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

// Package ctl is szctl, the CLI that manages the settings of an edge, or of
// the edges of a cluster, through their gRPC service. The root cmd/szctl
// runs it.
package ctl

import (
	"context"
	"errors"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/spf13/cobra"
)

const (
	_defaultTimeout     = 10 * time.Second
	_defaultWaitTimeout = time.Minute
	_defaultPoll        = 500 * time.Millisecond
)

var (
	errNoFile = errors.New("-f is required: a file, a directory or -")
	errNoRef  = errors.New("which one? give its id or its name")
)

// Options what the binary tells the CLI.
type Options struct {
	// Version of the binary, shown by --version.
	Version string
	// ServerName the name the certificate of an edge is verified by.
	ServerName string
}

// app what the commands share: the flags, and the client once connected.
type app struct {
	opts  Options
	flags profileFlags
	// poll how often wait asks the edges
	poll   time.Duration
	client *client
	// tenant the settings are limited to, "" for all
	tenant string
}

// New returns the root command of szctl.
func New(opts Options) *cobra.Command {
	return newRoot(&app{opts: opts, poll: _defaultPoll})
}

func newRoot(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:           "szctl",
		Short:         "Manage the settings of the edges",
		Version:       a.opts.Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(*cobra.Command, []string) {
			// the output is the one of the commands
			szlog.SetLogLevel(szlog.LevelError)
		},
	}
	a.flags.register(root.PersistentFlags())

	root.AddCommand(
		a.statusCmd(), a.getCmd(), a.applyCmd(), a.diffCmd(), a.editCmd(),
		a.deleteCmd(), a.setCmd(), a.toggleCmd("enable", true),
		a.toggleCmd("disable", false), a.contextCmd(),
	)

	return root
}

// run is the RunE of a command that talks to the edges: it connects, calls
// fn and closes the connections.
func (a *app) run(fn func(cmd *cobra.Command, args []string) error,
) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		p, err := a.flags.profile()
		if err != nil {
			return err
		}

		a.client, err = newClient(p, a.opts.ServerName, a.flags.insecure,
			a.flags.timeout)
		if err != nil {
			return err
		}
		defer a.client.close()
		a.tenant = p.Tenant

		return fn(cmd, args)
	}
}

// sleep waits for d, or fails once ctx ends.
func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
