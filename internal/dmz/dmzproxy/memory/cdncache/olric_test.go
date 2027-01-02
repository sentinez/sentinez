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

package cdncache

import (
	"context"
	"io"
	"log"
	"net"
	"testing"
	"time"

	"github.com/olric-data/olric"
	"github.com/olric-data/olric/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testNode is a node of an Olric node of its own, ready once started.
type testNode struct {
	client *olric.EmbeddedClient
	ready  chan struct{}
}

func (n *testNode) DMap(name string) (olric.DMap, error) {
	return n.client.NewDMap(name)
}

func (n *testNode) Ready() <-chan struct{} { return n.ready }

// startOlric starts a lone Olric node on loopback; it is not ready until
// start is called.
func startOlric(t *testing.T) (n *testNode, start func()) {
	t.Helper()

	n = &testNode{ready: make(chan struct{})}
	started := make(chan struct{})

	conf := config.New("local")
	conf.BindAddr, conf.BindPort = "127.0.0.1", freePort(t)
	conf.MemberlistConfig.BindAddr = "127.0.0.1"
	conf.MemberlistConfig.BindPort = freePort(t)
	conf.Logger = log.New(io.Discard, "", 0)
	conf.LogOutput = io.Discard
	conf.Started = func() { close(started) }

	db, err := olric.New(conf)
	require.NoError(t, err)

	n.client = db.NewEmbeddedClient()
	done := make(chan struct{})

	go func() {
		defer close(done)
		_ = db.Start()
	}()

	t.Cleanup(func() {
		_ = db.Shutdown(context.Background())
		<-done
	})

	<-started

	return n, func() { close(n.ready) }
}

func freePort(t *testing.T) int {
	t.Helper()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()

	addr, ok := l.Addr().(*net.TCPAddr)
	require.True(t, ok)

	return addr.Port
}

func TestOlricStoresInTheDMap(t *testing.T) {
	n, start := startOlric(t)
	start()

	s := newOlric(n)
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	_, ok := s.Get(context.Background(), []byte("k"))
	assert.False(t, ok)

	s.Set("tnt_1", []byte("k"), entry(64<<10), time.Minute)

	var got *Entry
	require.Eventually(t, func() bool {
		got, ok = s.Get(context.Background(), []byte("k"))
		return ok
	}, 5*time.Second, 5*time.Millisecond)

	assert.Equal(t, entry(64<<10), got)
}

// TestOlricSkipsAnEntryLargerThanATable sets an entry Olric refuses, then
// a small one: the first is not kept, the writer goes on.
func TestOlricSkipsAnEntryLargerThanATable(t *testing.T) {
	n, start := startOlric(t)
	start()

	s := newOlric(n)
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	s.Set("tnt_1", []byte("big"), entry(4<<20), time.Minute)
	s.Set("tnt_1", []byte("small"), entry(8), time.Minute)

	require.Eventually(t, func() bool {
		_, ok := s.Get(context.Background(), []byte("small"))
		return ok
	}, 5*time.Second, 5*time.Millisecond)

	_, ok := s.Get(context.Background(), []byte("big"))
	assert.False(t, ok)
}

// TestOlricMissesUntilReady checks a node not ready yet: a lookup misses
// without waiting; once ready the store works.
func TestOlricMissesUntilReady(t *testing.T) {
	n, start := startOlric(t)

	s := newOlric(n)
	t.Cleanup(func() { _ = s.Close(context.Background()) })

	_, ok := s.Get(context.Background(), []byte("k"))
	assert.False(t, ok)

	start()

	s.Set("tnt_1", []byte("k"), entry(8), time.Minute)
	require.Eventually(t, func() bool {
		_, ok = s.Get(context.Background(), []byte("k"))
		return ok
	}, 5*time.Second, 5*time.Millisecond)
}
