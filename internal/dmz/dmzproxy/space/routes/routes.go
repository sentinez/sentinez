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

// Package routes picks the upstream of the requests of a namespace by its
// locations.
package routes

import (
	"bytes"
	"cmp"
	"slices"
	"sync/atomic"

	"github.com/sentinez/common/szerror"
	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/core/szhttp/variable"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/upstream"
)

var _buffer = szsync.NewPool[bytes.Buffer]()

// Table the routes of a namespace, longest location first.
type Table []*route

// route is a location with its upstream balancing state.
type route struct {
	loc  *edgepb.Location
	next atomic.Uint64
	// headers the ones the same on every request: X-Forwarded-Prefix, its
	// location, then those of its config without variables.
	headers []econtext.SharedHeader
	// variables the headers of its config to evaluate on each request.
	variables map[string]string
}

// upstream returns the next upstream of the route following its balance
// strategy; round robin is the default (and only) one.
func (r *route) upstream() (upstream.Key, error) {
	upstreams := r.loc.GetProxyPass()
	if len(upstreams) == 0 {
		return upstream.Key{},
			szerror.F("no upstream: %s", r.loc.GetLocation())
	}
	if len(upstreams) == 1 {
		return upstream.KeyOf(upstreams[0]), nil
	}

	i := (r.next.Add(1) - 1) % uint64(len(upstreams))
	return upstream.KeyOf(upstreams[i]), nil
}

// Build the routes of the locations of server, normalized
// (normalize.NormalizeEdgeSetting fills its namespace); a location without
// upstream is left out.
func Build(server *edgepb.Resource) Table {
	ns := server.GetNamespace()

	var table Table
	for _, loc := range server.GetLocations() {
		if len(loc.GetProxyPass()) == 0 {
			szlog.Warnf("no proxyPass in ns=%q location=%q, ignoring",
				ns, loc.GetLocation())
			continue
		}

		szlog.Debugf(
			"edge: ns=%s %s -> %s (rewrite: %s)",
			ns, loc.GetLocation(), loc.GetProxyPass(), loc.GetProxyRewrite(),
		)

		table = append(table, newRoute(routable(ns, loc)))
	}

	// longest-prefix match (like nginx)
	slices.SortStableFunc(table, func(a, b *route) int {
		return cmp.Compare(len(b.loc.GetLocation()), len(a.loc.GetLocation()))
	})

	return table
}

// routable what a route of namespace ns needs of loc: its valid headers, and
// its rewrite, the location itself by default.
func routable(ns string, loc *edgepb.Location) *edgepb.Location {
	headers := make(map[string]string)
	for k, v := range loc.GetProxySetHeaders() {
		if !variable.IsValidHeaderKey(k) {
			szlog.Warnf(
				"invalid proxy header %q in ns=%q location=%q, ignoring",
				k, ns, loc.GetLocation(),
			)
			continue
		}

		headers[k] = v
	}

	return &edgepb.Location{
		Location:        loc.GetLocation(),
		ProxyPass:       loc.GetProxyPass(),
		ProxyRewrite:    cmp.Or(loc.GetProxyRewrite(), loc.GetLocation()),
		BalanceStrategy: loc.GetBalanceStrategy(),
		ProxySetHeaders: headers,
	}
}

// Match picks the route of the request and rewrites it for the upstream:
// the location a SecRule ROUTE_TO action chose (ContextExtra.route_location)
// when the namespace has it, else the longest location prefixing the path.
func (t Table) Match(ctx szhttp.Context) (upstream.Key, error) {
	x := econtext.Extra(ctx)
	path := ctx.Path()

	route := t.pick(x.GetRouteLocation(), path)
	if route == nil {
		return upstream.Key{}, szerror.F("not found: %q", path)
	}

	// checked first: boxing the arguments allocates, logged or not
	if szlog.Enabled(szlog.LevelDebug) {
		szlog.Debugf(
			"edge: routing match: ns=%s prefix=%s -> %s (prefix: %s)",
			x.GetNamespace(), route.loc.GetProxyRewrite(),
			route.loc.GetProxyPass(), route.loc.GetLocation(),
		)
	}

	return forward(ctx, route)
}

