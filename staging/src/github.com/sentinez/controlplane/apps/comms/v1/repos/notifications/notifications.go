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

// Package notificationrepo stores the notifications of the tenants.
package notificationrepo

import (
	"context"

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szrand"
	"github.com/sentinez/common/szstorage/dbx"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
	commsrepos "github.com/sentinez/controlplane/apps/comms/v1/repos"
	"github.com/sentinez/controlplane/pkg/schema"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
)

var _ commsrepos.INotification = (*Notifications)(nil)

// Notifications is the INotification of the table.CommsNotifications and
// table.CommsNotificationReads tables.
type Notifications struct {
	storage dbx.Database[commspb.Notification]
	reads   dbx.Database[commspb.NotificationRead]
}

// New opens the notification tables, created when missing.
func New(ctx context.Context,
	p dbx.Platform) (commsrepos.INotification, error) {
	storage, err := sqlb.Open[commspb.Notification](
		ctx,
		p,
		schema.CommsNotifications(),
	)
	if err != nil {
		return nil, err
	}

	reads, err := sqlb.Open[commspb.NotificationRead](
		ctx,
		p,
		schema.CommsNotificationReads(),
	)
	if err != nil {
		return nil, err
	}

	return &Notifications{storage: storage, reads: reads}, nil
}

// listCondition is the WHERE condition of the filters of the request, all
// of them must match.
func listCondition(req *commspb.ListNotificationsRequest) sqlb.And {
	var conds sqlb.And

	// a slice becomes id IN (...)
	if ids := req.GetIds(); len(ids) != 0 {
		conds = append(conds, sqlb.Eq{commspb.Notification_Id: ids})
	}

	if tenantIds := req.GetTenantIds(); len(tenantIds) != 0 {
		conds = append(conds,
			sqlb.Eq{commspb.Notification_TenantId: tenantIds})
	}

	return conds
}

// List implements INotification: the newest first, paged or not.
func (n *Notifications) List(ctx context.Context,
	req *commspb.ListNotificationsRequest,
) (*commspb.ListNotificationsResponse, error) {
	cond := listCondition(req)

	builder := sqlb.LimitOffset(n.selectQuery(), req.GetPage()).
		Where(cond).
		OrderBy(n.storage.CreatedAt() + " DESC")

	notifications, err := n.storage.CollectRows(ctx, builder,
		commspb.ScanNotification)
	if err != nil {
		return nil, err
	}

	var total int64
	if req.GetPage().GetTotal() {
		if total, err = n.total(ctx, cond); err != nil {
			return nil, err
		}
	}

	return &commspb.ListNotificationsResponse{
		Notifications: notifications,
		Total:         total,
	}, nil
}

// total counts the rows matching the list condition.
func (n *Notifications) total(ctx context.Context,
	cond sqlb.Sqlizer) (int64, error) {
	builder := sqlb.CountBuilder(n.storage).Where(cond)

	var total int64
	if err := n.storage.Query(ctx, builder, &total); err != nil {
		return 0, err
	}

	return total, nil
}

// Create implements INotification: the stored notification, its id set
// and its times those of the database.
func (n *Notifications) Create(ctx context.Context,
	notification *commspb.Notification,
) (*commspb.Notification, error) {
	notification.Id = szrand.NewUUID(prefix.Notification)

	event := notification.GetEvent()
	query := sqlb.InsertReturning(n.storage, sqlb.M{
		commspb.Notification_Id:            notification.GetId(),
		commspb.Notification_EventTitle:    event.GetTitle(),
		commspb.Notification_EventNotiType: event.GetNotiType(),
		commspb.Notification_EventMessage:  event.GetMessage(),
		commspb.Notification_TenantId:      notification.GetTenantId(),
	}, commspb.NotificationColumns()...)

	return n.storage.CollectOneRow(ctx, query,
		commspb.ScanOneNotification)
}

// Delete implements INotification.
func (n *Notifications) Delete(ctx context.Context, id string) error {
	return n.storage.Delete(ctx, id)
}

// Get implements INotification.
func (n *Notifications) Get(ctx context.Context,
	id string) (*commspb.Notification, error) {
	builder := n.selectQuery().
		Where(sqlb.Eq{commspb.Notification_Id: id})

	return n.storage.Select(ctx, builder,
		commspb.ScanOneNotification)
}

// Update implements INotification: the set fields of the event.
func (n *Notifications) Update(ctx context.Context,
	notification *commspb.Notification) error {
	query := sqlb.UpdateBuilder(n.storage, notification.GetId())

	event := notification.GetEvent()
	if event.GetTitle() != "" {
		query = query.Set(commspb.Notification_EventTitle,
			event.GetTitle())
	}

	if event.GetNotiType() != 0 {
		query = query.Set(commspb.Notification_EventNotiType,
			event.GetNotiType())
	}

	if event.GetMessage() != "" {
		query = query.Set(commspb.Notification_EventMessage,
			event.GetMessage())
	}

	_, err := n.storage.Exec(ctx, query)

	return err
}

func (n *Notifications) selectQuery() sqlb.SelectStmt {
	return sqlb.SelectBuilder(n.storage, nil,
		commspb.NotificationColumns()...)
}
