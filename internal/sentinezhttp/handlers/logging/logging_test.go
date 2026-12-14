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

package logging

import (
	"testing"

	"github.com/sentinez/sentinez/pkg/pools/ingress"
	"github.com/stretchr/testify/assert"
)

func TestSetHeaders(t *testing.T) {
	ctx := &fakeContext{headers: [][2]string{
		{"User-Agent", "ua"},
		{"Cookie", "a=b"},
		{"authorization", "Bearer secret"},
		{"Accept", "*/*"},
	}}
	event := ingress.Acquire()
	defer ingress.Release(event)

	setHeaders(ctx, event)

	assert.Equal(t, "User-Agent: ua\nAccept: */*\n", event.Headers)
}

func TestSetHeadersNone(t *testing.T) {
	event := ingress.Acquire()
	defer ingress.Release(event)

	setHeaders(&fakeContext{}, event)

	assert.Empty(t, event.Headers)
}
