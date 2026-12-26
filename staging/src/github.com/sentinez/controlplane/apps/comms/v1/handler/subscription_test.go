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
	"sync/atomic"
	"testing"
	"time"

	notificationmock "github.com/sentinez/controlplane/apps/comms/v1/repos/notifications/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// memberships the tenants of every user, changed while a stream is open;
// nil fails the read.
type memberships struct {
	tenantIds atomic.Pointer[[]string]
	// partner makes the user a partner with this access, instead of an
	// associate.
	partner atomic.Pointer[typepb.PartnerAccess]
}

func (m *memberships) set(tenantIds ...string) {
	m.tenantIds.Store(&tenantIds)
}

// List implements authz.MemberLister.
func (m *memberships) List(context.Context, *platformpb.ListMemberRequest,
) (*platformpb.ListMemberResponse, error) {
	tenantIds := m.tenantIds.Load()
	if tenantIds == nil {
		return nil, assert.AnError
	}

	role, access := typepb.Role_ROLE_ASSOCIATE, m.partner.Load()
	if access != nil {
		role = typepb.Role_ROLE_PARTNER
	}

	resp := &platformpb.ListMemberResponse{}
	for _, id := range *tenantIds {
		resp.Members = append(resp.Members, &platformpb.Member{
			TenantId: id, Roles: []typepb.Role{role}, PartnerAccess: access,
		})
	}

	return resp, nil
}

// fakeStream a notificationStream that keeps what it is sent.
type fakeStream struct {
	grpc.ServerStream
	ctx    context.Context
	opened chan struct{}
	sent   chan string
}

func (s *fakeStream) Context() context.Context { return s.ctx }

func (s *fakeStream) SendHeader(metadata.MD) error {
	close(s.opened)
	return nil
}

func (s *fakeStream) Send(resp *notificationResponse) error {
	select {
	case s.sent <- resp.GetNotification().GetTenantId():
	default:
	}

	return nil
}

// openStream opens the stream of a member of m; its result comes on the
// channel returned.
func openStream(t *testing.T, m *memberships,
) (*Comms, *fakeStream, <-chan error) {
	t.Helper()

	h := New(notificationmock.NewMockINotification(t),
		authz.New(m, resourcemock.NewMockIResource(t)))
	h.scopeInterval = time.Millisecond

	ctx, cancel := context.WithCancel(streaming(t))
	stream := &fakeStream{
		ctx: ctx, opened: make(chan struct{}), sent: make(chan string, 1),
	}

	done, ended := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(ended)
		done <- h.ServerStreamNotification(
			&commspb.ServerStreamNotificationRequest{}, stream)
	}()
	t.Cleanup(func() {
		cancel()
		<-ended
	})

	select {
	case <-stream.opened:
	case <-time.After(5 * time.Second):
		require.Fail(t, "stream not opened")
	}

	return h, stream, done
}

// receives tells whether stream gets a notification of tenantId published
// now.
func receives(h *Comms, stream *fakeStream, tenantId string) bool {
	h.hub.Publish(&commspb.Notification{TenantId: tenantId})

	select {
	case got := <-stream.sent:
		return got == tenantId
	case <-time.After(20 * time.Millisecond):
		return false
	}
}

func TestStreamFollowsMembership(t *testing.T) {
	m := &memberships{}
	m.set("tnt_a")
	h, stream, _ := openStream(t, m)
	require.True(t, receives(h, stream, "tnt_a"))
	require.False(t, receives(h, stream, "tnt_b"))

	// moved from a tenant to another
	m.set("tnt_b")
	assert.Eventually(t, func() bool {
		return receives(h, stream, "tnt_b")
	}, 5*time.Second, time.Millisecond)
	assert.False(t, receives(h, stream, "tnt_a"))

	// removed from its last one: nothing, not every tenant
	m.set()
	assert.Eventually(t, func() bool {
		return !receives(h, stream, "tnt_b")
	}, 5*time.Second, time.Millisecond)
	assert.False(t, receives(h, stream, "tnt_a"))
}

// TestStreamFollowsPartnerAccess: a partner receives while its access is
// switched on, and no more once it is switched off.
func TestStreamFollowsPartnerAccess(t *testing.T) {
	m := &memberships{}
	m.set("tnt_a")
	m.partner.Store(&typepb.PartnerAccess{Grants: []*typepb.FeatureGrant{{
		Feature: typepb.Feature_FEATURE_COMMS_NOTIFICATION,
		Permissions: []typepb.Permission{
			typepb.Permission_PERMISSION_READ},
	}}})
	h, stream, _ := openStream(t, m)
	require.True(t, receives(h, stream, "tnt_a"))

	m.partner.Store(&typepb.PartnerAccess{})
	assert.Eventually(t, func() bool {
		return !receives(h, stream, "tnt_a")
	}, 5*time.Second, time.Millisecond)
}

func TestStreamEndsWhenMembershipUnknown(t *testing.T) {
	m := &memberships{}
	m.set("tnt_a")
	_, _, done := openStream(t, m)

	m.tenantIds.Store(nil)

	select {
	case err := <-done:
		assert.ErrorIs(t, err, assert.AnError)
	case <-time.After(5 * time.Second):
		assert.Fail(t, "stream still open")
	}
}
