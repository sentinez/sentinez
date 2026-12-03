// Copyright 2026 Duc-Hung Ho.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//	http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package cron

import (
	"context"
	"testing"
	"time"

	commhdl "github.com/sentinez/controlplane/apps/communication/v1/handler"
	notificationmock "github.com/sentinez/controlplane/apps/communication/v1/repos/notifications/mock"
	membermock "github.com/sentinez/controlplane/apps/console/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/console/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	communicationpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/communication/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	notifypb "github.com/sentinez/sentinez/api/proto/sentinez/types/notify/v1"
	"github.com/sentinez/sentinez/internal/apps/controlplane"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// communication a communication handler whose repo stores what it is
// given.
func communication(t *testing.T) *commhdl.Communication {
	t.Helper()

	notifications := notificationmock.NewMockINotification(t)
	notifications.EXPECT().Create(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context,
			n *communicationpb.Notification,
		) (*communicationpb.Notification, error) {
			return n, nil
		}).Maybe()

	az := authz.New(membermock.NewMockIMember(t),
		resourcemock.NewMockIResource(t))

	return commhdl.New(notifications, az)
}

// clients the Clients New makes of handlers h.
func clients(t *testing.T, h *controlplane.Handlers) *controlplane.Clients {
	t.Helper()

	s, err := New(h)
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.conn.Close() })

	return s.clients
}

func notifyRequest() *communicationpb.NotifyRequest {
	return &communicationpb.NotifyRequest{
		TenantId: "tnt_a",
		Event:    &notifypb.Notification{Title: "hello"},
	}
}

func TestJobNotifies(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var got *communicationpb.Notification
	s, err := New(&controlplane.Handlers{Communication: communication(t)},
		Job{
			Name:     "notify",
			Interval: time.Hour,
			Run: func(ctx context.Context, cp *controlplane.Clients) error {
				defer cancel()

				resp, err := cp.Communication.Notify(ctx, notifyRequest())
				got = resp.GetNotification()
				return err
			},
		})
	require.NoError(t, err)
	require.NotNil(t, s)

	require.NoError(t, s.Run(ctx))
	assert.Equal(t, "tnt_a", got.GetTenantId())
}

func TestNotifyRefusesUsers(t *testing.T) {
	cp := clients(t, &controlplane.Handlers{Communication: communication(t)})

	_, err := cp.Communication.Notify(
		headerstest.User(t.Context(), "user_1"), notifyRequest())

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestNotifyRefusesAnonymous(t *testing.T) {
	cp := clients(t, &controlplane.Handlers{Communication: communication(t)})

	_, err := cp.Communication.Notify(t.Context(), notifyRequest())

	assert.Equal(t, codes.Unauthenticated, status.Code(err))
}

func TestNotifyValidates(t *testing.T) {
	cp := clients(t, &controlplane.Handlers{Communication: communication(t)})

	_, err := cp.Communication.Notify(headers.WithService(t.Context(), Name),
		&communicationpb.NotifyRequest{Event: notifyRequest().GetEvent()})

	assert.Equal(t, codes.InvalidArgument, status.Code(err))
}

func TestPortalMethodsRefuseJobs(t *testing.T) {
	cp := clients(t, &controlplane.Handlers{
		Communication: communication(t),
		Security:      securitypb.UnimplementedSecurityServiceServer{},
	})

	_, err := cp.Security.ListSecRules(
		headers.WithService(t.Context(), Name),
		&securitypb.ListSecRulesRequest{})

	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}
