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

// Package commsfac builds the comms handler.
package commsfac

import (
	"context"
	"fmt"

	commshdl "github.com/sentinez/controlplane/apps/comms/v1/handler"
	notificationrepo "github.com/sentinez/controlplane/apps/comms/v1/repos/notifications"
	pgrepo "github.com/sentinez/controlplane/apps/comms/v1/repos/postgres"
	platformfac "github.com/sentinez/controlplane/apps/platform/v1/factory"
	"github.com/sentinez/pkg/szstorage/dbx/platform/engines"
	"github.com/sentinez/pkg/szstorage/dbx/platform/postgres"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// NewDefaultHandler returns the comms handler of the setting; its
// Notify stores a notification and pushes it to the open streams, and its
// Run, which the caller must run, pushes those the other processes store.
func NewDefaultHandler(ctx context.Context,
	conf *settingpb.Config) (*commshdl.Comms, error) {
	p, err := engines.Open(conf)
	if err != nil {
		return nil, err
	}

	notifications, err := notificationrepo.New(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("notification repo: %w", err)
	}

	az, err := platformfac.NewAuthorizer(ctx, conf)
	if err != nil {
		return nil, err
	}

	db, ok := p.(*postgres.Platform)
	if !ok {
		return nil, fmt.Errorf("notifications: unsupported platform %s",
			p.Name())
	}

	listen, err := pgrepo.Open(ctx, db)
	if err != nil {
		return nil, fmt.Errorf("notification listener: %w", err)
	}

	return commshdl.NewListening(notifications, az, listen), nil
}
