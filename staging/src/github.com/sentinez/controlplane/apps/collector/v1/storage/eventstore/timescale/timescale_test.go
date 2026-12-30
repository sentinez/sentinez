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

package timescale

import (
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx"
	dbxts "github.com/sentinez/common/szstorage/dbx/platform/timescale"
	tshistogram "github.com/sentinez/common/szstorage/dbx/platform/timescale/histogram"
	es "github.com/sentinez/controlplane/apps/collector/v1/storage/eventstore"
	"github.com/stretchr/testify/assert"
)

// the parts of eventstore name the columns the views hold.
func TestAggregateOfTotal(t *testing.T) {
	assert.Equal(t, tshistogram.Total, aggregate(es.Total))
}

func TestAggregateFns(t *testing.T) {
	tests := []struct {
		give es.AggFn
		want dbxts.AggFn
	}{
		{es.Count, dbxts.Count},
		{es.Sum, dbxts.Sum},
		{es.Min, dbxts.Min},
		{es.Max, dbxts.Max},
	}

	for _, tt := range tests {
		t.Run(string(tt.give), func(t *testing.T) {
			assert.Equal(t, tt.want, aggregate(es.Part{Fn: tt.give}).Fn)
		})
	}
}

func TestRead(t *testing.T) {
	tests := []struct {
		name       string
		give       es.Part
		wantEvents string
		wantView   string
	}{
		{"count", es.Total, "count(*)", "sum(total)::BIGINT"},
		{
			"sum", es.Part{Fn: es.Sum, Expr: "n", As: "n_sum"},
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

// a table of views is rolled, the one of the events is not.
func TestViewTable(t *testing.T) {
	view, ok := viewTable("v", true)
	assert.True(t, ok)
	assert.True(t, view.Rolled)
	assert.Equal(t, dbxts.BucketColumn, view.TimeColumn)

	_, ok = viewTable("", false)
	assert.False(t, ok)
}

func TestDialect(t *testing.T) {
	var d Dialect

	assert.Equal(t, "time_bucket(60000::BIGINT, ts)",
		d.Bucket(time.Minute, "ts"))
	assert.Equal(t, "(a)::TEXT", d.Cast("(a)", dbx.Text))
	assert.Equal(t, "? = ANY(tags)", d.Has("tags", "?"))
	assert.Equal(t, "unnest(tags)", d.Unnest("tags"))
	assert.Equal(t, "CASE WHEN pg_input_is_valid(ip, 'inet') "+
		"THEN ip::inet <<= ?::text::inet ELSE FALSE END",
		d.InNetwork("ip", "?"))

	table, column := d.Elements("tags")
	assert.Equal(t, "LATERAL (SELECT DISTINCT unnest(tags)::TEXT "+
		"AS element) AS elements", table)
	assert.Equal(t, "NULLIF(elements.element, '')", column)
}
