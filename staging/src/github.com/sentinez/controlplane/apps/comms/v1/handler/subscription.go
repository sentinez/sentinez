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

package commshdl

import (
	"context"
	"sync/atomic"

	"github.com/sentinez/controlplane/pkg/authz"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
)

// subscription is the one of a caller to the notifications of its tenants.
type subscription struct {
	notifications <-chan *commspb.Notification
	// close ends the subscription.
	close func()

	authz *authz.Authorizer
	// requested the tenants asked for, all those of the caller when empty.
	requested []string
	// match is replaced by refresh, while the hub calls it.
	match atomic.Pointer[filter]
}

// subscribe subscribes the caller of ctx to the notifications of its
// tenants, narrowed to tenantIds when set. A caller of no tenant receives
// nothing until it joins one: its stream stays open, idle.
func (c *Comms) subscribe(ctx context.Context,
	tenantIds []string) (*subscription, error) {
	s := &subscription{authz: c.authz, requested: tenantIds}
	if err := s.refresh(ctx); err != nil {
		return nil, err
	}

	s.notifications, s.close = c.hub.Subscribe(
		func(n *commspb.Notification) bool {
			return (*s.match.Load())(n)
		})

	return s, nil
}

// refresh reads the tenants of the caller of ctx again; the notifications
// already queued are kept.
func (s *subscription) refresh(ctx context.Context) error {
	scope, err := s.authz.TenantIds(ctx, s.requested)
	if err != nil {
		return err
	}

	match := tenantFilter(scope.Ids...)
	if scope.None {
		// no tenant id would match every tenant
		match = func(*commspb.Notification) bool { return false }
	}

	s.match.Store(&match)

	return nil
}
