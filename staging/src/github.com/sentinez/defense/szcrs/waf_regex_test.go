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
	"strings"
	"testing"

	"github.com/corazawaf/coraza/v3"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestExclusionRegexNewline "^", "$" and "." of a pattern do not match at
// a newline of the path, as in the expression of a secrule.
//
//nolint:funlen
func TestExclusionRegexNewline(t *testing.T) {
	tests := []struct {
		name        string
		givePattern string
		givePath    string
		want        bool // blocked: the exclusion does not apply
	}{
		{name: "match", givePattern: "^/editor/", givePath: "/editor/x"},
		{
			name:        "start of a second line",
			givePattern: "^/editor/",
			givePath:    "/index.php/%0A/editor/",
			want:        true,
		},
		{
			name:        "end of the first line",
			givePattern: "^/editor$",
			givePath:    "/editor%0A/index.php",
			want:        true,
		},
		{
			name:        "dot",
			givePattern: "^/editor.*x$",
			givePath:    "/editor%0Ax",
			want:        true,
		},
		{
			name:        "flags of the pattern",
			givePattern: "(?i)^/EDITOR/|^/draft/",
			givePath:    "/draft/x",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			scoped, err := scopedDirectives(newCrs(&secpb.Exclusion{
				Tags: []string{"attack-sqli"},
				Expr: exprOf(secpb.FieldSource_FIELD_SOURCE_PATH, "",
					secpb.Operator_OPERATOR_MATCHES, tt.givePattern),
			}))
			require.NoError(t, err)

			var sb strings.Builder
			sb.WriteString("SecRuleEngine On\n")
			writeDirectives(&sb, scoped)
			sb.WriteString(_attackRule)

			waf, err := coraza.NewWAF(
				coraza.NewWAFConfig().WithDirectives(sb.String()))
			require.NoError(t, err)

			tx := waf.NewTransaction()
			t.Cleanup(func() { assert.NoError(t, tx.Close()) })
			tx.ProcessURI(tt.givePath+"?"+_giveQuery, "GET", "HTTP/1.1")
			tx.ProcessRequestHeaders()
			_, err = tx.ProcessRequestBody()
			require.NoError(t, err)

			assert.Equal(t, tt.want, tx.IsInterrupted())
		})
	}
}
