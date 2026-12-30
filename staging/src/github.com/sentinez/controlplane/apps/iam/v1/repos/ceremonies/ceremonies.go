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
	"time"

	szseal "github.com/sentinez/common/szsecurity/seal"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	iamrepos "github.com/sentinez/controlplane/apps/iam/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	"google.golang.org/protobuf/proto"
)

var _ iamrepos.ICeremony = (*Ceremonies)(nil)

// Ceremonies is the iamrepos.ICeremony of the table.IAMPasskeyCeremonies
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
func New(ctx context.Context, p dbx.Platform,
	sealer *szseal.Sealer, ttl time.Duration) (*Ceremonies, error) {
	storage, err := sqlb.Open[iampb.PasskeyCeremonyRecord](
		ctx,
		p,
		schema.IAMPasskeyCeremonies(),
	)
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
	d := c.storage.Dialect()
	values[len(values)-1] = sqlb.After(d, c.ttl)

	table := c.storage.Table()
	expired := sqlb.Delete(table).
		Where(iampb.PasskeyCeremonyRecord_ExpiresAt + " <= " + d.Now())
	query := sqlb.Insert(table).
		PrefixExpr(sqlb.Expr(d.With("expired"), expired)).
		Columns(iampb.PasskeyCeremonyRecordColumns()...).
		Values(values...)

	_, err = c.storage.Exec(ctx, query)

	return err
}

// Take implements iamrepos.ICeremony: szerror.ErrNotFound for a ceremony
// unknown or expired. One statement: two replicas cannot both take it.
func (c *Ceremonies) Take(ctx context.Context,
	id string) (*iampb.PasskeyCeremony, error) {
	d := c.storage.Dialect()
	query := sqlb.Delete(c.storage.Table()).
		Where(sqlb.Eq{iampb.PasskeyCeremonyRecord_Id: id}).
		Where(iampb.PasskeyCeremonyRecord_ExpiresAt + " > " + d.Now()).
		Suffix(d.Returning(iampb.PasskeyCeremonyRecordColumns()...))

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
