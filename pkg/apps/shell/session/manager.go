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

// Package session runs the shells: who waits for one, how many there are,
// and each from its ticket to the removal of its sandbox.
package session

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/sentinez/pkg/apps/shell/nodes"
	"github.com/sentinez/sentinez/pkg/apps/shell/sandbox"
	"google.golang.org/grpc"
)

const (
	_ticketLife = 30 * time.Second
	_maxPerUser = 2
	_maxShells  = 20
	_sweepEvery = 5 * time.Minute
)

var (
	// ErrTooMany the user, or szshell, has as many shells as allowed.
	ErrTooMany = errors.New("too many shells are open: close one")
	// ErrTicket the ticket is unknown, used or expired.
	ErrTicket = errors.New("the ticket is not valid")
	// ErrStopping szshell is stopping.
	ErrStopping = errors.New("the shell service is stopping")
)

// Dialer connects to the gRPC service of an edge.
type Dialer interface {
	Dial(addr string) (*grpc.ClientConn, error)
}

// Manager the shells of szshell, those waiting for their ticket included.
type Manager struct {
	runtime sandbox.Runtime
	dialer  Dialer
	now     func() time.Time
	limits  limits

	// ctx ends with Shutdown, and the shells with it
	ctx    context.Context
	cancel context.CancelCauseFunc
	wg     sync.WaitGroup

	mu       sync.Mutex
	stopping bool
	// pending the shells booked, by the hash of their ticket
	pending map[[sha256.Size]byte]*Session
	// running the shells started, by id
	running map[string]*Session
}

// NewManager returns the Manager of the shells in sandboxes of runtime.
func NewManager(runtime sandbox.Runtime, dialer Dialer) *Manager {
	ctx, cancel := context.WithCancelCause(context.Background())

	return &Manager{
		runtime: runtime, dialer: dialer, now: time.Now,
		limits: defaultLimits(), ctx: ctx, cancel: cancel,
		pending: make(map[[sha256.Size]byte]*Session),
		running: make(map[string]*Session),
	}
}

// Book keeps a place for a shell of user on node, and returns the ticket
// that starts it.
func (m *Manager) Book(node nodes.Node, user string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.stopping {
		return "", ErrStopping
	}

	m.expire()
	if m.count("") >= _maxShells || m.count(user) >= _maxPerUser {
		return "", ErrTooMany
	}

	ticket := rand.Text()
	m.pending[sha256.Sum256([]byte(ticket))] = &Session{
		id: strings.ToLower(rand.Text()[:16]), manager: m, node: node,
		user: user, expires: m.now().Add(_ticketLife),
	}

	return ticket, nil
}

// expire forgets the shells whose ticket was not used in time.
func (m *Manager) expire() {
	for key, s := range m.pending {
		if !m.now().Before(s.expires) {
			delete(m.pending, key)
		}
	}
}

// count the shells of user, of all for "".
func (m *Manager) count(user string) int {
	n := 0
	for _, s := range m.pending {
		if user == "" || s.user == user {
			n++
		}
	}

	for _, s := range m.running {
		if user == "" || s.user == user {
			n++
		}
	}

	return n
}

// Claim returns the shell of ticket, once. The caller runs it.
func (m *Manager) Claim(ticket string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.stopping {
		return nil, ErrStopping
	}

	m.expire()
	key := sha256.Sum256([]byte(ticket))
	s, ok := m.pending[key]
	if !ok {
		return nil, ErrTicket
	}

	delete(m.pending, key)
	m.running[s.id] = s
	m.wg.Add(1)

	return s, nil
}

// release forgets s, which ended.
func (m *Manager) release(s *Session) {
	m.mu.Lock()
	delete(m.running, s.id)
	m.mu.Unlock()
	m.wg.Done()
}

func (m *Manager) live(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.running[id]

	return ok
}

// Run removes the sandboxes left behind, by a crash first, then now and
// again until ctx is done. It fails when no sandbox could start.
func (m *Manager) Run(ctx context.Context) error {
	if err := m.runtime.Check(ctx); err != nil {
		return err
	}

	ticker := time.NewTicker(_sweepEvery)
	defer ticker.Stop()

	for {
		if err := m.runtime.Sweep(ctx, m.live); err != nil &&
			ctx.Err() == nil {
			szlog.Warnf("shell: remove the sandboxes left: %v", err)
		}

		select {
		case <-ticker.C:
		case <-ctx.Done():
			return nil
		}
	}
}

// Shutdown ends the shells and waits for their sandboxes to be removed,
// until ctx is done.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.stopping = true
	m.mu.Unlock()
	m.cancel(ErrStopping)

	done := make(chan struct{})
	go func() {
		defer close(done)
		m.wg.Wait()
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
