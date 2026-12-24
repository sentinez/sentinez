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

package szcrs

import (
	"fmt"
	"strings"
	"testing"

	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// longList 6000 addresses, over 64 KiB once joined, then last.
func longList(last ...any) []any {
	list := make([]any, 0, 6000+len(last))
	for i := range 6000 {
		list = append(list, fmt.Sprintf("203.%d.%d.100", 100+i/200, i%200))
	}

	return append(list, last...)
}

// TestExclusionLongList a list too long for one line of SecLang scopes the
// exclusion as a short one does, and the rules after it are loaded.
//
//nolint:funlen
func TestExclusionLongList(t *testing.T) {
	const (
		ip     = secpb.FieldSource_FIELD_SOURCE_IP
		header = secpb.FieldSource_FIELD_SOURCE_HEADER
		in     = secpb.Operator_OPERATOR_IN
		notIn  = secpb.Operator_OPERATOR_NOT_IN
	)

	tests := []struct {
		name string
		give *secpb.Expression
		want bool // blocked: the exclusion does not apply
	}{
		{
			name: "in, absent",
			give: exprOf(ip, "", in, longList()),
			want: true,
		},
		{
			name: "in, last",
			give: exprOf(ip, "", in, longList(_giveClient)),
		},
		{
			name: "in, first",
			give: exprOf(ip, "", in, append([]any{_giveClient},
				longList()...)),
		},
		{
			name: "not in, absent",
			give: exprOf(ip, "", notIn, longList()),
		},
		{
			name: "not in, last",
			give: exprOf(ip, "", notIn, longList(_giveClient)),
			want: true,
		},
		{
			name: "header in, absent",
			give: exprOf(header, "User-Agent", in, longList()),
			want: true,
		},
		{
			name: "header in, last",
			give: exprOf(header, "User-Agent", in, longList(_giveAgent)),
		},
		{
			name: "in, and another condition",
			give: expr(and(nil,
				cond(ip, "", in, longList(_giveClient)),
				cond(header, "User-Agent", in, longList()))),
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := blocked(t, &secpb.Exclusion{
				Tags: []string{"attack-sqli"}, Expr: tt.give,
			})

			assert.Equal(t, tt.want, got)
		})
	}
}

// TestGenerateRulesetsLongLine a setting that cannot be split is refused:
// Coraza would load none of the rules after the long line.
//
//nolint:funlen
func TestGenerateRulesetsLongLine(t *testing.T) {
	types := make([]string, 0, 6000)
	for i := range cap(types) {
		types = append(types, fmt.Sprintf("application/type-%d", i))
	}

	tests := []struct {
		name string
		give *secpb.Crs
	}{
		{
			name: "content types",
			give: &secpb.Crs{Request: &secpb.RequestPolicy{
				AllowedContentTypes: types,
			}},
		},
		{
			name: "one long value",
			give: newCrs(&secpb.Exclusion{
				Tags: []string{"attack-sqli"},
				Expr: exprOf(secpb.FieldSource_FIELD_SOURCE_PATH, "",
					secpb.Operator_OPERATOR_PREFIX,
					"/"+strings.Repeat("a", 64<<10)),
			}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.give.Mode = secpb.EngineMode_ENGINE_MODE_ON
			tt.give.Version = secpb.CRSVersion_CRS_VERSION_V4_17_0

			_, err := GenerateRulesets(tt.give)

			require.ErrorIs(t, err, ErrInvalidSetting)
		})
	}
}
