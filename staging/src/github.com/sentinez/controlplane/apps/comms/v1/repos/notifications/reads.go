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

	"github.com/sentinez/common/szdef/prefix"
	"github.com/sentinez/common/szstorage/dbx/sqlb"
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

// unreadQuery bounds the rows of each tenant by the time of its read, which
// the index of the table serves. Both times are set by the database: they
// compare whatever the clocks of the processes.
func (n *Notifications) unreadQuery(userId string,
	tenantIds []string) sqlb.SelectStmt {
	unread := fmt.Sprintf("(%s = ? AND %s > COALESCE("+
		"(SELECT %s FROM %s WHERE %s = ?), '0001-01-01'))",
		commspb.Notification_TenantId, n.storage.CreatedAt(),
		n.reads.UpdatedAt(), n.reads.Table(), commspb.NotificationRead_Id)

	conds := make(sqlb.Or, 0, len(tenantIds))
	for _, tenantId := range tenantIds {
		conds = append(conds,
			sqlb.Expr(unread, tenantId, readId(userId, tenantId)))
	}

	return sqlb.CountBuilder(n.storage).Where(conds)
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
// it is what the upsert conflicts on, and Unread looks up.
func readId(userId, tenantId string) string {
	return prefix.NotificationRead.Key() + userId + "_" + tenantId
}
