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
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/memory/settings"
	"github.com/stretchr/testify/assert"
)

func TestTerminates(t *testing.T) {
	const (
		terminated = "term.example.com"
		passed     = "pass.example.com"
	)
	store := settings.New()
	for domain, mode := range map[string]edgepb.TlsMode{
		terminated: edgepb.TlsMode_TLS_MODE_TERMINATE,
		passed:     _passthrough,
	} {
		store.Store(&edgepb.Setting{Ingress: &edgepb.Ingress{
			Resource: &edgepb.Resource{Domain: domain, TlsMode: mode},
		}})
		t.Cleanup(func() { store.Delete(domain) })
	}
	m := &Memory{setting: store}

	tests := []struct {
		name     string
		giveName string
		want     bool
	}{
		{"terminated", terminated, true},
		{"case and dot", "Term.Example.com.", true},
		{"passthrough", passed, false},
		{"unknown domain", "other.example.com", false},
		{"no server name", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, m.Terminates(tt.giveName))
		})
	}
}
