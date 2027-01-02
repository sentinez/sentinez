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

// Package central builds the settings of the resources from the tables of
// centraldata, and writes them to the cluster.
package central

import (
	"cmp"
	"context"
	"slices"
	"sync"

	"github.com/sentinez/common/szstorage/dbx"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/common/szlog"
	sztable "github.com/sentinez/common/szstorage/table"
	centraldatapb "github.com/sentinez/sentinez/api/proto/sentinez/apps/centraldata/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	secpb "github.com/sentinez/sentinez/api/proto/sentinez/types/security/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/sources"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// rows the rows of the synced tables, by table then id.
type rows map[dbx.Table]map[string]proto.Message

// Sink applies the tables centraldata syncs to the edges: it holds the rows,
// and rebuilds the setting of every resource whose rows change into the synced
// map of centraldata (sources.Sources.Central), which every edge loads. Only
// the leader of the zone runs one. The setting of szctl, else of the
// proxy.yaml, for the namespace of a resource, if any, is the base the rows
// are applied to, so what the tables do not hold (its ruleset) stays.
type Sink struct {
	src *sources.Sources
	// term ends when the edge stops leading the zone: nothing is written
	// past it
	term context.Context

	mu   sync.Mutex
	rows rows
	// unknown what the rows hold that this edge does not understand
	// (protobuf.Unknown), checked once as they are decoded: the
	// settings of their resources are not rebuilt
	unknown map[rowKey][]string
	// settled the setting the map held once the sink wrote it, by
	// resource id: another one there was written by a deposed leader
	settled map[string]*edgepb.Setting
	// bases the lower setting of its namespace each resource was last
	// built over, by resource id: nil for none
	bases map[string]*edgepb.Setting
}

// rowKey a row of the rows.
type rowKey struct {
	table dbx.Table
	id    string
}

// Replace implements dmzsync.Sink.
func (c *Sink) Replace(changes []*centraldatapb.Change) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	next, unknown := c.decode(changes)

	dirty := diff(c.rows, next)
	// the map may hold resources this sink never saw: those a former
	// leader wrote and that were deleted while the zone had none
	c.src.Central.Range(func(id string, _ *edgepb.Setting) bool {
		if _, live := liveResource(next, id); !live {
			dirty[id] = struct{}{}
		}

		return true
	})
	c.markOverwritten(dirty)
	c.markRebased(dirty, next)

	szlog.Debugf("edge: centraldata: loaded %d rows, %d resources to "+
		"rebuild", len(changes), len(dirty))

	c.rows, c.unknown = next, unknown
	c.rebuild(dirty)

	return nil
}

// Apply implements dmzsync.Sink.
func (c *Sink) Apply(change *centraldatapb.Change) error {
	table, id := dbx.Table(change.GetTable()), change.GetId()
	szlog.Debugf("edge: centraldata: received %s %s %s, version %d",
		change.GetOp(), change.GetTable(), change.GetId(),
		change.GetVersion())

	c.mu.Lock()
	defer c.mu.Unlock()

	dirty := make(map[string]struct{})
	old, held := c.rows[table][id]
	if held {
		dirty[resourceOf(old)] = struct{}{}
	}

	if change.GetOp() == centraldatapb.Change_OP_DELETE {
		delete(c.rows[table], id)
		delete(c.unknown, rowKey{table, id})
	} else if msg, paths := decodeRow(change, old); msg != nil {
		put(c.rows, table, id, msg)
		setUnknown(c.unknown, rowKey{table, id}, paths)
		dirty[resourceOf(msg)] = struct{}{}
	}

	c.rebuild(dirty)

	return nil
}

// setUnknown records in unknown paths, what the row of key holds that this
// edge does not understand, if anything.
func setUnknown(unknown map[rowKey][]string, key rowKey, paths []string) {
	if len(paths) > 0 {
		unknown[key] = paths

		return
	}

	delete(unknown, key)
}

func put(r rows, table dbx.Table, id string, msg proto.Message) {
	if r[table] == nil {
		r[table] = make(map[string]proto.Message)
	}

	r[table][id] = msg
}

