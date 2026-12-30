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
	"github.com/sentinez/common/szcodec/protobuf"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szstorage/dbx"
	sztable "github.com/sentinez/common/szstorage/table"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	"google.golang.org/protobuf/proto"
)

// newCentralRow returns an empty row of table, nil when no setting is built
// from it: centraldata sends all its tables, those of a newer version too.
func newCentralRow(table dbx.Table) proto.Message {
	switch table {
	case sztable.PlatformResources:
		return &platformpb.Resource{}
	case sztable.PlatformCaCertificates:
		return &platformpb.CaCertificate{}
	case sztable.SecuritySecRules:
		return &securitypb.SecRule{}
	case sztable.SecuritySecRateLimits:
		return &securitypb.SecRateLimit{}
	case sztable.SecuritySecRulesets:
		return &securitypb.SecRuleset{}
	case sztable.DeliveryCDNRules:
		return &deliverypb.CDNRule{}
	case sztable.DeliveryWaitingRoomRules:
		return &deliverypb.WaitingRoomRule{}
	case sztable.DeliveryTrafficRules:
		return &deliverypb.TrafficRule{}
	default:
		return nil
	}
}

// decode returns the rows of changes, and what they hold that this edge
// does not understand. A row that cannot be decoded never fails the others,
// which are those of every tenant.
func (c *CentralSink) decode(changes []*centraldatapb.Change,
) (rows, map[rowKey][]string) {
	next, unknown := make(rows), make(map[rowKey][]string)
	skipped := make(map[dbx.Table]int)

	for _, change := range changes {
		key := rowKey{dbx.Table(change.GetTable()), change.GetId()}
		if newCentralRow(key.table) == nil {
			skipped[key.table]++

			continue
		}

		msg, paths := decodeRow(change, c.rows[key.table][key.id])
		if msg != nil {
			put(next, key.table, key.id, msg)
			setUnknown(unknown, key, paths)
		}
	}

	for table, n := range skipped {
		szlog.Warnf("edge: centraldata: %d rows of table %s skipped: this "+
			"edge does not know it", n, table)
	}

	return next, unknown
}

// decodeRow returns the row of change and what it holds that this edge does
// not understand (protobuf.Unknown). A row of another type than the one of
// its table, or invalid, is not understood as a whole: what is returned
// then only tells its resource, whose setting is not rebuilt. It is nil
// when no setting is built from the table, or the resource is not known;
// old is the row held before, if any.
func decodeRow(change *centraldatapb.Change, old proto.Message,
) (proto.Message, []string) {
	table, id := dbx.Table(change.GetTable()), change.GetId()

	row := newCentralRow(table)
	if row == nil {
		szlog.Debugf("edge: centraldata: %s %s skipped", table, id)

		return nil, nil
	}

	err := change.GetRow().UnmarshalTo(row)
	if err == nil {
		return row, protobuf.Unknown(row)
	}

	if held := ownerRow(change, old); held != nil {
		return held, []string{err.Error()}
	}

	szlog.Errorf("edge: centraldata: %s %s skipped, of an unknown "+
		"resource, upgrade this edge: %v", table, id, err)

	return nil, nil
}

// ownerRow a row of the resource the row of change belongs to, although it
// is not understood: its bytes read as the type of the table when they
// hold its id, as the ones of a later type of the same row would, else
// old. The id of a resource is the one of its row.
func ownerRow(change *centraldatapb.Change, old proto.Message) proto.Message {
	table, id := dbx.Table(change.GetTable()), change.GetId()

	row := newCentralRow(table)
	if err := proto.Unmarshal(change.GetRow().GetValue(), row); err == nil &&
		idOf(row) == id && resourceOf(row) != "" {
		return row
	}

	if old == nil && table == sztable.PlatformResources {
		return &platformpb.Resource{Id: id}
	}

	return old
}
