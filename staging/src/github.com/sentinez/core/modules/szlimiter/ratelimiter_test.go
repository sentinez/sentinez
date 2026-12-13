// Copyright 2025 Sentinéz Labs.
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

package szlimiter

import (
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRateLimiter_BlockIsPerKey(t *testing.T) {
	lim := NewRateLimiter(time.Second, _size, 2)

	for _, want := range []bool{true, true, false} {
		assert.Equal(t, want, lim.AllowN("1.1.1.1", _t1, 1))
	}

	assert.True(t, lim.AllowN("2.2.2.2", _t2, 1))
}

func TestRateLimiter_BlockForTimeout(t *testing.T) {
	lim := NewRateLimiter(500*time.Millisecond, _size, 1)

	tests := []struct {
		give time.Time
		want bool
	}{
		{give: _t1, want: true},
		// over the limit: blocked until t7
		{give: _t2, want: false},
		// within the timeout; does not extend it
		{give: _t5, want: false},
		{give: _t6, want: false},
		// timeout over, but the window still holds the request of t1
		{give: _t0.Add(7 * _d), want: false},
		// blocked again until t13, then the window has moved on
		{give: _t13, want: true},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, lim.AllowN("k", tt.give, 1),
			"AllowN(%v)", tt.give.Sub(_t0))
	}
}

func TestRateLimiter_ExpireIdle(t *testing.T) {
	lim := NewRateLimiter(5*time.Second, _size, 1)

	require.True(t, lim.AllowN("a", _t1, 1))
	require.False(t, lim.AllowN("b", _t1, 2))
	require.Equal(t, int64(2), lim.Len())

	// a is idle for two windows, b is still blocked
	lim.AllowN("c", _t1.Add(2*_size), 1)
	assert.Equal(t, int64(2), lim.Len())
	assert.Zero(t, lim.Count("a"))
}

func TestRateLimiter_ExpireBlockedAfterTimeout(t *testing.T) {
	lim := NewRateLimiter(5*time.Second, _size, 1)

	require.False(t, lim.AllowN("b", _t1, 2))

	// b is idle, still blocked: kept
	lim.AllowN("c", _t1.Add(2*_size), 1)
	require.Equal(t, int64(2), lim.Len())

	// b and c are idle, b no longer blocked
	assert.True(t, lim.AllowN("d", _t1.Add(6*_size), 1))
	assert.Equal(t, int64(1), lim.Len())
}

func TestRateLimiter_MaxRecords(t *testing.T) {
	lim := NewRateLimiter(time.Second, _size, 2, WithMaxRecords(1))
	keys := sameShardKeys(t, 3)
	b, c, d := keys[0], keys[1], keys[2]

	require.True(t, lim.AllowN("a", _t1, 1))

	// b, c and d share an overflow record
	assert.True(t, lim.AllowN(b, _t1, 1))
	assert.True(t, lim.AllowN(c, _t1, 1))
	assert.False(t, lim.AllowN(d, _t1, 1))
	assert.Equal(t, int64(1), lim.Len())

	// a is not limited by the overflow
	assert.True(t, lim.AllowN("a", _t1, 1))
}

func TestRateLimiter_OverflowSharded(t *testing.T) {
	lim := NewRateLimiter(time.Second, _size, 1, WithMaxRecords(1))
	b := sameShardKeys(t, 1)[0]
	other := otherShardKey(t, b)

	require.True(t, lim.AllowN("a", _t1, 1))
	require.True(t, lim.AllowN(b, _t1, 1))

	// b blocked its shard only
	assert.False(t, lim.AllowN(b, _t1, 1))
	assert.True(t, lim.AllowN(other, _t1, 1))
}

func TestRateLimiter_OnBlockOnce(t *testing.T) {
	var got []string
	var gotUntil []time.Time
	lim := NewRateLimiter(500*time.Millisecond, _size, 1,
		WithOnBlock(func(key string, until time.Time) {
			got = append(got, key)
			gotUntil = append(gotUntil, until)
		}))

	for _, at := range []time.Time{_t1, _t2, _t3, _t4} {
		lim.AllowN("k", at, 1)
	}

	assert.Equal(t, []string{"k"}, got)
	assert.Equal(t, []time.Time{time.UnixMilli(_t2.UnixMilli() + 500)},
		gotUntil)
}

