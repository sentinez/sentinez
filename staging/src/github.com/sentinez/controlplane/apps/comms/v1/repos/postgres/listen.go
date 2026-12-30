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

// Package pgrepo tells every process of the notifications any of them stores,
// by the LISTEN / NOTIFY of postgres.
package pgrepo

import (
	"context"
	"fmt"
	"strings"

	"github.com/sentinez/common/szstorage/dbx/platform/postgres"
	"github.com/sentinez/common/szstorage/table"
	commsrepos "github.com/sentinez/controlplane/apps/comms/v1/repos"
)

// Channel the postgres channel table.CommsNotifications notifies.
const Channel postgres.Channel = "sentinez_notifications"

// _insert the Change.Op of a new row.
const _insert = "INSERT"

var _ commsrepos.Subscription = (*subscription)(nil)

// notifier what a subscription reads: a *postgres.Subscription.
type notifier interface {
	Next(ctx context.Context) (postgres.Change, error)
	Close(ctx context.Context) error
}

// subscription receives the new rows of relation, the notification table of
// the environment: those of the others notify the same channel.
type subscription struct {
	notifier
	relation string
}

// Open makes the notification table, which must exist, notify Channel, and
// returns what listens to it.
func Open(ctx context.Context,
	p *postgres.Platform) (commsrepos.Listen, error) {
	relation, err := p.Table(table.CommsNotifications)
	if err != nil {
		return nil, fmt.Errorf("listen: %w", err)
	}

	err = postgres.NotifyChange(ctx, p.Conn(), relation, Channel)
	if err != nil {
		return nil, err
	}

	return func(ctx context.Context) (commsrepos.Subscription, error) {
		sub, err := postgres.Listen(ctx, p, Channel)
		if err != nil {
			return nil, err
		}

		return &subscription{notifier: sub, relation: relation.String()}, nil
	}, nil
}

// Next implements commsrepos.Subscription.
func (s *subscription) Next(ctx context.Context) (string, error) {
	for {
		change, err := s.notifier.Next(ctx)
		if err != nil {
			return "", err
		}

		// postgres folds the name of the table to lower case
		if change.Op == _insert &&
			strings.EqualFold(change.Table, s.relation) {
			return change.Id, nil
		}
	}
}
