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

package rowsize

import (
	"strings"
	"testing"

	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestCheckRule(t *testing.T) {
	text := func(n int) *structpb.Struct {
		return &structpb.Struct{Fields: map[string]*structpb.Value{
			"a": structpb.NewStringValue(strings.Repeat("x", n)),
		}}
	}

	tests := []struct {
		name string
		give *securitypb.SecRule
		want codes.Code
	}{
		{"empty", &securitypb.SecRule{}, codes.OK},
		{"params", &securitypb.SecRule{ActionParams: text(1 << 10)},
			codes.OK},
		{"large params", &securitypb.SecRule{ActionParams: text(MaxParams)},
			codes.InvalidArgument},
		{"large rule", &securitypb.SecRule{
			Description: strings.Repeat("x", MaxWritten)},
			codes.InvalidArgument},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckRule(tt.give, tt.give.GetActionParams())
			assert.Equal(t, tt.want, status.Code(err), "%v", err)
		})
	}
}
