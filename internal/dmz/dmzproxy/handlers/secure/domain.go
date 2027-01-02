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
	"net/http"

	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"

	"github.com/sentinez/common/szdef/normalize"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/envhandlers"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/tenant"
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
// (ingress.resource.domain). The stages after it read what the namespace
// runs from the Space it sets on the request (space.Of). The first stage a
// request may be refused at, it sets its path to the canonical one too, and
// bounds the requests of a tenant served at once (SZ_TENANT_MAX_REQUESTS), so
// that one takes the place of no other.
type DomainBased struct {
	// space of a namespace (space.Registry.Space)
	space func(ns string) (*space.Space, bool)
	// namespace of a host (space.Registry.Namespace)
	namespace func(host string) (string, bool)
}

func (*DomainBased) ID() string { return DomainBasedId }

func (d *DomainBased) Provision(env *envhandlers.Env) error {
	d.space = env.Spaces().Space
	d.namespace = env.Spaces().Namespace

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

	// it may have changed since the handshake
	s, ok := d.space(d.namespaceOf(xctx, host))
	if !ok {
		return szhttp.Forbidden(ctx)
	}

	// switched to passthrough since the handshake
	if !s.Terminates() {
		return szhttp.MisdirectedRequest(ctx)
	}

	enter(ctx, xctx, s)

	// given back however the response ends, a panic cutting it included
	if !s.Tenant.Enter() {
		return overloaded(ctx)
	}
	defer leave(ctx, s.Tenant)

	return next.Handle(ctx)
}

// leave gives the place of the request of ctx in t back, once its response
// ended.
func leave(ctx szhttp.Context, t *tenant.Tenant) {
	r, ok := ctx.(szhttp.StreamedResponse)
	if ok && r.OnResponseEnd(func(int64) { t.Leave() }) {
		return
	}

	t.Leave()
}

// _retryAfter the seconds a client waits before it asks again a tenant that
// serves as many requests as it may: a place is free as soon as one ends.
var _retryAfter = []byte("1")

// overloaded answers 503: the tenant of the request serves as many of them
// as it may on this edge.
func overloaded(ctx szhttp.Context) error {
	ctx.SetResponseHeader(szbytestr.HeaderRetryAfter, _retryAfter)

	return szhttp.ErrorPage(ctx, http.StatusServiceUnavailable)
}

// enter makes the request ctx, whose edge data is xctx, one of s until it
// ends, even if its namespace is reloaded meanwhile.
func enter(ctx szhttp.Context, xctx *edgepb.ContextExtra, s *space.Space) {
	ctx.SetScope(s)

	xctx.Namespace = s.Resource().GetNamespace()
	// the ids the next stages fill into their logs
	ctx.SetTenantId(s.Setting.GetMetadata().GetTenantId())
	ctx.SetResourceId(s.Resource().GetId())
	// how much of the body ctx:body() and the BODY source of the rules
	// read: the one of the WAF
	ctx.SetBodyLimit(s.Setting.GetSecurity().GetRuleset().GetCrs().
		GetRequest().GetBodyLimitBytes())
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
// (configForClient of dmzproxy): the transport put it in xctx.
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
