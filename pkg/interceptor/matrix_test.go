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

package interceptor

import (
	"strings"
	"testing"

	_ "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	_ "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
)

// _matrix who may call each method the users call, by service then by
// "<permission> <lowest role> <feature>", "-" for no feature, "any" when no
// role is needed: a change of a proto that opens or closes a method must
// change it too.
var _matrix = map[string]map[string]string{
	"platform": {
		"READ ASSOCIATE PLAT_CERTIFICATE": `
			GetCaCertificate ListCaCertificate
		`,
		"READ ASSOCIATE PLAT_MEMBER": `
			GetMember ListMember
		`,
		"READ ASSOCIATE PLAT_RESOURCE": `
			GetResource GetResourceByDomain ListDomainRoute ListResource
		`,
		"READ ASSOCIATE PLAT_TENANT": `
			GetTenant ListTenant
		`,
		"WRITE ADMIN -": `
			CreateMember DeleteMember DeleteTenant UpdateMember
			UpdateTenant
		`,
		"WRITE LEADER PLAT_CERTIFICATE": `
			CreateCaCertificate DeleteCaCertificate
		`,
		"WRITE LEADER PLAT_RESOURCE": `
			CreateResource DeleteResource UpdateResource
		`,
		"READ SUPER_ADMIN -": `
			ListEdgeNode
		`,
		"WRITE SUPER_ADMIN -": `
			CreateEdgeCluster DeleteDomainRoute DeleteEdgeCluster
			OpenEdgeShell SetDomainRoute UpdateEdgeCluster
		`,
		"any": `
			CreateTenant GetEdgeCluster ListEdgeCluster
		`,
	},
	"security": {
		"READ ASSOCIATE SEC_RULE": `
			GetSecRateLimit GetSecRule GetSecRuleset ListSecRateLimits
			ListSecRules ListSecRulesets
		`,
		"WRITE MEMBER SEC_RULE": `
			CreateSecRateLimit CreateSecRule CreateSecRuleset
			DeleteSecRateLimit DeleteSecRule DeleteSecRuleset
			UpdateSecRateLimit UpdateSecRule UpdateSecRuleset
		`,
		"WRITE SUPER_ADMIN -": `
			CreateBot DeleteBot UpdateBot
		`,
		"any": `
			GetBot GetCRSRuleInfo GetConditionSchema ListBots
			ListCRSRuleInfos ListCRSRuleTags
		`,
	},
	"delivery": {
		"READ ASSOCIATE DLV_RULE": `
			GetCDNRule GetTrafficRule GetWaitingRoomRule ListCDNRules
			ListTrafficRules ListWaitingRoomRules
		`,
		"WRITE MEMBER DLV_RULE": `
			CreateCDNRule CreateTrafficRule CreateWaitingRoomRule
			DeleteCDNRule DeleteTrafficRule DeleteWaitingRoomRule
			UpdateCDNRule UpdateTrafficRule UpdateWaitingRoomRule
		`,
	},
	"analytic": {
		"READ ASSOCIATE ANA_AUDIT_LOG": `
			GetAuditLogHistogram GetAuditLogTopValues ListAuditLogs
		`,
		"READ ASSOCIATE ANA_DASHBOARD": `
			GetDashboard ListDashboards
		`,
		"READ ASSOCIATE ANA_EVENT": `
			GetEgressLatency GetEventHistogram GetEventTopValues GetRecap
			GetUniqueVisitorHistogram GetYearRecap ListActivities
			ListCDNRuleEvents ListHttpEgressEvents ListHttpIngressEvents
			ListRecaps ListSecRateLimitEvents ListSecRuleEvents
			ListSecRulesetEvents ListTrafficRuleEvents ListVisitors
			ListWaitingRoomEvents QueryChart
		`,
		"WRITE MEMBER ANA_DASHBOARD": `
			CreateDashboard DeleteDashboard UpdateDashboard
		`,
		"any": `
			ListChartSources
		`,
	},
	"comms": {
		"READ ASSOCIATE COMMS_NOTIFICATION": `
			ListNotifications MarkNotificationsRead
			ServerStreamNotification
		`,
	},
	"iam": {
		"WRITE SUPER_ADMIN -": `
			CreateUser DeleteUser
		`,
		"any": `
			GetUser ListAccounts ListUsers PasskeyLinkChallenge Status
			UpdateUser
		`,
	},
}

// grantOf names who may call method, as the keys of _matrix.
func grantOf(method *typepb.XMethod) string {
	if method.GetNoRole() {
		return "any"
	}

	roles := method.GetRoles()
	if len(roles) == 0 {
		return ""
	}

	feature := "-"
	if method.GetFeature() != 0 {
		feature = strings.TrimPrefix(
			method.GetFeature().String(), "FEATURE_")
	}

	return strings.Join([]string{
		strings.TrimPrefix(method.GetPermission().String(), "PERMISSION_"),
		strings.TrimPrefix(roles[len(roles)-1].String(), "ROLE_"),
		feature,
	}, " ")
}

func TestMatrix(t *testing.T) {
	want := map[string]string{}
	for service, grants := range _matrix {
		for grant, names := range grants {
			for name := range strings.FieldsSeq(names) {
				want[service+"/"+name] = grant
			}
		}
	}

	got := map[string]string{}
	_, protected := methods()
	for _, full := range protected {
		if grant := grantOf(MethodOf(full)); grant != "" {
			// "/sentinez.apps.<service>.v1.<Service>/<Method>"
			name := full[strings.LastIndex(full, "/")+1:]
			got[strings.Split(full, ".")[2]+"/"+name] = grant
		}
	}

	assert.Equal(t, want, got)
}