func TestRateLimiter_OnBlockNotOverflow(t *testing.T) {
	var got []string
	lim := NewRateLimiter(time.Second, _size, 1, WithMaxRecords(1),
		WithOnBlock(func(key string, _ time.Time) { got = append(got, key) }))

	require.True(t, lim.AllowN("a", _t1, 1))
	require.True(t, lim.AllowN("b", _t1, 1))
	require.False(t, lim.AllowN("b", _t1, 1))

	assert.Empty(t, got)
}

func TestRateLimiter_ConcurrentExact(t *testing.T) {
	const workers, perWorker = 16, 500
	lim := NewRateLimiter(time.Second, time.Hour, workers*perWorker)

	var allowed atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			// one more than the limit in all
			for range perWorker + 1 {
				if lim.Allow("k") {
					allowed.Add(1)
				}
			}
		})
	}
	wg.Wait()

	assert.Equal(t, int64(workers*perWorker), allowed.Load())
	assert.Equal(t, int64(workers*perWorker), lim.Count("k"))
}

func TestRateLimiter_Concurrent(t *testing.T) {
	const workers, perWorker = 8, 100
	lim := NewRateLimiter(time.Second, time.Hour, workers*perWorker)

	var wg sync.WaitGroup
	for i := range workers {
		wg.Go(func() {
			for range perWorker {
				lim.Allow("k")
				lim.Allow(strconv.Itoa(i))
			}
		})
	}
	wg.Wait()

	assert.Equal(t, int64(workers*perWorker), lim.Count("k"))
	assert.Equal(t, int64(workers+1), lim.Len())
}

func TestRateLimiter_Nil(t *testing.T) {
	var lim *RateLimiter

	assert.True(t, lim.Allow("k"))
	assert.Zero(t, lim.Len())
}

func TestClientKey(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{name: "ipv4", give: "1.2.3.4", want: "1.2.3.4"},
		{name: "ipv6", give: "2001:db8:1:2:3:4:5:6", want: "2001:db8:1:2::/64"},
		{name: "ipv6 same /64", give: "2001:db8:1:2::9",
			want: "2001:db8:1:2::/64"},
		{name: "ipv6 zone", give: "fe80::1%eth0", want: "fe80::/64"},
		{name: "ipv4 mapped", give: "::ffff:1.2.3.4", want: "1.2.3.4"},
		{name: "not an ip", give: "unknown", want: "unknown"},
		{name: "empty", give: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ClientKey(tt.give))
		})
	}
}

func BenchmarkRateLimiter_SameKeyParallel(b *testing.B) {
	lim := NewRateLimiter(time.Second, time.Second, 1<<62)

	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			lim.Allow("192.0.2.1")
		}
	})
}

func BenchmarkRateLimiter_BlockedParallel(b *testing.B) {
	lim := NewRateLimiter(time.Hour, time.Hour, 1)
	lim.Allow("192.0.2.1")
	lim.Allow("192.0.2.1")

	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			lim.Allow("192.0.2.1")
		}
	})
}

// sameShardKeys n keys of one overflow shard.
func sameShardKeys(t *testing.T, n int) []string {
	t.Helper()

	var keys []string
	for i := 0; len(keys) < n; i++ {
		k := "k" + strconv.Itoa(i)
		if len(keys) == 0 || overflowShard(k) == overflowShard(keys[0]) {
			keys = append(keys, k)
		}
	}

	return keys
}

// otherShardKey a key of another overflow shard than key.
func otherShardKey(t *testing.T, key string) string {
	t.Helper()

	for i := 0; ; i++ {
		k := "o" + strconv.Itoa(i)
		if overflowShard(k) != overflowShard(key) {
			return k
		}
	}
}

func BenchmarkClientKey_IPv4(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		_ = ClientKey("192.168.10.200")
	}
}

func TestClientAddr(t *testing.T) {
	tests := []struct {
		name string
		give string
		want string
	}{
		{name: "ipv4", give: "1.2.3.4", want: "1.2.3.4"},
		{name: "ipv4 mapped", give: "::ffff:1.2.3.4", want: "1.2.3.4"},
		{name: "ipv6", give: "2001:db8:1:2:3:4:5:6", want: "2001:db8:1:2::"},
		{name: "ipv6 zone", give: "fe80::1%eth0", want: "fe80::"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ClientAddr(netip.MustParseAddr(tt.give))
			assert.Equal(t, netip.MustParseAddr(tt.want), got)
		})
	}
}
