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

package contents

import (
	"bytes"
	"maps"
	"slices"

	"github.com/sentinez/core/szhttp"
)

// hookHeaders the headers a response had before the stages after the cache
// answered: the ones the hooks of the caching stage set, for this request
// only. A nil one is none.
type hookHeaders struct {
	values map[string][][]byte
	// kept whether the response of the upstream comes with them, before
	// its own ones of the same name. Hertz replaces them.
	kept bool
}

// takeHookHeaders copies the headers of the response to ctx so far: Hertz
// reuses their bytes for the response of the upstream. It returns nil for
// none.
func takeHookHeaders(ctx szhttp.Context) *hookHeaders {
	values := make(map[string][][]byte)
	ctx.VisitResponseHeaders(func(k, v []byte) {
		name := string(k)
		values[name] = append(values[name], bytes.Clone(v))
	})
	if len(values) == 0 {
		return nil
	}

	h := &hookHeaders{values: values}

	// only called by the engines that send the response as it is written
	ctx.OnResponseHeader(func(int) { h.kept = true })

	return h
}

// with returns headers, the ones of the response, as the client gets them:
// with the ones of h it lacks (exchange.RestoreResponseHeaders).
func (h *hookHeaders) with(headers map[string][][]byte) map[string][][]byte {
	if h == nil || h.kept {
		return headers
	}

	out := maps.Clone(h.values)
	maps.Copy(out, headers)

	return out
}

// remove removes the values of h from headers, the ones of the response,
// leaving the ones of the upstream.
func (h *hookHeaders) remove(headers map[string][][]byte) {
	if h == nil || !h.kept {
		return
	}

	for name, values := range h.values {
		got := headers[name]
		// else a later stage replaced them
		if len(got) < len(values) || !slices.EqualFunc(
			got[:len(values)], values, bytes.Equal) {
			continue
		}

		if len(got) == len(values) {
			delete(headers, name)
			continue
		}

		headers[name] = got[len(values):]
	}
}
