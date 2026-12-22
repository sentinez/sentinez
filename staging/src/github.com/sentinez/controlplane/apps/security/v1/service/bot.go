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

package securitysvc

import (
	"context"
	"fmt"

	"github.com/sentinez/controlplane/pkg/auditchange"
	"github.com/sentinez/pkg/szcodec/protobuf"
	"github.com/sentinez/pkg/szerror"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	"google.golang.org/protobuf/proto"
)

// _botUpdatable the fields of a bot UpdateBot writes.
var _botUpdatable = []string{
	observepb.Bot_Name, observepb.Bot_Description, observepb.Bot_Tags,
	observepb.Bot_Url, observepb.Bot_Provider, observepb.Bot_UserAgents,
	observepb.Bot_Ips,
}

// ListBots implements securitypb.SecurityServiceServer: the bots belong to
// no tenant, every signed-in caller reads them.
func (srv *SecurityService) ListBots(ctx context.Context,
	req *securitypb.ListBotsRequest) (*securitypb.ListBotsResponse, error) {
	bots, total, err := srv.botRepo.List(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("bot.List: %w", err)
	}

	return &securitypb.ListBotsResponse{Bots: bots, Total: total}, nil
}

// GetBot implements securitypb.SecurityServiceServer.
func (srv *SecurityService) GetBot(ctx context.Context,
	req *securitypb.GetBotRequest) (*securitypb.GetBotResponse, error) {
	bot, err := srv.getBot(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	return &securitypb.GetBotResponse{Bot: bot}, nil
}

// CreateBot implements securitypb.SecurityServiceServer; super admin only.
func (srv *SecurityService) CreateBot(ctx context.Context,
	req *securitypb.CreateBotRequest) (*securitypb.CreateBotResponse, error) {
	if err := srv.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	if err := checkBot(req.GetBot()); err != nil {
		return nil, err
	}

	created, err := srv.botRepo.Create(ctx, proto.CloneOf(req.GetBot()))
	if err != nil {
		return nil, fmt.Errorf("bot.Create: %w", err)
	}

	return &securitypb.CreateBotResponse{Bot: created}, nil
}

// UpdateBot implements securitypb.SecurityServiceServer: it writes the
// fields of a bot its update_mask names; super admin only.
func (srv *SecurityService) UpdateBot(ctx context.Context,
	req *securitypb.UpdateBotRequest) (*securitypb.UpdateBotResponse, error) {
	if err := srv.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	bot, err := srv.getBot(ctx, req.GetId())
	if err != nil {
		return nil, err
	}

	before := proto.CloneOf(bot)
	paths, err := protobuf.ApplyMask(bot, req.GetBot(),
		req.GetUpdateMask(), _botUpdatable...)
	if err != nil {
		return nil, err
	}

	if err = checkBot(bot); err != nil {
		return nil, err
	}

	if err = srv.botRepo.Update(ctx, bot, paths); err != nil {
		return nil, fmt.Errorf("bot.Update: %w", err)
	}

	auditchange.Set(ctx, before, bot, paths)

	return &securitypb.UpdateBotResponse{Bot: bot}, nil
}

// DeleteBot implements securitypb.SecurityServiceServer; super admin only.
func (srv *SecurityService) DeleteBot(ctx context.Context,
	req *securitypb.DeleteBotRequest) (*securitypb.DeleteBotResponse, error) {
	if err := srv.authz.RequireSuperAdmin(ctx); err != nil {
		return nil, err
	}

	if _, err := srv.getBot(ctx, req.GetId()); err != nil {
		return nil, err
	}

	if err := srv.botRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, fmt.Errorf("bot.Delete: %w", err)
	}

	return &securitypb.DeleteBotResponse{}, nil
}

// getBot returns the bot, or a NotFound status when it is missing.
func (srv *SecurityService) getBot(ctx context.Context,
	id string) (*observepb.Bot, error) {
	bot, err := srv.botRepo.Get(ctx, id)
	if szerror.IsNotFound(err) {
		return nil, szerror.StatusNotFoundF("bot not found: id=%s", id)
	}
	if err != nil {
		return nil, fmt.Errorf("bot.Get: %w", err)
	}

	return bot, nil
}

// checkBot fails with InvalidArgument unless bot has a name, which the
// validation of a partial update cannot require.
func checkBot(bot *observepb.Bot) error {
	if bot.GetName() == "" {
		return szerror.StatusInvalidArgumentF("bot.name is required")
	}

	return nil
}
