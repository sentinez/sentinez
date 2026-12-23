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

package logging

import (
	"bytes"
	"time"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szlog"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/sentinezhttp/econtext"
	"github.com/sentinez/sentinez/internal/sentinezhttp/envhandlers"
	"github.com/sentinez/sentinez/pkg/mmdb"
	"github.com/sentinez/sentinez/pkg/pools/ingress"
)

// LoggingId is the chain stage name of Logging.
const LoggingId = "logging"

var (
	_ chains.Plugin                        = (*Logging)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*Logging)(nil)

	// _credentialHeaders are left out of the exported events.
	_credentialHeaders = [...][]byte{
		szbytestr.HeaderAuthorization,
		szbytestr.HeaderProxyAuth,
		szbytestr.HeaderCookie,
	}
)

// Logging logs every request of the chain as it came in (ingress) and,
// when it was proxied, its leg from the reverse proxy to the upstream
// origin (egress), then exports the records through the Env logger
// provider; without one they are not exported.
// The client location comes from the GeoLite2 databases compiled in.
type Logging struct {
	log    szlog.LogCloser
	egress szlog.LogCloser
	geo    *mmdb.DB
}

func (*Logging) ID() string { return LoggingId }

func (l *Logging) Provision(env *envhandlers.Env) error {
	geo, err := env.GeoIP()
	if err != nil {
		return err
	}
	if names := geo.Loaded(); len(names) > 0 {
		szlog.Infof("edge: geoip databases: %v", names)
	}

	l.geo = geo
	l.log = env.Logger(typepb.LogType_LOG_TYPE_HTTP_INGRESS)
	l.egress = env.Logger(typepb.LogType_LOG_TYPE_HTTP_EGRESS)
	return nil
}

// Handle logs the request once next returned, or panicked: the reverse
// proxy aborts with http.ErrAbortHandler a response the client or the
// origin cut short, whose records must not be lost.
func (l *Logging) Handle(ctx szhttp.Context, next chains.Handler) error {
	// szlog.Debug("[edge] >>> visit logging")
	ip := ctx.RequestIP()

	// the request as the client sent it: the next stages rewrite it, e.g.
	// the reverse proxy sets the upstream host
	var event *ingress.IngressEvent
	if l.log.V(szlog.LevelInfo.Int()) {
		event = newEvent(ctx, ip)
		l.geo.Fill(bytesconv.B2s(ip), event)
	}

	defer l.logServed(ctx, event)

	return next.Handle(ctx)
}

// logServed logs event, the ingress of the request of ctx, nil when not
// logged, and its egress if it was proxied, as the stages left them.
func (l *Logging) logServed(ctx szhttp.Context, event *ingress.IngressEvent) {
	if event != nil {
		// set by the stages of next, e.g. once the route is known
		event.ResourceId = ctx.ResourceId()
		event.TenantId = ctx.TenantId()
		event.Status = int32(ctx.StatusCode())
		setMeasures(ctx, event)
		setResponseType(ctx, event)
		l.log.Info("http: request", event, event)
	}

	if x := econtext.Extra(ctx); l.proxied(x) {
		upstream := newEgressEvent(ctx, x)
		l.egress.Info("http: upstream", upstream, upstream)
	}
}

func newEvent(ctx szhttp.Context, ip []byte) *ingress.IngressEvent {
	event := ingress.Acquire()

	// the event is exported after the request: Keep copies what does not
	// outlive it
	event.Id = ctx.RequestId()
	event.Scheme = ctx.Scheme()
	event.Host = szhttp.Keep(ctx, ctx.Host())
	event.Path = szhttp.Keep(ctx, ctx.Path())
	event.Method = szhttp.Keep(ctx, ctx.Method())
	event.Protocol = ctx.Protocol()
	event.UserAgent = szhttp.Keep(ctx, ctx.Header(szbytestr.HeaderUserAgent))
	event.ContentType = szhttp.Keep(ctx,
		ctx.Header(szbytestr.HeaderContentType))
	event.Queries = szhttp.Keep(ctx, ctx.QueryStr())
	setHeaders(ctx, event)
	event.RemoteAddress = szhttp.Keep(ctx, ctx.RemoteAddr())
	event.ClientIp = szhttp.Keep(ctx, ip)
	event.Fingerprint = ctx.JA4()
	event.Timestamp = ctx.RequestTime().UnixMilli()

	return event
}

// setMeasures sets the sizes of the request and of its response, and the
// time the edge took to serve it, once it was.
func setMeasures(ctx szhttp.Context, event *ingress.IngressEvent) {
	// none, streamed or invalid: 0
	if n, err := bytesconv.ParseUint(
		ctx.Header(szbytestr.HeaderContentLength)); err == nil {
		event.RequestBytes = int64(n)
	}

	event.ResponseBytes = ctx.ResponseSize()
	event.DurationMicros = time.Since(ctx.RequestTime()).Microseconds()
}

// setResponseType sets the media type of the response of ctx, without its
// parameters (charset, boundary): the charts count by it.
func setResponseType(ctx szhttp.Context, event *ingress.IngressEvent) {
	ctx.VisitResponseHeaders(func(k, v []byte) {
		if !bytes.EqualFold(k, szbytestr.HeaderContentType) {
			return
		}

		media, _, _ := bytes.Cut(v, _paramSep)
		event.ResponseContentType = szhttp.Keep(ctx, bytes.TrimSpace(media))
	})
}

// setHeaders sets the headers of event to the request headers of ctx,
// as "Name: value" lines without the credential ones, appended to the
// buffer of the pooled event rather than to one of their own.
func setHeaders(ctx szhttp.Context, event *ingress.IngressEvent) {
	b := event.HeadersBuf()
	ctx.VisitRequestHeaders(func(k, v []byte) {
		if !isCredential(k) {
			b = appendHeaderLine(b, k, v)
		}
	})

	event.SetHeaders(b)
}

// _paramSep what comes before the parameters of a media type.
var _paramSep = []byte{';'}

// _headerLineExtra the bytes of a header line besides its name and
// value: ": " and the newline.
const _headerLineExtra = 3

// appendHeaderLine appends the header k: v to b as a "Name: value"
// line, the format of the headers of the events the console parses.
func appendHeaderLine(b, k, v []byte) []byte {
	b = append(b, k...)
	b = append(b, ": "...)
	b = append(b, v...)

	return append(b, '\n')
}

func isCredential(k []byte) bool {
	for _, h := range _credentialHeaders {
		if bytes.EqualFold(k, h) {
			return true
		}
	}

	return false
}
