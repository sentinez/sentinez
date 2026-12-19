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

// Package pgrepo reads from postgres the tables centraldata syncs, and makes
// them notify their changes.
package pgrepo

import (
	"context"
	"fmt"
	"strings"

	sq "github.com/Masterminds/squirrel"
	centraldatarepos "github.com/sentinez/controlplane/apps/centraldata/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	"github.com/sentinez/pkg/szstorage/sztable"
	consolepb "github.com/sentinez/sentinez/api/proto/sentinez/apps/console/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/protobuf/proto"
)

// _idColumn the primary key every table has.
const _idColumn = "id"

// Defaults the tables synced when none is configured.
func Defaults() []dbx.Table {
	return []dbx.Table{
		sztable.SecuritySecRules,
		sztable.SecuritySecRateLimits,
		sztable.SecuritySecRulesets,
		sztable.DeliveryTrafficRules,
		sztable.DeliveryCDNRules,
		sztable.DeliveryWaitingRoomRules,
		sztable.ConsoleResources,
		sztable.ConsoleCaCertificates,
	}
}

// Parse the comma-separated names of tables, [Defaults] when empty. It
// fails on a table that cannot be synced.
func Parse(list string) ([]dbx.Table, error) {
	if strings.TrimSpace(list) == "" {
		return Defaults(), nil
	}

	var tables []dbx.Table
	for _, name := range strings.Split(list, ",") {
		table := dbx.Table(strings.TrimSpace(name))
		if _, ok := _openers[table]; !ok {
			return nil, fmt.Errorf("table %q cannot be synced", table)
		}

		tables = append(tables, table)
	}

	return tables, nil
}

// Open the tables, creating them and their notify trigger on channel.
func Open(ctx context.Context, conf *settingpb.Config,
	tables []dbx.Table, channel postgres.Channel,
) ([]centraldatarepos.Table, error) {

	opened := make([]centraldatarepos.Table, 0, len(tables))
	for _, name := range tables {
		open, ok := _openers[name]
		if !ok {
			return nil, fmt.Errorf("table %q cannot be synced", name)
		}

		table, err := open(ctx, conf, channel)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", name, err)
		}

		opened = append(opened, table)
	}

	return opened, nil
}

type opener func(context.Context, *settingpb.Config,
	postgres.Channel) (centraldatarepos.Table, error)

// _openers the tables that can be synced, each with the scanners generated
// for its model.
var _openers = map[dbx.Table]opener{
	sztable.SecuritySecRules: openerOf(schema.SecuritySecRules,
		securitypb.SecRuleColumns, securitypb.ScanSecRule,
		securitypb.ScanOneSecRule),
	sztable.SecuritySecRateLimits: openerOf(schema.SecuritySecRateLimits,
		securitypb.SecRateLimitColumns, securitypb.ScanSecRateLimit,
		securitypb.ScanOneSecRateLimit),
	sztable.SecuritySecRulesets: openerOf(schema.SecuritySecRulesets,
		securitypb.SecRulesetColumns, securitypb.ScanSecRuleset,
		securitypb.ScanOneSecRuleset),
	sztable.DeliveryTrafficRules: openerOf(schema.DeliveryTrafficRules,
		deliverypb.TrafficRuleColumns, deliverypb.ScanTrafficRule,
		deliverypb.ScanOneTrafficRule),
	sztable.DeliveryCDNRules: openerOf(schema.DeliveryCDNRules,
		deliverypb.CDNRuleColumns, deliverypb.ScanCDNRule,
		deliverypb.ScanOneCDNRule),
	sztable.DeliveryWaitingRoomRules: openerOf(
		schema.DeliveryWaitingRoomRules, deliverypb.WaitingRoomRuleColumns,
		deliverypb.ScanWaitingRoomRule, deliverypb.ScanOneWaitingRoomRule),
	sztable.ConsoleResources: openerOf(schema.ConsoleResources,
		consolepb.ResourceColumns, consolepb.ScanResource,
		consolepb.ScanOneResource),
	sztable.ConsoleCaCertificates: openerOf(schema.ConsoleCaCertificates,
		consolepb.CaCertificateColumns, consolepb.ScanCaCertificate,
		consolepb.ScanOneCaCertificate),
}

// openerOf the opener of the table of sch, whose model is T.
func openerOf[T any, P rowPtr[T]](sch func() dbx.Schema,
	columns func() []string, scan dbx.ScanFn[T],
	scanOne dbx.ScanOneFn[T]) opener {

	return func(ctx context.Context, conf *settingpb.Config,
		channel postgres.Channel) (centraldatarepos.Table, error) {

		return open[T, P](ctx, conf, channel, sch(), columns(), scan,
			scanOne)
	}
}

type rowPtr[T any] interface {
	*T
	proto.Message
}

// table is a centraldatarepos.Table of the model T.
type table[T any, P rowPtr[T]] struct {
	name    dbx.Table
	storage dbx.Database[T]
	columns []string
	scan    dbx.ScanFn[T]
	scanOne dbx.ScanOneFn[T]
}

func open[T any, P rowPtr[T]](ctx context.Context, conf *settingpb.Config,
	channel postgres.Channel, sch dbx.Schema, columns []string,
	scan dbx.ScanFn[T], scanOne dbx.ScanOneFn[T],
) (centraldatarepos.Table, error) {

	storage, err := postgres.NewNotifying[T](ctx, conf, sch, channel)
	if err != nil {
		return nil, err
	}

	return &table[T, P]{
		name:    sch.Table,
		storage: storage,
		columns: columns,
		scan:    scan,
		scanOne: scanOne,
	}, nil
}

func (t *table[T, P]) Name() dbx.Table { return t.name }

func (t *table[T, P]) List(ctx context.Context) ([]proto.Message, error) {
	rows, err := t.storage.CollectRows(ctx, t.selectQ(), t.scan)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", t.name, err)
	}

	list := make([]proto.Message, 0, len(rows))
	for _, row := range rows {
		list = append(list, P(row))
	}

	return list, nil
}

func (t *table[T, P]) Get(ctx context.Context,
	id string) (proto.Message, error) {

	q := t.selectQ().Where(sq.Eq{_idColumn: id})

	row, err := t.storage.CollectOneRow(ctx, q, t.scanOne)
	if err != nil {
		return nil, fmt.Errorf("get %s %s: %w", t.name, id, err)
	}

	return P(row), nil
}

func (t *table[T, P]) selectQ() sq.SelectBuilder {
	return postgres.SelectBuilder(t.storage, nil, t.columns...)
}
