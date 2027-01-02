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

// Package controlplane builds the handlers of the control plane services
// a process serves, once the proxy.yaml of Consul is imported, and their
// in-process clients.
package controlplane

import (
	"context"
	"fmt"

	"github.com/sentinez/common/szlog"
	analyticfac "github.com/sentinez/controlplane/apps/analytic/v1/factory"
	commsfac "github.com/sentinez/controlplane/apps/comms/v1/factory"
	deliveryfac "github.com/sentinez/controlplane/apps/delivery/v1/factory"
	deliveryhdl "github.com/sentinez/controlplane/apps/delivery/v1/handler"
	deliverysvc "github.com/sentinez/controlplane/apps/delivery/v1/service"
	greeterfac "github.com/sentinez/controlplane/apps/greeter/v1/factory"
	iamfac "github.com/sentinez/controlplane/apps/iam/v1/factory"
	iamsvc "github.com/sentinez/controlplane/apps/iam/v1/service"
	platformfac "github.com/sentinez/controlplane/apps/platform/v1/factory"
	platformhdl "github.com/sentinez/controlplane/apps/platform/v1/handler"
	platformsvc "github.com/sentinez/controlplane/apps/platform/v1/service"
	securityfac "github.com/sentinez/controlplane/apps/security/v1/factory"
	securityhdl "github.com/sentinez/controlplane/apps/security/v1/handler"
	securitysvc "github.com/sentinez/controlplane/apps/security/v1/service"
	analyticpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/analytic/v1"
	commspb "github.com/sentinez/sentinez/api/proto/sentinez/apps/comms/v1"
	deliverypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/delivery/v1"
	greeterpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/greeter/v1"
	iampb "github.com/sentinez/sentinez/api/proto/sentinez/apps/iam/v1"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	securitypb "github.com/sentinez/sentinez/api/proto/sentinez/apps/security/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	"github.com/sentinez/sentinez/pkg/interceptor"
)

// Handlers the handlers of the control plane services, built once per
// process: the apiserver serves them, the cron jobs call them. The
// comms one keeps the streams of its notifications in memory: Run feeds
// them those the other processes store.
type Handlers struct {
	Analytic analyticpb.AnalyticServiceServer
	Comms    commspb.CommsServiceServer
	Greeter  greeterpb.GreeterServiceServer
	IAM      iampb.IdentityAccessManagementServiceServer
	Security securitypb.SecurityServiceServer
	Delivery deliverypb.DeliveryServiceServer
	Platform platformpb.PlatformServiceServer

	// Roles tells the authorization interceptor in front of the handlers
	// what the caller may do; without it only the methods that need no
	// role are open.
	Roles interceptor.RoleChecker

	// run is the background work of the handlers, nil for none.
	run func(ctx context.Context) error
}

// Run does the background work of the handlers until ctx is done.
func (h *Handlers) Run(ctx context.Context) error {
	if h.run == nil {
		<-ctx.Done()
		return nil
	}

	return h.run(ctx)
}

// NewHandlers builds the handlers of conf, once the proxy.yaml of its
// Consul is imported into the platform, security and delivery services.
func NewHandlers(ctx context.Context,
	conf *settingpb.Config) (*Handlers, error) {
	platform, iam, err := backOffice(ctx, conf)
	if err != nil {
		return nil, err
	}

	if err = iam.EnsureSuperAdmin(ctx); err != nil {
		return nil, fmt.Errorf("super admin: %w", err)
	}

	imported, err := importedServices(ctx, conf, platform)
	if err != nil {
		return nil, err
	}

	roles, err := platformfac.NewAuthorizer(ctx, conf)
	if err != nil {
		return nil, err
	}

	h := &Handlers{
		Greeter:  greeterfac.NewDefaultHandler(conf),
		IAM:      iamfac.NewHandler(iam, conf),
		Security: securityhdl.New(imported.security),
		Delivery: deliveryhdl.New(imported.delivery),
		Platform: platformhdl.New(imported.platform),
		Roles:    roles,
	}

	if err = h.addDefaults(ctx, conf); err != nil {
		return nil, err
	}

	return h, nil
}

// addDefaults adds the handlers that need nothing of the proxy.yaml.
func (h *Handlers) addDefaults(ctx context.Context,
	conf *settingpb.Config) error {
	var err error

	h.Analytic, err = analyticfac.NewDefaultHandler(ctx, conf)
	if err != nil {
		return err
	}

	comms, err := commsfac.NewDefaultHandler(ctx, conf)
	if err != nil {
		return err
	}

	h.Comms, h.run = comms, comms.Run

	return nil
}

// backOffice returns the platform service, its database holding the tenant
// that runs the platform, and the iam service, whose super admins are the
// members of that tenant.
func backOffice(ctx context.Context, conf *settingpb.Config,
) (*platformsvc.Service, *iamsvc.IAMService, error) {
	platform, err := platformfac.NewDefaultService(ctx, conf)
	if err != nil {
		return nil, nil, err
	}

	if err = platform.EnsureSentinezTenant(ctx); err != nil {
		return nil, nil, fmt.Errorf("sentinez tenant: %w", err)
	}

	iam, err := iamfac.NewDefaultService(ctx, conf)

	return platform, iam, err
}

// ResetSuperAdmin gives the super admin of SZ_ADMIN_USERNAME its role and the
// password of SZ_ADMIN_PASSWORD back, on the database of conf.
func ResetSuperAdmin(ctx context.Context, conf *settingpb.Config) error {
	_, iam, err := backOffice(ctx, conf)
	if err != nil {
		return err
	}

	return iam.ResetSuperAdmin(ctx)
}

// services the services the proxy.yaml is imported into.
type services struct {
	security *securitysvc.SecurityService
	delivery *deliverysvc.DeliveryService
	platform *platformsvc.Service
}

// importedServices platform and the security and delivery services of conf,
// the proxy.yaml of its Consul imported into them.
func importedServices(ctx context.Context, conf *settingpb.Config,
	platform *platformsvc.Service) (*services, error) {
	security, err := securityfac.NewDefaultService(ctx, conf)
	if err != nil {
		return nil, err
	}

	delivery, err := deliveryfac.NewDefaultService(ctx, conf)
	if err != nil {
		return nil, err
	}

	svc := &services{security: security, delivery: delivery, platform: platform}
	// Consul down or a bad proxy.yaml must not stop the services.
	if err := importProxy(ctx, conf, importers{
		platform: platform, security: security, delivery: delivery,
	}); err != nil {
		szlog.Warnf("proxy import: %v", err)
	}

	return svc, nil
}
