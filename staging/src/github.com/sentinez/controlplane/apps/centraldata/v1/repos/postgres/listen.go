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

package pgrepo

import (
	"context"
	"fmt"
	"strings"

	centraldatarepos "github.com/sentinez/controlplane/apps/centraldata/v1/repos"
	"github.com/sentinez/pkg/szstorage/dbx"
	"github.com/sentinez/pkg/szstorage/dbx/postgres"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

var _ centraldatarepos.Subscription = (*subscription)(nil)

// notifier what a subscription reads: a *postgres.Subscription.
type notifier interface {
	Next(ctx context.Context) (postgres.Change, error)
	Close(ctx context.Context) error
}

// subscription receives the changes of tables, named as the notifications
// name them: their relation in the database, in lower case.
type subscription struct {
	notifier
	tables map[string]dbx.Table
}

// Listen subscribes to the changes of tables, which notify channel (Open).
func Listen(ctx context.Context, conf *settingpb.Config,
	tables []dbx.Table, channel postgres.Channel,
) (centraldatarepos.Subscription, error) {
	byRelation := make(map[string]dbx.Table, len(tables))
	for _, table := range tables {
		relation, err := postgres.TableName(conf, table)
		if err != nil {
			return nil, fmt.Errorf("listen: %w", err)
		}
		byRelation[strings.ToLower(relation.String())] = table
	}

	sub, err := postgres.Listen(ctx, conf, channel)
	if err != nil {
		return nil, err
	}

	return &subscription{notifier: sub, tables: byRelation}, nil
}

// Next implements centraldatarepos.Subscription: the changes of the other
// tables are skipped.
func (s *subscription) Next(
	ctx context.Context) (centraldatarepos.Change, error) {
	for {
		change, err := s.notifier.Next(ctx)
		if err != nil {
			return centraldatarepos.Change{}, err
		}

		table, ok := s.tables[strings.ToLower(change.Table)]
		if ok {
			return centraldatarepos.Change{
				Table: table, Op: change.Op, Id: change.Id}, nil
		}
	}
}
