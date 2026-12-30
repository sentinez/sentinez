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

package collectorfac

import (
	"testing"

	"github.com/sentinez/common/szmsg/topic"
	"github.com/stretchr/testify/assert"
)

func TestSinksTopics(t *testing.T) {
	topics := make([]topic.Topic, 0, len(_sinks))
	for _, s := range _sinks {
		topics = append(topics, s.topic)
	}

	// each once: a topic listed twice would lose a sink
	assert.ElementsMatch(t, []topic.Topic{
		topic.EventHTTPSecRule, topic.EventHTTPSecRateLimit,
		topic.EventHTTPSecRuleset, topic.EventHTTPTrafficRule,
		topic.EventHTTPCDNRule, topic.EventHTTPWaitingRoom,
		topic.EventHTTPIngress, topic.EventHTTPEgress,
		topic.EventNetworkBandwidth, topic.EventActivityAuditLog,
	}, topics)
}
