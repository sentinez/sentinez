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

package notificationrepo

import (
	"context"
	"fmt"

	"github.com/sentinez/pkg/szdef/prefix"
	"github.com/sentinez/pkg/szstorage/dbx/sqlb"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
)

// Unread implements INotification.
func (n *Notifications) Unread(ctx context.Context, userId string,
	tenantIds []string) (int64, error) {
	if len(tenantIds) == 0 {
		return 0, nil
	}

	var unread int64
	err := n.storage.Query(ctx, n.unreadQuery(userId, tenantIds), &unread)

	return unread, err
}

// unreadQuery both times are set by the database: they compare whatever the
// clocks of the processes.
func (n *Notifications) unreadQuery(userId string,
	tenantIds []string) sqlb.SelectStmt {
	join := fmt.Sprintf("%s AS r ON r.%s = n.%s AND r.%s = ?",
		n.reads.Table(), commspb.NotificationRead_TenantId,
		commspb.Notification_TenantId, commspb.NotificationRead_UserId)
	since := fmt.Sprintf("n.%s > r.%s",
		n.storage.CreatedAt(), n.reads.UpdatedAt())

	return sqlb.Select("COUNT(*)").
		From(n.storage.Table().String()+" AS n").
		LeftJoin(join, userId).
		Where(sqlb.Eq{"n." + commspb.Notification_TenantId: tenantIds}).
		Where(sqlb.Or{
			sqlb.Eq{"r." + commspb.NotificationRead_Id: nil},
			sqlb.Expr(since),
		})
}

// MarkRead implements INotification.
func (n *Notifications) MarkRead(ctx context.Context, userId string,
	tenantIds []string) error {
	for _, tenantId := range tenantIds {
		// the upsert sets the update time, that of the read
		_, err := n.reads.Insert(ctx, sqlb.UpsertBuilder(n.reads, sqlb.M{
			commspb.NotificationRead_Id:       readId(userId, tenantId),
			commspb.NotificationRead_UserId:   userId,
			commspb.NotificationRead_TenantId: tenantId,
		}))
		if err != nil {
			return fmt.Errorf("mark read %s: %w", tenantId, err)
		}
	}

	return nil
}

// readId the id of the row of userId and tenantId, the same at every read:
// it is what the upsert conflicts on.
func readId(userId, tenantId string) string {
	return prefix.NotificationRead.String() + "_" + userId + "_" + tenantId
}
