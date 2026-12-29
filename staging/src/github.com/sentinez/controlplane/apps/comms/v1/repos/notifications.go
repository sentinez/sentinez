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

package commsrepos

import (
	"context"

	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
)

// INotification is the store of the notifications.
//
// nolint
type INotification interface {
	Create(ctx context.Context, notification *commspb.Notification) (*commspb.Notification, error)
	Update(ctx context.Context, notification *commspb.Notification) error
	Get(ctx context.Context, id string) (*commspb.Notification, error)
	Delete(ctx context.Context, id string) error

	List(ctx context.Context, req *commspb.ListNotificationsRequest) (*commspb.ListNotificationsResponse, error)

	// Unread counts the notifications of tenantIds created since userId last
	// marked them read, all of them when it never did.
	Unread(ctx context.Context, userId string, tenantIds []string) (int64, error)
	// MarkRead marks read for userId the notifications of tenantIds created
	// so far.
	MarkRead(ctx context.Context, userId string, tenantIds []string) error
}

// Subscription receives the notifications stored by any process.
type Subscription interface {
	// Next blocks until a notification is stored, and returns its id; an
	// error means the subscription is over, and some may have been missed.
	Next(ctx context.Context) (string, error)
	Close(ctx context.Context) error
}

// Listen opens a Subscription.
type Listen func(ctx context.Context) (Subscription, error)
