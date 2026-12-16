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

package byname

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type rule struct{ id, name string }

func (r rule) GetId() string   { return r.id }
func (r rule) GetName() string { return r.name }

func TestUpsertGivesTheStoredId(t *testing.T) {
	stored := []rule{{"r_1", "a"}, {"r_2", "b"}}
	got := map[string]string{}

	err := Upsert(t.Context(), stored, []rule{{name: "a"}, {name: "c"}},
		func(_ context.Context, m rule, id string) error {
			got[m.name] = id
			return nil
		})

	require.NoError(t, err)
	assert.Equal(t, map[string]string{"a": "r_1", "c": ""}, got)
}

func TestUpsertRefusesAnUnnamedRule(t *testing.T) {
	err := Upsert(t.Context(), nil, []rule{{}},
		func(context.Context, rule, string) error { return nil })

	require.ErrorIs(t, err, ErrUnnamed)
}
