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

package httpx

import (
	"net/http/httputil"

	"github.com/sentinez/common/szsync"
)

// _copyBufSize the size of the buffer httputil.ReverseProxy copies a body
// with, as the one it makes without a pool.
const _copyBufSize = 32 << 10

var _ httputil.BufferPool = (*copyBufs)(nil)

// _copyBufs the buffers of every reverse proxy: a response is copied out
// of its buffer before the next read, none is kept.
var _copyBufs = &copyBufs{
	pool: szsync.NewPool[[_copyBufSize]byte](),
}

// copyBufs pools arrays, not slices: putting a slice back would allocate
// its header.
type copyBufs struct {
	pool *szsync.Pool[[_copyBufSize]byte]
}

// Get implements httputil.BufferPool.
func (p *copyBufs) Get() []byte {
	return p.pool.Get()[:]
}

// Put implements httputil.BufferPool. A buffer Get did not give is
// dropped.
func (p *copyBufs) Put(b []byte) {
	if cap(b) < _copyBufSize {
		return
	}

	p.pool.Put((*[_copyBufSize]byte)(b[:_copyBufSize]))
}
