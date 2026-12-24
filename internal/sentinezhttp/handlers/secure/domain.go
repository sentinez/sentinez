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
	"bytes"

	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/pkg/szdef/normalize"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/envhandlers"
	"github.com/sentinez/sentinez/internal/sentinezhttp/memory/settings"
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
// (ingress.resource.domain). The first stage a request may be refused at,
// it sets its path to the canonical one too, for the stages after it.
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

	xctx := econtext.Extra(ctx)
	if xctx == nil || !canonicalizePath(ctx) {
		return szhttp.BadRequest(ctx)
	}

	host := normalize.ResourceDomain(
		bytesconv.B2s(szhttp.StripPort(ctx.Host())),
	)
	if misdirected(ctx, host) {
		return szhttp.MisdirectedRequest(ctx)
	}

	// the setting may have changed since the handshake
	st, err := d.settings.Load(d.namespaceOf(xctx, host))
	if err != nil {
		return szhttp.Forbidden(ctx)
	}

	// switched to passthrough since the handshake
	if st.GetIngress().GetResource().GetTlsMode() ==
		edgepb.TlsMode_TLS_MODE_PASSTHROUGH {
		return szhttp.MisdirectedRequest(ctx)
	}

	xctx.Namespace = st.GetIngress().GetResource().GetNamespace()
	// the ids the next stages fill into their logs
	ctx.SetTenantId(st.GetMetadata().GetTenantId())
	ctx.SetResourceId(st.GetIngress().GetResource().GetId())
	// how much of the body ctx:body() and the BODY source of the rules
	// read: the one of the WAF
	ctx.SetBodyLimit(st.GetSecurity().GetRuleset().GetCrs().
		GetRequest().GetBodyLimitBytes())

	return next.Handle(ctx)
}

// canonicalizePath sets the path of the request to its canonical form
// (szhttp.CanonicalPath): the rules and the routes then match the path the
// upstream gets. It reports false when the path has none.
func canonicalizePath(ctx szhttp.Context) bool {
	path := ctx.EscapedPath()

	canonical, ok := szhttp.CanonicalPath(path)
	if ok && !bytes.Equal(canonical, path) {
		ctx.SetPath(canonical)
	}

	return ok
}

// namespaceOf the namespace of the request of host, "" when the edge
// serves none. The TLS handshake validated the server name, which the
// request is for (misdirected), and resolved its namespace
// (configForClient of pkg/apps/dmz/edge): the transport put it in xctx.
// A request without one (no TLS) resolves its host here.
func (d *DomainBased) namespaceOf(xctx *edgepb.ContextExtra,
	host string) string {
	if ns := xctx.GetNamespace(); ns != "" {
		return ns
	}

	ns, _ := d.namespace(host)

	return ns
}

// misdirected reports whether the request came on a TLS conn made for
// another domain than its host. A browser reuses the conn of a domain
// for any other its certificate covers (HTTP/2 and HTTP/3 connection
// coalescing): a wildcard certificate of one domain would then serve the
// domains without one, or with another. 421 makes it open a conn for
// host.
func misdirected(ctx szhttp.Context, host string) bool {
	sni := ctx.ServerName()

	return sni != "" && normalize.ResourceDomain(sni) != host
}
