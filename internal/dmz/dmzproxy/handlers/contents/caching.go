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
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdncache"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/cdnrules"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/trafficrules"
	"github.com/sentinez/sentinez/pkg/pools/cdnrule"
)

// CachingId is the chain stage name of Caching.
const CachingId = "caching"

var (
	_ chains.Plugin                        = (*Caching)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*Caching)(nil)
)

type Caching struct {
	store *cdnrules.Rule
	// traffic the rules the trafficrule stage runs, after this one: what
	// they make of a request is in its key.
	traffic *trafficrules.TrafficRules

	cached cdncache.Store
	buf    *szsync.Pool[bytes.Buffer]
	log    szlog.LogCloser
}

func (*Caching) ID() string { return CachingId }

func (c *Caching) Provision(env *envhandlers.Env) error {
	c.store = env.Store().CDNRules()
	c.traffic = env.Store().TrafficRules()
	c.cached = env.Store().CDNCache()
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

	rule := matchFirst(ctx, c.store.LoadContext(ctx))
	if rule == nil {
		return next.Handle(ctx)
	}

	traffic := c.traffic.LoadContext(ctx)
	keyBuf := c.makeKey(ctx, traffic)
	// what the scripts changed so far is in the key
	ctx.SetVaried(false)

	defer func() {
		keyBuf.Reset()
		c.buf.Put(keyBuf)
	}()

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

	status, err = c.caching(ctx, next, keyBuf.Bytes(), traffic)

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

// caching serves the response cached under key, else stores the one of
// next, and returns how the cache answered. key is a pooled buffer: it is
// only copied when stored. traffic is the chain key was made with.
func (c *Caching) caching(
	ctx szhttp.Context, next chains.Handler, key []byte,
	traffic []trafficrules.Entry,
) (deliveryrulepb.CacheStatus, error) {
	resp, ok := c.cached.Get(ctx.Context(), key)
	if !ok {
		// the body of the response to store
		ctx.CaptureResponse()
		if err := next.Handle(ctx); err != nil {
			return deliveryrulepb.CacheStatus_CACHE_STATUS_UNSPECIFIED, err
		}

		if c.keyed(ctx, traffic) && c.setCache(ctx, key) {
			return deliveryrulepb.CacheStatus_CACHE_STATUS_MISS, nil
		}

		return deliveryrulepb.CacheStatus_CACHE_STATUS_BYPASS, nil
	}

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

	return deliveryrulepb.CacheStatus_CACHE_STATUS_HIT, nil
}

// keyed reports whether the key of ctx, made with traffic, still tells the
// request sent upstream: no script changed or answered it since, and the
// traffic rules it met are those of the key, not of a setting loaded
// meanwhile, which replaces the chain.
func (c *Caching) keyed(
	ctx szhttp.Context, traffic []trafficrules.Entry,
) bool {
	now := c.traffic.LoadContext(ctx)

	return !ctx.Varied() && len(now) == len(traffic) &&
		(len(now) == 0 || &now[0] == &traffic[0])
}

// _keySep ends each part of a cache key: no part holds a NUL (a request
// line or a header value cannot), so two requests whose parts differ
// cannot share a key, e.g. "/a?b=1" and "/ab=1".
const _keySep = 0

// _keyHeaders are the request headers in the cache key, the only ones a
// stored response may vary on. Accept-Encoding: the body is stored as
// encoded by the upstream (gzip, br, ...).
var _keyHeaders = [][]byte{szbytestr.HeaderAcceptEncoding}

// What a change of the request in the cache key is of. Neither is a header
// name, nor a value: the headers of the scripts end at _keyTraffic.
var (
	_keyScript  = []byte("\x00s")
	_keyTraffic = []byte("\x00t")
)

// makeKey the cache key of the request: its method, scheme, host, path,
// query and _keyHeaders, each ended by _keySep. The path is the escaped
// one, as the upstream gets it: /a%2Fb and /a/b are two resources. What
// the edge changes of the request follows, if anything (writeChanges).
func (c *Caching) makeKey(
	ctx szhttp.Context, traffic []trafficrules.Entry,
) *bytes.Buffer {
	key := c.buf.Get()
	writePart(key, ctx.Method())
	writePart(key, bytesconv.S2b(ctx.Scheme()))
	writePart(key, ctx.Host())
	writePart(key, ctx.EscapedPath())
	writePart(key, ctx.QueryStr())

	for _, h := range _keyHeaders {
		writePart(key, ctx.Header(h))
	}

	writeChanges(key, ctx, traffic)

	return key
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

// writeSized writes the length of part to key, then part, which may hold
// any byte.
func writeSized(key *bytes.Buffer, part []byte) {
	_, _ = key.Write(binary.AppendUvarint(
		key.AvailableBuffer(), uint64(len(part))))
	_, _ = key.Write(part)
}

// setCache stores the response to ctx under key when it may be shared,
// and reports whether it did.
func (c *Caching) setCache(ctx szhttp.Context, key []byte) bool {
	// checked before the headers are copied out of the response
	if ctx.StatusCode() != http.StatusOK || len(ctx.ResponseBody()) == 0 {
		return false
	}

	headers := ctx.ResponseHeader()

	ttl := keepFor(ctx, headers, time.Now())
	if ttl <= 0 {
		return false
	}

	// Alt-Svc describes the edge listener, not the content; the server
	// sets it on every response, so caching it would duplicate it. The map
	// is a copy, the values are not: the store copies them.
	delete(headers, httpconst.HeaderAltSvc)

	c.cached.Set(key, &cdncache.Entry{StatusCode: ctx.StatusCode(),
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
