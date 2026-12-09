// Copyright 2025 Duc-Hung Ho.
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

package secure

import (
	"net/http"

	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/sznormalize"
	"github.com/sentinez/sentinez/internal/envhandlers"
	"github.com/sentinez/sentinez/internal/memory/settings"
)

// DomainBasedId is the chain stage name of DomainBased.
const DomainBasedId = "domain"

var (
	_ chains.Plugin                        = (*DomainBased)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*DomainBased)(nil)
)

// DomainBased resolves the namespace of the request from its host: the
// first label of the internal domain <namespace>.<SZ_EDGE_DOMAIN>, else
// the namespace whose setting has it as custom domain
// (ingress.resource.domain).
type DomainBased struct {
	settings *settings.Setting
	// namespace of a host (memory.Memory.Namespace)
	namespace func(host string) (string, bool)
}

func (*DomainBased) ID() string { return DomainBasedId }

func (d *DomainBased) Provision(env *envhandlers.Env) error {
	d.settings = env.Store().Setting()
	d.namespace = env.Store().Namespace

	return nil
}

func (d *DomainBased) Handle(
	ctx szhttp.Context, next chains.Handler) error {

	xctx := ctx.X()
	if xctx == nil {
		return szhttp.BadRequest(ctx)
	}

	ns, status := d.namespaceOf(ctx)
	switch status {
	case http.StatusMisdirectedRequest:
		return szhttp.MisdirectedRequest(ctx)
	case http.StatusForbidden:
		return szhttp.Forbidden(ctx)
	}

	// the setting may have changed since the handshake
	st, err := d.settings.Load(ns)
	if err != nil {
		return szhttp.Forbidden(ctx)
	}

	// switched to passthrough since the handshake
	if st.GetIngress().GetResource().GetTlsMode() ==
		edgepb.TlsMode_TLS_MODE_PASSTHROUGH {
		return szhttp.MisdirectedRequest(ctx)
	}

	xctx.Namespace = ns
	// the ids the next stages fill into their logs
	ctx.SetTenantId(st.GetMetadata().GetTenantId())
	ctx.SetResourceId(st.GetIngress().GetResource().GetId())
	// how much of the body ctx:body() and the BODY source of the rules
	// read: the one of the WAF
	ctx.SetBodyLimit(st.GetSecurity().GetRuleset().GetCrs().
		GetRequest().GetBodyLimitBytes())

	return next.Handle(ctx)
}

// namespaceOf the namespace of the request, else the status refusing it.
// The TLS handshake validated the server name and resolved its namespace
// (configForClient of pkg/apps/dmz/edge), which the transport put in X:
// the request must be for that name (421 otherwise). A request without
// one (no TLS) resolves its host here, 403 when the edge serves none.
func (d *DomainBased) namespaceOf(ctx szhttp.Context) (string, int) {
	host := sznormalize.ResourceDomain(
		bytesconv.B2s(szhttp.StripPort(ctx.Host())),
	)

	if misdirected(ctx, host) {
		return "", http.StatusMisdirectedRequest
	}

	if ns := ctx.X().GetNamespace(); ns != "" {
		return ns, 0
	}

	ns, ok := d.namespace(host)
	if !ok {
		return "", http.StatusForbidden
	}

	return ns, 0
}

// misdirected reports whether the request came on a TLS conn made for
// another domain than its host. A browser reuses the conn of a domain
// for any other its certificate covers (HTTP/2 and HTTP/3 connection
// coalescing): a wildcard certificate of one domain would then serve the
// domains without one, or with another. 421 makes it open a conn for
// host.
func misdirected(ctx szhttp.Context, host string) bool {
	sni := ctx.ServerName()

	return sni != "" && sznormalize.ResourceDomain(sni) != host
}
