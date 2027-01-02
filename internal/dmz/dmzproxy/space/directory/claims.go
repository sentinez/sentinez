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
// settings that are not served, with why. The requests read the holders at
// any time; who changes the directory takes a lock around it.
package directory

import (
	"github.com/sentinez/common/szsync"
)

// Claims the holder of each key: the resource id of a namespace, the namespace
// of a custom domain (Hosts).
type Claims struct {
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

// Claim gives key to holder, unless another one holds it: it returns the
// holder.
func (c *Claims) Claim(key, holder string) (string, bool) {
	if cur, ok := c.held.Load(key); ok && cur != holder {
		return cur, false
	}

	c.held.Store(key, holder)

	return holder, true
}

// Take gives key to holder, whoever held it.
func (c *Claims) Take(key, holder string) {
	c.held.Store(key, holder)
}

// Release frees key if holder holds it, and reports whether it did.
func (c *Claims) Release(key, holder string) bool {
	if cur, ok := c.held.Load(key); !ok || cur != holder {
		return false
	}

	c.held.Delete(key)

	return true
}
