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

package commsfac

import (
	"context"
	"testing"
	"time"

	"github.com/sentinez/common/szstorage/dbx/dbxtest"
	commshdl "github.com/sentinez/controlplane/apps/comms/v1/handler"
	"github.com/sentinez/controlplane/pkg/headers/headerstest"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	observepb "github.com/sentinez/sentinez/api/proto/sentinez/types/observe/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// adminStream the open stream of an admin, which receives every tenant.
type adminStream struct {
	grpc.ServerStream
	ctx    context.Context
	opened chan struct{}
	sent   chan *commspb.Notification
}

func (s *adminStream) Context() context.Context { return s.ctx }

func (s *adminStream) SendHeader(metadata.MD) error {
	close(s.opened)
	return nil
}

func (s *adminStream) Send(
	resp *commspb.ServerStreamNotificationResponse) error {
	s.sent <- resp.GetNotification()
	return nil
}

// replica starts the handler of a process on the database of the test, and
// returns it with its stream.
func replica(t *testing.T) (*commshdl.Comms, *adminStream) {
	t.Helper()

	h, err := NewDefaultHandler(t.Context(), dbxtest.LiveConfig(t))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(headerstest.Admin(t.Context()))
	stream := &adminStream{ctx: ctx, opened: make(chan struct{}),
		sent: make(chan *commspb.Notification, 16)}
	done := make(chan error, 2)
	go func() { done <- h.Run(ctx) }()
	go func() {
		done <- h.ServerStreamNotification(
			&commspb.ServerStreamNotificationRequest{}, stream)
	}()
	t.Cleanup(func() {
		cancel()
		assert.NoError(t, <-done)
		assert.NoError(t, <-done)
	})
	<-stream.opened

	return h, stream
}

// TestLiveNotifyReachesTheOtherReplica stores notifications through one
// handler until the other has subscribed and streams one.
func TestLiveNotifyReachesTheOtherReplica(t *testing.T) {
	a, _ := replica(t)
	_, stream := replica(t)

	assert.Eventually(t, func() bool {
		resp, err := a.Notify(t.Context(), &commspb.NotifyRequest{
			TenantId: "tnt_live",
			Event:    &observepb.Notification{Title: "live"},
		})
		require.NoError(t, err)

		select {
		case got := <-stream.sent:
			return got.GetId() == resp.GetNotification().GetId()
		case <-time.After(200 * time.Millisecond):
			return false
		}
	}, 10*time.Second, time.Millisecond)
}
