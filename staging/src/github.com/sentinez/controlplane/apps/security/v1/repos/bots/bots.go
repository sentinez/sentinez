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

// Package bots stores the known bots in sqlb.
package bots

import (
	"context"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	securityrepos "github.com/sentinez/controlplane/apps/security/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
)

var _ securityrepos.IBot = (*Bots)(nil)

// Bots the postgres IBot.
type Bots struct {
	storage dbx.Database[observepb.Bot]
}

// New returns the IBot of the platform p.
func New(ctx context.Context, p dbx.Platform) (securityrepos.IBot, error) {
	storage, err := sqlb.Open[observepb.Bot](ctx, p, schema.SecurityBots())
	if err != nil {
		return nil, err
	}

	return &Bots{storage: storage}, nil
}

// Create implements IBot.
func (r *Bots) Create(ctx context.Context,
	bot *observepb.Bot) (*observepb.Bot, error) {
	bot.Id = szrand.NewUUID(prefix.Bot)
	q := sqlb.InsertReturning(r.storage, botRow(bot),
		observepb.BotColumns()...)

	return r.storage.CollectOneRow(ctx, q, observepb.ScanOneBot)
}

// Get implements IBot.
func (r *Bots) Get(ctx context.Context, id string) (*observepb.Bot, error) {
	q := sqlb.SelectBuilder(r.storage, nil, observepb.BotColumns()...).
		Where(sqlb.Eq{observepb.Bot_Id: id})

	return r.storage.CollectOneRow(ctx, q, observepb.ScanOneBot)
}

// Update implements IBot; a path of no column is skipped.
func (r *Bots) Update(ctx context.Context,
	bot *observepb.Bot, paths []string) error {
	q := sqlb.UpdateBuilder(r.storage, bot.GetId()).
		SetMap(botRow(bot).Only(paths))
	_, err := r.storage.Exec(ctx, q)

	return err
}

// Delete implements IBot.
func (r *Bots) Delete(ctx context.Context, id string) error {
	return r.storage.Delete(ctx, id)
}

// List implements IBot: the bots of req, and how many when its page asks for
// the total.
func (r *Bots) List(ctx context.Context,
	req *securitypb.ListBotsRequest) ([]*observepb.Bot, int64, error) {
	cond := listCond(r.storage.Dialect(), req)
	q := sqlb.SelectBuilder(r.storage, req.GetPage(),
		observepb.BotColumns()...).Where(cond)

	bots, err := r.storage.CollectRows(ctx, q, observepb.ScanBot)
	if err != nil || !req.GetPage().GetTotal() {
		return bots, 0, err
	}

	var total int64
	err = r.storage.Query(ctx,
		sqlb.CountBuilder(r.storage).Where(cond), &total)

	return bots, total, err
}

// listCond the condition of the bots of req: every one without a query.
func listCond(d dbx.Dialect, req *securitypb.ListBotsRequest) sqlb.Sqlizer {
	query := req.GetQuery()
	if query == "" {
		return sqlb.And{}
	}

	return sqlb.Or{
		sqlb.ContainsFold(d, observepb.Bot_Name, query),
		sqlb.ContainsFold(d, observepb.Bot_Provider, query),
	}
}

// botRow the stored columns of bot.
func botRow(bot *observepb.Bot) sqlb.M {
	return sqlb.M{
		observepb.Bot_Id:          bot.GetId(),
		observepb.Bot_Name:        bot.GetName(),
		observepb.Bot_Description: bot.GetDescription(),
		observepb.Bot_Tags:        textsOf(bot.GetTags()),
		observepb.Bot_Url:         bot.GetUrl(),
		observepb.Bot_Provider:    bot.GetProvider(),
		observepb.Bot_UserAgents:  textsOf(bot.GetUserAgents()),
		observepb.Bot_Ips:         textsOf(bot.GetIps()),
	}
}

// textsOf values, empty rather than NULL.
func textsOf(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}
