// Copyright 2026 Sentinéz Labs.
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
	"testing"

	"github.com/sentinez/common/szstorage/dbx"
	sztable "github.com/sentinez/common/szstorage/table"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/anypb"
)

const (
	_brokenHost = "broken.example"
	_otherHost  = "other.example"
)

// newerType makes the type of the row of change one this edge does not
// know.
func newerType(change *centraldatapb.Change) *centraldatapb.Change {
	change.Row.TypeUrl = "type.googleapis.com/sentinez.v9.Row"

	return change
}

// corrupt makes the row of change one that does not decode.
func corrupt(change *centraldatapb.Change) *centraldatapb.Change {
	change.Row.Value = []byte{0xff}

	return change
}

// undecodable the rows this edge cannot decode, by name. All but the last
// are rows of _brokenHost, which serves the rule srule_1.
func undecodable(t *testing.T) map[string]*centraldatapb.Change {
	t.Helper()
	rule := func() *centraldatapb.Change {
		return ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_DISABLE)
	}
	res := func() *centraldatapb.Change {
		return resourceRow(t, "rsrc_1", "tnt_1", _brokenHost)
	}

	return map[string]*centraldatapb.Change{
		"rule of a newer type":     newerType(rule()),
		"corrupt rule":             corrupt(rule()),
		"rule of another type":     {Row: res().Row},
		"resource of a newer type": newerType(res()),
		"corrupt resource":         corrupt(res()),
		"unknown table": {Table: "platform.future", Id: "f_1",
			Row: &anypb.Any{TypeUrl: "type.googleapis.com/x.Future"}},
	}
}

func baseRows(t *testing.T) []*centraldatapb.Change {
	t.Helper()

	return []*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", _brokenHost),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
		resourceRow(t, "rsrc_2", "tnt_2", _otherHost),
	}
}

// overlay returns base with change in place of the row of its id.
func overlay(base []*centraldatapb.Change, change *centraldatapb.Change,
) []*centraldatapb.Change {
	if change.GetId() == "" { // a row of another type
		change.Table, change.Id = sztable.SecuritySecRules.String(), "srule_1"
		change.Op = centraldatapb.Change_OP_UPSERT
	}

	next := []*centraldatapb.Change{change}
	for _, c := range base {
		if c.GetTable() != change.GetTable() || c.GetId() != change.GetId() {
			next = append(next, c)
		}
	}

	return next
}

// TestUndecodableRowStopsOnlyItsResource a row the edge cannot decode
// leaves its resource as it is, and the other tenants keep changing.
func TestUndecodableRowStopsOnlyItsResource(t *testing.T) {
	apply := map[string]func(*CentralSink, *centraldatapb.Change) error{
		"replace": func(s *CentralSink, c *centraldatapb.Change) error {
			return s.Replace(append(overlay(baseRows(t), c), ruleRow(t,
				"srule_2", "rsrc_2", typepb.Status_STATUS_ACTIVE)))
		},
		"apply": func(s *CentralSink, c *centraldatapb.Change) error {
			overlay(nil, c)
			if err := s.Apply(c); err != nil {
				return err
			}

			return s.Apply(ruleRow(t, "srule_2", "rsrc_2",
				typepb.Status_STATUS_ACTIVE))
		},
	}

	for how, fn := range apply {
		for name, change := range undecodable(t) {
			t.Run(how+"/"+name, func(t *testing.T) {
				m := newSyncStore()
				sink := m.CentralSink()
				require.NoError(t, sink.Replace(baseRows(t)))

				require.NoError(t, fn(sink, change))

				assert.Equal(t, []string{"srule_1"}, ruleIds(m, _brokenHost))
				assert.Equal(t, []string{"srule_2"}, ruleIds(m, _otherHost))
			})
		}
	}
}

// TestUndecodableRowOfANewLeader a leader that never held the row keeps
// what the former one wrote for its resource.
func TestUndecodableRowOfANewLeader(t *testing.T) {
	for name, change := range undecodable(t) {
		if name == "corrupt rule" || name == "rule of another type" {
			continue // nothing tells their resource
		}

		t.Run(name, func(t *testing.T) {
			m := newSyncStore()
			require.NoError(t, m.CentralSink().Replace(baseRows(t)))

			err := m.CentralSink().Replace(overlay(baseRows(t), change))

			require.NoError(t, err)
			assert.Equal(t, []string{"srule_1"}, ruleIds(m, _brokenHost))
		})
	}
}

func TestDecodedRowReplacesTheUndecodable(t *testing.T) {
	m := newSyncStore()
	sink := m.CentralSink()
	require.NoError(t, sink.Replace(baseRows(t)))
	off := ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_DISABLE)
	require.NoError(t, sink.Apply(corrupt(off)))

	require.NoError(t, sink.Apply(ruleRow(t, "srule_1", "rsrc_1",
		typepb.Status_STATUS_DISABLE)))

	assert.Empty(t, ruleIds(m, _brokenHost))
}

// TestNewCentralRow every table a setting is built from has its row type.
func TestNewCentralRow(t *testing.T) {
	assert.IsType(t, &platformpb.Resource{},
		newCentralRow(sztable.PlatformResources))
	assert.Nil(t, newCentralRow(dbx.Table("platform.future")))
}
