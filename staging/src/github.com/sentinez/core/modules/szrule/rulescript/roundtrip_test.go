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

package rulescript_test

import (
	"context"
	"testing"

	"github.com/sentinez/core/modules/internal/httpreq"
	"github.com/sentinez/core/modules/szrule"
	"github.com/sentinez/core/modules/szrule/rulescript"
	"github.com/sentinez/core/szhttp"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	rulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/rule/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_srcHeader = rulepb.FieldSource_FIELD_SOURCE_HEADER
	_srcQuery  = rulepb.FieldSource_FIELD_SOURCE_QUERY
	_srcPath   = rulepb.FieldSource_FIELD_SOURCE_PATH
)

// TestRoundTripEval evaluates an expr and the expr of its script, read
// back, on the same requests: they agree, a request without any header
// or query included.
//
//nolint:funlen
func TestRoundTripEval(t *testing.T) {
	list := func(keys ...any) *structpb.Value {
		v, err := structpb.NewList(keys)
		require.NoError(t, err)

		return structpb.NewListValue(v)
	}
	one := structpb.NewStringValue

	tests := []struct {
		name     string
		giveExpr *rulepb.Expression
	}{
		{"header in", expr(presence(_srcHeader,
			rulepb.Operator_OPERATOR_IN, list("X-A", "X-B")))},
		{"header not in", expr(presence(_srcHeader,
			rulepb.Operator_OPERATOR_NOT_IN, list("X-A", "X-B")))},
		{"header eq", expr(presence(_srcHeader,
			rulepb.Operator_OPERATOR_EQ, one("X-A")))},
		{"header ne", expr(presence(_srcHeader,
			rulepb.Operator_OPERATOR_NE, one("X-A")))},
		{"query in", expr(presence(_srcQuery,
			rulepb.Operator_OPERATOR_IN, list("a", "b")))},
		{"query not in", expr(presence(_srcQuery,
			rulepb.Operator_OPERATOR_NOT_IN, list("a", "b")))},
		{"query eq list", expr(presence(_srcQuery,
			rulepb.Operator_OPERATOR_EQ, list("a", "b")))},
		{"query ne list", expr(presence(_srcQuery,
			rulepb.Operator_OPERATOR_NE, list("a", "b")))},
		{"query not in and path", expr(
			presence(_srcQuery, rulepb.Operator_OPERATOR_NOT_IN,
				list("debug")),
			&rulepb.Condition{Source: _srcPath,
				Operator: rulepb.Operator_OPERATOR_PREFIX,
				Value:    one("/api")})},
	}

	block := &rulepb.SecurityAction{
		Type: rulepb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK,
	}
	reqs := requests()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			script, err := rulescript.ToScript(tt.giveExpr, block)
			require.NoError(t, err)

			back, _, err := rulescript.FromScript(script)
			require.NoError(t, err)

			want := szrule.NewEval("a", tt.giveExpr)
			got := szrule.NewEval("b", back)
			for name, req := range reqs {
				assert.Equal(t, want(req, nil), got(req, nil),
					"%s on %s:\n%s", tt.name, name, script)
			}
		})
	}
}

// requests the requests the round trip is evaluated on, by name.
func requests() map[string]szhttp.Request {
	ctx := context.Background()

	return map[string]szhttp.Request{
		"empty": httpreq.NewRequestContext(ctx, &httppb.Request{
			Method: "GET", Path: []byte("/api/x"),
		}),
		"some": httpreq.NewRequestContext(ctx, &httppb.Request{
			Method:  "GET",
			Path:    []byte("/api/x"),
			Headers: []*httppb.RequestHeader{header("X-A", "1")},
			Queries: []*httppb.RequestQuery{query("a", "1")},
		}),
		"all": httpreq.NewRequestContext(ctx, &httppb.Request{
			Method: "GET",
			Path:   []byte("/web"),
			Headers: []*httppb.RequestHeader{
				header("X-A", "1"), header("X-B", "2"),
			},
			Queries: []*httppb.RequestQuery{
				query("a", "1"), query("b", "2"), query("debug", ""),
			},
		}),
	}
}

func header(k string, v ...string) *httppb.RequestHeader {
	return &httppb.RequestHeader{Key: []byte(k), Values: byteValues(v)}
}

func query(k string, v ...string) *httppb.RequestQuery {
	return &httppb.RequestQuery{Key: []byte(k), Values: byteValues(v)}
}

func byteValues(v []string) [][]byte {
	values := make([][]byte, len(v))
	for i, s := range v {
		values[i] = []byte(s)
	}

	return values
}

func presence(src rulepb.FieldSource, op rulepb.Operator,
	v *structpb.Value) *rulepb.Condition {
	return &rulepb.Condition{Source: src, Operator: op, Value: v}
}

// expr the expression of the conditions all true.
func expr(conds ...*rulepb.Condition) *rulepb.Expression {
	rules := make([]*rulepb.Rule, len(conds))
	for i, c := range conds {
		rules[i] = &rulepb.Rule{Condition: c}
	}

	return &rulepb.Expression{OrCondition: []*rulepb.AndCondition{
		{Rules: rules},
	}}
}
