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

// Package ceremonyrepo stores the passkey ceremonies in the database, so
// that every replica of the api server finishes the ceremonies of the
// others, and they outlive a restart.
package ceremonyrepo

import (
	"context"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _ iamrepos.ICeremony = (*Ceremonies)(nil)

// Ceremonies is the iamrepos.ICeremony of the sztable.IAMPasskeyCeremonies
// table, a row an iampb.PasskeyCeremonyRecord. A ceremony expires by the
// clock of the database, the same for every replica.
type Ceremonies struct {
	storage dbx.Database[iampb.PasskeyCeremonyRecord]
	ttl     time.Duration
}

// New opens the ceremony table, created when missing; a ceremony is kept
// for ttl.
func New(ctx context.Context, appConf *settingpb.Config,
	ttl time.Duration) (*Ceremonies, error) {
	storage, err := postgres.New[iampb.PasskeyCeremonyRecord](ctx,
		appConf, schema.IAMPasskeyCeremonies())
	if err != nil {
		return nil, err
	}

	return &Ceremonies{storage: storage, ttl: ttl}, nil
}

// Save implements iamrepos.ICeremony; the expired ceremonies go on the
// way, in the same round trip.
func (c *Ceremonies) Save(ctx context.Context, id string,
	ceremony *iampb.PasskeyCeremony) error {
	values, err := iampb.PasskeyCeremonyRecordValues(
		&iampb.PasskeyCeremonyRecord{Id: id, Ceremony: ceremony})
	if err != nil {
		return err
	}
	// expires_at, the last column, by the clock of the database
	values[len(values)-1] = sq.Expr("now() + make_interval(secs => ?)",
		c.ttl.Seconds())

	table := c.storage.Table().String()
	expired := sq.Delete(table).
		Where(iampb.PasskeyCeremonyRecord_ExpiresAt + " <= now()")
	query := sq.Insert(table).
		PrefixExpr(sq.Expr("WITH expired AS (?)", expired)).
		Columns(iampb.PasskeyCeremonyRecordColumns()...).
		Values(values...)

	_, err = c.storage.Exec(ctx, query)

	return err
}

// Take implements iamrepos.ICeremony: szerror.ErrNotFound for a ceremony
// unknown or expired. One statement: two replicas cannot both take it.
func (c *Ceremonies) Take(ctx context.Context,
	id string) (*iampb.PasskeyCeremony, error) {
	query := sq.Delete(c.storage.Table().String()).
		Where(sq.Eq{iampb.PasskeyCeremonyRecord_Id: id}).
		Where(iampb.PasskeyCeremonyRecord_ExpiresAt + " > now()").
		Suffix("RETURNING " +
			strings.Join(iampb.PasskeyCeremonyRecordColumns(), ", "))

	record, err := c.storage.CollectOneRow(ctx, query,
		iampb.ScanOnePasskeyCeremonyRecord[dbx.Row])
	if err != nil {
		return nil, err
	}

	return record.GetCeremony(), nil
}
