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

package space

import (
	"net/netip"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/structpb"
)

// securedSetting the setting of ns with secrule ruleId and limiter
// limiterId; a bad limiter has no expr, so it fails to build.
func securedSetting(ns, ruleId, limiterId string, bad bool,
) *edgepb.Setting {
	st := newSetting("", ns)
	expr := &secpb.Expression{OrCondition: []*secpb.AndCondition{{}}}
	limiter := newRateLimit(limiterId, 1)
	if bad {
		limiter.Expr = nil
	}

	st.Security = &edgepb.Security{
		Secrules: []*secpb.SecRule{{
			Id: ruleId, Status: typepb.Status_STATUS_ACTIVE, Expr: expr,
		}},
		Limiters: []*secpb.RateLimit{limiter},
	}

	return st
}

// newRateLimit a limiter of every request, limit a second.
func newRateLimit(id string, limit int64) *secpb.RateLimit {
	return &secpb.RateLimit{
		Id:          id,
		Status:      typepb.Status_STATUS_ACTIVE,
		Expr:        &secpb.Expression{OrCondition: []*secpb.AndCondition{{}}},
		TimeWindow:  "1s",
		Timeout:     "1s",
		MaxRequests: limit,
	}
}

// condRule the rule of a condition on source with a string value.
func condRule(source secpb.FieldSource, op secpb.Operator, value string,
) *secpb.Rule {
	return &secpb.Rule{Condition: &secpb.Condition{
		Source: source, Operator: op, Value: structpb.NewStringValue(value),
	}}
}

// exprOf the expression of one group of rules.
func exprOf(rules ...*secpb.Rule) *secpb.Expression {
	return &secpb.Expression{
		OrCondition: []*secpb.AndCondition{{Rules: rules}},
	}
}

func storeIds(r *Registry, ns string) (string, string) {
	var rule, limiter string
	if chain := runs(r, ns).SecRules; len(chain) == 1 {
		rule = chain[0].Rule.GetId()
	}

	if entries := runs(r, ns).Limiters; len(entries) == 1 {
		limiter = entries[0].Rule.GetId()
	}

	return rule, limiter
}

func TestLoadRejectsANewNamespaceWithABadStore(t *testing.T) {
	const ns = "load-bad-new.example"
	r := newSyncRegistry()

	r.load("", securedSetting(ns, "srule_1", "srlim_1", true))

	assert.False(t, loadedNs(r, ns), "the namespace is not served")
	assert.Empty(t, runs(r, ns).SecRules, "no store is swapped in")
}

func TestLoadKeepsThePreviousSettingOnABadStore(t *testing.T) {
	const ns = "load-bad-reload.example"
	r := newSyncRegistry()
	r.load("", securedSetting(ns, "srule_1", "srlim_1", false))

	r.load("", securedSetting(ns, "srule_2", "srlim_2", true))

	require.True(t, loadedNs(r, ns))
	rule, limiter := storeIds(r, ns)
	assert.Equal(t, "srule_1", rule, "the secrules are not swapped in")
	assert.Equal(t, "srlim_1", limiter)
}

func TestLoadSwapsEveryStore(t *testing.T) {
	const ns = "load-good-reload.example"
	r := newSyncRegistry()
	r.load("", securedSetting(ns, "srule_1", "srlim_1", false))

	r.load("", securedSetting(ns, "srule_2", "srlim_2", false))

	rule, limiter := storeIds(r, ns)
	assert.Equal(t, "srule_2", rule)
	assert.Equal(t, "srlim_2", limiter)
}

// TestLoadBlocksTheLimitedClients the clients a limiter of every request
// blocks are turned away in the TLS handshake, until the namespace has no
// such limiter.
func TestLoadBlocksTheLimitedClients(t *testing.T) {
	const ns, client = "load-limited.example", "192.0.2.1"
	addr := netip.MustParseAddr(client)
	r := newSyncRegistry()
	all := securedSetting(ns, "srule_1", "srlim_1", false)
	r.load("", all)
	limiter := runs(r, ns).Limiters[0].Limiter
	require.True(t, limiter.Allow(client))
	require.False(t, limiter.Allow(client))
	require.True(t, r.Blocked(ns, addr))
	assert.False(t, r.Blocked("other.example", addr))

	r.load("", all)
	assert.True(t, r.Blocked(ns, addr), "a reload unblocks no one")

	path := securedSetting(ns, "srule_1", "srlim_1", false)
	path.Security.Limiters[0].Expr = exprOf(condRule(
		secpb.FieldSource_FIELD_SOURCE_PATH,
		secpb.Operator_OPERATOR_PREFIX, "/login"))
	r.load("", path)
	assert.False(t, r.Blocked(ns, addr), "no longer in the handshake")
}

func TestLoadBlocksTheRangesOfSecrules(t *testing.T) {
	const ns = "load-ranges.example"
	addr := netip.MustParseAddr("10.1.2.3")
	r := newSyncRegistry()
	blocking := securedSetting(ns, "srule_1", "srlim_1", false)
	blocking.Security.Secrules[0].Action = &secpb.SecurityAction{
		Type: secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK,
	}
	blocking.Security.Secrules[0].Expr = exprOf(condRule(
		secpb.FieldSource_FIELD_SOURCE_IP, secpb.Operator_OPERATOR_EQ,
		"10.0.0.0/8"))

	r.load("", blocking)
	require.True(t, r.Blocked(ns, addr))

	r.load("", securedSetting(ns, "srule_2", "srlim_2", false))
	assert.False(t, r.Blocked(ns, addr))
}

func TestLoadBlocksTheClassicalClientsOfSecrules(t *testing.T) {
	const ns = "load-classical.example"
	r := newSyncRegistry()
	blocking := securedSetting(ns, "srule_1", "srlim_1", false)
	blocking.Security.Secrules[0].Action = &secpb.SecurityAction{
		Type: secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK,
	}
	blocking.Security.Secrules[0].Expr = exprOf(condRule(
		secpb.FieldSource_FIELD_SOURCE_TLS_PQC,
		secpb.Operator_OPERATOR_EQ, "false"))

	r.load("", blocking)
	require.True(t, r.BlocksClassical(ns))
	assert.False(t, r.BlocksClassical("other.example"))

	r.load("", securedSetting(ns, "srule_2", "srlim_2", false))
	assert.False(t, r.BlocksClassical(ns), "the rule is gone")

	r.load("", blocking)
	require.True(t, r.BlocksClassical(ns))
	require.True(t, r.unload("", ns))
	assert.False(t, r.BlocksClassical(ns), "the namespace is gone")
}
