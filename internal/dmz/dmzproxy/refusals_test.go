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

package dmzproxy

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// newTestRefusals refusals on the clock *now, logging into *lines.
func newTestRefusals(now *time.Time, lines *[]string) *refusals {
	r := newRefusals(_blockedClients)
	r.now = func() time.Time { return *now }
	r.logf = func(format string, args ...any) {
		*lines = append(*lines, fmt.Sprintf(format, args...))
	}
	r.lastLog.Store(now.UnixNano())

	return r
}

func TestRefusalsLogOncePerInterval(t *testing.T) {
	now := time.Unix(1000, 0)
	var lines []string
	r := newTestRefusals(&now, &lines)

	r.add("a")
	r.add("a")
	now = now.Add(_refusalLogEvery)
	r.add("a")
	r.add("a")

	assert.Equal(t, []string{
		`edge: refused 3 handshakes of blocked clients of "a" in 10s`,
	}, lines)
}

func TestRefusalsLogPerNamespace(t *testing.T) {
	now := time.Unix(1000, 0)
	var lines []string
	r := newTestRefusals(&now, &lines)

	r.add("a")
	now = now.Add(_refusalLogEvery)
	r.add("b")

	assert.ElementsMatch(t, []string{
		`edge: refused 1 handshakes of blocked clients of "a" in 10s`,
		`edge: refused 1 handshakes of blocked clients of "b" in 10s`,
	}, lines)
}

func TestRefusalsCloseFlushes(t *testing.T) {
	now := time.Unix(1000, 0)
	var lines []string
	r := newTestRefusals(&now, &lines)
	r.add("a")
	now = now.Add(2 * time.Second)

	r.close()
	r.close()

	assert.Equal(t, []string{
		`edge: refused 1 handshakes of blocked clients of "a" in 2s`,
	}, lines)
}

func TestRefusalsNil(t *testing.T) {
	var r *refusals

	assert.NotPanics(t, func() {
		r.add("a")
		r.close()
	})
}
