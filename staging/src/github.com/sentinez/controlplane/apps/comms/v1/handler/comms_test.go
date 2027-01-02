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

package commshdl

import (
	"context"
	"testing"

	notificationmock "github.com/sentinez/controlplane/apps/comms/v1/repos/notifications/mock"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// handlerOf returns the handler of a caller member of tenantIds, and its
// notification repo.
func handlerOf(t *testing.T, tenantIds ...string,
) (*Comms, *notificationmock.MockINotification) {
	t.Helper()

	var members []*platformpb.Member
	for _, id := range tenantIds {
		members = append(members, &platformpb.Member{
			TenantId: id, Roles: []typepb.Role{typepb.Role_ROLE_ASSOCIATE},
		})
	}

	memberRepo := membermock.NewMockIMember(t)
	memberRepo.EXPECT().List(mock.Anything, mock.Anything).
		Return(&platformpb.ListMemberResponse{Members: members}, nil).Maybe()

	notifications := notificationmock.NewMockINotification(t)
	az := authz.New(memberRepo, resourcemock.NewMockIResource(t))

	return New(notifications, az, nil), notifications
}

func portal(t *testing.T) context.Context {
	t.Helper()

	return headerstest.User(t.Context(), "user_1")
}

// streaming is portal opening the stream of its notifications.
func streaming(t *testing.T) context.Context {
	t.Helper()

	return authz.WithMethod(portal(t),
		commspb.GetCommsServiceServerStreamNotification())
}

// tenantsOf matches a list request for tenantIds.
func tenantsOf(tenantIds ...string) any {
	return mock.MatchedBy(
		func(req *commspb.ListNotificationsRequest) bool {
			return assert.ObjectsAreEqual(tenantIds, req.GetTenantIds())
		})
}

func TestListNotificationsOfCallerTenants(t *testing.T) {
	h, notifications := handlerOf(t, "tnt_a", "tnt_b")
	want := &commspb.ListNotificationsResponse{Total: 2, Unread: 3}
	notifications.EXPECT().
		List(mock.Anything, tenantsOf("tnt_a", "tnt_b")).
		Return(&commspb.ListNotificationsResponse{Total: 2}, nil)
	notifications.EXPECT().
		Unread(mock.Anything, "user_1", []string{"tnt_a", "tnt_b"}).
		Return(3, nil)

	got, err := h.ListNotifications(
		authz.WithMethod(portal(t), commspb.GetCommsServiceListNotifications()),
		&commspb.ListNotificationsRequest{})

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestListNotificationsNarrowsRequestedTenants(t *testing.T) {
	h, notifications := handlerOf(t, "tnt_a")
	notifications.EXPECT().
		List(mock.Anything, tenantsOf("tnt_a")).
		Return(&commspb.ListNotificationsResponse{}, nil)
	notifications.EXPECT().
		Unread(mock.Anything, "user_1", []string{"tnt_a"}).Return(0, nil)

	_, err := h.ListNotifications(
		authz.WithMethod(portal(t), commspb.GetCommsServiceListNotifications()),
		&commspb.ListNotificationsRequest{
			TenantIds: []string{"tnt_a", "tnt_other"},
		})

	require.NoError(t, err)
}

func TestListNotificationsWithoutTenantSeesNothing(t *testing.T) {
	// the repo mock fails the test if List is called
	h, _ := handlerOf(t)

	got, err := h.ListNotifications(
		authz.WithMethod(portal(t), commspb.GetCommsServiceListNotifications()),
		&commspb.ListNotificationsRequest{})

	require.NoError(t, err)
	assert.Empty(t, got.GetNotifications())
}

func TestListNotificationsWithoutCallerFails(t *testing.T) {
	h, _ := handlerOf(t)

	_, err := h.ListNotifications(t.Context(),
		&commspb.ListNotificationsRequest{})

	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestListNotificationsOfAdminHasNoReadState(t *testing.T) {
	// the repo mock fails the test if Unread is called
	h, notifications := handlerOf(t)
	notifications.EXPECT().List(mock.Anything, mock.Anything).
		Return(&commspb.ListNotificationsResponse{Total: 2}, nil)

	got, err := h.ListNotifications(admin(t),
		&commspb.ListNotificationsRequest{})

	require.NoError(t, err)
	assert.Zero(t, got.GetUnread())
}

// marking is portal marking its notifications read.
func marking(t *testing.T) context.Context {
	t.Helper()

	return authz.WithMethod(portal(t),
		commspb.GetCommsServiceMarkNotificationsRead())
}

func TestMarkNotificationsReadOfCallerTenants(t *testing.T) {
	h, notifications := handlerOf(t, "tnt_a")
	notifications.EXPECT().
		MarkRead(mock.Anything, "user_1", []string{"tnt_a"}).Return(nil)

	_, err := h.MarkNotificationsRead(marking(t),
		&commspb.MarkNotificationsReadRequest{
			TenantIds: []string{"tnt_a", "tnt_other"},
		})

	require.NoError(t, err)
}

func TestMarkNotificationsReadWithoutTenant(t *testing.T) {
	// the repo mock fails the test if MarkRead is called
	h, _ := handlerOf(t)

	_, err := h.MarkNotificationsRead(marking(t),
		&commspb.MarkNotificationsReadRequest{})

	require.NoError(t, err)
}

// TestNotificationsOfEveryTenant: a caller of every tenant names those whose
// read state it asks for; the repo mock fails the test if it is called.
func TestNotificationsOfEveryTenant(t *testing.T) {
	h, _ := handlerOf(t, authz.SentinezTenantId)

	_, err := h.ListNotifications(
		authz.WithMethod(portal(t), commspb.GetCommsServiceListNotifications()),
		&commspb.ListNotificationsRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))

	_, err = h.MarkNotificationsRead(marking(t),
		&commspb.MarkNotificationsReadRequest{})
	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestMarkNotificationsReadOfAnyTenant(t *testing.T) {
	h, notifications := handlerOf(t, authz.SentinezTenantId)
	notifications.EXPECT().
		MarkRead(mock.Anything, "user_1", []string{"tnt_other"}).Return(nil)

	_, err := h.MarkNotificationsRead(marking(t),
		&commspb.MarkNotificationsReadRequest{
			TenantIds: []string{"tnt_other"},
		})

	require.NoError(t, err)
}

func notifyOf(tenantId string) *commspb.NotifyRequest {
	return &commspb.NotifyRequest{TenantId: tenantId}
}

func TestNotifyStoresThenPublishes(t *testing.T) {
	h, notifications := handlerOf(t)
	stored := &commspb.Notification{Id: "ntf_1", TenantId: "tnt_a"}
	notifications.EXPECT().Create(mock.Anything, mock.Anything).
		Return(stored, nil)
	got, unsubscribe := h.hub.Subscribe(tenantFilter("tnt_a"))
	defer unsubscribe()

	resp, err := h.Notify(t.Context(), notifyOf("tnt_a"))

	require.NoError(t, err)
	assert.Equal(t, stored, resp.GetNotification())
	assert.Equal(t, stored, <-got)
}

func TestNotifyNotPublishedWhenNotStored(t *testing.T) {
	h, notifications := handlerOf(t)
	notifications.EXPECT().Create(mock.Anything, mock.Anything).
		Return(nil, assert.AnError)
	got, unsubscribe := h.hub.Subscribe(tenantFilter())
	defer unsubscribe()

	_, err := h.Notify(t.Context(), notifyOf("tnt_a"))

	require.ErrorIs(t, err, assert.AnError)
	assert.Empty(t, got)
}

type subscribeTest struct {
	name          string
	giveTenants   []string
	giveCtx       func(*testing.T) context.Context
	giveRequested []string
	// wantReceived by tenant id: whether its notification is received
	wantReceived map[string]bool
}

func admin(t *testing.T) context.Context {
	t.Helper()

	return headerstest.Admin(t.Context())
}

var _subscribeTests = []subscribeTest{
	{
		name:         "member",
		giveTenants:  []string{"tnt_a", "tnt_b"},
		giveCtx:      streaming,
		wantReceived: map[string]bool{"tnt_a": true, "tnt_c": false},
	},
	{
		name:          "requested",
		giveTenants:   []string{"tnt_a", "tnt_b"},
		giveCtx:       streaming,
		giveRequested: []string{"tnt_b", "tnt_other"},
		wantReceived:  map[string]bool{"tnt_a": false, "tnt_b": true},
	},
	{
		name:         "every tenant",
		giveTenants:  []string{authz.SentinezTenantId},
		giveCtx:      streaming,
		wantReceived: map[string]bool{"tnt_a": true, "tnt_b": true},
	},
	{
		name:         "no tenant",
		giveCtx:      streaming,
		wantReceived: map[string]bool{"tnt_a": false},
	},
	{
		name:         "admin",
		giveCtx:      admin,
		wantReceived: map[string]bool{"tnt_a": true, "tnt_b": true},
	},
}

func TestSubscribe(t *testing.T) {
	for _, tt := range _subscribeTests {
		t.Run(tt.name, func(t *testing.T) {
			h, _ := handlerOf(t, tt.giveTenants...)

			sub, err := h.subscribe(tt.giveCtx(t), tt.giveRequested)
			require.NoError(t, err)
			defer sub.close()

			for tenantId, want := range tt.wantReceived {
				h.hub.Publish(notificationOf(tenantId))
				assert.Equal(t, want, len(sub.notifications) == 1,
					tenantId)
				drain(sub.notifications)
			}
		})
	}
}

// drain empties a buffered channel.
func drain(ch <-chan *commspb.Notification) {
	for len(ch) > 0 {
		<-ch
	}
}