// diff the resources whose rows differ between old and next.
func diff(old, next rows) map[string]struct{} {
	dirty := make(map[string]struct{})

	for table, byId := range old {
		for id, msg := range byId {
			if cur, ok := next[table][id]; !ok || !proto.Equal(cur, msg) {
				dirty[resourceOf(msg)] = struct{}{}
			}
		}
	}

	for table, byId := range next {
		for id, msg := range byId {
			if _, ok := old[table][id]; !ok {
				dirty[resourceOf(msg)] = struct{}{}
			}
		}
	}

	return dirty
}

// resourceOf the resource a row belongs to: the resource itself, or the
// owner of the other rows.
func resourceOf(msg proto.Message) string {
	switch row := msg.(type) {
	case *platformpb.Resource:
		return row.GetId()
	case interface{ GetOwner() *typepb.Owner }:
		return row.GetOwner().GetResourceId()
	}

	return ""
}

// rebuild never fails: a write the cluster missed is applied here, and
// the next reconcile of the map shares it. It stops with the term: what the
// rest of the rows hold may be older than what the next leader wrote.
func (c *Sink) rebuild(dirty map[string]struct{}) {
	ctx, cancel := context.WithTimeout(c.term, sources.WriteTimeout)
	defer cancel()

	for id := range dirty {
		if id == "" {
			continue
		}

		if c.term.Err() != nil {
			szlog.Infof("edge: centraldata: no longer the leader, the " +
				"rebuild stops")

			return
		}

		delete(c.settled, id)
		if err := c.rebuildOne(ctx, id); err != nil {
			szlog.Warnf("edge: centraldata: resource %s: %v", id, err)
		}
	}
}

// rebuildOne writes the setting of resource id from its rows, or removes
// it when the resource is gone. The map skips a setting it holds
// unchanged, so the edges rebuild only what changed.
func (c *Sink) rebuildOne(ctx context.Context, id string) error {
	res, live := liveResource(c.rows, id)
	c.keepBase(id, res, live)

	// a resource whose own row is not understood may look like it has no
	// namespace: it is not removed either
	if _, held := c.rows[sztable.PlatformResources][id]; held {
		if unknown := c.unknownOf(id); len(unknown) > 0 {
			sources.LogRefused("centraldata", "rows of resource "+id, unknown)

			return nil
		}
	}

	if live {
		// the map skips it when unchanged: no edge logs it then
		szlog.Debugf("edge: centraldata: rebuild resource %s (%s) for the "+
			"cluster", id, res.GetNamespace())

		return c.store(ctx, id, c.setting(res))
	}

	if _, held := c.src.Central.Load(id); held {
		szlog.Debugf("edge: centraldata: remove resource %s from the "+
			"cluster", id)

		return c.src.Central.Delete(ctx, id)
	}

	return nil
}

// unknownOf what the rows of resource id hold that this edge does not
// understand, each path prefixed by its table and row.
func (c *Sink) unknownOf(id string) []string {
	var paths []string
	for key, unknown := range c.unknown {
		if resourceOf(c.rows[key.table][key.id]) != id {
			continue
		}

		for _, p := range unknown {
			paths = append(paths, string(key.table)+" "+key.id+" "+p)
		}
	}
	slices.Sort(paths)

	return paths
}

// liveResource the resource id of r, when it has a namespace to serve and
// its status lets the edge serve it.
func liveResource(r rows, id string) (*platformpb.Resource, bool) {
	res, ok := r[sztable.PlatformResources][id].(*platformpb.Resource)

	return res, ok && normalize.TenantNamespace(res) != "" &&
		served(res.GetStatus())
}

// served reports whether the edge serves a resource in status: an active
// one, or one stored without a status. A pending one is served as a
// disabled one (typepb.Status), so not at its internal domain either.
func served(status typepb.Status) bool {
	return status == typepb.Status_STATUS_ACTIVE ||
		status == typepb.Status_STATUS_UNSPECIFIED
}

