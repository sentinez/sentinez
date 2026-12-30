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

// Package topic names the Kafka topics of sentinez.
package topic

// Topic the name of a Kafka topic.
type Topic string

func (t Topic) String() string {
	return string(t)
}

// Edge traffic events, one topic per log type, produced by
// common/szmsg/szplatform/kafka.
// Each record value is the proto event itself (see kafka.Header*).
const (
	EventHTTPIngress      Topic = "sentinez.event.http.ingress"
	EventHTTPEgress       Topic = "sentinez.event.http.egress"
	EventHTTPSecRuleset   Topic = "sentinez.event.http.secruleset"
	EventHTTPSecRule      Topic = "sentinez.event.http.secrule"
	EventHTTPSecRateLimit Topic = "sentinez.event.http.secratelimit"
	EventHTTPCDNRule      Topic = "sentinez.event.http.cdnrule"
	EventHTTPTrafficRule  Topic = "sentinez.event.http.trafficrule"
	EventHTTPWaitingRoom  Topic = "sentinez.event.http.waitingroom"

	// EventNetworkBandwidth what the connections to the edge carried,
	// counted by the dataplane.
	EventNetworkBandwidth Topic = "sentinez.event.network.bandwidth"

	EventActivityAuditLog Topic = "sentinez.auditlog.activities"
)
