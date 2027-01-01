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
	"google.golang.org/protobuf/types/known/structpb"
)

// _attackRule stands in for a CRS rule, it blocks any "attack" argument.
const _attackRule = `SecRule ARGS "@contains attack" ` +
	`"id:942100,phase:2,deny,status:403,tag:'attack-sqli'"` + "\n"

// The request every test case sends, carrying an attack.
const (
	_giveMethod = "POST"
	_givePath   = "/api/search"
	_giveQuery  = "q=attack&lang=vi"
	_giveHost   = "api.example.com"
	_giveClient = "10.0.0.10"
	_giveAgent  = "curl/8.0.1"
)

func cond(
	source secpb.FieldSource, key string, op secpb.Operator, value any,
) *secpb.Condition {
	v, err := structpb.NewValue(value)
	if err != nil {
		panic(err)
	}

	return &secpb.Condition{
		Source: source, Key: key, Operator: op, Value: v,
	}
}

// and a conjunction of conditions, optionally and one of the nested.
func and(
	nested []*secpb.AndCondition, conds ...*secpb.Condition,
) *secpb.AndCondition {
	rules := make([]*secpb.Rule, 0, len(conds))
	for _, c := range conds {
		rules = append(rules, &secpb.Rule{Condition: c})
	}

	return &secpb.AndCondition{Rules: rules, OrCondition: nested}
}

func expr(or ...*secpb.AndCondition) *secpb.Expression {
	return &secpb.Expression{OrCondition: or}
}

// exprOf an expression of a single condition.
func exprOf(
	source secpb.FieldSource, key string, op secpb.Operator, value any,
) *secpb.Expression {
	return expr(and(nil, cond(source, key, op, value)))
}

func newCrs(e *secpb.Exclusion) *secpb.Crs {
	return &secpb.Crs{
		Mode:       secpb.EngineMode_ENGINE_MODE_ON,
		Exclusions: []*secpb.Exclusion{e},
	}
}

// blocked sends the request through a WAF built from the exclusion and
// the attack rule.
func blocked(t *testing.T, exclusion *secpb.Exclusion) bool {
	t.Helper()

	return blockedBy(t, newCrs(exclusion))
}

// checkSetting the errors GenerateRulesets reports on crs: its
// validation, then its scoped rules.
func checkSetting(crs *secpb.Crs) error {
	if err := validateSetting(crs); err != nil {
		return err
	}

	_, err := scopedDirectives(crs)

	return err
}

func blockedBy(t *testing.T, crs *secpb.Crs) bool {
	t.Helper()

	require.NoError(t, validateSetting(crs))
	scoped, err := scopedDirectives(crs)
	require.NoError(t, err)

	var sb strings.Builder
	sb.WriteString("SecRuleEngine On\n")
	writeDirectives(&sb, scoped)
	sb.WriteString(_attackRule)
	sb.WriteString(globalDirectives(
		crs, func(uint32) bool { return true },
	))

	waf, err := coraza.NewWAF(
		coraza.NewWAFConfig().WithDirectives(sb.String()),
	)
	require.NoError(t, err, sb.String())

	tx := waf.NewTransaction()
	t.Cleanup(func() { assert.NoError(t, tx.Close()) })

	tx.ProcessConnection(_giveClient, 52341, "", 0)
	tx.ProcessURI(_givePath+"?"+_giveQuery, _giveMethod, "HTTP/1.1")
	tx.AddRequestHeader("Host", _giveHost)
	tx.AddRequestHeader("User-Agent", _giveAgent)
	tx.SetServerName(_giveHost)
	tx.ProcessRequestHeaders()
	_, err = tx.ProcessRequestBody()
	require.NoError(t, err)

	return tx.IsInterrupted()
}

