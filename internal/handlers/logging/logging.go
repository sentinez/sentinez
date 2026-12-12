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
	"strings"

	"github.com/sentinez/contrib/pkg/bytesconv"
	"github.com/sentinez/core/szbytestr"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	"github.com/sentinez/pkg/szlog"
	typepb "github.com/sentinez/sentinez/api/proto/sentinez/types/v1"
	"github.com/sentinez/sentinez/internal/edgectx"
	"github.com/sentinez/sentinez/internal/envhandlers"
	"github.com/sentinez/sentinez/pkg/mmdb"
	"github.com/sentinez/sentinez/pkg/pools/ingress"
)

// LoggingId is the chain stage name of Logging.
const LoggingId = "logging"

// _headersSizeHint presizes the headers of an event: most requests fit.
const _headersSizeHint = 1 << 10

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

	err := next.Handle(ctx)

	if event != nil {
		// set by the stages of next, e.g. once the route is known
		event.ResourceId = ctx.ResourceId()
		event.TenantId = ctx.TenantId()
		event.Status = int32(ctx.StatusCode())
		l.log.Info("http: request", event, event)
	}

	if x := edgectx.Extra(ctx); l.proxied(x) {
		upstream := newEgressEvent(ctx, x)
		l.egress.Info("http: upstream", upstream, upstream)
	}

	return err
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
	event.Headers = headersOf(ctx)
	event.RemoteAddress = szhttp.Keep(ctx, ctx.RemoteAddr())
	event.ClientIp = szhttp.Keep(ctx, ip)
	event.Fingerprint = ctx.JA4()
	event.Timestamp = ctx.RequestTime().UnixMilli()

	return event
}

// headersOf returns the request headers as "Name: value" lines, without
// the credentials ones.
func headersOf(ctx szhttp.Context) string {
	var b strings.Builder
	b.Grow(_headersSizeHint)

	ctx.VisitRequestHeaders(func(k, v []byte) {
		if isCredential(k) {
			return
		}
		writeHeaderLine(&b, bytesconv.B2s(k), bytesconv.B2s(v))
	})

	return b.String()
}

// _headerLineExtra the bytes of a header line besides its name and
// value: ": " and the newline.
const _headerLineExtra = 3

// writeHeaderLine writes the header k: v to b as a "Name: value" line,
// the format of the headers of the events the console parses.
func writeHeaderLine(b *strings.Builder, k, v string) {
	b.WriteString(k)
	b.WriteString(": ")
	b.WriteString(v)
	b.WriteByte('\n')
}

func isCredential(k []byte) bool {
	for _, h := range _credentialHeaders {
		if bytes.EqualFold(k, h) {
			return true
		}
	}

	return false
}
