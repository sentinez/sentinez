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

package actionparam

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/protobuf/types/known/structpb"
)

func TestValue(t *testing.T) {
	tests := []struct {
		name string
		give *structpb.Value
		want string
	}{
		{"string", structpb.NewStringValue("/a"), "/a"},
		{"integer", structpb.NewNumberValue(301), "301"},
		{"float", structpb.NewNumberValue(1.5), "1.5"},
		{"bool", structpb.NewBoolValue(true), "true"},
		{"null", structpb.NewNullValue(), ""},
		{"missing", nil, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, Value(tt.give))
		})
	}
}

func TestString(t *testing.T) {
	params, err := structpb.NewStruct(map[string]any{"status": 301})
	assert.NoError(t, err)

	assert.Equal(t, "301", String(params, "status"))
	assert.Empty(t, String(params, "location"))
	assert.Empty(t, String(nil, "status"))
}