// setting the setting of res: the one of szctl or the file for its
// namespace, if any and not of another tenant, with the resource, the
// certificates, the security and the traffic rules of the rows. The setting
// loaded is no base: it is the last result of this sink, or the one of the
// former holder of the namespace, and would bring back the ruleset of a
// deleted row.
func (c *Sink) setting(res *platformpb.Resource) *edgepb.Setting {
	// none below: the setting is res alone
	_, base := c.src.Lower(normalize.TenantNamespace(res))
	if sources.Foreign(res.GetTenantId(), base) {
		base = nil
	}

	st := normalize.EdgeSetting(res, base)
	st.Ingress.Tls = c.tls(res.GetId())
	st.Security = c.security(res.GetId(), st.GetSecurity())
	st.Delivery = c.delivery(res.GetId())

	return st
}

// tls the certificates of resource id, still sealed, by id, sorted by
// usage: the ones the edge serves (SERVER), the CAs of the upstreams
// (UPSTREAM) and the client certificate it presents to them
// (UPSTREAM_CLIENT). Among SERVER and UPSTREAM_CLIENT, the ones without a
// private key are the chain of the others.
func (c *Sink) tls(id string) *edgepb.Tls {
	t := &edgepb.Tls{}
	found := false
	for _, msg := range c.sorted(sztable.PlatformCaCertificates, id) {
		row, ok := msg.(*platformpb.CaCertificate)
		if !ok {
			continue
		}

		if dst := tlsSlot(t, row.GetUsage()); dst != nil {
			found = true
			*dst = append(*dst, &edgepb.Certificate{
				Id:         row.GetId(),
				Pem:        row.GetPem(),
				PrivateKey: row.GetPrivateKey(),
			})
		}
	}

	if !found {
		return nil
	}

	return t
}

// tlsSlot the list of t a certificate of usage goes in, nil for none.
func tlsSlot(t *edgepb.Tls, usage platformpb.CaCertificateUsage,
) *[]*edgepb.Certificate {
	switch usage {
	case platformpb.CaCertificateUsage_CA_CERTIFICATE_USAGE_SERVER:
		return &t.Certificates
	case platformpb.CaCertificateUsage_CA_CERTIFICATE_USAGE_UPSTREAM:
		return &t.UpstreamCas
	case platformpb.CaCertificateUsage_CA_CERTIFICATE_USAGE_UPSTREAM_CLIENT:
		return &t.UpstreamCertificates
	default:
		return nil
	}
}

// security the security of resource id from its rows; the ruleset of
// base stays when the tables hold none.
func (c *Sink) security(id string, base *edgepb.Security,
) *edgepb.Security {
	sec := &edgepb.Security{Ruleset: base.GetRuleset()}

	for _, msg := range c.sorted(sztable.SecuritySecRules, id) {
		sec.Secrules = append(sec.Secrules,
			secRuleOf(msg.(*securitypb.SecRule)))
	}

	for _, msg := range c.sorted(sztable.SecuritySecRateLimits, id) {
		sec.Limiters = append(sec.Limiters, rateLimitOf(
			msg.(*securitypb.SecRateLimit)))
	}

	for _, msg := range c.sorted(sztable.SecuritySecRulesets, id) {
		sec.Ruleset = msg.(*securitypb.SecRuleset).GetSetting()

		break
	}

	return sec
}

// delivery the delivery of resource id: the CDN, waiting room and traffic
// rules of the rows.
func (c *Sink) delivery(id string) *edgepb.Delivery {
	d := &edgepb.Delivery{}

	for _, msg := range c.sorted(sztable.DeliveryCDNRules, id) {
		d.Cdn = append(d.Cdn, &deliveryrulepb.CDN{
			Rule: cdnRuleOf(msg.(*deliverypb.CDNRule)),
		})
	}

	for _, msg := range c.sorted(sztable.DeliveryWaitingRoomRules, id) {
		d.WaitingRooms = append(d.WaitingRooms,
			roomRuleOf(msg.(*deliverypb.WaitingRoomRule)))
	}

	for _, msg := range c.sorted(sztable.DeliveryTrafficRules, id) {
		d.TrafficRules = append(d.TrafficRules,
			trafficRuleOf(msg.(*deliverypb.TrafficRule)))
	}

	return d
}

// sorted the rows of table of resource id, by id.
func (c *Sink) sorted(table dbx.Table, id string) []proto.Message {
	var list []proto.Message
	for _, msg := range c.rows[table] {
		if resourceOf(msg) == id {
			list = append(list, msg)
		}
	}

	slices.SortFunc(list, func(a, b proto.Message) int {
		return cmp.Compare(idOf(a), idOf(b))
	})

	return list
}

