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

package communicationrepos

import (
	"context"

	communicationpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/communication/v1"
)

// INotification is the store of the notifications.
//
// nolint
type INotification interface {
	Create(ctx context.Context, notification *communicationpb.Notification) (*communicationpb.Notification, error)
	Update(ctx context.Context, notification *communicationpb.Notification) error
	Get(ctx context.Context, id string) (*communicationpb.Notification, error)
	Delete(ctx context.Context, id string) error

	List(ctx context.Context, req *communicationpb.ListNotificationsRequest) (*communicationpb.ListNotificationsResponse, error)
}
