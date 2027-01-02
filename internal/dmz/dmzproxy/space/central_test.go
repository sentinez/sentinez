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

package space

import (
	"context"
	"testing"

	"github.com/sentinez/common/szstorage/dbx"

	sztable "github.com/sentinez/common/szstorage/table"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/central"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/structpb"
)

const (
	_setTag   = secpb.SecurityActionType_SECURITY_ACTION_TYPE_SET_TAG
	_redirect = secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_REDIRECT
)

func upsertOf(t *testing.T, table dbx.Table, id string,
	msg proto.Message) *centraldatapb.Change {
	t.Helper()

	packed, err := anypb.New(msg)
	require.NoError(t, err)

	return &centraldatapb.Change{
		Table: table.String(),
		Op:    centraldatapb.Change_OP_UPSERT,
		Id:    id,
		Row:   packed,
	}
}

func resourceRow(t *testing.T, id, tenant,
	domain string) *centraldatapb.Change {
	t.Helper()

	return upsertOf(t, sztable.PlatformResources, id, &platformpb.Resource{
		Id:       id,
		TenantId: tenant,
		Domain:   domain,
	})
}

func ruleRow(t *testing.T, id, resource string,
	status typepb.Status) *centraldatapb.Change {
	t.Helper()

	return upsertOf(t, sztable.SecuritySecRules, id, &securitypb.SecRule{
		Id:     id,
		Owner:  &typepb.Owner{ResourceId: resource},
		Name:   id,
		Action: secpb.SecurityActionType_SECURITY_ACTION_TYPE_BLOCK,
		Status: status,
		Expr:   &secpb.Expression{OrCondition: []*secpb.AndCondition{{}}},
	})
}

// sinkOf a sink of r for a term that never ends.
func sinkOf(r *Registry) *central.Sink {
	return central.NewSink(context.Background(), r.src)
}

func ruleIds(r *Registry, ns string) []string {
	var ids []string
	for _, e := range runs(r, ns).SecRules {
		ids = append(ids, e.Rule.GetId())
	}

	return ids
}

func TestReplaceLoadsTheResource(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)

	err := sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-load.example"),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
		ruleRow(t, "srule_off", "rsrc_1", typepb.Status_STATUS_DISABLE),
		ruleRow(t, "srule_other", "rsrc_2", typepb.Status_STATUS_ACTIVE),
	})

	require.NoError(t, err)
	st, err := r.Setting("central-load.example")
	require.NoError(t, err)
	assert.Equal(t, "tnt_1", st.GetMetadata().GetTenantId())
	assert.Equal(t, []string{"srule_1"}, ruleIds(r, "central-load.example"),
		"only the active rule of the resource")
	assert.Equal(t, "rsrc_1", heldBy(r.owners, "central-load.example"))
}

// statusRow the resource rsrc_1 of namespace ns, in status.
func statusRow(t *testing.T, ns string,
	status typepb.Status) *centraldatapb.Change {
	t.Helper()

	return upsertOf(t, sztable.PlatformResources, "rsrc_1",
		&platformpb.Resource{
			Id: "rsrc_1", TenantId: "tnt_1", Namespace: ns, Status: status,
		})
}

// TestServesTheResourcesOfTheirStatus checks which resources are served,
// in a snapshot and once their status changes.
func TestServesTheResourcesOfTheirStatus(t *testing.T) {
	const ns = "central-status"
	tests := []struct {
		name string
		give typepb.Status
		want bool
	}{
		{"active", typepb.Status_STATUS_ACTIVE, true},
		{"stored without one", typepb.Status_STATUS_UNSPECIFIED, true},
		{"disabled", typepb.Status_STATUS_DISABLE, false},
		{"pending", typepb.Status_STATUS_PENDING, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newSyncRegistry()
			sink := sinkOf(r)
			t.Cleanup(func() { r.unload("rsrc_1", ns) })

			require.NoError(t, sink.Replace([]*centraldatapb.Change{
				statusRow(t, ns, tt.give)}))
			assert.Equal(t, tt.want, loadedNs(r, ns), "snapshot")

			active := statusRow(t, ns, typepb.Status_STATUS_ACTIVE)
			require.NoError(t, sink.Apply(active))
			assert.True(t, loadedNs(r, ns), "made active")

			require.NoError(t, sink.Apply(statusRow(t, ns, tt.give)))
			assert.Equal(t, tt.want, loadedNs(r, ns), "change")
		})
	}
}