// nolint:funlen
func TestExclusionExpr(t *testing.T) {
	const (
		path   = secpb.FieldSource_FIELD_SOURCE_PATH
		host   = secpb.FieldSource_FIELD_SOURCE_HOST
		method = secpb.FieldSource_FIELD_SOURCE_METHOD
		ip     = secpb.FieldSource_FIELD_SOURCE_IP
		header = secpb.FieldSource_FIELD_SOURCE_HEADER
		query  = secpb.FieldSource_FIELD_SOURCE_QUERY

		eq       = secpb.Operator_OPERATOR_EQ
		ne       = secpb.Operator_OPERATOR_NE
		contains = secpb.Operator_OPERATOR_CONTAINS
		matches  = secpb.Operator_OPERATOR_MATCHES
		prefix   = secpb.Operator_OPERATOR_PREFIX
		suffix   = secpb.Operator_OPERATOR_SUFFIX
		in       = secpb.Operator_OPERATOR_IN
		notIn    = secpb.Operator_OPERATOR_NOT_IN
	)

	list := func(values ...any) []any { return values }

	tests := []struct {
		name        string
		give        *secpb.Expression
		wantBlocked bool
	}{
		{name: "path eq", give: exprOf(path, "", eq, "/api/search")},
		{
			name: "path eq, other", give: exprOf(path, "", eq, "/api"),
			wantBlocked: true,
		},
		{name: "path ne", give: exprOf(path, "", ne, "/web")},
		{name: "path prefix", give: exprOf(path, "", prefix, "/api/")},
		{name: "path suffix", give: exprOf(path, "", suffix, "/search")},
		{name: "path contains", give: exprOf(path, "", contains, "i/s")},
		{
			name: "path matches",
			give: exprOf(path, "", matches, `^/api/\w+$`),
		},
		{
			name:        "path matches, other",
			give:        exprOf(path, "", matches, `^/api/\d+$`),
			wantBlocked: true,
		},
		{name: "host eq", give: exprOf(host, "", eq, "api.example.com")},
		{
			name: "host eq, other", give: exprOf(host, "", eq, "example.com"),
			wantBlocked: true,
		},
		{
			name: "host eq, not normalized",
			give: exprOf(host, "", eq, "API.Example.com.:443"),
		},
		{
			name:        "host ne, not normalized",
			give:        exprOf(host, "", ne, "API.example.com"),
			wantBlocked: true,
		},
		{
			name: "host matches, upper case",
			give: exprOf(host, "", matches, `^API\.`),
		},
		{name: "method eq", give: exprOf(method, "", eq, "POST")},
		{
			name: "method in",
			give: exprOf(method, "", in, list("PUT", "POST")),
		},
		{
			name:        "method in, substring",
			give:        exprOf(method, "", in, list("POSTS", "PO")),
			wantBlocked: true,
		},
		{
			name:        "method not in",
			give:        exprOf(method, "", notIn, list("PUT", "POST")),
			wantBlocked: true,
		},
		{name: "ip eq", give: exprOf(ip, "", eq, "10.0.0.10")},
		{name: "ip eq, cidr", give: exprOf(ip, "", eq, "10.0.0.0/24")},
		{
			name: "ip ne", give: exprOf(ip, "", ne, "10.0.0.0/24"),
			wantBlocked: true,
		},
		{
			name: "ip in",
			give: exprOf(ip, "", in, list("192.168.0.0/16", "10.0.0.10")),
		},
		{
			name:        "ip not in",
			give:        exprOf(ip, "", notIn, list("10.0.0.0/8")),
			wantBlocked: true,
		},
		{
			name: "header value",
			give: exprOf(header, "User-Agent", prefix, "curl/"),
		},
		{
			name:        "header value, other",
			give:        exprOf(header, "User-Agent", prefix, "wget/"),
			wantBlocked: true,
		},
		{
			name: "header value in",
			give: exprOf(header, "User-Agent", in, list("a", "curl/8.0.1")),
		},
		{name: "header present", give: exprOf(header, "", eq, "User-Agent")},
		{
			name:        "header present, missing",
			give:        exprOf(header, "", eq, "X-Internal"),
			wantBlocked: true,
		},
		{name: "header absent", give: exprOf(header, "", ne, "X-Internal")},
		{
			name: "headers present",
			give: exprOf(header, "", in, list("Host", "User-Agent")),
		},
		{
			name:        "headers present, one missing",
			give:        exprOf(header, "", in, list("Host", "X-Internal")),
			wantBlocked: true,
		},
		{
			name: "headers absent",
			give: exprOf(header, "", notIn, list("X-A", "X-B")),
		},
		{name: "query value", give: exprOf(query, "lang", eq, "vi")},
		{
			name: "query value, other", give: exprOf(query, "lang", eq, "en"),
			wantBlocked: true,
		},
		{
			name: "query parameter named query",
			give: exprOf(query, "query", ne, "x"), wantBlocked: true,
		},
		{name: "query present", give: exprOf(query, "", eq, "lang")},
		{
			name: "and",
			give: expr(and(nil,
				cond(method, "", eq, "POST"), cond(ip, "", eq, "10.0.0.10"),
			)),
		},
		{
			name: "and, one not matched",
			give: expr(and(nil,
				cond(method, "", eq, "POST"), cond(ip, "", eq, "10.0.0.11"),
			)),
			wantBlocked: true,
		},
		{
			name: "or, second matched",
			give: expr(
				and(nil, cond(method, "", eq, "GET")),
				and(nil, cond(ip, "", eq, "10.0.0.10")),
			),
		},
		{
			name: "or, none matched",
			give: expr(
				and(nil, cond(method, "", eq, "GET")),
				and(nil, cond(ip, "", eq, "10.0.0.11")),
			),
			wantBlocked: true,
		},
		{
			name: "nested or matched",
			give: expr(and(
				[]*secpb.AndCondition{
					and(nil, cond(ip, "", eq, "10.0.0.11")),
					and(nil, cond(query, "lang", eq, "vi")),
				},
				cond(method, "", eq, "POST"),
			)),
		},
		{
			name: "nested or not matched",
			give: expr(and(
				[]*secpb.AndCondition{
					and(nil, cond(ip, "", eq, "10.0.0.11")),
					and(nil, cond(query, "lang", eq, "en")),
				},
				cond(method, "", eq, "POST"),
			)),
			wantBlocked: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := blocked(t, &secpb.Exclusion{
				Tags: []string{"attack-sqli"},
				Expr: tt.give,
			})

			assert.Equal(t, tt.wantBlocked, got)
		})
	}
}

