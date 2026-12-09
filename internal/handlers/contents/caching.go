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
	"net/http"
	"time"

	"github.com/sentinez/core/szhttp/chains"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/httpconst"
	"github.com/sentinez/pkg/szlog"
	"github.com/sentinez/pkg/szstorage/cache/mem"
	"github.com/sentinez/pkg/szsync"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/envhandlers"
	"github.com/sentinez/sentinez/internal/memory/cdnrules"
)

// CachingId is the chain stage name of Caching.
const CachingId = "caching"

var (
	_ chains.Plugin                        = (*Caching)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*Caching)(nil)
)

type Caching struct {
	store *cdnrules.Rule

	cached *mem.Cache[*CachedResponse]
	buf    *szsync.Pool[bytes.Buffer]
	log    szlog.LogCloser
}

func (*Caching) ID() string { return CachingId }

func (c *Caching) Provision(env *envhandlers.Env) error {
	c.store = env.Store().CDNRules()
	c.cached = mem.New[*CachedResponse](time.Hour, time.Hour)
	c.buf = szsync.NewPool[bytes.Buffer]()
	c.log = env.Logger(typepb.LogType_LOG_TYPE_CDN_RULE)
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

	if !matchAny(ctx, c.store.LoadContext(ctx)) {
		return next.Handle(ctx)
	}

	keyBuf := c.makeKey(ctx)
	defer func() {
		keyBuf.Reset()
		c.buf.Put(keyBuf)
	}()

	return c.caching(ctx, next, keyBuf.Bytes())
}

// matchAny reports whether a rule of chain matches ctx.
func matchAny(ctx szhttp.Context, chain []cdnrules.Entry) bool {
	for _, e := range chain {
		if e.Eval(ctx, nil) {
			return true
		}
	}

	return false
}

// caching serves the response cached under key, else stores the one of
// next. key is a pooled buffer: it is only copied when stored.
func (c *Caching) caching(
	ctx szhttp.Context, next chains.Handler, key []byte,
) error {

	resp, ok := c.cached.Get(bytesconv.B2s(key))
	if !ok {
		// the body of the response to store
		ctx.CaptureResponse()
		if err := next.Handle(ctx); err != nil {
			return err
		}

		c.setCache(ctx, key)
		return nil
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

	return nil
}

type CachedResponse struct {
	StatusCode int
	Headers    map[string][][]byte
	Body       []byte
}

// _keySep ends each part of a cache key: no part holds a NUL (a request
// line or a header value cannot), so two requests whose parts differ
// cannot share a key, e.g. "/a?b=1" and "/ab=1".
const _keySep = 0

// makeKey the cache key of the request: its method, scheme, host, path,
// query and Accept-Encoding, each ended by _keySep.
func (c *Caching) makeKey(ctx szhttp.Context) *bytes.Buffer {
	key := c.buf.Get()
	writePart(key, ctx.Method())
	writePart(key, bytesconv.S2b(ctx.Scheme()))
	writePart(key, ctx.Host())
	writePart(key, ctx.Path())
	writePart(key, ctx.QueryStr())
	// The cached body is stored as encoded by the upstream (gzip, br, ...).
	writePart(key, ctx.Header(szbytestr.HeaderAcceptEncoding))

	return key
}

// writePart writes part to key, then _keySep.
func writePart(key *bytes.Buffer, part []byte) {
	_, _ = key.Write(part)
	_ = key.WriteByte(_keySep)
}

func (c *Caching) setCache(ctx szhttp.Context, key []byte) {
	// checked before the headers are copied out of the response
	if ctx.StatusCode() != http.StatusOK || len(ctx.ResponseBody()) == 0 {
		return
	}

	headers := ctx.ResponseHeader()

	ttl := keepFor(ctx, headers, time.Now())
	if ttl <= 0 {
		return
	}

	cr := &CachedResponse{
		StatusCode: ctx.StatusCode(),
		Body:       bytes.Clone(ctx.ResponseBody()),
		Headers:    make(map[string][][]byte),
	}

	for k, vs := range headers {
		// Alt-Svc describes the edge listener, not the content; the server
		// sets it on every response, so caching it would duplicate it.
		if k == httpconst.HeaderAltSvc {
			continue
		}

		for _, v := range vs {
			cr.Headers[k] = append(cr.Headers[k], bytes.Clone(v))
		}
	}

	c.cached.SetWithTTL(string(key), cr, ttl)
}

// keepFor how long a shared cache may keep the response to ctx, with
// headers, at now; 0 when it may not (RFC 9111 3): it sets a cookie, it
// varies on a header the key lacks, its Cache-Control forbids it, or the
// request carries credentials the response does not allow sharing.
func keepFor(ctx szhttp.Request, headers map[string][][]byte,
	now time.Time) time.Duration {
	if len(headers[httpconst.HeaderSetCookie]) > 0 ||
		!variesOnlyOnEncoding(headers[httpconst.HeaderVary]) {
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