// pick returns the route named location, else the longest one prefixing
// path (t is sorted longest first), or nil.
func (t Table) pick(location string, path []byte) *route {
	if location != "" {
		for _, route := range t {
			if route.loc.GetLocation() == location {
				return route
			}
		}
	}

	for _, route := range t {
		if matchLocation(path, bytesconv.S2b(route.loc.GetLocation())) {
			return route
		}
	}

	return nil
}

// forward rewrites the request path and headers for route and returns its
// upstream.
func forward(ctx szhttp.Context, r *route) (upstream.Key, error) {
	target, err := r.upstream()
	if err != nil {
		return upstream.Key{}, err
	}

	route := r.loc
	locationBytes := bytesconv.S2b(route.GetLocation())
	rewriteBytes := bytesconv.S2b(route.GetProxyRewrite())

	// path = /api/v1/users, location = /api, rewrite = /v1
	// remainingPath = /v1 + /v1/users = /v1/v1/users
	remainingPath := _buffer.Get()
	defer func() {
		remainingPath.Reset()
		_buffer.Put(remainingPath)
	}()

	joinRewrite(remainingPath, rewriteBytes, trimLocation(ctx, locationBytes))

	// Set default proxy routing headers
	for _, h := range r.headers {
		h.SetUpstream(ctx)
	}

	if err := setVariables(ctx, r.variables); err != nil {
		return upstream.Key{}, err
	}

	// last: $request_uri is the URI of the request
	ctx.SetPath(remainingPath.Bytes())

	return target, nil
}

// trimLocation returns the escaped path of the request (EscapedPath)
// without location, which prefixes its decoded path (Path), if it does:
// what follows location is sent upstream as the client encoded it, so an
// escape such as %2F is not decoded into a / the upstream would route on.
func trimLocation(ctx szhttp.Context, location []byte) []byte {
	path, escaped := ctx.Path(), ctx.EscapedPath()
	if !bytes.HasPrefix(path, location) {
		return escaped
	}

	if bytes.Equal(path, escaped) {
		return escaped[len(location):]
	}

	return escaped[escapedLen(escaped, len(location)):]
}

// escapedLen returns the length of the prefix of escaped that gives the
// first n bytes of its Path, each %XX decoding to one, repeated slashes
// too.
func escapedLen(escaped []byte, n int) int {
	i, slash := 0, false
	for n > 0 && i < len(escaped) {
		repeated := slash

		slash = escaped[i] == '/' || isEscapedSlash(escaped[i:])
		if !slash || !repeated {
			n--
		}

		if escaped[i] == '%' {
			i += 2
		}

		i++
	}

	return min(i, len(escaped))
}

// isEscapedSlash reports whether b starts with %2F.
func isEscapedSlash(b []byte) bool {
	return len(b) >= 3 && b[0] == '%' && b[1] == '2' &&
		(b[2] == 'F' || b[2] == 'f')
}

// setVariables sets headers, the values of which are variables, on the
// request sent upstream.
func setVariables(ctx szhttp.Context, headers map[string]string) error {
	for hk, hv := range headers {
		val, err := variable.ParseProxyVal(ctx, hv)
		if err != nil {
			return err
		}

		econtext.SetUpstreamHeader(ctx, hk, val)
	}

	return nil
}

func newRoute(loc *edgepb.Location) *route {
	r := &route{
		loc: loc,
		headers: []econtext.SharedHeader{econtext.NewSharedHeader(
			httpconst.HeaderXForwardedPrefix, loc.GetLocation())},
		variables: make(map[string]string),
	}

	for k, v := range loc.GetProxySetHeaders() {
		if variable.HasVariable(v) {
			r.variables[k] = v
			continue
		}

		r.headers = append(r.headers, econtext.NewSharedHeader(k, v))
	}

	return r
}

func matchLocation(path, location []byte) bool {
	if !bytes.HasPrefix(path, location) {
		return false
	}

	return len(path) == len(location) ||
		bytes.HasSuffix(location, []byte("/")) ||
		path[len(location)] == '/'
}

// joinRewrite writes rewrite+rest without doubling the slash between them,
// e.g. rewrite "/" and rest "/x" give "/x" rather than "//x".
func joinRewrite(dst *bytes.Buffer, rewrite, rest []byte) {
	if bytes.HasSuffix(rewrite, []byte("/")) &&
		bytes.HasPrefix(rest, []byte("/")) {
		rest = rest[1:]
	}

	dst.Write(rewrite)
	dst.Write(rest)
}
