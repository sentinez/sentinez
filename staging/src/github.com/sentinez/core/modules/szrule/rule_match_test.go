// Copyright 2025 Duc-Hung Ho.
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

package szrule

import (
	"context"
	"testing"

	"github.com/sentinez/core/modules/internal/httpreq"
	"github.com/sentinez/core/szhttp"
	httppb "github.com/sentinez/sentinez/api/proto/sentinez/types/net/http/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// nolint
func newTestContext() szhttp.Request {
	reqCtx := &httppb.Request{
		Body: []byte(`{"message":"hello world"}`),
		Headers: []*httppb.RequestHeader{
			{Key: []byte("Host"), Values: [][]byte{[]byte("example.com")}},
			{Key: []byte("User-Agent"), Values: [][]byte{[]byte("test-agent/1.0")}},
		},
		Host:        "example.com",
		ClientIp:    "192.168.1.100",
		Fingerprint: "t13d1516h2_8daaf1195655_e49aeecd9438",
		Method:      "PUT",
		Path:        []byte("/api/test"),
		Queries: []*httppb.RequestQuery{
			{Key: []byte("search"), Values: [][]byte{[]byte("golang")}},
			{Key: []byte("page"), Values: [][]byte{[]byte("1")}},
		},
		Scheme: "https",
	}
	return httpreq.NewRequestContext(context.Background(), reqCtx)
}

// newEmptyContext a request without headers nor query.
func newEmptyContext() szhttp.Request {
	return httpreq.NewRequestContext(context.Background(), &httppb.Request{
		Method: "GET", Path: []byte("/"), Host: "example.com",
	})
}

// nolint
func TestMatchSourceBody(t *testing.T) {
	ctx := newTestContext()

	tests := []struct {
		name   string
		op     secpb.Operator
		val    string
		expect bool
	}{
		{"Contains hello", secpb.Operator_OPERATOR_CONTAINS, "hello", true},
		{"Contains foo", secpb.Operator_OPERATOR_CONTAINS, "foo", false},
		{"Prefix {", secpb.Operator_OPERATOR_PREFIX, "{", true},
		{"Suffix }", secpb.Operator_OPERATOR_SUFFIX, "}", true},
		{"Matches regex", secpb.Operator_OPERATOR_MATCHES, "^\\{.*\\}$", true},
		{"Matches regex fail", secpb.Operator_OPERATOR_MATCHES, "^foo", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule := newRule(secpb.FieldSource_FIELD_SOURCE_BODY, tt.op, tt.val)
			if matchSourceBody(ctx, rule.Condition) != tt.expect {
				t.Errorf("expected %v", tt.expect)
			}
		})
	}
}

// nolint
func TestMatchSourceJA4(t *testing.T) {
	ctx := newTestContext()

	tests := []struct {
		name   string
		op     secpb.Operator
		val    string
		expect bool
	}{
		{"EQ exact", secpb.Operator_OPERATOR_EQ, "t13d1516h2_8daaf1195655_e49aeecd9438", true},
		{"EQ wrong", secpb.Operator_OPERATOR_EQ, "t13", false},
		{"PREFIX t13", secpb.Operator_OPERATOR_PREFIX, "t13", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule := newRule(secpb.FieldSource_FIELD_SOURCE_JA4, tt.op, tt.val)
			if matchSourceJA4(ctx, rule.Condition) != tt.expect {
				t.Errorf("expected %v", tt.expect)
			}
		})
	}
}

// nolint
func TestMatchSourceIPList(t *testing.T) {
	ctx := newTestContext() // IP is 192.168.1.100

	listVal := structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{
		structpb.NewStringValue("10.0.0.0/8"),
		structpb.NewStringValue("192.168.1.0/24"),
	}})

	ruleIn := newRuleValue(secpb.FieldSource_FIELD_SOURCE_IP, secpb.Operator_OPERATOR_IN, listVal)
	if matchSourceIP(ctx, ruleIn.Condition) != true {
		t.Errorf("expected true for IN")
	}

	ruleNotIn := newRuleValue(secpb.FieldSource_FIELD_SOURCE_IP, _notIn, listVal)
	if matchSourceIP(ctx, ruleNotIn.Condition) != false {
		t.Errorf("expected false for NOT_IN")
	}
}

// nolint
func TestMatchSourceHeaderKey(t *testing.T) {
	ctx := newTestContext() // User-Agent: test-agent/1.0

	rule := newRule(secpb.FieldSource_FIELD_SOURCE_HEADER, secpb.Operator_OPERATOR_CONTAINS, "test-agent")
	rule.Condition.Key = "User-Agent"

	if matchSourceHeader(ctx, rule.Condition) != true {
		t.Errorf("expected true")
	}
}

