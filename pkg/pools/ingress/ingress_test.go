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

package ingress

import (
	"testing"

	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	"github.com/stretchr/testify/assert"
)

func newEvent() *IngressEvent {
	return &IngressEvent{IngressEvent: &httppb.IngressEvent{}}
}

func TestSetHeaders(t *testing.T) {
	ie := newEvent()

	ie.SetHeaders(append(ie.HeadersBuf(), "A: b\n"...))

	assert.Equal(t, "A: b\n", ie.Headers)
}

func TestReleaseKeepsHeadersBuf(t *testing.T) {
	ie := newEvent()
	ie.SetHeaders(append(ie.HeadersBuf(), "A: b\n"...))

	Release(ie)

	assert.Empty(t, ie.Headers)
	assert.Empty(t, ie.HeadersBuf())
	assert.GreaterOrEqual(t, cap(ie.HeadersBuf()), len("A: b\n"))
}

func TestReleaseDropsLargeHeadersBuf(t *testing.T) {
	ie := newEvent()
	ie.SetHeaders(make([]byte, 0, _maxHeadersCap+1))

	Release(ie)

	assert.Zero(t, cap(ie.HeadersBuf()))
}
