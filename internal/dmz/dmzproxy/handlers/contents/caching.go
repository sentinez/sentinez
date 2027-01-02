// Copyright 2026 Sentinéz Labs.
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

package contents

import (
	"bytes"
	"encoding/binary"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/sentinez/core/szhttp/chains"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/common/szsync"
	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	deliveryrulepb "github.com/sentinez/sentinez/api/proto/sentinez/types/delivery/v1"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/envhandlers"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/cdnrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/space/trafficrules"
	"github.com/sentinez/sentinez/pkg/pools/cdnrule"
)

// CachingId is the chain stage name of Caching.
const CachingId = "caching"

var (
	_ chains.Plugin                        = (*Caching)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*Caching)(nil)
)

type Caching struct {
	cached cdncache.Store
	buf    *szsync.Pool[bytes.Buffer]
	log    szlog.LogCloser
}

func (*Caching) ID() string { return CachingId }

func (c *Caching) Provision(env *envhandlers.Env) error {
	c.cached = env.Spaces().CDNCache()
	c.buf = szsync.NewPool[bytes.Buffer]()
	c.log = env.Logger(typepb.LogType_LOG_TYPE_CDNRULE)
	return nil
}

// _get is the one method cached: a HEAD, which has no body to keep, and
// the unsafe methods reach the upstream.
var _get = []byte(http.MethodGet)

// Handle serves and stores the responses to the GET requests any active
// CDN rule of the namespace matches, tried in priority order. System
// paths are answered by the edge itself and never cached.
func (c *Caching) Handle(ctx szhttp.Context, next chains.Handler) error {
	if !bytes.Equal(ctx.Method(), _get) ||
		bytes.HasPrefix(ctx.Path(), szbytestr.PathSystemPrefix) {
		return next.Handle(ctx)
	}

	s := space.Of(ctx)

	rule := matchFirst(ctx, s.CDNRules)
	if rule == nil {
		return next.Handle(ctx)
	}

	// taken before next: the router rewrites the host and the path
	req := econtext.RuleRequestOf(ctx)

	// deferred: a response cut short panics through the chain (see
	// logging), and is logged as one the cache let through
	status, err := deliveryrulepb.CacheStatus_CACHE_STATUS_BYPASS, error(nil)
	defer func() {
		if err == nil {
			c.logMatched(ctx, req, rule, status)
		}
	}()

	status, err = c.caching(ctx, next, s)

	return err
}

// matchFirst returns the first rule of chain that matches ctx, nil when
// none does.
func matchFirst(
	ctx szhttp.Context, chain []cdnrules.Entry,
) *deliveryrulepb.CDNRule {
	for _, e := range chain {
		if e.Eval(ctx, nil) {
			return e.Rule
		}
	}

	return nil
}

// logMatched emits a CDN rule event for req, the request of ctx as the
// client sent it, which rule matched and the cache answered as status.
func (c *Caching) logMatched(
	ctx szhttp.Context,
	req econtext.RuleRequest,
	rule *deliveryrulepb.CDNRule,
	status deliveryrulepb.CacheStatus,
) {
	event := cdnrule.Acquire()

	event.MatchedCdnruleId = rule.GetId()
	event.Message = rule.GetName()
	event.CacheStatus = status
	event.ResponseStatus = int32(ctx.StatusCode())

	event.MatchedTime = req.MatchedTime
	event.RequestId, event.RequestIp = req.Id, req.Ip
	event.RequestDomain, event.RequestScheme = req.Domain, req.Scheme
	event.RequestPath, event.RequestQuery = req.Path, req.Query
	event.ResourceId, event.TenantId = req.ResourceId, req.TenantId

	// Info releases the event back to the pool.
	c.log.Info("cdnrule: matched", event, event)
}

// _overrideHeaders are the request headers an origin may take the method
// from: the request is then not the GET it says, so it always reaches the
// upstream, as the other methods.
var _overrideHeaders = [][]byte{
	[]byte("X-Http-Method-Override"),
	[]byte("X-Method-Override"),
	[]byte("X-Http-Method"),
}

// keyable reports whether the cache key tells the request of ctx whole:
// it has no body, which an origin may answer a GET by, nor another method
// than GET (_overrideHeaders).
func keyable(ctx szhttp.Context) bool {
	// HasHeader walks every header on hertz, HeaderValues looks one up
	return !ctx.HasBody() &&
		!slices.ContainsFunc(_overrideHeaders, func(name []byte) bool {
			return len(ctx.HeaderValues(name)) > 0
		})
}