func TestExclusionScope(t *testing.T) {
	tags := []string{"attack-sqli"}
	targets := []*secpb.ExclusionTarget{
		{RuleId: 942100, Variable: "ARGS:q"},
	}
	post := exprOf(
		secpb.FieldSource_FIELD_SOURCE_METHOD, "",
		secpb.Operator_OPERATOR_EQ, "POST",
	)

	tests := []struct {
		name        string
		give        *secpb.Exclusion
		wantBlocked bool
	}{
		{
			name:        "nothing excluded",
			give:        &secpb.Exclusion{},
			wantBlocked: true,
		},
		{name: "global", give: &secpb.Exclusion{Tags: tags}},
		{
			name: "target with expr",
			give: &secpb.Exclusion{Targets: targets, Expr: post},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantBlocked, blocked(t, tt.give))
		})
	}
}

func TestOverrideExpr(t *testing.T) {
	method := func(m string) *secpb.Expression {
		return exprOf(
			secpb.FieldSource_FIELD_SOURCE_METHOD, "",
			secpb.Operator_OPERATOR_EQ, m,
		)
	}

	tests := []struct {
		name        string
		give        *secpb.Expression
		wantBlocked bool
	}{
		{name: "global"},
		{name: "expr matched", give: method("POST")},
		{name: "expr not matched", give: method("GET"), wantBlocked: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := blockedBy(t, &secpb.Crs{
				Overrides: []*secpb.RuleOverride{{
					Id:    942100,
					State: secpb.RuleState_RULE_STATE_DISABLED,
					Expr:  tt.give,
				}},
			})

			assert.Equal(t, tt.wantBlocked, got)
		})
	}
}

