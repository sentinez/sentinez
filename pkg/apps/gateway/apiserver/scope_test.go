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

package apiserver

import (
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/sentinez/sentinez/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// _unscreened the REST prefixes Injection skips on purpose.
var _unscreened = []string{"/security", "/delivery"}

// routePrefixes the first segment of every path of the OpenAPI documents,
// e.g. "/iam" for "/iam/login".
func routePrefixes(t *testing.T) []string {
	t.Helper()

	docs, err := fs.Glob(api.DocsV1(), "*.swagger.json")
	require.NoError(t, err)
	require.NotEmpty(t, docs)

	var prefixes []string
	for _, name := range docs {
		raw, err := fs.ReadFile(api.DocsV1(), name)
		require.NoError(t, err)

		var doc struct {
			Paths map[string]json.RawMessage `json:"paths"`
		}
		require.NoError(t, json.Unmarshal(raw, &doc), name)

		for path := range doc.Paths {
			first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
			prefixes = append(prefixes, "/"+first)
		}
	}

	slices.Sort(prefixes)
	return slices.Compact(prefixes)
}

// TestScopeCoversRoutes keeps _scope in step with the services: each REST
// prefix is screened or exempted on purpose, and no entry is stale.
func TestScopeCoversRoutes(t *testing.T) {
	prefixes := routePrefixes(t)

	for _, prefix := range prefixes {
		assert.True(t, slices.Contains(_scope, prefix) ||
			slices.Contains(_unscreened, prefix),
			"%s is neither in _scope nor in _unscreened", prefix)
	}

	for _, prefix := range _scope {
		assert.Contains(t, prefixes, prefix, "stale _scope entry")
	}
}
