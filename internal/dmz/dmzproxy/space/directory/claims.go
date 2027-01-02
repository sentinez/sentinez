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

// Package directory tells which resource holds each namespace and custom
// domain of the edge, resolves the hosts of the requests by it, and keeps the
// settings that wait for a name another one holds.
package directory

import (
	"sync"

	"github.com/sentinez/common/szsync"
)

// Claims the holder of each key: the resource id of a namespace, the namespace
// of a custom domain (Hosts).
type Claims struct {
	// mu orders the writes; held is read without it
	mu   sync.Mutex
	held *szsync.Map[string, string]
}

// NewClaims no key is held yet.
func NewClaims() *Claims {
	return &Claims{held: szsync.NewMap[string, string]()}
}

// Holder of key.
func (c *Claims) Holder(key string) (string, bool) {
	return c.held.Load(key)
}

// All the holders, by key.
func (c *Claims) All() map[string]string {
	all := make(map[string]string)
	c.held.Range(func(key, holder string) bool {
		all[key] = holder

		return true
	})

	return all
}

// Claim gives key to holder, unless another one holds it: it returns the
// holder.
func (c *Claims) Claim(key, holder string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if cur, ok := c.held.Load(key); ok && cur != holder {
		return cur, false
	}

	c.held.Store(key, holder)

	return holder, true
}

// Take gives key to holder, whoever held it.
func (c *Claims) Take(key, holder string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.held.Store(key, holder)
}

// Release frees key if holder holds it, and reports whether it did.
func (c *Claims) Release(key, holder string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if cur, ok := c.held.Load(key); !ok || cur != holder {
		return false
	}

	c.held.Delete(key)

	return true
}
