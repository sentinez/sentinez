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

package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/pkg/apps/shell/nodes"
	"github.com/sentinez/sentinez/pkg/apps/shell/relay"
	"github.com/sentinez/sentinez/pkg/apps/shell/sandbox"
)

const (
	_outputBytes = 32 << 10
	// _closeTimeout how long the removal of a sandbox may take.
	_closeTimeout = 30 * time.Second
)

var (
	// ErrIdle nothing was typed for too long.
	ErrIdle = errors.New("idle")
	// ErrExpired the shell was open for as long as allowed.
	ErrExpired = errors.New("expired")
	// errLeft the browser left.
	errLeft = errors.New("the browser left")
)

// limits how long a shell lasts.
type limits struct {
	start, idle, life time.Duration
}

func defaultLimits() limits {
	return limits{start: time.Minute, idle: 15 * time.Minute,
		life: time.Hour}
}

// Event what the browser sends: what was typed, or the size of its terminal
// when Input is nil.
type Event struct {
	Input      []byte
	Cols, Rows uint16
}

// Browser the terminal of the user.
type Browser interface {
	// Ready tells that the shell started.
	Ready() error
	// Receive returns what comes next, and fails once the browser left.
	Receive() (Event, error)
	// Write shows what the shell printed.
	io.Writer
	// Close tells why the shell ended, nil when it exited, then ends Receive
	// and Write. Only the first call counts.
	Close(reason error)
}

// Session a shell of user on an edge.
type Session struct {
	id      string
	manager *Manager
	node    nodes.Node
	user    string
	expires time.Time
}

// Run runs the shell for browser until either leaves, or a limit. It
// returns why it ended, nil when the shell exited, its sandbox removed.
func (s *Session) Run(browser Browser) error {
	defer s.manager.release(s)

	ctx, cancel := context.WithTimeoutCause(s.manager.ctx,
		s.manager.limits.life, ErrExpired)
	defer cancel()

	szlog.Infof("shell: session %s: user %q opens a shell on %q", s.id,
		s.user, s.node.Name)
	err := s.run(ctx, browser)
	browser.Close(err)
	szlog.Infof("shell: session %s: user %q: ended: %v", s.id, s.user, err)

	return err
}

func (s *Session) run(ctx context.Context, browser Browser) error {
	conn, err := s.manager.dialer.Dial(s.node.GRPC)
	if err != nil {
		return fmt.Errorf("edge: %w", err)
	}
	defer func() { _ = conn.Close() }()

	start, cancel := context.WithTimeout(ctx, s.manager.limits.start)
	defer cancel()

	box, err := s.manager.runtime.Prepare(start, s.id)
	if err != nil {
		return fmt.Errorf("sandbox: %w", err)
	}
	defer s.remove(ctx, box)

	r, err := relay.Listen(start, box.Relay(), box.Subnet(), relay.Target{
		Edge: edgepb.NewSentinezEdgeServiceClient(conn), HTTP: s.node.HTTP,
		Session: s.id, User: s.user,
	})
	if err != nil {
		return err
	}
	defer r.Close()

	term, err := box.Start(start, s.env())
	if err != nil {
		return fmt.Errorf("sandbox: %w", err)
	}

	return s.pipe(ctx, browser, term)
}

// env what the shell tells the user of itself.
func (s *Session) env() []string {
	return []string{
		"TERM=xterm-256color",
		"SZ_EDGE_NODE=" + s.node.Name,
		"SZ_EDGE_ZONE=" + s.node.Zone,
		"SZ_SHELL_LIFE=" + short(s.manager.limits.life),
		"SZ_SHELL_IDLE=" + short(s.manager.limits.idle),
	}
}

// short writes d without its zero units: 1h, not 1h0m0s.
func short(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = strings.TrimSuffix(s, "0s")
	}
	if strings.HasSuffix(s, "h0m") {
		s = strings.TrimSuffix(s, "0m")
	}

	return s
}

// remove removes box, also when ctx ended.
func (s *Session) remove(ctx context.Context, box sandbox.Sandbox) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx),
		_closeTimeout)
	defer cancel()

	if err := box.Close(ctx); err != nil {
		// Sweep tries again
		szlog.Warnf("shell: session %s: remove the sandbox: %v", s.id, err)
	}
}

// pipe carries what is typed and printed until either side, or ctx, ends.
func (s *Session) pipe(ctx context.Context, browser Browser,
	term sandbox.Terminal) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	var wg sync.WaitGroup
	if err := browser.Ready(); err != nil {
		cancel(errLeft)
	} else {
		wg.Go(func() { cancel(output(browser, term)) })
		wg.Go(func() { cancel(s.input(ctx, browser, term, cancel)) })
	}

	<-ctx.Done()
	err := context.Cause(ctx)
	if errors.Is(err, io.EOF) {
		err = nil
	}

	// both ends, for both goroutines to return
	_ = term.Close()
	browser.Close(err)
	wg.Wait()

	return err
}

// output shows what term prints until it ends, io.EOF when the shell
// exited.
func output(browser Browser, term sandbox.Terminal) error {
	buf := make([]byte, _outputBytes)
	for {
		n, err := term.Read(buf)
		if n > 0 {
			if _, werr := browser.Write(buf[:n]); werr != nil {
				return errLeft
			}
		}

		if err != nil {
			return err
		}
	}
}

// input types what browser sends into term until it leaves, or the shell
// exited.
func (s *Session) input(ctx context.Context, browser Browser,
	term sandbox.Terminal, cancel context.CancelCauseFunc) error {
	idle := time.AfterFunc(s.manager.limits.idle, func() {
		cancel(ErrIdle)
	})
	defer idle.Stop()

	for {
		event, err := browser.Receive()
		if err != nil {
			return errLeft
		}

		if event.Input == nil {
			err = term.Resize(ctx, event.Cols, event.Rows)
			if err != nil {
				szlog.Debugf("shell: session %s: resize: %v", s.id, err)
			}

			continue
		}

		idle.Reset(s.manager.limits.idle)
		if _, err := term.Write(event.Input); err != nil {
			// the shell exited before output saw it
			return io.EOF
		}
	}
}