// nolint:funlen
func TestOverrideExprInvalid(t *testing.T) {
	post := exprOf(
		secpb.FieldSource_FIELD_SOURCE_METHOD, "",
		secpb.Operator_OPERATOR_EQ, "POST",
	)
	body := exprOf(
		secpb.FieldSource_FIELD_SOURCE_BODY, "",
		secpb.Operator_OPERATOR_EQ, "a",
	)

	tests := []struct {
		name      string
		give      *secpb.Expression
		giveState secpb.RuleState
	}{
		{
			name:      "detection only scoped",
			give:      post,
			giveState: secpb.RuleState_RULE_STATE_DETECTION_ONLY,
		},
		{
			name:      "enabled scoped",
			give:      post,
			giveState: secpb.RuleState_RULE_STATE_ENABLED,
		},
		{
			name:      "source",
			give:      body,
			giveState: secpb.RuleState_RULE_STATE_DISABLED,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkSetting(&secpb.Crs{
				Overrides: []*secpb.RuleOverride{{
					Id: 942100, State: tt.giveState, Expr: tt.give,
				}},
			})

			require.ErrorIs(t, err, ErrInvalidSetting)
		})
	}
}

// nolint:funlen
func TestExclusionExprInvalid(t *testing.T) {
	const (
		path = secpb.FieldSource_FIELD_SOURCE_PATH
		eq   = secpb.Operator_OPERATOR_EQ
	)

	tests := []struct {
		name string
		give *secpb.Expression
	}{
		{
			name: "body",
			give: exprOf(secpb.FieldSource_FIELD_SOURCE_BODY, "", eq, "a"),
		},
		{
			name: "ja4",
			give: exprOf(secpb.FieldSource_FIELD_SOURCE_JA4, "", eq, "a"),
		},
		{
			name: "tls",
			give: exprOf(secpb.FieldSource_FIELD_SOURCE_TLS, "", eq, "true"),
		},
		{
			name: "tls group",
			give: exprOf(secpb.FieldSource_FIELD_SOURCE_TLS_GROUP, "", eq,
				"x25519"),
		},
		{
			name: "tls pqc",
			give: exprOf(secpb.FieldSource_FIELD_SOURCE_TLS_PQC, "", eq,
				"true"),
		},
		{name: "no condition", give: expr(and(nil, nil))},
		{name: "empty value", give: exprOf(path, "", eq, "")},
		{name: "quote", give: exprOf(path, "", eq, `/a" "id:1,deny`)},
		{name: "macro", give: exprOf(path, "", eq, "%{tx.a}")},
		{name: "trailing backslash", give: exprOf(path, "", eq, `/a\`)},
		{name: "new line", give: exprOf(path, "", eq, "/a\nSecRuleEngine Off")},
		{
			name: "operator",
			give: exprOf(path, "", secpb.Operator_OPERATOR_GT, "/a"),
		},
		{
			name: "regex",
			give: exprOf(path, "", secpb.Operator_OPERATOR_MATCHES, "("),
		},
		{
			name: "address",
			give: exprOf(secpb.FieldSource_FIELD_SOURCE_IP, "", eq, "10.0.0"),
		},
		{
			name: "key",
			give: exprOf(
				secpb.FieldSource_FIELD_SOURCE_HEADER, `a"b`, eq, "a",
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := scopedDirectives(newCrs(&secpb.Exclusion{
				Tags: []string{"attack-sqli"}, Expr: tt.give,
			}))

			require.ErrorIs(t, err, ErrInvalidSetting)
		})
	}
}

// andGroups the expression (path a or path b) and (method c or method d):
// the second or group is an and condition of the first.
func andGroups(a, b, c, d string) *secpb.Expression {
	const (
		path   = secpb.FieldSource_FIELD_SOURCE_PATH
		method = secpb.FieldSource_FIELD_SOURCE_METHOD
		eq     = secpb.Operator_OPERATOR_EQ
	)

	return expr(&secpb.AndCondition{
		OrCondition: []*secpb.AndCondition{
			and(nil, cond(path, "", eq, a)),
			and(nil, cond(path, "", eq, b)),
		},
		AndCondition: []*secpb.AndCondition{{
			OrCondition: []*secpb.AndCondition{
				and(nil, cond(method, "", eq, c)),
				and(nil, cond(method, "", eq, d)),
			},
		}},
	})
}

