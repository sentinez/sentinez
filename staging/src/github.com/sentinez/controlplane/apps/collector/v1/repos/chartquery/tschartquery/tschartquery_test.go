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

package tschartquery

import (
	"testing"

	"github.com/sentinez/controlplane/apps/collector/v1/repos/chartquery"
	"github.com/sentinez/pkg/szstorage/dbx/timescale"
	tshistogram "github.com/sentinez/pkg/szstorage/dbx/timescale/histogram"
	"github.com/stretchr/testify/assert"
)

// the parts of chartquery name the columns the views hold.
func TestAggregateOfTotal(t *testing.T) {
	assert.Equal(t, tshistogram.Total, aggregate(chartquery.Total))
}

func TestAggregateFns(t *testing.T) {
	tests := []struct {
		give chartquery.AggFn
		want timescale.AggFn
	}{
		{chartquery.Count, timescale.Count},
		{chartquery.Sum, timescale.Sum},
		{chartquery.Min, timescale.Min},
		{chartquery.Max, timescale.Max},
	}

	for _, tt := range tests {
		t.Run(string(tt.give), func(t *testing.T) {
			assert.Equal(t, tt.want, aggregate(chartquery.Part{Fn: tt.give}).Fn)
		})
	}
}

func TestRead(t *testing.T) {
	tests := []struct {
		name       string
		give       chartquery.Part
		wantEvents string
		wantView   string
	}{
		{"count", chartquery.Total, "count(*)", "sum(total)::BIGINT"},
		{
			"sum",
			chartquery.Part{Fn: chartquery.Sum, Expr: "n", As: "n_sum"},
			"sum(n)", "sum(n_sum)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantEvents, readEvents(tt.give))
			assert.Equal(t, tt.wantView, readView(tt.give))
		})
	}
}