// nolint
func TestMatchSourceMethodList(t *testing.T) {
	ctx := newTestContext() // Method is PUT

	listVal := structpb.NewListValue(&structpb.ListValue{Values: []*structpb.Value{
		structpb.NewStringValue("POST"),
		structpb.NewStringValue("PUT"),
	}})

	ruleIn := newRuleValue(secpb.FieldSource_FIELD_SOURCE_METHOD, secpb.Operator_OPERATOR_IN, listVal)
	if matchSourceMethod(ctx, ruleIn.Condition) != true {
		t.Errorf("expected true for IN PUT")
	}
}

// nolint
func TestMatchSourceTLS(t *testing.T) {
	ctx := newTestContext() // TLS is true

	ruleTlsTrue := newRule(secpb.FieldSource_FIELD_SOURCE_TLS, secpb.Operator_OPERATOR_EQ, "true")
	if matchSourceTLS(ctx, ruleTlsTrue.Condition) != true {
		t.Errorf("expected true for matching true")
	}

	ruleTlsFalse := newRule(secpb.FieldSource_FIELD_SOURCE_TLS, secpb.Operator_OPERATOR_EQ, "false")
	if matchSourceTLS(ctx, ruleTlsFalse.Condition) != false {
		t.Errorf("expected false for matching false")
	}
}

func TestMatchNumber(t *testing.T) {
	const (
		gt  = secpb.Operator_OPERATOR_GT
		gte = secpb.Operator_OPERATOR_GTE
		lt  = secpb.Operator_OPERATOR_LT
		lte = secpb.Operator_OPERATOR_LTE
	)

	tests := []struct {
		name    string
		giveOp  secpb.Operator
		giveSrc string
		giveDes string
		want    bool
	}{
		{"gt", gt, "10", "9", true},
		{"gt equal", gt, "10", "10", false},
		{"gte equal", gte, "10", "10", true},
		{"lt", lt, "2.5", "3", true},
		{"lte equal", lte, "3", "3", true},
		{"lte above", lte, "4", "3", false},
		{"negative", lt, "-1", "0", true},
		{"src not a number", gt, "abc", "1", false},
		{"des not a number", gt, "1", "abc", false},
		{"empty src", lt, "", "1", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := matchString(tt.giveOp, tt.giveSrc, tt.giveDes)
			gotBytes := matchBytes(tt.giveOp, []byte(tt.giveSrc), tt.giveDes)

			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.want, gotBytes)
		})
	}
}

//nolint:funlen
func TestMatchSourcePresence(t *testing.T) {
	list := func(keys ...any) *structpb.Value {
		v, err := structpb.NewList(keys)
		require.NoError(t, err)

		return structpb.NewListValue(v)
	}
	one := structpb.NewStringValue
	full, empty := newTestContext(), newEmptyContext()

	tests := []struct {
		name     string
		giveCtx  szhttp.Request
		giveCond *secpb.Condition
		want     bool
	}{
		{"header in", full,
			cond(_header, "", _opIn, list("Host", "User-Agent")), true},
		{"header in, one missing", full,
			cond(_header, "", _opIn, list("Host", "X-A")), false},
		{"header not in", full,
			cond(_header, "", _notIn, list("X-A", "X-B")), true},
		{"header not in, one present", full,
			cond(_header, "", _notIn, list("X-A", "Host")), false},
		{"header single", full,
			cond(_header, "", _opIn, one("Host")), true},
		{"header not in, no header", empty,
			cond(_header, "", _notIn, list("X-A")), true},
		{"query in", full,
			cond(_srcQuery, "", _opIn, list("search", "page")), true},
		{"query in, one missing", full,
			cond(_srcQuery, "", _opIn, list("search", "x")), false},
		{"query not in", full,
			cond(_srcQuery, "", _notIn, list("x", "y")), true},
		{"query single missing", full,
			cond(_srcQuery, "", _opIn, one("x")), false},
		{"query not in, no query", empty,
			cond(_srcQuery, "", _notIn, list("x")), true},
		{"query in, no query", empty,
			cond(_srcQuery, "", _opIn, list("x")), false},
		{"query eq on a list", full,
			cond(_srcQuery, "", _eq, list("search")), true},
		{"query ne on a list", empty,
			cond(_srcQuery, "", _opNe, list("search")), true},
		{"query gt on a list", full,
			cond(_srcQuery, "", _opGt, list("search")), false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, visit(tt.giveCtx, tt.giveCond))
		})
	}
}