// TestExclusionAndGroups the exclusion applies when both or groups match
// POST /api/search.
func TestExclusionAndGroups(t *testing.T) {
	tests := []struct {
		name        string
		give        *secpb.Expression
		wantBlocked bool
	}{
		{"both", andGroups("/x", "/api/search", "GET", "POST"), false},
		{"path only", andGroups("/x", "/api/search", "GET", "PUT"), true},
		{"method only", andGroups("/x", "/y", "GET", "POST"), true},
		{"none", andGroups("/x", "/y", "GET", "PUT"), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := blocked(t, &secpb.Exclusion{
				Tags: []string{"attack-sqli"}, Expr: tt.give,
			})

			assert.Equal(t, tt.wantBlocked, got)
		})
	}
}

func TestExclusionAndGroupsRules(t *testing.T) {
	got, err := translateExpr(andGroups("/a", "/b", "GET", "POST"), "f")

	require.NoError(t, err)
	assert.Len(t, got.flags, 4)
	assert.Len(t, got.chains, 1)
}

// orGroups n or groups and-ed, each matching when the path is /x or want.
func orGroups(n int, want string) *secpb.Expression {
	const (
		path = secpb.FieldSource_FIELD_SOURCE_PATH
		eq   = secpb.Operator_OPERATOR_EQ
	)

	root := &secpb.AndCondition{}
	for range n {
		root.AndCondition = append(root.AndCondition, &secpb.AndCondition{
			OrCondition: []*secpb.AndCondition{
				and(nil, cond(path, "", eq, "/x")),
				and(nil, cond(path, "", eq, want)),
			},
		})
	}

	return expr(root)
}

// nolint:funlen
func TestExclusionNestedGroups(t *testing.T) {
	const (
		method = secpb.FieldSource_FIELD_SOURCE_METHOD
		eq     = secpb.Operator_OPERATOR_EQ
	)

	// (GET or (POST and (/x or /api/search))) below one and.
	nested := func(path string) *secpb.Expression {
		return expr(and([]*secpb.AndCondition{
			and(nil, cond(method, "", eq, "GET")),
			and(
				orGroups(1, path).GetOrCondition(),
				cond(method, "", eq, "POST"),
			),
		}))
	}

	tests := []struct {
		name        string
		give        *secpb.Expression
		wantBlocked bool
	}{
		{name: "many groups", give: orGroups(8, _givePath)},
		{name: "many groups unmet", give: orGroups(8, "/y"), wantBlocked: true},
		{name: "nested", give: nested(_givePath)},
		{name: "nested unmet", give: nested("/y"), wantBlocked: true},
		{
			name: "empty member",
			give: expr(and([]*secpb.AndCondition{
				and(nil, cond(method, "", eq, "GET")),
				and(nil),
			})),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := blocked(t, &secpb.Exclusion{
				Tags: []string{"attack-sqli"}, Expr: tt.give,
			})

			assert.Equal(t, tt.wantBlocked, got)
		})
	}
}

// TestExclusionGroupFlags the flags of an expression are not read by the
// next one.
func TestExclusionGroupFlags(t *testing.T) {
	crs := newCrs(&secpb.Exclusion{
		Tags: []string{"other"}, Expr: orGroups(1, _givePath),
	})
	crs.Exclusions = append(crs.Exclusions, &secpb.Exclusion{
		Tags: []string{"attack-sqli"}, Expr: orGroups(1, "/y"),
	})

	assert.True(t, blockedBy(t, crs))
}

func TestExclusionTooManyRules(t *testing.T) {
	_, err := scopedDirectives(newCrs(&secpb.Exclusion{
		Tags: []string{"attack-sqli"}, Expr: orGroups(500, "/a"),
	}))

	require.ErrorIs(t, err, ErrInvalidSetting)
}
