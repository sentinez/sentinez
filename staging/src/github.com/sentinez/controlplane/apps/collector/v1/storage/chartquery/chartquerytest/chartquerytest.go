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

// Package chartquerytest helps the tests of the Rollups of the event tables.
package chartquerytest

import (
	"slices"
	"testing"

	"github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery"
	"github.com/sentinez/controlplane/apps/collector/v1/storage/eventsql"
	"github.com/stretchr/testify/assert"
)

// AssertRolledUp fails unless every field is key or in a Rollup: a chart of
// another one scans the events. Those of scanned do on purpose: they must be
// in none.
func AssertRolledUp(t *testing.T, fields []eventsql.Field, key string,
	rollups []chartquery.Rollup, scanned ...string) {
	t.Helper()

	held := map[string]bool{key: true}
	for _, r := range rollups {
		for _, name := range r.Fields {
			held[name] = true
		}
	}

	for _, f := range fields {
		assert.Equal(t, !slices.Contains(scanned, f.Name), held[f.Name],
			f.Name)
	}
}