// caching serves the response cached for the request, which s serves, else
// the one of next, stored if it may be, and returns how the cache answered.
func (c *Caching) caching(
	ctx szhttp.Context, next chains.Handler, s *space.Space,
) (deliveryrulepb.CacheStatus, error) {
	if !keyable(ctx) {
		return deliveryrulepb.CacheStatus_CACHE_STATUS_BYPASS,
			next.Handle(ctx)
	}

	key := c.makeKey(ctx, s)
	defer func() {
		key.Reset()
		c.buf.Put(key)
	}()

	resp, ok := c.cached.Get(ctx.Context(), key.Bytes())
	if !ok {
		return c.miss(ctx, next, s.Tenant.Key(), key.Bytes())
	}

	serve(ctx, resp)

	return deliveryrulepb.CacheStatus_CACHE_STATUS_HIT, nil
}

// miss answers ctx by next, and stores the response under key as one of
// tenant, if it may be. key is a pooled buffer: it is only copied when
// stored. The response to a request a script changed or answered since key
// was made is not: key no longer tells it.
func (c *Caching) miss(
	ctx szhttp.Context, next chains.Handler, tenant string, key []byte,
) (deliveryrulepb.CacheStatus, error) {
	var hooked *hookHeaders
	if ctx.Varied() {
		// by the hooks of this stage: what they changed of the request
		// is in the key, what they set on the response is not stored
		hooked = takeHookHeaders(ctx)
		ctx.SetVaried(false)
	}

	// the body of the response to store
	ctx.CaptureResponse()
	if err := next.Handle(ctx); err != nil {
		return deliveryrulepb.CacheStatus_CACHE_STATUS_UNSPECIFIED, err
	}

	if !ctx.Varied() && c.setCache(ctx, tenant, key, hooked) {
		return deliveryrulepb.CacheStatus_CACHE_STATUS_MISS, nil
	}

	return deliveryrulepb.CacheStatus_CACHE_STATUS_BYPASS, nil
}

// serve answers ctx with resp, the response cached.
func serve(ctx szhttp.Context, resp *cdncache.Entry) {
	for k, vs := range resp.Headers {
		for _, v := range vs {
			ctx.AddResponseHeader(bytesconv.S2b(k), v)
		}
	}

	ctx.SetResponseHeader(szbytestr.HeaderXCache, szbytestr.HitCache)
	ctx.SetResponseHeader(szbytestr.HeaderServer, szbytestr.DefaultServerName)
	// Status must be written before the body, or it is silently dropped.
	ctx.SetStatusCode(resp.StatusCode)
	// SetBody copies the body: the cached one is shared, never written.
	ctx.SetBody(resp.Body)
}

// _keySep ends each part of a cache key: no part holds a NUL (a request
// line or a header value cannot), so two requests whose parts differ
// cannot share a key, e.g. "/a?b=1" and "/ab=1".
const _keySep = 0

// _keyHeaders are the request headers in the cache key, the only ones a
// stored response may vary on. Accept-Encoding: the body is stored as
// encoded by the upstream (gzip, br, ...).
var _keyHeaders = [][]byte{szbytestr.HeaderAcceptEncoding}

// _forwardHeaders are the request headers an origin may take its public
// URL from, and repeat in the response. The client may send them as well as
// a proxy in front of the edge, and the upstream gets them as they came:
// they are in the key when present, whoever sent them, so that a response
// made for one value is only served to the requests with the same. In the
// key rather than never cached: a load balancer adds the same ones to every
// request.
var _forwardHeaders = [][]byte{
	[]byte("X-Forwarded-Host"),
	[]byte("X-Forwarded-Proto"),
	[]byte("X-Forwarded-Port"),
	[]byte("X-Forwarded-Scheme"),
	[]byte("X-Forwarded-Ssl"),
	[]byte("Forwarded"),
	[]byte("X-Host"),
	[]byte("X-Original-Url"),
	[]byte("X-Rewrite-Url"),
}

// What the sized parts at the end of the cache key are of. None is a header
// name, nor a value: the values of a header end at the next one.
var (
	_keyForward = []byte("\x00f")
	_keyScript  = []byte("\x00s")
	_keyTraffic = []byte("\x00t")
)

// makeKey the cache key of the request, which s serves: the scope of s, then
// the method, scheme, host, path, query and _keyHeaders of the request, each
// ended by _keySep. The path is the escaped one, as the upstream gets it:
// /a%2Fb and /a/b are two resources. The _forwardHeaders of the request and
// what the edge changes of it follow, if any (writeForwarded, writeChanges).
func (c *Caching) makeKey(ctx szhttp.Context, s *space.Space,
) *bytes.Buffer {
	key := c.buf.Get()
	_, _ = key.Write(s.CacheScope)
	writePart(key, ctx.Method())
	writePart(key, bytesconv.S2b(ctx.Scheme()))
	writePart(key, ctx.Host())
	writePart(key, ctx.EscapedPath())
	writePart(key, ctx.QueryStr())

	for _, h := range _keyHeaders {
		writeLines(key, ctx.HeaderValues(h))
	}

	writeForwarded(key, ctx)
	writeChanges(key, ctx, s.TrafficRules)

	return key
}

