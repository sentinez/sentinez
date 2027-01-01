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

package routing

import (
	"time"

	"github.com/sentinez/common/szlog"
	"github.com/sentinez/core/szhttp"
	"github.com/sentinez/core/szhttp/chains"
	edgepb "github.com/sentinez/sentinez/api/proto/sentinez/dmz/edge/v1"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/econtext"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/envhandlers"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/routes"
	"github.com/sentinez/sentinez/internal/dmz/dmzproxy/memory/upstream"
)

// StandardRouterId is the chain stage name of StandardRouter.
const StandardRouterId = "router"

var (
	_ chains.Plugin                        = (*StandardRouter)(nil)
	_ chains.Provisioner[*envhandlers.Env] = (*StandardRouter)(nil)
)

// StandardRouter proxies the request to the upstream of its route,
// recording the upstream and its latency in econtext.Extra(ctx) for the
// egress log (logging.Logging). It ends the chain: next is never called.
type StandardRouter struct {
	route *routes.Router
	proxy *upstream.ReverseProxy
}

func (*StandardRouter) ID() string { return StandardRouterId }

func (r *StandardRouter) Provision(env *envhandlers.Env) error {
	r.route = env.Store().Route()
	r.proxy = env.Store().ReverseProxy()
	return nil
}

func (r *StandardRouter) Handle(ctx szhttp.Context, _ chains.Handler) error {
	target, err := r.route.Match(ctx)
	if err != nil {
		szlog.Error("[edge] routing match error: ", err)
		return szhttp.NotFound(ctx)
	}

	x := econtext.Extra(ctx)

	rprx, ok := r.proxy.Load(x.GetNamespace(), target)
	if !ok {
		szlog.Errorf("[edge] no reverse proxy to %s", target.Server)
		return szhttp.BadGateway(ctx)
	}

	serve(ctx, x, target.Server, rprx)

	return nil
}

// serve proxies ctx to the upstream target with rprx, recording the leg in
// x, the edge data of ctx; its latency too when rprx panics, aborting a
// response cut short.
func serve(ctx szhttp.Context, x *edgepb.ContextExtra, target string,
	rprx szhttp.ReverseProxy,
) {
	start := time.Now()
	x.Upstream = target
	x.UpstreamTimestamp = start.UnixMilli()

	defer func() {
		x.UpstreamLatencyMicros = time.Since(start).Microseconds()
	}()

	rprx.Serve(ctx)
}
