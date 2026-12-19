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
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	"github.com/sentinez/pkg/szsecurity/szseal"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"google.golang.org/protobuf/proto"
)

var _ iamrepos.ICeremony = (*Ceremonies)(nil)

// Ceremonies is the iamrepos.ICeremony of the sztable.IAMPasskeyCeremonies
// table, a row an iampb.PasskeyCeremonyRecord. A ceremony is sealed under
// its id, and expires by the clock of the database, the same for every
// replica.
type Ceremonies struct {
	storage dbx.Database[iampb.PasskeyCeremonyRecord]
	sealer  *szseal.Sealer
	ttl     time.Duration
}

// New opens the ceremony table, created when missing; a ceremony is
// sealed by sealer, and kept for ttl.
func New(ctx context.Context, appConf *settingpb.Config,
	sealer *szseal.Sealer, ttl time.Duration) (*Ceremonies, error) {
	storage, err := postgres.New[iampb.PasskeyCeremonyRecord](ctx,
		appConf, schema.IAMPasskeyCeremonies())
	if err != nil {
		return nil, err
	}

	return &Ceremonies{storage: storage, sealer: sealer, ttl: ttl}, nil
}

// Save implements iamrepos.ICeremony; the expired ceremonies go on the
// way, in the same round trip.
func (c *Ceremonies) Save(ctx context.Context, id string,
	ceremony *iampb.PasskeyCeremony) error {
	sealed, err := c.seal(id, ceremony)
	if err != nil {
		return err
	}

	values, err := iampb.PasskeyCeremonyRecordValues(
		&iampb.PasskeyCeremonyRecord{Id: id, Ceremony: sealed})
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

	return c.open(id, record.GetCeremony())
}

// seal returns the ceremony as protobuf, sealed for the row of id.
func (c *Ceremonies) seal(id string,
	ceremony *iampb.PasskeyCeremony) (string, error) {
	data, err := proto.Marshal(ceremony)
	if err != nil {
		return "", fmt.Errorf("marshal ceremony: %w", err)
	}

	return c.sealer.Seal(string(data), id)
}

// open returns the ceremony that seal sealed for the row of id.
func (c *Ceremonies) open(id,
	sealed string) (*iampb.PasskeyCeremony, error) {
	data, err := c.sealer.Open(sealed, id)
	if err != nil {
		return nil, err
	}

	var ceremony iampb.PasskeyCeremony
	if err := proto.Unmarshal([]byte(data), &ceremony); err != nil {
		return nil, fmt.Errorf("unmarshal ceremony: %w", err)
	}

	return &ceremony, nil
}
