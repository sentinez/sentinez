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

package memory

import (
	"sync"

	"github.com/sentinez/common/szsync"
)

// claims the holder of each key: the resource id of a namespace (owners),
// the namespace of a custom domain (hosts).
type claims struct {
	// mu orders the writes; held is read without it
	mu   sync.Mutex
	held *szsync.Map[string, string]
}

func newClaims() *claims {
	return &claims{held: szsync.NewMap[string, string]()}
}

// holder of key.
func (c *claims) holder(key string) (string, bool) {
	return c.held.Load(key)
}

// claim gives key to holder, unless another one holds it: it returns the
// holder.
func (c *claims) claim(key, holder string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if cur, ok := c.held.Load(key); ok && cur != holder {
		return cur, false
	}

	c.held.Store(key, holder)

	return holder, true
}

// take gives key to holder, whoever held it.
func (c *claims) take(key, holder string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.held.Store(key, holder)
}

// release frees key if holder holds it, and reports whether it did.
func (c *claims) release(key, holder string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if cur, ok := c.held.Load(key); !ok || cur != holder {
		return false
	}

	c.held.Delete(key)

	return true
}
