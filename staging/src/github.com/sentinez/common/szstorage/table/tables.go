// Copyright 2025 Duc-Hung Ho.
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

package table

import "github.com/sentinez/common/szstorage/dbx"

const (
	IAMUsers    dbx.Table = "iam.users"
	IAMAccounts dbx.Table = "iam.accounts"
	// IAMPasskeyCeremonies the WebAuthn ceremonies waiting for the
	// authenticator, shared by the api server replicas.
	IAMPasskeyCeremonies dbx.Table = "iam.passkey_ceremonies"
)

const (
	Tenants                dbx.Table = "tenants"
	PlatformResources      dbx.Table = "platform.resources"
	PlatformMembers        dbx.Table = "platform.members"
	PlatformCaCertificates dbx.Table = "platform.cacertificates"
	PlatformEdgeClusters   dbx.Table = "platform.edgeclusters"
	PlatformDomainRoutes   dbx.Table = "platform.domainroutes"
)

const (
	AnalyticActivities    dbx.Table = "analytic.activities"
	AnalyticDashboards    dbx.Table = "analytic.dashboards"
	AnalyticRecaps        dbx.Table = "analytic.recaps"
	AnalyticSecRules      dbx.Table = "analytic.secrules"
	AnalyticSecRulesets   dbx.Table = "analytic.secrulesets"
	AnalyticSecRateLimits dbx.Table = "analytic.secratelimits"

	AnalyticSecRulesEvent      dbx.Table = "analytic.secrules.events"
	AnalyticSecRulesetsEvent   dbx.Table = "analytic.secrulesets.events"
	AnalyticSecRateLimitsEvent dbx.Table = "analytic.secratelimits.events"
	AnalyticHttpIngressEvent   dbx.Table = "analytic.httpingress.events"
	AnalyticHttpEgressEvent    dbx.Table = "analytic.httpegress.events"
	AnalyticAuditLogsEvent     dbx.Table = "analytic.auditlogs.events"
	AnalyticTrafficRulesEvent  dbx.Table = "analytic.trafficrules.events"
	AnalyticCDNRulesEvent      dbx.Table = "analytic.cdnrules.events"
	AnalyticWaitingRoomsEvent  dbx.Table = "analytic.waitingrooms.events"
	AnalyticBandwidthEvent     dbx.Table = "analytic.bandwidth.events"
)

const (
	CommsNotifications     dbx.Table = "comms.notifications"
	CommsNotificationReads dbx.Table = "comms.notification_reads"
)

const (
	SecuritySecRules      dbx.Table = "security.secrules"
	SecuritySecRateLimits dbx.Table = "security.secratelimits"
	SecuritySecRulesets   dbx.Table = "security.secrulesets"
	SecurityBots          dbx.Table = "security.bots"
)

const (
	DeliveryTrafficRules     dbx.Table = "delivery.trafficrules"
	DeliveryCDNRules         dbx.Table = "delivery.cdnrules"
	DeliveryWaitingRoomRules dbx.Table = "delivery.waitingroomrules"
)
