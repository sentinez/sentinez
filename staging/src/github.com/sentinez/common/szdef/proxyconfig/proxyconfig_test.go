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

package proxyconfig

import (
	"os"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
)

func shipped(t *testing.T) []byte {
	t.Helper()

	data, err := os.ReadFile("../../../../../../../cmd/szedge/v1/proxy.yaml")
	require.NoError(t, err)

	return data
}

func requireRoundTrip(t *testing.T, want *edgepb.Setting) {
	t.Helper()

	data, err := Marshal(want)
	require.NoError(t, err)

	got, err := Parse(data)
	require.NoError(t, err, string(data))
	require.True(t, proto.Equal(want, got), string(data))
}

func TestMarshalShippedProxy(t *testing.T) {
	want, err := Parse(shipped(t))
	require.NoError(t, err)

	requireRoundTrip(t, want)
}

// TestMarshalStrings the strings a YAML decoder may read as another type,
// or fold.
func TestMarshalStrings(t *testing.T) {
	tests := []string{
		"yes", "on", "null", "~", "1.10", "0x1F", "1e3", "2026-12-29",
		"# no comment", "a: b", "- a", "'quoted\"", "{a}", "*a", "&a", "%a",
		" padded ", "tab\there", "é ✓", "a\nb\n", "a\nb", "\n  a\n b\n\n",
		"line\n\n\nend  \n", "a\r\nb", "---\na: b\n", "",
		"? ask the team, then remove", "? a\nb\n", "?", "?why", "-\n \n",
		"a\n\t\n",
		"function match(ctx)\n  return ctx:path() == \"/a\" -- # x\nend\n",
	}

	for _, tt := range tests {
		t.Run(tt, func(t *testing.T) {
			requireRoundTrip(t, &edgepb.Setting{
				Metadata: &edgepb.Metadata{TenantName: tt},
				Scripting: &edgepb.Scripting{
					Scripts: []*edgepb.Script{{Name: tt, Source: tt}},
				},
			})
		})
	}
}

func TestParseAll(t *testing.T) {
	const doc = "setting:\n  metadata:\n    tenantId: "

	tests := []struct {
		name    string
		give    string
		want    []string
		wantErr string
	}{
		{name: "one", give: doc + "a\n", want: []string{"a"}},
		{
			name: "several, one empty",
			give: doc + "a\n---\n# none\n---\n" + doc + "b\n",
			want: []string{"a", "b"},
		},
		{name: "none", give: ""},
		{name: "no setting", give: doc + "a\n---\nother: 1\n",
			wantErr: "document 2: missing 'setting'"},
		{name: "unknown field", give: "setting:\n  nope: 1\n",
			wantErr: "nope"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseAll([]byte(tt.give))
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, tenantsOf(got))
		})
	}
}

func tenantsOf(settings []*edgepb.Setting) []string {
	var ids []string
	for _, s := range settings {
		ids = append(ids, s.GetMetadata().GetTenantId())
	}

	return ids
}