func idOf(msg proto.Message) string {
	if m, ok := msg.(interface{ GetId() string }); ok {
		return m.GetId()
	}

	return ""
}

// securityRow the fields of a rule the rows of the security tables share.
type securityRow interface {
	GetId() string
	GetName() string
	GetDescription() string
	GetExpr() *secpb.Expression
	GetAction() secpb.SecurityActionType
	GetActionParams() *structpb.Struct
	GetStatus() typepb.Status
	GetPriority() int32
}

// secRuleOf the runtime rule of a row.
func secRuleOf(row securityRow) *secpb.SecRule {
	return &secpb.SecRule{
		Id:          row.GetId(),
		Name:        row.GetName(),
		Description: row.GetDescription(),
		Expr:        row.GetExpr(),
		Action:      actionOf(row.GetAction(), row.GetActionParams()),
		Status:      row.GetStatus(),
		Priority:    row.GetPriority(),
	}
}

func rateLimitOf(row *securitypb.SecRateLimit) *secpb.RateLimit {
	return &secpb.RateLimit{
		Id:          row.GetId(),
		Name:        row.GetName(),
		Description: row.GetDescription(),
		Expr:        row.GetExpr(),
		Action:      actionOf(row.GetAction(), row.GetActionParams()),
		Status:      row.GetStatus(),
		Priority:    row.GetPriority(),
		TimeWindow:  row.GetTimeWindow(),
		MaxRequests: row.GetMaxRequests(),
		Timeout:     row.GetTimeout(),
	}
}

// actionOf the action of type typ with params, nil without a type.
func actionOf(
	typ secpb.SecurityActionType, params *structpb.Struct,
) *secpb.SecurityAction {
	if typ == secpb.SecurityActionType_SECURITY_ACTION_TYPE_UNSPECIFIED {
		return nil
	}

	return &secpb.SecurityAction{Type: typ, Params: params}
}

// cdnRuleOf the runtime rule of a CDN rule row.
func cdnRuleOf(row *deliverypb.CDNRule) *deliveryrulepb.CDNRule {
	return &deliveryrulepb.CDNRule{
		Id:          row.GetId(),
		Name:        row.GetName(),
		Description: row.GetDescription(),
		Expr:        row.GetExpr(),
		Status:      row.GetStatus(),
		Priority:    row.GetPriority(),
	}
}

// roomRuleOf the runtime rule of a waiting room rule row.
func roomRuleOf(
	row *deliverypb.WaitingRoomRule) *deliveryrulepb.WaitingRoomRule {
	return &deliveryrulepb.WaitingRoomRule{
		Id:              row.GetId(),
		Name:            row.GetName(),
		Description:     row.GetDescription(),
		Expr:            row.GetExpr(),
		Status:          row.GetStatus(),
		Priority:        row.GetPriority(),
		MaxConcurrent:   row.GetMaxConcurrent(),
		SessionDuration: row.GetSessionDuration(),
		RefreshInterval: row.GetRefreshInterval(),
		Message:         row.GetMessage(),
	}
}

// trafficRuleOf the runtime rule of a traffic rule row.
func trafficRuleOf(row *deliverypb.TrafficRule) *deliveryrulepb.TrafficRule {
	action := trafficActionOf(row.GetAction(), row.GetActionParams())

	return &deliveryrulepb.TrafficRule{
		Id:          row.GetId(),
		Name:        row.GetName(),
		Description: row.GetDescription(),
		Expr:        row.GetExpr(),
		Action:      action,
		Status:      row.GetStatus(),
		Priority:    row.GetPriority(),
	}
}

// trafficActionOf the traffic action of type typ with params, nil without
// a type.
func trafficActionOf(
	typ secpb.TrafficActionType, params *structpb.Struct,
) *secpb.TrafficAction {
	if typ == secpb.TrafficActionType_TRAFFIC_ACTION_TYPE_UNSPECIFIED {
		return nil
	}

	return &secpb.TrafficAction{Type: typ, Params: params}
}
