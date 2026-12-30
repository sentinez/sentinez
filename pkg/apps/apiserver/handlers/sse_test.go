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

package apiserverhdl

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	commshdl "github.com/sentinez/controlplane/apps/comms/v1/handler"
	notificationmock "github.com/sentinez/controlplane/apps/comms/v1/repos/notifications/mock"
	membermock "github.com/sentinez/controlplane/apps/platform/v1/repos/members/mock"
	resourcemock "github.com/sentinez/controlplane/apps/platform/v1/repos/resources/mock"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/clients"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	"github.com/sentinez/core/szgrpc/grpcgateway"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	"github.com/sentinez/sentinez/pkg/interceptor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
)

// serve serves hdl over a local conn with opts, and the SSE route on an
// HTTP test server, whose URL it returns.
func serveSSE(t *testing.T, hdl *commshdl.Comms,
	opts ...grpcgateway.LocalOption) string {
	t.Helper()

	cli, conn := clients.NewLocalComms(hdl, opts...)
	t.Cleanup(func() { _ = conn.Close() })

	mux := http.NewServeMux()
	RegisterServerSentEvents(mux, cli)

	hs := httptest.NewServer(mux)
	// cleanups run last first: the server closes before the conn
	t.Cleanup(hs.Close)

	return hs.URL + defaults.SSEPath
}

// handler returns the comms handler of a caller member of
// tenantIds, its stored notifications created by the repo mock as given.
func handler(t *testing.T, tenantIds ...string) *commshdl.Comms {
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
	notifications.EXPECT().Create(mock.Anything, mock.Anything).
		RunAndReturn(func(_ context.Context,
			n *commspb.Notification,
		) (*commspb.Notification, error) {
			n.Id = "ntf_" + n.GetEvent().GetTitle()
			return n, nil
		}).Maybe()

	az := authz.New(memberRepo, resourcemock.NewMockIResource(t))

	return commshdl.New(notifications, az, nil)
}

// signedIn signs every stream in as user_1, as the authorization
// interceptor would for its token.
func signedIn() grpcgateway.LocalOption {
	return grpcgateway.WithStreamInterceptors(func(srv any,
		ss grpc.ServerStream, _ *grpc.StreamServerInfo,
		h grpc.StreamHandler) error {
		ctx := authz.WithMethod(headerstest.User(ss.Context(), "user_1"),
			commspb.GetCommsServiceServerStreamNotification())
		return h(srv, &ctxStream{ServerStream: ss, ctx: ctx})
	})
}

type ctxStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *ctxStream) Context() context.Context { return s.ctx }

func TestServerSentEventsUnauthorized(t *testing.T) {
	url := serveSSE(t, handler(t), interceptor.LocalOptions(nil)...)

	resp, err := http.Get(url)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

// TestServerSentEventsRelay sends the notifications of the tenants of the
// caller only.
func TestServerSentEventsRelay(t *testing.T) {
	hdl := handler(t, "tnt_a")
	url := serveSSE(t, hdl, signedIn()) + "?tenantIds=tnt_a"

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))

	// the stream is subscribed once its headers are sent
	notify(t, hdl, "tnt_other", "not yours")
	n := notify(t, hdl, "tnt_a", "hi")

	lines := readEvent(t, bufio.NewReader(resp.Body))
	require.Len(t, lines, 3)
	assert.Equal(t, "id: "+n.GetId(), lines[0])
	assert.Equal(t, "event: notification", lines[1])

	var got commspb.Notification
	data, ok := strings.CutPrefix(lines[2], "data: ")
	require.True(t, ok)
	require.NoError(t, protojson.Unmarshal([]byte(data), &got))
	assert.Equal(t, "hi", got.GetEvent().GetTitle())
}

func notify(t *testing.T, hdl *commshdl.Comms,
	tenantId, title string) *commspb.Notification {
	t.Helper()

	resp, err := hdl.Notify(t.Context(), &commspb.NotifyRequest{
		TenantId: tenantId,
		Event:    &observepb.Notification{Title: title},
	})
	require.NoError(t, err)

	return resp.GetNotification()
}

// readEvent reads the lines of the next event, without the blank line
// ending it.
func readEvent(t *testing.T, r *bufio.Reader) []string {
	t.Helper()

	var lines []string
	for {
		line, err := r.ReadString('\n')
		require.NoError(t, err)

		line = strings.TrimSuffix(line, "\n")
		if line == "" {
			return lines
		}

		lines = append(lines, line)
	}
}