func TestReplaceKeepsTheActionParams(t *testing.T) {
	r := newSyncRegistry()
	params, err := structpb.NewStruct(map[string]any{
		"bot": "yes",
	})
	require.NoError(t, err)
	rule := upsertOf(t, sztable.SecuritySecRules, "srule_1",
		&securitypb.SecRule{
			Id:           "srule_1",
			Owner:        &typepb.Owner{ResourceId: "rsrc_1"},
			Action:       _setTag,
			ActionParams: params,
			Status:       typepb.Status_STATUS_ACTIVE,
			Expr: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{{}},
			},
		})

	err = sinkOf(r).Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-params.example"),
		rule,
	})

	require.NoError(t, err)
	rules := runs(r, "central-params.example").SecRules
	require.Len(t, rules, 1)
	action := rules[0].Rule.GetAction()
	assert.Equal(t, _setTag,
		action.GetType())
	assert.True(t, proto.Equal(params, action.GetParams()))
}

func TestReplaceLoadsTheTrafficRules(t *testing.T) {
	r := newSyncRegistry()
	params, err := structpb.NewStruct(map[string]any{"location": "/docs"})
	require.NoError(t, err)
	rule := upsertOf(t, sztable.DeliveryTrafficRules, "trule_1",
		&deliverypb.TrafficRule{
			Id:           "trule_1",
			Owner:        &typepb.Owner{ResourceId: "rsrc_1"},
			Action:       _redirect,
			ActionParams: params,
			Status:       typepb.Status_STATUS_ACTIVE,
			Expr: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{{}},
			},
		})

	err = sinkOf(r).Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-traffic.example"),
		rule,
	})

	require.NoError(t, err)
	rules := runs(r, "central-traffic.example").TrafficRules
	require.Len(t, rules, 1)
	assert.Equal(t, "trule_1", rules[0].Rule.GetId())
	action := rules[0].Rule.GetAction()
	assert.Equal(t, _redirect, action.GetType())
	assert.True(t, proto.Equal(params, action.GetParams()))
}

func TestReplaceLoadsTheCDNRules(t *testing.T) {
	r := newSyncRegistry()
	rule := upsertOf(t, sztable.DeliveryCDNRules, "cdnr_1",
		&deliverypb.CDNRule{
			Id:       "cdnr_1",
			Owner:    &typepb.Owner{ResourceId: "rsrc_1"},
			Status:   typepb.Status_STATUS_ACTIVE,
			Priority: 4,
			Expr: &secpb.Expression{
				OrCondition: []*secpb.AndCondition{{}},
			},
		})

	err := sinkOf(r).Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-cdn.example"),
		rule,
	})

	require.NoError(t, err)
	rules := runs(r, "central-cdn.example").CDNRules
	require.Len(t, rules, 1)
	assert.Equal(t, "cdnr_1", rules[0].Rule.GetId())
	assert.Equal(t, int32(4), rules[0].Rule.GetPriority())
}

func TestReplaceLoadsTheWaitingRoomRules(t *testing.T) {
	r := newSyncRegistry()
	room := upsertOf(t, sztable.DeliveryWaitingRoomRules, "wroom_1",
		&deliverypb.WaitingRoomRule{
			Id:              "wroom_1",
			Owner:           &typepb.Owner{ResourceId: "rsrc_1"},
			Status:          typepb.Status_STATUS_ACTIVE,
			MaxConcurrent:   3,
			SessionDuration: "1m",
			RefreshInterval: "5s",
			Message:         "busy",
		})

	err := sinkOf(r).Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-room.example"),
		room,
	})

	require.NoError(t, err)
	rooms := runs(r, "central-room.example").Rooms
	require.Len(t, rooms, 1)
	assert.Equal(t, "wroom_1", rooms[0].Id())
	assert.Equal(t, "busy", rooms[0].Message())
	assert.Equal(t, 5, rooms[0].RefreshSeconds())
}

func TestApplyRebuildsOnlyTheChangedResource(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-a.example"),
		resourceRow(t, "rsrc_2", "tnt_1", "central-b.example"),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
	}))
	before, err := r.Setting("central-b.example")
	require.NoError(t, err)

	require.NoError(t, sink.Apply(
		ruleRow(t, "srule_2", "rsrc_1", typepb.Status_STATUS_ACTIVE)))

	assert.Equal(t, []string{"srule_1", "srule_2"},
		ruleIds(r, "central-a.example"))
	after, err := r.Setting("central-b.example")
	require.NoError(t, err)
	assert.Same(t, before, after, "the other resource is not rebuilt")
}

func TestApplyRefusesRowsItDoesNotUnderstand(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-newer.example"),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
	}))

	// srule_2 as a newer control plane writes it
	newer := ruleRow(t, "srule_2", "rsrc_1", typepb.Status_STATUS_ACTIVE)
	newer.Row.Value = newerField(newer.Row.Value)
	require.NoError(t, sink.Apply(newer))

	assert.Equal(t, []string{"srule_1"}, ruleIds(r, "central-newer.example"),
		"the setting in force stays")
}

