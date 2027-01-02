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
	"strings"
	"testing"

	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/authz/authztest"
	"github.com/sentinez/core/szgrpc/validate"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
)

const _botId = "bot_1"

// authBots the IBot of a fixture, of one bot: _botId.
type authBots struct {
	*rows[*observepb.Bot]
}

func newAuthBots() *authBots {
	return &authBots{rows: &rows[*observepb.Bot]{
		byId: map[string]*observepb.Bot{
			_botId: {Id: _botId, Name: "Googlebot", Provider: "Google"},
		}}}
}

func (f *authBots) List(context.Context, *securitypb.ListBotsRequest,
) ([]*observepb.Bot, int64, error) {
	return []*observepb.Bot{f.byId[_botId]}, 1, nil
}

type botCall struct {
	name string
	call func(*SecurityService, context.Context) error
}

var _botWrites = []botCall{
	{"create", func(s *SecurityService, c context.Context) error {
		_, err := s.CreateBot(
			authz.WithMethod(c, securitypb.GetSecurityServiceCreateBot()),
			&securitypb.CreateBotRequest{
				Bot: &observepb.Bot{Name: "Bingbot"}})
		return err
	}},
	{"update", func(s *SecurityService, c context.Context) error {
		_, err := s.UpdateBot(
			authz.WithMethod(c, securitypb.GetSecurityServiceUpdateBot()),
			&securitypb.UpdateBotRequest{
				Id: _botId, Bot: &observepb.Bot{Name: "Bingbot"}})
		return err
	}},
	{"delete", func(s *SecurityService, c context.Context) error {
		_, err := s.DeleteBot(
			authz.WithMethod(c, securitypb.GetSecurityServiceDeleteBot()),
			&securitypb.DeleteBotRequest{Id: _botId})
		return err
	}},
}

// TestBotWrites: who may write is up to the authorization interceptor, as
// a bot belongs to no tenant.
func TestBotWrites(t *testing.T) {
	for _, tt := range _botWrites {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t, typepb.Role_ROLE_SUPER_ADMIN)

			assert.NoError(t, tt.call(f.svc, signedIn(t)))
		})
	}
}

func TestMemberReadsBots(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)

	list, err := f.svc.ListBots(
		authz.WithMethod(signedIn(t),
			securitypb.GetSecurityServiceListBots()),
		&securitypb.ListBotsRequest{})
	require.NoError(t, err)
	assert.Len(t, list.GetBots(), 1)
	assert.EqualValues(t, 1, list.GetTotal())

	got, err := f.svc.GetBot(
		authz.WithMethod(signedIn(t), securitypb.GetSecurityServiceGetBot()),
		&securitypb.GetBotRequest{Id: _botId})
	require.NoError(t, err)
	assert.Equal(t, "Googlebot", got.GetBot().GetName())
}

func TestMissingBot(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)

	_, err := f.svc.DeleteBot(authztest.SuperAdmin(t),
		&securitypb.DeleteBotRequest{Id: "bot_x"})

	assert.Equal(t, codes.NotFound, status.Code(err))
	assert.Empty(t, f.bots.deleted)
}

func TestUpdateBotWritesTheMask(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)
	ctx := authztest.SuperAdmin(t)

	resp, err := f.svc.UpdateBot(ctx, &securitypb.UpdateBotRequest{
		Id:         _botId,
		Bot:        &observepb.Bot{Name: "ignored", Tags: []string{"search"}},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"tags"}},
	})

	require.NoError(t, err)
	assert.Equal(t, "Googlebot", resp.GetBot().GetName())
	assert.Equal(t, [][]string{{"tags"}}, f.bots.updated)
}

func TestBotNeedsAName(t *testing.T) {
	f := newFixture(t, typepb.Role_ROLE_MEMBER)
	ctx := authztest.SuperAdmin(t)

	_, err := f.svc.CreateBot(ctx,
		&securitypb.CreateBotRequest{Bot: &observepb.Bot{}})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = f.svc.UpdateBot(ctx, &securitypb.UpdateBotRequest{
		Id: _botId, Bot: &observepb.Bot{},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
	})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestBotValidation(t *testing.T) {
	tests := []struct {
		name    string
		give    *observepb.Bot
		wantErr bool
	}{
		{"empty", &observepb.Bot{}, false},
		{"addresses", &observepb.Bot{Ips: []string{
			"66.249.66.1", "66.249.64.0/19", "2001:4860:4801::/48",
		}}, false},
		{"host bits set", &observepb.Bot{
			Ips: []string{"66.249.64.5/19"}}, true},
		{"not an address", &observepb.Bot{Ips: []string{"google"}}, true},
		{"https url", &observepb.Bot{Url: "https://a.com/bot"}, false},
		{"script url", &observepb.Bot{Url: "javascript:alert(1)"}, true},
		{"tag twice", &observepb.Bot{Tags: []string{"a", "a"}}, true},
		{"long name", &observepb.Bot{
			Name: strings.Repeat("a", 129)}, true},
		{"foreign id", &observepb.Bot{Id: "rsrc_1"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validate.Message(tt.give)

			assert.Equal(t, tt.wantErr, err != nil, "%v", err)
		})
	}
}
