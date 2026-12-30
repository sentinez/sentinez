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

// Package deliveryfac wires the delivery service.
package deliveryfac

import (
	"context"
	"fmt"

	"github.com/sentinez/common/szstorage/dbx/platform/engines"
	deliveryhdl "github.com/sentinez/controlplane/apps/delivery/v1/handler"
	"github.com/sentinez/controlplane/apps/delivery/v1/repos/cdnrule"
	"github.com/sentinez/controlplane/apps/delivery/v1/repos/trafficrule"
	"github.com/sentinez/controlplane/apps/delivery/v1/repos/waitingroomrule"
	deliverysvc "github.com/sentinez/controlplane/apps/delivery/v1/service"
	platformfac "github.com/sentinez/controlplane/apps/platform/v1/factory"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
)

// NewDefaultHandler initializes the Delivery handler with its
// dependencies.
func NewDefaultHandler(ctx context.Context,
	appConf *settingpb.Config,
) (deliverypb.DeliveryServiceServer, error) {
	service, err := NewDefaultService(ctx, appConf)
	if err != nil {
		return nil, err
	}

	return deliveryhdl.New(service), nil
}

// NewDefaultService initializes the Delivery service.
func NewDefaultService(ctx context.Context,
	appConf *settingpb.Config,
) (*deliverysvc.DeliveryService, error) {
	repos, err := newRepos(ctx, appConf)
	if err != nil {
		return nil, err
	}

	// who may touch a rule follows the memberships of the tenants
	az, err := platformfac.NewAuthorizer(ctx, appConf)
	if err != nil {
		return nil, err
	}

	return deliverysvc.New(repos, az), nil
}

// newRepos the repositories of the delivery rules of appConf.
func newRepos(ctx context.Context,
	appConf *settingpb.Config) (deliverysvc.Repos, error) {
	p, err := engines.Open(appConf)
	if err != nil {
		return deliverysvc.Repos{}, err
	}

	traffic, err := trafficrule.New(ctx, p)
	if err != nil {
		return deliverysvc.Repos{}, fmt.Errorf("trafficrule repo: %w", err)
	}

	cdn, err := cdnrule.New(ctx, p)
	if err != nil {
		return deliverysvc.Repos{}, fmt.Errorf("cdnrule repo: %w", err)
	}

	room, err := waitingroomrule.New(ctx, p)
	if err != nil {
		return deliverysvc.Repos{},
			fmt.Errorf("waitingroomrule repo: %w", err)
	}

	return deliverysvc.Repos{
		TrafficRule:     traffic,
		CDNRule:         cdn,
		WaitingRoomRule: room,
	}, nil
}
