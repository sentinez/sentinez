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

package controlplane

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/sentinez/pkg/szdef/normalize"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/sznet/consul"
	platformpb "github.com/sentinez/sentinez/api/proto/sentinez/apps/platform/v1"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	settingpb "github.com/sentinez/sentinez/api/proto/sentinez/types/setting/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/defaults"
	edgeyaml "github.com/sentinez/sentinez/pkg/apps/dmz/edge/yaml"
)

var errNoResource = errors.New("proxy.yaml has no ingress.resource")

// _proxyImportTimeout bounds the import, which runs before the services
// start.
const _proxyImportTimeout = 10 * time.Second

// platformImporter stores the tenant and resource of a proxy.yaml.
type platformImporter interface {
	ImportResource(ctx context.Context, tenant *platformpb.Tenant,
		srv *edgepb.Resource) error
}

// securityImporter stores the security block of a proxy.yaml.
type securityImporter interface {
	ImportSecurity(ctx context.Context, owner *typepb.Owner, name string,
		sec *edgepb.Security) error
}

// deliveryImporter stores the traffic, CDN and waiting room rules of a
// proxy.yaml.
type deliveryImporter interface {
	ImportDelivery(ctx context.Context, owner *typepb.Owner,
		delivery *edgepb.Delivery) error
}

// importers the services a proxy.yaml is stored into.
type importers struct {
	platform platformImporter
	security securityImporter
	delivery deliveryImporter
}

// importProxy reads proxy.yaml from the Consul key of the proxy_config
// flag and stores it into the platform, security and delivery services.
// Without SZ_CONSUL_URI or the key there is nothing to import.
func importProxy(ctx context.Context, conf *settingpb.Config,
	imp importers) error {

	uri := conf.Get(settingpb.Sz_SZ_CONSUL_URI)
	if uri == "" {
		szlog.Warnf("proxy import: no SZ_CONSUL_URI, skipped")
		return nil
	}

	client, err := consul.New(uri)
	if err != nil {
		return fmt.Errorf("consul: %w", err)
	}

	// startup waits for the import: never longer than _proxyImportTimeout
	ctx, cancel := context.WithTimeout(ctx, _proxyImportTimeout)
	defer cancel()

	key := conf.GetFlag().GetProxyConfig()
	data, err := client.GetRaw(ctx, key)
	if errors.Is(err, consul.ErrKeyNotFound) {
		szlog.Warnf("proxy import: no consul key %q, skipped", key)
		return nil
	}
	if err != nil {
		return err
	}

	return storeProxy(ctx, data, imp)
}

// storeProxy stores the proxy.yaml data into the platform, security and
// delivery services: the traffic, CDN and waiting room rules go to the
// delivery service.
func storeProxy(ctx context.Context, data []byte, imp importers) error {

	setting, err := edgeyaml.Parse(data)
	if err != nil {
		return err
	}
	normalize.NormalizeEdgeSetting(setting)
	srv := setting.GetIngress().GetResource()
	if srv == nil {
		return errNoResource
	}

	// the ids the edge gives the requests of a setting without them; a
	// resource without a namespace has no derived id
	srv.Id = cmp.Or(srv.GetId(), defaults.ResourceId)
	meta := setting.GetMetadata()
	tenantId := cmp.Or(meta.GetTenantId(), defaults.TenantId)

	err = imp.platform.ImportResource(ctx, &platformpb.Tenant{
		Id:   tenantId,
		Name: cmp.Or(meta.GetTenantName(), tenantId),
		Plan: meta.GetPlan(),
	}, srv)
	if err != nil {
		return fmt.Errorf("import resource: %w", err)
	}

	owner := &typepb.Owner{TenantId: tenantId, ResourceId: srv.GetId()}
	if err = importRules(ctx, imp, owner, srv.GetName(), setting); err != nil {
		return err
	}

	szlog.Infof("proxy import: resource %q stored as %s",
		srv.GetName(), srv.GetId())
	return nil
}

// importRules stores the security, the traffic and the CDN rules of
// setting under owner.
func importRules(ctx context.Context, imp importers, owner *typepb.Owner,
	name string, setting *edgepb.Setting) error {
	err := imp.security.ImportSecurity(ctx, owner, name,
		setting.GetSecurity())
	if err != nil {
		return err
	}

	err = imp.delivery.ImportDelivery(ctx, owner, setting.GetDelivery())
	if err != nil {
		return fmt.Errorf("import delivery: %w", err)
	}

	return nil
}
