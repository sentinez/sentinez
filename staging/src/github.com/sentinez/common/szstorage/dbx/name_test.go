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

package dbx

import (
	"testing"

	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestQualifiedTable(t *testing.T) {
	conf := &settingpb.Config{Flag: &settingpb.Flag{EnvMode: "dev"}}
	tests := []struct {
		give Table
		want Table
	}{
		{"analytic.httpingress.events.30m",
			"dev_sentinez_analytic_httpingress_events_30m"},
		{"analytic.events.client_ip.12h",
			"dev_sentinez_analytic_events_client_ip_12h"},
	}

	for _, tt := range tests {
		t.Run(tt.give.String(), func(t *testing.T) {
			got, err := QualifiedTable(conf, tt.give)

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestQualifiedTableInvalid(t *testing.T) {
	conf := &settingpb.Config{Flag: &settingpb.Flag{EnvMode: "dev"}}
	tests := []struct {
		give Table
	}{
		{""}, {"analytic..events"}, {"Analytic"}, {"analytic;drop"},
	}

	for _, tt := range tests {
		t.Run(tt.give.String(), func(t *testing.T) {
			_, err := QualifiedTable(conf, tt.give)

			assert.Error(t, err)
		})
	}
}
