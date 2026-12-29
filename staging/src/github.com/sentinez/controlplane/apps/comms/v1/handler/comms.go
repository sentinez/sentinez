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

// Package commshdl provides the controller of the comms
// service.
package commshdl

import (
	"context"
	"fmt"
	"time"

	commsrepos "github.com/sentinez/controlplane/apps/comms/v1/repos"
	"github.com/sentinez/controlplane/pkg/authz"
	"github.com/sentinez/controlplane/pkg/headers"
	"github.com/sentinez/pkg/szlog"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

// _scopeInterval how often an open stream reads the tenants of its caller
// again: a member removed from a tenant gets its notifications no longer
// than that.
const _scopeInterval = time.Minute

type (
	notificationResponse = commspb.ServerStreamNotificationResponse
	notificationStream   = grpc.ServerStreamingServer[notificationResponse]
)

// Comms is the handler of CommsService.
type Comms struct {
	commspb.UnimplementedCommsServiceServer
	hub           *Hub
	notifications commsrepos.INotification
	authz         *authz.Authorizer
	// listen tells of the notifications the other processes store, nil for
	// none: see Run.
	listen commsrepos.Listen
	// scopeInterval is _scopeInterval, shorter in the tests.
	scopeInterval time.Duration
}

var _ commspb.CommsServiceServer = (*Comms)(nil)

// New creates the comms handler of the stored notifications; az
// limits what a caller lists to its tenants.
func New(notifications commsrepos.INotification,
	az *authz.Authorizer) *Comms {
	return &Comms{
		hub:           NewHub(),
		notifications: notifications,
		authz:         az,
		scopeInterval: _scopeInterval,
	}
}

// NewListening is New whose Run also streams the notifications the other
// processes store, which listen tells of.
func NewListening(notifications commsrepos.INotification,
	az *authz.Authorizer, listen commsrepos.Listen) *Comms {
	c := New(notifications, az)
	c.listen = listen

	return c
}

// Notify stores the notification, its id generated, then sends it to the
// open streams of the callers of its tenant, those of the other processes
// through their Run. It is not sent when it cannot
// be stored. Its tenant is required by the validation of the request,
// which the server and the in-process conns run.
func (c *Comms) Notify(ctx context.Context,
	req *commspb.NotifyRequest,
) (*commspb.NotifyResponse, error) {
	n, err := c.notifications.Create(ctx, &commspb.Notification{
		TenantId: req.GetTenantId(),
		Event:    req.GetEvent(),
	})
	if err != nil {
		return nil, err
	}

	c.hub.Publish(n)

	return &commspb.NotifyResponse{Notification: n}, nil
}

// SayHello implements CommsServiceServer.
func (c *Comms) SayHello(_ context.Context,
	msg *commspb.SayHelloRequest,
) (*commspb.SayHelloResponse, error) {
	szlog.Debugf("comms.SayHello: req = %v", msg)

	resp := fmt.Sprintf("Hello %s! Current time is %s",
		msg.GetName(), time.Now().Format(time.DateTime),
	)

	return &commspb.SayHelloResponse{Message: resp}, nil
}

// Status is the health check of consul.
func (c *Comms) Status(_ context.Context,
	msg *commspb.StatusRequest,
) (*commspb.StatusResponse, error) {
	szlog.Debugf("comms.Status: req = %v", msg)

	return &commspb.StatusResponse{Message: "ok"}, nil
}

// ServerStreamNotification streams the notifications of the tenants of the
// caller (of any tenant for the admin site), of those of
// tenant_ids among them when set, published from now until the caller
// leaves; the tenants are read again every scopeInterval, and the stream
// ends when they cannot be. The headers go first, once subscribed: the
// caller knows the stream is authorized, and misses nothing published after
// them.
func (c *Comms) ServerStreamNotification(
	req *commspb.ServerStreamNotificationRequest,
	stream notificationStream,
) error {
	ctx := stream.Context()

	sub, err := c.subscribe(ctx, req.GetTenantIds())
	if err != nil {
		return err
	}
	defer sub.close()

	if err := stream.SendHeader(metadata.MD{}); err != nil {
		return err
	}

	return c.follow(ctx, sub, stream)
}

// follow sends the notifications of sub to stream until ctx is done, and
// refreshes the tenants of sub.
func (c *Comms) follow(ctx context.Context, sub *subscription,
	stream notificationStream) error {
	ticker := time.NewTicker(c.scopeInterval)
	defer ticker.Stop()

	for {
		var err error

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			err = sub.refresh(ctx)
		case n := <-sub.notifications:
			err = stream.Send(&notificationResponse{Notification: n})
		}

		if err != nil {
			return err
		}
	}
}

// ListNotifications lists the notifications of the tenants of the caller,
// of those of tenant_ids among them when set, and counts those it has not
// read; the admin site lists those of any tenant, and has no read state.
func (c *Comms) ListNotifications(ctx context.Context,
	req *commspb.ListNotificationsRequest,
) (*commspb.ListNotificationsResponse, error) {
	req, ok, err := authz.ScopedTenants(ctx, c.authz, req)
	if err != nil || !ok {
		return &commspb.ListNotificationsResponse{}, err
	}

	resp, err := c.notifications.List(ctx, req)
	if err != nil {
		return nil, err
	}

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, err
	}

	if auth.IsAdmin() {
		return resp, nil
	}

	resp.Unread, err = c.notifications.Unread(ctx, auth.GetUserId(),
		req.GetTenantIds())

	return resp, err
}

// MarkNotificationsRead marks read, for the caller, the notifications stored
// so far of its tenants, of those of tenant_ids among them when set.
func (c *Comms) MarkNotificationsRead(ctx context.Context,
	req *commspb.MarkNotificationsReadRequest,
) (*commspb.MarkNotificationsReadResponse, error) {
	req, ok, err := authz.ScopedTenants(ctx, c.authz, req)
	if err != nil || !ok {
		return &commspb.MarkNotificationsReadResponse{}, err
	}

	auth, err := headers.GetAuth(ctx)
	if err != nil {
		return nil, err
	}

	err = c.notifications.MarkRead(ctx, auth.GetUserId(), req.GetTenantIds())
	if err != nil {
		return nil, err
	}

	return &commspb.MarkNotificationsReadResponse{}, nil
}
