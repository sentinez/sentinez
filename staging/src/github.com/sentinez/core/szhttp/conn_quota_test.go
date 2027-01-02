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

package szhttp

import (
	"errors"
	"io"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seats a ConnQuota of left places.
type seats struct{ left int }

func (s *seats) Acquire() (func(), error) {
	if s.left == 0 {
		return nil, ErrConnQuota
	}
	s.left--

	return func() { s.left++ }, nil
}

// pipeConn dials one end of a pipe.
func pipeConn() (net.Conn, error) {
	conn, _ := net.Pipe()

	return conn, nil
}

func TestDialInHoldsAPlaceUntilClosed(t *testing.T) {
	quota := &seats{left: 1}

	conn, err := DialIn(quota, pipeConn)
	require.NoError(t, err)
	assert.Zero(t, quota.left)

	_, err = DialIn(quota, func() (net.Conn, error) {
		t.Error("dialed without a place")
		return pipeConn()
	})
	require.ErrorIs(t, err, ErrConnQuota)

	require.NoError(t, conn.Close())
	_ = conn.Close()
	assert.Equal(t, 1, quota.left, "given back once")
}

func TestDialInFailedHoldsNone(t *testing.T) {
	quota, errDial := &seats{left: 1}, errors.New("refused")

	conn, err := DialIn(quota, func() (net.Conn, error) {
		return nil, errDial
	})

	require.ErrorIs(t, err, errDial)
	assert.Nil(t, conn)
	assert.Equal(t, 1, quota.left)
}

func TestDialInWithoutQuota(t *testing.T) {
	want, _ := net.Pipe()

	got, err := DialIn(nil, func() (net.Conn, error) { return want, nil })

	require.NoError(t, err)
	assert.Same(t, want, got, "not wrapped")
}

// TestDialInHalfCloses a connection with a place half-closes as the one it
// wraps: the peer reads its end, and may still answer.
func TestDialInHalfCloses(t *testing.T) {
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = lis.Close() }()

	conn, err := DialIn(&seats{left: 1}, func() (net.Conn, error) {
		return net.Dial("tcp", lis.Addr().String())
	})
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	peer, err := lis.Accept()
	require.NoError(t, err)

	half, ok := conn.(interface{ CloseWrite() error })
	require.True(t, ok)
	require.NoError(t, half.CloseWrite())

	_, err = io.ReadAll(peer)
	require.NoError(t, err)
	_, err = io.WriteString(peer, "late")
	require.NoError(t, err)
	require.NoError(t, peer.Close())
	got, err := io.ReadAll(conn)
	require.NoError(t, err)
	assert.Equal(t, "late", string(got))
}

func TestDialInCannotHalfCloseAPipe(t *testing.T) {
	conn, err := DialIn(&seats{left: 1}, pipeConn)
	require.NoError(t, err)

	half, ok := conn.(interface{ CloseWrite() error })
	require.True(t, ok)
	assert.ErrorIs(t, half.CloseWrite(), errors.ErrUnsupported)
}
