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

package memory

import (
	"net/netip"
	"testing"

	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// securedSetting the setting of ns with secrule ruleId and limiter
// limiterId; a bad limiter has no expr, so it fails to build.
func securedSetting(ns, ruleId, limiterId string, bad bool,
) *edgepb.Setting {
	st := newSetting("", ns)
	expr := &secpb.Expression{OrCondition: []*secpb.AndCondition{{}}}
	limiter := newRateLimit(limiterId, typepb.Status_STATUS_ACTIVE, 1)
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

func storeIds(m *Memory, ns string) (string, string) {
	var rule, limiter string
	if chain := m.secRule.Load(ns); len(chain) == 1 {
		rule = chain[0].Rule.GetId()
	}

	if entries := m.limiter.Load(ns); len(entries) == 1 {
		limiter = entries[0].Rule.GetId()
	}

	return rule, limiter
}

func TestLoadRejectsANewNamespaceWithABadStore(t *testing.T) {
	const ns = "load-bad-new.example"
	m := newSyncStore()

	m.load("", securedSetting(ns, "srule_1", "srlim_1", true))

	assert.False(t, loadedNs(m, ns), "the namespace is not served")
	assert.Empty(t, m.secRule.Load(ns), "no store is swapped in")
}

func TestLoadKeepsThePreviousSettingOnABadStore(t *testing.T) {
	const ns = "load-bad-reload.example"
	m := newSyncStore()
	m.load("", securedSetting(ns, "srule_1", "srlim_1", false))

	m.load("", securedSetting(ns, "srule_2", "srlim_2", true))

	require.True(t, loadedNs(m, ns))
	rule, limiter := storeIds(m, ns)
	assert.Equal(t, "srule_1", rule, "the secrules are not swapped in")
	assert.Equal(t, "srlim_1", limiter)
}

func TestLoadSwapsEveryStore(t *testing.T) {
	const ns = "load-good-reload.example"
	m := newSyncStore()
	m.load("", securedSetting(ns, "srule_1", "srlim_1", false))

	m.load("", securedSetting(ns, "srule_2", "srlim_2", false))

	rule, limiter := storeIds(m, ns)
	assert.Equal(t, "srule_2", rule)
	assert.Equal(t, "srlim_2", limiter)
}

func TestLoadBlocksTheRangesOfSecrules(t *testing.T) {
	const ns = "load-ranges.example"
	addr := netip.MustParseAddr("10.1.2.3")
	m := newSyncStore()
	blocking := securedSetting(ns, "srule_1", "srlim_1", false)
	blocking.Security.Secrules[0].Action = &secpb.SecurityAction{
		Type: secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK,
	}
	blocking.Security.Secrules[0].Expr = exprOf(condRule(
		secpb.FieldSource_FIELD_SOURCE_IP, secpb.Operator_OPERATOR_EQ,
		"10.0.0.0/8"))

	m.load("", blocking)
	require.True(t, m.Blocked(ns, addr))

	m.load("", securedSetting(ns, "srule_2", "srlim_2", false))
	assert.False(t, m.Blocked(ns, addr))
}

func TestLoadBlocksTheClassicalClientsOfSecrules(t *testing.T) {
	const ns = "load-classical.example"
	m := newSyncStore()
	blocking := securedSetting(ns, "srule_1", "srlim_1", false)
	blocking.Security.Secrules[0].Action = &secpb.SecurityAction{
		Type: secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK,
	}
	blocking.Security.Secrules[0].Expr = exprOf(condRule(
		secpb.FieldSource_FIELD_SOURCE_TLS_PQC,
		secpb.Operator_OPERATOR_EQ, "false"))

	m.load("", blocking)
	require.True(t, m.BlocksClassical(ns))
	assert.False(t, m.BlocksClassical("other.example"))

	m.load("", securedSetting(ns, "srule_2", "srlim_2", false))
	assert.False(t, m.BlocksClassical(ns), "the rule is gone")

	m.load("", blocking)
	require.True(t, m.BlocksClassical(ns))
	require.True(t, m.unload("", ns))
	assert.False(t, m.BlocksClassical(ns), "the namespace is gone")
}