// writeForwarded writes to key the _forwardHeaders of ctx, each line of them:
// an origin may read the first, the last or all. Nothing when it has none.
func writeForwarded(key *bytes.Buffer, ctx szhttp.Context) {
	for _, name := range _forwardHeaders {
		values := ctx.HeaderValues(name)
		if len(values) == 0 {
			continue
		}

		writeSized(key, _keyForward)
		writeSized(key, name)

		for _, v := range values {
			writeSized(key, v)
		}
	}
}

// writeChanges writes to key what the edge makes of the request, which the
// upstream may answer by: the headers the scripts set before this stage,
// then the actions of the rules of traffic ctx matches, up to a redirect,
// as the trafficrule stage applies them. Nothing when there is none.
func writeChanges(
	key *bytes.Buffer, ctx szhttp.Context, traffic []trafficrules.Entry,
) {
	set := econtext.Extra(ctx).GetSetHeaders()
	if len(set) > 0 {
		writeSized(key, _keyScript)
	}

	for _, name := range slices.Sorted(maps.Keys(set)) {
		writeSized(key, bytesconv.S2b(name))
		writeSized(key, bytesconv.S2b(set[name]))
	}

	for _, e := range traffic {
		if !e.Eval(ctx, nil) {
			continue
		}

		writeSized(key, _keyTraffic)
		writeSized(key, e.Key)

		if e.Redirects() {
			return
		}
	}
}

// writePart writes part to key, then _keySep.
func writePart(key *bytes.Buffer, part []byte) {
	_, _ = key.Write(part)
	_ = key.WriteByte(_keySep)
}

// writeLines writes the lines of a header to key as the one they mean,
// joined by commas (RFC 9110 5.3), then _keySep.
func writeLines(key *bytes.Buffer, lines [][]byte) {
	for i, line := range lines {
		if i > 0 {
			_ = key.WriteByte(',')
		}

		_, _ = key.Write(line)
	}

	_ = key.WriteByte(_keySep)
}

// writeSized writes the length of part to key, then part, which may hold
// any byte.
func writeSized(key *bytes.Buffer, part []byte) {
	_, _ = key.Write(binary.AppendUvarint(
		key.AvailableBuffer(), uint64(len(part))))
	_, _ = key.Write(part)
}

// setCache stores the response to ctx under key, as one of tenant, when it
// may be shared, and reports whether it did. The headers hooked, nil for
// none, are not stored: the hooks set them on each request, hits included.
func (c *Caching) setCache(ctx szhttp.Context, tenant string, key []byte,
	hooked *hookHeaders) bool {
	// checked before the headers are copied out of the response
	if ctx.StatusCode() != http.StatusOK || len(ctx.ResponseBody()) == 0 {
		return false
	}

	headers := ctx.ResponseHeader()

	ttl := keepFor(ctx, hooked.with(headers), time.Now())
	if ttl <= 0 {
		return false
	}

	hooked.remove(headers)

	// Alt-Svc describes the edge listener, not the content; the server
	// sets it on every response, so caching it would duplicate it. The map
	// is a copy, the values are not: the store copies them.
	delete(headers, httpconst.HeaderAltSvc)

	c.cached.Set(tenant, key, &cdncache.Entry{StatusCode: ctx.StatusCode(),
		Headers: headers, Body: ctx.ResponseBody()}, ttl)

	return true
}

// keepFor how long a shared cache may keep the response to ctx, with
// headers, at now; 0 when it may not (RFC 9111 3): it sets a cookie, it
// varies on a header the key lacks, its Cache-Control forbids it, or the
// request carries credentials the response does not allow sharing.
func keepFor(ctx szhttp.Request, headers map[string][][]byte,
	now time.Time) time.Duration {
	if len(headers[httpconst.HeaderSetCookie]) > 0 ||
		!variesOnlyOnKey(headers[httpconst.HeaderVary]) {
		return 0
	}

	cc := parseCacheControl(headers[httpconst.HeaderCacheControl])
	if !cc.shareable(credentialed(ctx)) {
		return 0
	}

	return freshness(cc, headers, now)
}

// credentialed reports whether the request carries the credentials of a
// user, whose response is theirs unless it says otherwise.
func credentialed(req szhttp.Request) bool {
	return req.HasHeader(szbytestr.HeaderAuthorization) ||
		req.HasHeader(szbytestr.HeaderCookie)
}
