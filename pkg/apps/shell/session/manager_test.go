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
	"testing"
	"testing/synctest"
	"time"

	"github.com/sentinez/sentinez/pkg/apps/shell/nodes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func book(t *testing.T, m *Manager, user string) string {
	t.Helper()

	ticket, err := m.Book(nodes.Node{Name: "edge"}, user)
	require.NoError(t, err)

	return ticket
}

func TestClaim(t *testing.T) { synctest.Test(t, testClaim) }

func testClaim(t *testing.T) {
	m := NewManager(nil, nil)

	_, err := m.Claim("unknown")
	require.ErrorIs(t, err, ErrTicket)

	ticket := book(t, m, "user")
	s, err := m.Claim(ticket)
	require.NoError(t, err)
	assert.Equal(t, "user", s.user)
	_, err = m.Claim(ticket)
	require.ErrorIs(t, err, ErrTicket, "used twice")

	late := book(t, m, "user")
	time.Sleep(_ticketLife)
	_, err = m.Claim(late)
	require.ErrorIs(t, err, ErrTicket, "expired")
}

func TestBook_PerUser(t *testing.T) { synctest.Test(t, testBookPerUser) }

func testBookPerUser(t *testing.T) {
	m := NewManager(nil, nil)

	s, err := m.Claim(book(t, m, "user"))
	require.NoError(t, err)
	book(t, m, "user")

	_, err = m.Book(nodes.Node{}, "user")
	require.ErrorIs(t, err, ErrTooMany)
	book(t, m, "other")

	// the ticket left unused frees its place, the running shell does not
	time.Sleep(_ticketLife)
	book(t, m, "user")
	_, err = m.Book(nodes.Node{}, "user")
	require.ErrorIs(t, err, ErrTooMany)

	m.release(s)
	book(t, m, "user")
}

func TestBook_All(t *testing.T) {
	m := NewManager(nil, nil)
	for i := range _maxShells {
		book(t, m, string(rune('a'+i)))
	}

	_, err := m.Book(nodes.Node{}, "one more")
	require.ErrorIs(t, err, ErrTooMany)
}

func TestShutdown_TakesNone(t *testing.T) {
	m := NewManager(nil, nil)
	ticket := book(t, m, "user")
	require.NoError(t, m.Shutdown(t.Context()))

	_, err := m.Book(nodes.Node{}, "user")
	require.ErrorIs(t, err, ErrStopping)
	_, err = m.Claim(ticket)
	require.ErrorIs(t, err, ErrStopping)
}
