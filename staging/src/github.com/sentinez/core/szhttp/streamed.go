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

package szhttp

// MaxCapturedBody the most bytes of a proxied response every engine keeps for
// ResponseBody: a larger one is streamed, not captured.
const MaxCapturedBody = 4 << 20

// StreamedResponse is a Context of an engine that sends the response once
// the handler returned (Hertz), its proxied body being read from the
// upstream only then.
// Callers assert it themselves, and make fn only then: a helper taking fn
// would allocate it for every request of the other engines.
type StreamedResponse interface {
	// OnResponseEnd calls fn once the body of the response ended, whole
	// or cut short, with the bytes read of it. It reports false, and
	// never calls fn, when no body is still on its way. fn may run on
	// another goroutine, once the context is gone: it must not use it.
	OnResponseEnd(fn func(sent int64)) bool
}
