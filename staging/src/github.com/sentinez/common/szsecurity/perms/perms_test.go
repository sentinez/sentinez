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

package perms

import (
	"testing"

	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
)

// nolint:funlen
func TestAllow(t *testing.T) {
	var (
		user    = &typepb.XMethod{}
		service = &typepb.XMethod{Internal: true}
		public  = &typepb.XMethod{Public: true}
	)

	tests := []struct {
		name         string
		giveMethod   *typepb.XMethod
		giveInternal bool
		wantErr      error
	}{
		{"user", user, false, nil},
		{"user, no option", nil, false, nil},
		{"user on a service method", service, false, errServiceMethod},
		{"user on a public method", public, false, nil},
		{"service", service, true, nil},
		{"service on a user method", user, true, errUserMethod},
		{"service, no option", nil, true, errUserMethod},
		{"service on a public method", public, true, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorIs(t,
				Allow(tt.giveMethod, tt.giveInternal), tt.wantErr)
		})
	}
}
