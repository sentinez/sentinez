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

package chains

import "github.com/sentinez/core/szhttp"

// BeforeResponse passes ctx to next, calling fn once with the final status
// while it may still change the headers of the response: right before
// they are sent (szhttp.Context.OnResponseHeader), or once next returned
// on an engine that sends them only then (Hertz).
func BeforeResponse(
	ctx szhttp.Context, next Handler, fn func(status int),
) error {
	done := false
	ctx.OnResponseHeader(func(status int) {
		done = true
		fn(status)
	})

	err := next.Handle(ctx)
	if !done {
		fn(ctx.StatusCode())
	}

	return err
}