func TestApplyDeleteOfARule(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-del.example"),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
	}))

	require.NoError(t, sink.Apply(&centraldatapb.Change{
		Table: sztable.SecuritySecRules.String(),
		Op:    centraldatapb.Change_OP_DELETE,
		Id:    "srule_1",
	}))

	assert.Empty(t, ruleIds(r, "central-del.example"))
	assert.True(t, loadedNs(r, "central-del.example"),
		"the resource stays")
}

func TestApplyDeleteOfTheResourceUnloadsIt(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-gone.example"),
	}))
	require.True(t, loadedNs(r, "central-gone.example"))

	require.NoError(t, sink.Apply(&centraldatapb.Change{
		Table: sztable.PlatformResources.String(),
		Op:    centraldatapb.Change_OP_DELETE,
		Id:    "rsrc_1",
	}))

	assert.False(t, loadedNs(r, "central-gone.example"))
	_, held := r.owners.Holder("central-gone.example")
	assert.False(t, held)
}

func TestReplaceRemovesWhatTheNewSnapshotLacks(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-lack.example"),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
	}))

	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-lack.example"),
	}))

	assert.Empty(t, ruleIds(r, "central-lack.example"))
}

// A new leader starts with a sink of its own: it removes what a former
// leader wrote and its first snapshot lacks.
func TestReplaceRemovesWhatAFormerLeaderWrote(t *testing.T) {
	r := newSyncRegistry()
	require.NoError(t, sinkOf(r).Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-former.example"),
	}))
	require.True(t, loadedNs(r, "central-former.example"))

	require.NoError(t, sinkOf(r).Replace(nil))

	assert.False(t, loadedNs(r, "central-former.example"))
	_, held := r.src.Central.Load("rsrc_1")
	assert.False(t, held, "the map no longer holds it")
}

// A resync that finds the same rows rebuilds nothing.
func TestReplaceSameSnapshotRebuildsNothing(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
	snapshot := []*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-same.example"),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
	}
	require.NoError(t, sink.Replace(snapshot))
	before, err := r.Setting("central-same.example")
	require.NoError(t, err)

	require.NoError(t, sink.Replace(snapshot))

	after, err := r.Setting("central-same.example")
	require.NoError(t, err)
	assert.Same(t, before, after)
}

// What the leader writes in the map is what every edge loads.
func TestCentralSinkWritesTheSyncedMap(t *testing.T) {
	r := newSyncRegistry()

	require.NoError(t, sinkOf(r).Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-map.example"),
	}))

	st, held := r.src.Central.Load("rsrc_1")
	require.True(t, held)
	assert.Equal(t, "central-map.example",
		st.GetIngress().GetResource().GetDomain())
}

func TestMovingTheDomainUnloadsTheOldOne(t *testing.T) {
	r := newSyncRegistry()
	sink := sinkOf(r)
	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-old.example"),
	}))

	require.NoError(t, sink.Apply(
		resourceRow(t, "rsrc_1", "tnt_1", "central-new.example")))

	assert.False(t, loadedNs(r, "central-old.example"))
	assert.True(t, loadedNs(r, "central-new.example"))
}

// The tables outrank the file, but keep what they do not hold: the CDN.
// TestTakesOverTheFileWithTheCDNOfTheRows: the CDN of the file is
// imported into the delivery service, so its rows replace it.
func TestTakesOverTheFileWithTheCDNOfTheRows(t *testing.T) {
	r := newSyncRegistry()
	file := newSetting("tnt_1", "central-file.example")
	file.Delivery = &edgepb.Delivery{Cdn: []*deliveryrulepb.CDN{{}, {}}}
	r.load("tnt_1", file)
	require.Equal(t, "tnt_1", heldBy(r.owners, "central-file.example"))
	sink := sinkOf(r)

	require.NoError(t, sink.Replace([]*centraldatapb.Change{
		resourceRow(t, "rsrc_1", "tnt_1", "central-file.example"),
		ruleRow(t, "srule_1", "rsrc_1", typepb.Status_STATUS_ACTIVE),
		upsertOf(t, sztable.DeliveryCDNRules, "cdnr_1", &deliverypb.CDNRule{
			Id:    "cdnr_1",
			Owner: &typepb.Owner{ResourceId: "rsrc_1"},
		}),
	}))

	assert.Equal(t, "rsrc_1", heldBy(r.owners, "central-file.example"))
	assert.Equal(t, []string{"srule_1"}, ruleIds(r, "central-file.example"))
	st, err := r.Setting("central-file.example")
	require.NoError(t, err)
	require.Len(t, st.GetDelivery().GetCdn(), 1)
	assert.Equal(t, "cdnr_1", st.GetDelivery().GetCdn()[0].GetRule().GetId())
}
