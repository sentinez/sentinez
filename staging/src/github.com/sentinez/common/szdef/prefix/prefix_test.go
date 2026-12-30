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

package prefix_test

import (
	"regexp"
	"testing"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/stretchr/testify/assert"
)

var _validPrefix = regexp.MustCompile(`^[a-z]{2,5}$`)

var _all = []prefix.Prefix{
	prefix.User, prefix.Account,
	prefix.Tenant, prefix.Member, prefix.TenantResource,
	prefix.CaCertificate, prefix.EdgeCluster, prefix.DomainRoute,
	prefix.SecRule, prefix.Condition, prefix.SecRateLimit,
	prefix.SecRuleset, prefix.TrafficRule, prefix.CDNRule,
	prefix.WaitingRoomRule, prefix.Bot,
	prefix.Activity, prefix.Dashboard, prefix.Recap,
	prefix.SecRuleEvent, prefix.SecRulesetEvent, prefix.TrafficRuleEvent,
	prefix.CDNRuleEvent, prefix.WaitingRoomEvent, prefix.BandwidthEvent,
	prefix.Team, prefix.Role, prefix.Invitation, prefix.Session,
	prefix.APIKey, prefix.AccessToken, prefix.SSOConnection,
	prefix.Project, prefix.Environment, prefix.Region, prefix.Tag,
	prefix.Instance, prefix.Cluster, prefix.Node, prefix.Service,
	prefix.Deployment, prefix.Build, prefix.Image, prefix.Function,
	prefix.Volume, prefix.Snapshot, prefix.Bucket, prefix.Database,
	prefix.Backup,
	prefix.VPC, prefix.Subnet, prefix.Firewall, prefix.LoadBalancer,
	prefix.StaticIP, prefix.Domain, prefix.DNSZone,
	prefix.Certificate,
	prefix.Secret, prefix.Policy,
	prefix.Customer, prefix.Plan, prefix.Subscription,
	prefix.Invoice, prefix.Payment, prefix.UsageRecord,
	prefix.Credit,
	prefix.Event, prefix.Job, prefix.JobRun, prefix.Webhook,
	prefix.Notification, prefix.NotificationRead,
	prefix.Alert, prefix.Incident,
	prefix.AuditLog, prefix.Request, prefix.Ticket,
}

func TestPrefixFormat(t *testing.T) {
	for _, p := range _all {
		assert.Regexp(t, _validPrefix, p.String())
	}
}

func TestPrefixUnique(t *testing.T) {
	seen := make(map[prefix.Prefix]struct{}, len(_all))
	for _, p := range _all {
		assert.NotContains(t, seen, p)
		seen[p] = struct{}{}
	}
}
