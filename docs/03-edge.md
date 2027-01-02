# 3. Edge proxy (`szedge`)

The edge carries the main load: it accepts HTTPS from the Internet, applies
the protection layers, then reverse-proxies to the tenant's origin.

Relevant source:

| Path | Role |
|---|---|
| [cmd/szedge/v1/main.go](../cmd/szedge/v1/main.go) | Entry point; pprof on `SZ_PPROF_ADDRESS`, off when unset |
| [pkg/apps/edge/](../pkg/apps/edge/) | `SentinezEdgeServer` (Start/Lead/Shutdown), `SentinezEdgeService` (gRPC), config, flags, YAML loading |
| [internal/dmz/dmzproxy/proxy.go](../internal/dmz/dmzproxy/proxy.go) | `Proxy`, the data plane `SentinezEdgeServer` runs: engine, chain, listeners, TLS handshake, store and log exporter, from `Start` to `Shutdown` |
| [internal/dmz/dmzproxy/engine.go](../internal/dmz/dmzproxy/engine.go) | HTTP engine constructors, chosen by `NewEngine` from `--engine`: `Quic` (default, HTTP/3 + HTTP/1.1/2), `Hertz` or `Standard` (`net/http`) |
| [internal/dmz/dmzproxy/handlers/](../internal/dmz/dmzproxy/handlers/) | Middleware chain plugins |
| [internal/dmz/dmzproxy/transport_*.go](../internal/dmz/dmzproxy/) | TLS handshake (`configForClient`), JA4 and OnConnect hooks |
| [internal/dmz/dmzproxy/space/](../internal/dmz/dmzproxy/space/) | The runtime state: a `Space` per namespace, which owns its routes, proxies, rules, limiters and WAF (3.7) |
| [pkg/cluster/](../pkg/cluster/) | Embedded Olric + `SyncMap[T]` (memory synced between edges) |
| [pkg/cluster/leader/](../pkg/cluster/leader/) | Zone leader election (Consul session lock) |
| [contrib/httphz](../staging/src/github.com/sentinez/contrib/httphz/) | Hertz server + `szhttp.Context` + reverse proxy |
| [pkg/network/](../pkg/network/) | TCP (`StdListener`/`StdConn`, with IDs) and QUIC (`QuicListener`) listeners, `net/http` transport |
| [pkg/network/httpx/](../pkg/network/httpx/) | Shared `net/http` `Context` + `ReverseProxy`; servers in `std/` (`stdhttpx`) and `quic/` (`quichttpx`) |

## 3.1 Startup

```mermaid
flowchart LR
    run["main: run()<br/>runner.Run(ctx, apps...)"]
    run --> edgeApp["server.SentinezEdge"]
    run --> grpcApp["server.GRPC"]
    run --> pprof["server.Pprof<br/>SZ_PPROF_ADDRESS<br/>off when unset"]
    edgeApp -- "Inject" --> create["leader.New<br/>edge.NewSentinezEdgeServer"]
    edgeApp -- "Serve" --> start["server.Start"]
    edgeApp -- "Serve" --> lead["server.Lead<br/>zone leader, see 3.8"]
    grpcApp -- "Inject" --> svc["edge.NewSentinezEdgeService"]
    grpcApp -- "Serve" --> grpc["service.Start<br/>gRPC on<br/>SZ_EDGE_GRPC_ADDRESS"]
```

```mermaid
flowchart TB
    create(["edge.NewSentinezEdgeServer(conf)"])
    create --> load["edgeyaml.LoadSetting<br/>raw setting of proxy.yaml"]
    load --> proxy["dmzproxy.NewProxy<br/>space.NewRegistry, singleton<br/>cluster, SyncMap of the settings<br/>sdklog.New, exporter of the events"]
    proxy --> flows["newFlowTracker<br/>tells the dataplane the connections<br/>nil without SZ_DATAPLANE_URI<br/>Proxy.OnConn: flows.follow"]
    proxy --> engine{{"NewEngine<br/>--engine"}}
    engine -- "hertz" --> hz["Hertz<br/>httphz.NewServer<br/>OnHertzConnect"]
    engine -- "quic" --> qc["Quic<br/>quichttpx.NewServer<br/>OnStandardConnect"]
    engine -- "std, other" --> st["Standard<br/>stdhttpx.NewServer<br/>OnStandardConnect"]
```

```mermaid
flowchart TB
    start(["SentinezEdgeServer.Start()<br/>dmzproxy.Proxy.Start()"])
    start --> sync["Registry.Sync, 30 s at most<br/>waits for Olric<br/>loads the settings of the cluster<br/>shares this one"]
    sync -. "each change" .-> rebuild["Rebuilds<br/>routes, reverse proxies, CDN<br/>SecRule, limiter, WAF"]
    sync --> chain["dmzproxy.NewHandler<br/>middleware chain (3.4)<br/>Server.Handle"]
    chain --> proxies["trustedProxies<br/>SZ_TRUSTED_PROXIES"]
    proxies --> tls["newTLSConfig<br/>TLS 1.3 at least, certificate<br/>configForClient<br/>onConn"]
    tls --> tcp["TCP: network.StdListen<br/>passthrough: see 3.6"]
    tls --> udp["UDP: network.QuicListen<br/>same address"]
    tcp --> serve["Server.ListenAndServe<br/>SZ_ADDRESS<br/>default 0.0.0.0:443"]
    udp --> serve
```

The certificate is loaded into the `tls.Config` **before** the listeners are
created: `QuicListen` clones the config (via `http3.ConfigureTLSConfig`, which
also adds the `h3` ALPN), so certificates added later would never be served.
QUIC has no plaintext mode, so the QUIC engine fails with
`quic: tls certificate required` when no certificate is configured.

`Proxy.Shutdown` stops the engine within two thirds of its time, closes the
listeners, logs the last refusals, closes the chain, flushes the exporter,
then leaves the cluster. It may run before `Start` or beside it: the sync is
cancelled and `Start` returns `http.ErrServerClosed`, which the runner takes
for a normal stop.

### QUIC engine (default)

[pkg/network/httpx/quic/server.go](../pkg/network/httpx/quic/server.go)
(`quichttpx.Server`) serves on the same address:

- **HTTP/3 over UDP** with `quic-go/http3` (`ServeListener`, 120s idle
  timeout).
- **HTTP/1.1 and HTTP/2 over TCP** with `net/http` (`ServeTLS`, 120s idle,
  10s read-header timeout). Every TCP response gets an `Alt-Svc` header
  (`http3.Server.SetQUICHeaders`), so clients switch to HTTP/3 on their next
  request — clients always reach TCP first, so both listeners are required.

When either server fails, the other is closed. `Shutdown` stops both at once
and lets the requests in flight finish until its context ends, then cuts the
ones left; `ListenAndServe` returns after it. Requests on both protocols go through the same
`http.ServeMux` and the same middleware chain, using the shared
`httpx.Context`. `AcceptReverse` uses `network.NewAltSvcTransport(opts)`
([altsvc.go](../pkg/network/altsvc.go)): an upstream is reached over TCP
(HTTP/1.1 or HTTP/2) until it advertises HTTP/3 with `Alt-Svc`, then over
HTTP/3. A failure of HTTP/3 puts it back on TCP for 5 minutes, and the
request is sent again over TCP when that is safe: its headers never left or
the upstream rejected it unprocessed, its method is `GET`, `HEAD`,
`OPTIONS` or `TRACE`, or it has an `Idempotency-Key`; and its body can be
sent again. Otherwise the client gets the error. A request the client
aborts does neither.

### Hertz engine

The Hertz server ([httphz/server.go](../staging/src/github.com/sentinez/contrib/httphz/server.go))
enables ALPN, H2C, HTTP/2 (`AddProtocol("h2", ...)`) and body streaming, and
uses a `net/std` transport forked from Hertz. Every route goes to
`NoRoute(handler)` — a single handler for all paths. It only uses the TCP
listener (`opt.StdListener`).

## 3.2 Fingerprints & connection context

Every TLS connection gets an empty `szcontext.Hello` before its handshake.
`dmzproxy.RememberHello` (called by the `GetConfigForClient` callback) fills
it with the JA4 fingerprint and the namespace of the server name: it lives on
the connection, so no global cache, lock or TTL, and it goes with the
connection. It reaches the request context (`szcontext.WithHello`), and
`httpx.NewContext` / `httphz.NewContext` copy its JA4 and `X().Namespace`
from `szcontext.GetHello`. TCP and QUIC only differ in where the `Hello`
lives:

| | TCP (HTTP/1.1, HTTP/2) | QUIC (HTTP/3) |
|---|---|---|
| `Hello` kept in | a field of the `*network.StdConn` of `network.StdListener.Accept` (`StdConn.Hello()`) | a value of the connection context, put by `quic.Transport.ConnContext` in `network.QuicListen` |
| `RememberHello` finds it with `network.ConnHello(chi)` from | `chi.Conn.(*network.StdConn)` | `szcontext.GetHello(chi.Context())` |
| Into the request context | `OnStandardConnect` / `OnHertzConnect` (`WithOnStdConnect`) unwrap `TLSConn → tls.Conn → network.StdConn` | no hook: http3 derives the context of the requests from `conn.Context()` |
| JA4 prefix | `t` | `q` |

**QUIC details**

- `QuicListen` builds its own `quic.Transport` on a UDP socket (instead of
  `quic.ListenAddr`) so it can set `ConnContext`. quic-go derives the context
  passed to `crypto/tls` (`tls.ClientHelloInfo.Context`) and the one returned
  by `quic.Conn.Context` from the context `ConnContext` returns, so the
  handshake and the requests see the same `Hello`. `QuicListener.Close` closes the
  transport (which closes the listener) and the UDP socket, which quic-go
  does not close for a socket it did not create.
- The `Hello` is not keyed by the QUIC Connection ID: a client chooses it,
  and could reuse one to reach another connection's. Being a value of the
  connection context, it does not depend on the client address, so it stays
  the same after connection migration.
- `ja4plus` (v0.0.3) picks the protocol character from
  `LocalAddr().Network()`, which is `"udp"` for QUIC, and so writes `d`
  (DTLS). For a `"udp"` handshake `RememberHello` passes `ja4plus` a copy of the
  `ClientHelloInfo` whose conn reports `"quic"`, so it writes `q` as the JA4
  spec requires. The edge serves no DTLS.
- Test: [transport_quic_test.go](../internal/dmz/dmzproxy/transport_quic_test.go)
  runs a real QUIC handshake and checks the `q13…` fingerprint, the SNI and
  the removal after close.

**Key exchange group**

`szhttp.Request.TLSGroup()` is the key exchange group of the connection, 0
without TLS. It cannot be in the `Hello`: `GetConfigForClient` runs before
the group is chosen. The `std` and `quic` engines read it from the
`tls.ConnectionState` of the request; Hertz keeps it on its `TLSConn` at the first
request, as reading the state locks and copies it. A resumed session
has the group of its own handshake.

[core/szhttp/tls_group.go](../staging/src/github.com/sentinez/core/szhttp/tls_group.go)
gives its IANA name (`TLSGroupName`) and whether it is post-quantum
(`IsPostQuantum`). Go negotiates `X25519MLKEM768` with every client that offers
it; the JA4 does not tell which do, as it hashes neither the groups nor the key
shares. The `logging` stage records the name in `IngressEvent.tls_group`, and
the rules match on both (`TLS_GROUP`, `TLS_PQC`, see
[04-rule-engine.md](04-rule-engine.md#42-field-sources-and-operators)).
Behind a proxy that terminates TLS, the group is the one of the proxy, as the
JA4 is.

Where a block rule is "not post-quantum" and nothing else
(`Space.Classical`), `configForClient` refuses the clients that support
none of the hybrids of the edge, trusted proxies included. It gives them a
config with the hybrids only: no group in common, so the handshake fails with
`handshake_failure`, where an error would be an `internal_error`. The other
clients keep their config. The refusals are counted in the log of the edge
(`refusals.go`). See
[04-rule-engine.md](04-rule-engine.md#block-rules-applied-in-the-handshake) for
the rules concerned and how to roll one out.

## 3.3 `szhttp.Context`

An interface that abstracts request/response
([core/szhttp/context.go](../staging/src/github.com/sentinez/core/szhttp/context.go)):
`RequestContext` (read/write headers, query, path, body, IP, JA4, ...) +
`ResponseWriter` + `X()`, which returns `edgepb.ContextExtra` (holding the
`namespace`). The rest of the request state (status, JA4, start time) is
plain fields of the context; no protobuf mirrors the request.

`HasHeader(k)` / `HasQuery(k)` tell whether the request has a header or a
query parameter without building `Headers()` / `Queries()` (the std context
looks the header up in its map and the key up in the raw query).
`HeaderValues(k)` / `QueryValues(k)` give every value of one, `Header(k)` /
`Query(k)` the first: a rule reads them all. The case of the name of a
header does not matter. The presence conditions of the rules and the Lua
`ctx:has_header` / `ctx:has_query` use them.

There are three implementations:

| Implementation | File | Used for |
|---|---|---|
| `httphz.Context` | `contrib/httphz/request_context.go` | Edge (Hertz) |
| `httpx.Context` | `pkg/network/httpx/context.go` | Edge in `Quic` (HTTP/3 and TCP) and `Standard` modes, realtime |
| `httpreq.RequestContext` | `defense/internal/httpreq/context_value.go` | Evaluating rules against an `httppb.Request` (only tests use it now) |

Contexts come from a `sync.Pool` and are returned in `Close()`, which
keeps the emptied `X.SetHeaders` map for the next request.

`RequestIP()` (every engine) is the peer of the connection (`RemoteAddr`),
unless that peer is one of the trusted proxies of `SZ_TRUSTED_PROXIES`
(`szhttp.TrustedProxies`, none by default). Then the client is the
right-most `X-Forwarded-For` hop that is not a trusted proxy, the hops left
of it being chosen by the client; without `X-Forwarded-For`, `X-Real-IP`.
Hertz's own `ClientIP()`, which trusts the headers of every peer, is not
used. The IP is computed once per request. The CRS engine
(`szruleset`) takes it as `REMOTE_ADDR` too, so CRS, the secrules and the
rate limits see the same client.

**Request body.** `Body()` reads the request body once per request: its
first `BodyLimit()` bytes, set by the `domain` stage to the
`bodyLimitBytes` of the namespace's WAF setting (0 = the default,
`szcrs.DefaultBodyLimitBytes`, 12.5 MiB, also the `SecRequestBodyLimit` of a
setting without one). The bytes read are given again before the rest of the
stream, so the upstream gets the body whole. `ctx:body()`, the `BODY` source
of the rules and the WAF all read it through `Body()`. On Hertz, a request
answered before the end of a body `Body()` read in part closes its HTTP/1.1
connection, so the rest is never taken for the next request.

<a id="canonical-path"></a>
**Canonical path.** The `domain` stage sets the path of the request to its
canonical form (`szhttp.CanonicalPath`): dot segments resolved, `%2e` being a
dot, and repeated slashes collapsed. The other escapes stay, so the upstream
gets the `%2F` of an object name. A path servers read differently is answered
`400`: an invalid escape, or a dot segment next to an escaped slash
(`/x/..%2Fadmin`), next to a backslash (`/x/..\admin`, IIS) or before a
semicolon (`/x/..;/admin`, Tomcat), the last two escaped or not. Another path
parameter stays (`/a;b=c`). `Path()`, what the rules and the routes match, is that path
decoded, the slashes collapsed again (`/%2Fadmin` matches `/admin`);
`EscapedPath()` is what goes upstream and into the cache key.

**Response writer.** Every response, proxied or written by the edge, goes
through one writer of the context (`httpx/response.go`), which records the
status and:

- `CaptureResponse()` keeps the body written from then on for
  `ResponseBody()` (the CDN cache on a miss, the WAF), up to 4 MiB; a larger
  body is streamed through and `ResponseBody()` returns `nil`. Without it
  the body only goes to the client.
- `HoldResponse(decide)` holds the response instead of sending it, while
  nothing of it was sent: once the status and headers are written,
  `decide(status)` says `HoldBody` (hold the body too; one outgrowing 4 MiB
  is sent), `HoldRelease` (send and stream) or `HoldDrop`.
  `ReleaseResponse()` sends what is held, `DropResponse()` drops it (false
  once part of it was sent) for the stage to answer instead. A `101`
  is always sent, other `1xx` are dropped.

On Hertz these are no-ops: fasthttp keeps the response body and sends the
response once the handler returned, so it is held anyway; `decide` is never
called and the WAF inspects the response after `next`, and `DropResponse`
resets it.

Pooled contexts drop body buffers larger than 64 KiB. `SetPath` copies the
path, since callers may pass pooled buffers.

**Allocations on the request path.** The `[]byte` getters of `httpx.Context`
(`Host`, `Path`, `Method`, `QueryStr`, `URI`, `RemoteAddr`, headers) are
zero-copy views of strings `net/http` already holds (`contrib/pkg/bytesconv`, `S2b`): they
are read-only, and `httpx.Context` implements the marker
`szhttp.ImmutableRequest`. Whatever outlives the request (the log events,
which the exporters send asynchronously) takes its strings through
`szhttp.Keep(ctx, b)`: no copy for an immutable context, `string(b)` for one
that reuses its buffers (Hertz). Response header names and values the edge
sets itself are interned (`httpx/intern.go`), and the debug logs are guarded
by `szlog.Enabled` so their arguments are not boxed when the level is off.

Benchmarks of the path (`make bench`, medians in the
[README](../README.md#benchmarks)): a request denied at a stage, a CDN hit,
the rate limiter and a static asset cost 0 to 18 allocations.

## 3.4 Middleware chain

Built in [internal/dmz/dmzproxy/handlers/handlers.go](../internal/dmz/dmzproxy/handlers/handlers.go) with
`chains.Build(envhandlers.NewEnv(mem, opts...), wrap, plugins()...)`, where
`wrap` is `Stage` around the Lua hooks of the stage (see below). Each
plugin implements `chains.Plugin` (`ID()`, `Handle(ctx, next)`) and, when it
needs dependencies, `Provision(*envhandlers.Env)`: the
[Env](../internal/dmz/dmzproxy/envhandlers/envhandlers.go) resolves the options once and hands out
`space.Registry`, the secret key and event loggers (`Env.Logger(kind)`), so
plugins take no constructor arguments. Every plugin
is wrapped by `wrapStage` ([internal/dmz/dmzproxy/handlers/stage.go](../internal/dmz/dmzproxy/handlers/stage.go)), which tags errors with the plugin `ID()`
(`sztracer.StageError{Stage, Elapsed, Err}`) and logs them once, at the
stage that produced them; the stage names are exported constants (e.g.
`secure.SecRuleId`). A panic of a plugin is recovered by its stage too: logged once with the stage and the stack, then answered with a `500` page, so the outer plugins (e.g. `logging`) still record the request; `http.ErrAbortHandler`, the reverse proxy aborting a response, is panicked again for the server. The edge closes the chain (`Chain.Close`) on shutdown.

| Order | Stage (plugin id) | Plugin | Behavior |
|---|---|---|---|
| 0 | `tracing` | `tracing.Tracer` | Generates request ID `sz:req:<xid>` when the context has none |
| 1 | `logging` | `logging.Logging` | Calls `next` first, then (also when the client or the origin cut the response short) logs an `httppb.IngressEvent` (JSON, kind `LOG_TYPE_HTTP_INGRESS`, the ingress) and, when `router` proxied the request, an `httppb.EgressEvent` of the proxy → upstream origin leg (kind `LOG_TYPE_HTTP_EGRESS`: upstream, origin status, content type/length, latency, and the headers the edge set on the upstream request via `econtext.SetUpstreamHeader`, sorted by name with credential headers omitted). An event keeps 8 KiB of a value (path, query, user agent, one header), then `[truncated]`, and 32 KiB of headers, whose last line is then `[truncated]: <n> bytes`; the rule events cut theirs the same way |
| 2 | `domain` | `secure.DomainBased` | The domain and its namespace are validated by the TLS handshake (`configForClient` of `dmzproxy`, `Registry.Terminates`, see 3.7): a server name that resolves to no namespace with a loaded setting, none, or a namespace in `TLS_MODE_PASSTHROUGH` fails with `unrecognized_name`, before any request. The handshake keeps the namespace on the connection (`szcontext.Hello`, with the JA4), and the transport puts it in `X().Namespace`. The stage: a host (port stripped, lower case) other than the SNI → `421` (connection coalescing); without TLS, it resolves the host itself (`Registry.Namespace`), none → `403`; no setting (removed since the handshake) → `403`; a namespace switched to `TLS_MODE_PASSTHROUGH` since → `421` (see 3.6). Sets the tenant/resource ids of the setting and pins the `Space` of the namespace on the request (`SetScope`), which every later stage reads with `space.Of(ctx)`: a reload in the middle of a request does not change what it runs on (3.7). Past `SZ_TENANT_MAX_REQUESTS` requests of the tenant at once → `503` with `Retry-After: 1` ([Quota of a tenant](#quota-of-a-tenant)) |
| 3 | `caching` | `contents.Caching` | If the namespace has an active CDN rule whose expression matches: look up the cache by the tenant, resource and namespace, then `method+scheme+host+escaped path+query+Accept-Encoding`, plus the forwarded host and scheme headers and what the traffic rules and the scripts make of the request; hit → return the cached response with `X-Cache: HIT`; `GET` only, without a body nor a method override header; miss → continue and store the responses a shared cache may keep, for their freshness capped at 1h (see [04-rule-engine.md](04-rule-engine.md#44-cdn-rules)). A `GET` a rule matches logs one `deliveryrulepb.CDNRuleEvent` (`LOG_TYPE_CDNRULE`): the first matched rule, the response status and the cache status, `HIT`, `MISS` (stored) or `BYPASS` (not storable) |
| 4 | `secratelimit` | `secure.SecLimiter` | for each limiter, in priority order like `secrule`: an `ingress.expr` that matches counts the client IP, an `ingress.script` (`key(ctx)`, converted to its expr at load) counts it too, see [04-rule-engine.md](04-rule-engine.md#45-rate-limiter)); `limiter.Allow(key)` exceeded → `429` |
| 5 | `waitingroom` | `delivery.WaitingRoom` | If an active waiting room of the namespace (`delivery.waitingRooms`, package `space/rooms`, queue `common/szruntime/queue`) matches the request, the first by descending priority (a room without `expr` matches every request): at most `maxConcurrent` active visitors of that room per edge, each keeping its place until it sends no request for `sessionDuration` (default 5m). The others get a ticket in the `sz-room-<room id>` cookie (HMAC under a random key per room, so a restart or another edge starts it again) and a `503` waiting page with their position, `Retry-After` and a gopher run mini-game, whose script polls the page with `HEAD` every `refreshInterval` (default 10s), reading the position from the `X-Queue-Position` header and reloading once a response is no waiting room (a meta refresh without JavaScript); tickets are admitted in order, an admitted one not claimed within 3 refreshes loses its place. A client dropping the cookie takes a new ticket on each request: pair the room with a limiter. Cache hits (`caching`) run before it. The console manages the rooms on the Delivery → Waiting room pages of the domain, rows of the delivery service (`delivery.waitingroomrules`) that the central sink sets in place of the ones of `proxy.yaml`. A visitor admitted with a new ticket (`ADMITTED`) and each waiting page served (`QUEUED`, with its position) log one `deliveryrulepb.WaitingRoomEvent` (`LOG_TYPE_WAITINGROOM`); the requests of an admitted ticket are not logged |
| 6 | `staticassets` | `contents.StaticAssets` | If the path has a static extension (`.css .js .png ...`), sets `Cache-Control: public, max-age=3600, immutable` on a 2xx response the origin sent no `Cache-Control` with, `private` instead of `public` when the request has a `Cookie` or `Authorization`, so that `caching` never stores a page of a user served under such a path; set before the response is sent (`OnResponseHeader`; on Hertz after the rest of the chain), so the client and `caching` see the same one |
| 7 | `secrule` | `secure.SecRule` | Walks the active SecRules (an `expr` + `action`, or a `match(ctx)` script converted to them at load) by descending priority and applies the matched actions, see [04-rule-engine.md](04-rule-engine.md#43-secrule) |
| 8 | `secruleset` | `secure.SecRuleset` | Coraza transaction: `ExecIngress` (phases 1–2 on the headers and the `Body()` of the request, then holds the response) → rest of chain → `ExecEgress` (phases 3–4 on the held response). An interruption of either side is answered the error page of its status, the client never getting the upstream response. Finally logs a `secpb.SecRulesetEvent` (`LOG_TYPE_SECRULESET`) if the transaction was interrupted, see [04-rule-engine.md](04-rule-engine.md#per-request-processing) |
| 9 | `trafficrule` | `delivery.TrafficRule` | Walks the active traffic rules of `delivery.trafficRules` (package `space/trafficrules`) by descending priority: the first matched `REDIRECT` answers the request, the `MODIFY_HEADER` and `ROUTE_TO` of the others apply, see [04-rule-engine.md](04-rule-engine.md#traffic-rules). The console sets them on the Delivery → Traffic rule page of the domain, rows of the delivery service (`delivery.trafficrules`) that centraldata puts in `delivery.trafficRules`. A request matching any rule logs one `deliveryrulepb.TrafficRuleEvent` (`LOG_TYPE_TRAFFICRULE`): the matched rules, and the redirect, else the action of the matched rule of the higher priority |
| 10 | `router` | `routing.StandardRouter` | Ends the chain: finds the route, rewrites the path, sets headers, calls `ReverseProxy.Serve` of the namespace's proxy to the upstream; none → `502` |

The stages after `domain` also run the Lua hooks of the namespace: the wrap
of the chain is `wrapStage(id, hooks.wrap(id, h))`, with `hooks` of
[internal/dmz/dmzproxy/handlers/hook.go](../internal/dmz/dmzproxy/handlers/hook.go); both wraps are
private to the package `handlers`. A script of the
setting (`scripting.scripts`, compiled into
[internal/dmz/dmzproxy/space/scripts](../internal/dmz/dmzproxy/space/scripts/)) hooks a global
function before or after a stage with `---@stage http.request/<stage>` or
`http.response/<stage>`, by the names `caching`, `secratelimit`, `waitingroom`,
`staticassets`, `secrule`, `secruleset`, `trafficrule` and `router`. A before hook may answer
the request, which skips the stage; an after hook runs once the stage and
the ones after it returned. A script that fails or passes its 50 ms, even
within a Lua pattern, is logged and skipped (the wait for a body the client
sends slowly does not count, the engine bounds it); with `---@on_error block` in it,
the request is answered `503` instead of going on. See
the [szscript README](../staging/src/github.com/sentinez/defense/szscript/README.md).

Error responses (`400/403/404/429/500`) are rendered with `templ` templates
([core/internal/render](../staging/src/github.com/sentinez/core/internal/render/))
that include the `X-Request-ID`; if rendering fails they fall back to plain
text.

### Waiting room

The `waitingroom` stage caps the active visitors of each waiting room of a
namespace on one edge and queues the others; a request goes to the first
room by priority whose expression matches it. Everything lives in the memory of the edge: no Olric,
no Consul, no goroutine.

```mermaid
sequenceDiagram
    participant B as Browser
    participant R as delivery.WaitingRoom
    participant M as space/rooms.Room
    participant Q as queue.Queue
    participant U as Upstream
    B->>R: GET / (cookie sz-room-<id>?)
    R->>R: Rooms.Match: the first room whose expr matches
    R->>M: Admit(req, now)
    M->>M: verify the HMAC of the ticket
    alt valid ticket
        M->>Q: Visit(ticket, now)
    else none or forged
        M->>Q: Enter(now)
    end
    alt admitted
        R->>U: next (the rest of the chain)
        U-->>B: response (+ Set-Cookie of a new ticket)
    else waiting
        R-->>B: 503, Retry-After, X-Queue-Position, page
        loop every refreshInterval
            B->>R: HEAD / (script of the page)
            R-->>B: 503 + X-Queue-Position (position updated in place)
        end
        B->>R: GET / (reload once a response is no 503)
    end
```

| Layer | Where | Role |
|---|---|---|
| Setting | `dmz.edge.v1.Delivery.waiting_rooms` | `types.delivery.v1.WaitingRoomRule`: `id`, `name`, `expr`, `status`, `priority`, `maxConcurrent`, `sessionDuration`, `refreshInterval`, `message`; from `proxy.yaml` (`delivery.waitingRooms`) or the rows of the delivery service (`delivery.waitingroomrules`, set by the central sink); `normalize.NormalizeEdgeSetting` fills 5m and 10s, and the id a room of `proxy.yaml` lacks, derived from its name so that a reload keeps its queue |
| Build | [space/rooms/build.go](../internal/dmz/dmzproxy/space/rooms/build.go) | `rooms.Build`: the `STATUS_ACTIVE` rooms by descending priority (`rulechain.Build`), each with the eval of its `expr`, its parsed durations, `Claim` = 3 × `refreshInterval`; a bad room rejects the whole setting, like a bad limiter |
| Rooms | [space/rooms](../internal/dmz/dmzproxy/space/rooms/) | The `Room`s of a `Space` in their order; `Match` returns the first whose expr matches the request. A reload takes the queue and the HMAC key of the room of the same id from the previous `Space`, and `Apply` only calls `SetLimits` once the new one takes its place, so the line survives a setting change; a room gone, inactive, or of a namespace unloaded or given to another tenant loses it |
| Queue | [common/szruntime/queue](../staging/src/github.com/sentinez/common/szruntime/queue/) | Two counters, `issued` and `admitted`, and `active` (admitted ticket → when it loses its place). A waiting ticket costs nothing: memory grows with the admitted visitors only (at most `maxConcurrent`), and a room takes none when it loads. Expired places are swept on the request path, at most once a second |
| Ticket | cookie `sz-room-<room id>` | `<number>.<hex HMAC-SHA256>` under a random 32-byte key per room, so a restart or another edge does not accept it; `HttpOnly`, `SameSite=Lax`, `Secure` on TLS. Set only for a new ticket, added after the upstream ones (`chains.BeforeResponse`) |
| Stage | [handlers/delivery](../internal/dmz/dmzproxy/handlers/delivery/room.go) | No matching room: `next`, after the evals of the rooms. Admitted: `next`. Waiting: `szhttp.WaitingRoom` |
| Page | [core/internal/render](../staging/src/github.com/sentinez/core/internal/render/) | `waitingroom.templ` compiled once with markers (`pages.go`); a request only copies it and fills the request id, message, position and refresh, without allocating. `503`, `Cache-Control: no-store`, `Retry-After`, `X-Queue-Position` |
| Client | script of the page | Polls `HEAD` every `refreshInterval`: a `503` with `X-Queue-Position` updates the position, anything else reloads the page. Without JavaScript a `<noscript>` meta refresh reloads it. A canvas mini-game (the CC0 gopher sprite of egonelbre/gophers) keeps the visitor company, its best score in `localStorage` |

Admission, in `queue`:

- A newcomer (`Enter`) goes straight in only when nobody waits and a place
  is free; otherwise it takes the next ticket, so nobody jumps the line.
- A visit (`Visit`) first admits waiting tickets in order while places are
  free. A ticket admitted that way has `Claim` (3 refreshes) to come back;
  an admitted visitor that comes back keeps its place for `sessionDuration`
  after its last request.
- A ticket whose place expired enters again as a newcomer, at the end.
- `SetLimits` applies a new `maxConcurrent` at once: a lower one admits
  nobody until enough places expire.

Limits: the line is per edge and in memory (a restart or another edge starts
a new one); a client dropping the cookie takes a new ticket per request, so
pair the room with a rate limiter; cache hits (`caching`) are served before
the room; the `HEAD` poll that sees the visitor admitted reaches the
upstream once before the reload.

## 3.5 `proxy.yaml` configuration

The YAML file has a root key `setting`; it is converted to JSON and then
`protojson.Unmarshal`-ed into `edgepb.Setting`
([pkg/apps/edge/yaml/config.go](../pkg/apps/edge/yaml/config.go)).
Field names therefore follow the proto's **JSON camelCase** and enums are
written as strings. Full example:
[cmd/szedge/v1/proxy.yaml](../cmd/szedge/v1/proxy.yaml).

```yaml
setting:
  metadata:
    tenantId: tnt_acme           # id of this proxy.yaml (default tnt_default: local only, not synced)
  ingress:
    resource:
      name: badcheese              # display name
      namespace: badcheese         # served at badcheese.<SZ_EDGE_DOMAIN>
      domain: badcheese.is.s6z.io.vn # custom domain (optional with a namespace)
      id: rsrc_shop                # id of the resource (default derived from the namespace)
      locations:
        - location: /api           # prefix to match
          proxyRewrite: /          # replaces the prefix before forwarding (default = location)
          proxyPass:
            - server: api.example.com
              protocol: PROXY_PROTOCOL_HTTPS   # or PROXY_PROTOCOL_HTTP
              maxConns: 128                    # connections at most (default SZ_UPSTREAM_MAX_CONNS)
          balanceStrategy: BALANCE_STRATEGY_ROUND_ROBIN
          proxySetHeaders:
            X-Real-IP: $remote_addr
  security:
    ruleset:                # rulesets of the namespace
      status: STATUS_ACTIVE
      provider: PROVIDER_OWASP   # PROVIDER_OWASP (default) | PROVIDER_MANAGED
      crs:                       # OWASP CRS, one configuration per namespace
        mode: ENGINE_MODE_ON       # ENGINE_MODE_OFF | ENGINE_MODE_DETECTION_ONLY | ENGINE_MODE_ON
        version: CRS_VERSION_V4_17_0   # CRS_VERSION_V4_16_0 | CRS_VERSION_V4_17_0; unset = latest
        paranoiaLevel: 1           # 1 (fewest false positives) .. 4 (strictest)
        detectionParanoiaLevel: 2  # log up to this level, block up to paranoiaLevel; 0 = same
        threshold:                 # anomaly score needed to block, 0 = CRS default (5 / 4)
          inbound: 5
          outbound: 4
          earlyBlocking: true
        categories:                # enabled rule groups, empty = all
          - CATEGORY_RCE           # 932
          - CATEGORY_XSS           # 941
          - CATEGORY_SQLI          # 942
        request:
          bodyAccess: true         # inspect request bodies
          bodyLimitBytes: 13107200 # 12.5 MiB with the files, 0 = default
          allowedMethods: [GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS]
          # allowedContentTypes: [application/json]   # empty = setup.conf value
        exclusions:                # false-positive tuning
          - tags: [attack-sqli]    # skip the SQLi rules under /api/search
            expr:                  # same syntax as secrules
              orCondition:
                - rules:
                    - condition:
                        source: FIELD_SOURCE_PATH
                        operator: OPERATOR_PREFIX
                        value: /api/search
          - targets:               # no expr = whole namespace
              - ruleId: 942100
                variable: ARGS:password
        overrides:                 # per-rule state
          - id: 920420
            state: RULE_STATE_DISABLED        # removed under /webhook only
            expr:
              orCondition:
                - rules:
                    - condition:
                        source: FIELD_SOURCE_PATH
                        operator: OPERATOR_PREFIX
                        value: /webhook
          - id: 942430
            state: RULE_STATE_DETECTION_ONLY  # logged, never counted
          - id: 942130
            state: RULE_STATE_ENABLED         # forced on above paranoiaLevel
      # managed:                 # with provider: PROVIDER_MANAGED
      #   mode: ENGINE_MODE_DETECTION_ONLY
    secrules:                   # SecRules
      - name: "Block /block"
        status: STATUS_ACTIVE
        expr:
          orCondition:
            - rules:
                - condition:
                    source: FIELD_SOURCE_PATH
                    operator: OPERATOR_EQ
                    value: "/block"
        action:
          type: SECURITY_ACTION_TYPE_BLOCK
    limiters:
      - timeWindow: 5s
        maxRequests: 500
        timeout: 5s
  delivery:
    cdn:
      - rule:
          name: cache GET
          status: STATUS_ACTIVE
          expr: { orCondition: [ { rules: [ { condition: { source: FIELD_SOURCE_METHOD, operator: OPERATOR_EQ, value: GET } } ] } ] }
  personal: {}
```

Notes:

- `security.ruleset` is a `types.security.v1.Setting`
  ([setting.proto](../api/proto/sentinez/types/security/v1/ruleset_setting.proto)):
  `status`, `provider`, the OWASP CRS block `crs` (`Crs`) and the
  `managed` ruleset (`Managed`). The edge runs the CRS when
  `provider` is `PROVIDER_OWASP` or unset; `PROVIDER_MANAGED` is not loaded
  yet. In `crs`, `version` picks the embedded rule files
  (both ship every group, but v4.16.0 has no `DATA_LEAKAGES_RUBY`). An
  unset version is the latest one. A `threshold` of 0, or none, is the
  default of the CRS, 5 inbound and 4 outbound: one critical match blocks a
  request. `paranoiaLevel` and
  `detectionParanoiaLevel` are limited to 0–4; rule IDs in `exclusions` and
  `overrides` must be in 900000–999999.
- With `request.bodyAccess`, a body is read in the format of its
  `Content-Type` (form, multipart, JSON, XML) and one the WAF cannot parse is
  refused with a `400`, as is a form or a JSON document of more than 1000
  arguments, which Coraza would not inspect whole (rules 200002, 200003 and
  200005, only logged in `ENGINE_MODE_DETECTION_ONLY`).
- The WAF inspects 128 KiB of body at most, whatever `bodyLimitBytes`: the
  rules take about 9 ms of CPU per KB with every category. More is refused
  with a `413` before the CRS reads it (rule 200022), as is a JSON document
  of more than 256 KiB once each value is named by its whole path (rule
  200023). The content of the files of a multipart body does not count, its
  fields and part headers do; a file sent as the raw body does count. In
  `ENGINE_MODE_DETECTION_ONLY` the request passes, logged, and its body is
  not inspected further.
- A multipart body of more than 1000 parts is refused with a `400` (rule
  200024): Coraza writes a temporary file for each one with a file name. In
  `ENGINE_MODE_DETECTION_ONLY` the request passes, logged, and its body is not
  inspected.
- A query of more than 1000 arguments is refused with a `400` the same way
  (rule 200004), whatever the `categories` and with or without
  `request.bodyAccess`.
- `exclusions[].expr` and `overrides[].expr` limit the entry to the requests
  matching the expression; without one it applies to the whole namespace.
  They are translated to SecLang, so the `BODY`, `JA4`, `TLS`, `TLS_GROUP` and
  `TLS_PQC` sources are refused.
- `categories` values map 1:1 to the CRS files: request groups
  `COMMON_EXCEPTIONS` (905), `METHOD_ENFORCEMENT` (911), `SCANNER_DETECTION`
  (913), `PROTOCOL_ENFORCEMENT` (920), `PROTOCOL_ATTACK` (921),
  `MULTIPART_ATTACK` (922), `LFI` (930), `RFI` (931), `RCE` (932), `PHP`
  (933), `GENERIC` (934), `XSS` (941), `SQLI` (942), `SESSION_FIXATION`
  (943), `JAVA` (944); response groups `DATA_LEAKAGES` (950),
  `DATA_LEAKAGES_SQL` (951), `DATA_LEAKAGES_JAVA` (952), `DATA_LEAKAGES_PHP`
  (953), `DATA_LEAKAGES_IIS` (954), `WEB_SHELLS` (955), `DATA_LEAKAGES_RUBY`
  (956). All are prefixed with `CATEGORY_`. The response groups see the
  bodies only when `categories` names one of them; an empty list runs them on
  the status and the headers. The edge then holds every `text/plain`,
  `text/html` and `text/xml` response until its end, 4 MiB at most (a longer
  one is streamed uninspected), and inspects its first 512 KiB: the first byte
  is later, and a page the upstream streams arrives at once. Other types,
  `text/event-stream` included, and compressed bodies are not inspected.
- `overrides[].state`: `RULE_STATE_DISABLED` can be scoped with an `expr`;
  `RULE_STATE_DETECTION_ONLY` and `RULE_STATE_ENABLED` always apply to the
  whole namespace.
- Rules are written directly in their runtime types (`SecRule`, `cdn.Rule`,
  `Expression`): `source/operator/status` take the enum names, an unknown
  one fails the parse. `NormalizeEdgeSetting` turns the number and bool
  `value`s into strings and generates the missing IDs `srule_<uuid>` /
  `cond_<nanoid>`.
- Variables supported in `proxySetHeaders`
  ([core/szhttp/variable](../staging/src/github.com/sentinez/core/szhttp/variable/variable.go)):
  `$host`, `$remote_addr`, `$scheme`, `$request_uri`,
  `$proxy_add_x_forwarded_for`. They only work when the **whole value** is
  one variable; any other string containing `$` makes routing fail. Invalid
  header keys (RFC 7230) are dropped with a warning. `$remote_addr` is
  `RequestIP()`. `$proxy_add_x_forwarded_for` is the peer of the
  connection alone, unless the peer is a trusted proxy
  (`SZ_TRUSTED_PROXIES`): then the incoming `X-Forwarded-For` (or the
  client of `X-Real-IP`) followed by the peer. A chain the client sends
  itself never reaches the upstream.
- The edge always adds `X-Forwarded-Prefix: <location>`.

## 3.6 Routing

[internal/dmz/dmzproxy/space/routes/routes.go](../internal/dmz/dmzproxy/space/routes/routes.go):

- `Build(server)`: the `Table` of a namespace. It copies locations, skips
  (with a warning) those without `proxyPass`, filters valid headers, sets the
  default `proxyRewrite`, and **sorts by `location` length, descending**, for
  nginx-style longest-prefix matching.
- `Table.Match(ctx)`: finds the first location
  that matches the path **on a segment boundary** (`/api` matches `/api` and
  `/api/x` but not `/apix`; a location ending in `/` matches any path under
  it), sets the new path to `rewrite + (path − location)` without doubling
  the `/` between them, sets headers, and returns the next upstream of
  `proxyPass`, **round robin** (per location, atomic counter; the only
  `balanceStrategy`, also used when it is unspecified).

Examples:

| location | proxyRewrite | Request path | Forwarded path |
|---|---|---|---|
| `/` | `/` | `/about` | `/about` |
| `/api` | `/v1` | `/api/users` | `/v1/users` |
| `/api` | `/` | `/api/users` | `/users` |
| `/api` | `/` | `/api` | `/` |
| `/api` | `/v1/` | `/api/users` | `/v1/users` |
| `/api` | — | `/apix` | not matched by `/api` |

Each load builds the proxies of a namespace
([internal/dmz/dmzproxy/space/upstream](../internal/dmz/dmzproxy/space/upstream/upstream.go)), one per
`upstream.server` and protocol (a server behind an HTTP and an HTTPS
location is dialed with the protocol of each), via `server.AcceptReverse(target, opts)`.
`opts.TLS` is the upstream TLS of the setting (below), nil without one;
`opts.MaxConns` bounds the connections to the upstream, the idle ones kept
included: the `max_conns` of the upstream (the first one of its server and
protocol), else `SZ_UPSTREAM_MAX_CONNS` (`256` unset).

A proxy belongs to its namespace, never shared with another one: the
requests of a namespace take no connection another one waits for. So the
namespaces routing to the same origin each open up to their bound to it; size
the origin for the sum, or lower the bound. `opts.Conns` bounds the
connections to all the upstreams of a tenant together
([Quota of a tenant](#quota-of-a-tenant)). A reload keeps the proxies of the
upstreams that did not change (same server, protocol and bound, without an
upstream TLS of the setting), with their connections; the others are made
again, and the idle connections of those a reload or an unload leaves out are
closed (`ReverseProxy.CloseIdleConnections`), rather than left to their idle
timeout.

- Hertz (`proxyhz.ReverseProxy`): two clients (TLS / plain), each bounded
  to `MaxConns` (`WithMaxConns`): a request waits 5s for a free connection
  (`WithMaxConnWait`), then fails with `502`; the director
  rewrites the URI with `JoinURLPath` and sets `Host` to the upstream host.
  Requests with `Upgrade: websocket` go to `WSReverseProxy`, which builds
  the target (`upstream + URI`) per request. It checks the handshake of the
  client before dialing, sends the upstream the headers of the request (the
  ones the edge set included, the peer appended to `X-Forwarded-For`), and
  closes the upstream connection with the request. An upstream that does not
  answer gives `502`.
- `net/http` (`httpx.ReverseProxy`, used by the `Quic` and `Standard`
  engines): `httputil.NewSingleHostReverseProxy` with the given
  `http.RoundTripper` (`network.StandardTransporter(opts)`, 30s dial
  timeout, `MaxConnsPerHost` the bound and as many idle connections kept,
  so a burst reuses the ones of the last; past the bound a request waits
  until its context is done. The `Quic` engine uses
  `network.NewAltSvcTransport(opts)`: that transport over TCP, HTTP/3
  with a TLS 1.3 clone of `opts.TLS`, multiplexed on one connection).
  It writes to the response writer of the context (3.3), which records the
  status, captures or holds the body for the stages asking for it;
  `Unwrap` keeps `Flush`/`Hijack` reachable for streaming and upgrades.

Both remove the hop-by-hop headers and the ones the client names in
`Connection`, but never a header the edge set on the request
(`X().SetHeaders`): `szhttp.ConnectionWithout` takes it out of `Connection`
first.

An upstream is never dialed at an address none has: link-local (the cloud
metadata service), unspecified, multicast (`szhttp.UpstreamGuard`, the `Guard`
of `szhttp.UpstreamDial`). `SZ_UPSTREAM_DENY` adds CIDRs, or `private` for
loopback and the private networks, which an edge shared by tenants should
set. The address is checked as resolved, on TCP, HTTP/3, websocket and
passthrough, so a name changing its address (DNS rebinding) is refused too;
the request gets `502`.

### TLS modes

`ingress.resource.tls_mode` (`edgepb.TlsMode`, tenant column `tls_mode`)
says how the edge carries the TLS of a domain to its origin:

| Mode | Edge | Upstream |
|---|---|---|
| `UNSPECIFIED` (default) | Terminates TLS, runs the chain | The `protocol` of each upstream |
| `TERMINATE` | Terminates TLS, runs the chain | `http://` for every upstream; no upstream TLS is built |
| `REENCRYPT` | Terminates TLS, runs the chain | `https://` for every upstream, with the upstream TLS below |
| `PASSTHROUGH` | Forwards the TCP stream untouched, no HTTP | The upstream servers on port `443` |

`targetOf` maps the mode, or else the upstream, to a protocol and builds
the target URL.

**Passthrough** is decided on the TCP listener, before any handshake
([pkg/network/passthrough.go](../pkg/network/passthrough.go)). With
`WithPassthrough(fn)`, `StdListen` accepts on its own (`sniRouter`) and
reads the client hello of each connection in its own goroutine
(`peekServerName`: a `tls.Server` over a tee of the conn, stopped by
`GetConfigForClient` once it has the SNI; 10s timeout).

- `fn` (`Registry.Passthrough`) resolves the SNI to the upstream addresses
  of the namespace (`Space.Passthrough`, each server once, in
  location order). Those connections are dialed in order (first that
  answers, 10s each) and piped both ways, with half-close.
- An upstream that leads back to the edge (its own domain or address, also
  through NAT or a load balancer) would loop: the client hello comes back
  with the same random, so a hello already being passed through is closed
  (logged) instead of dialed again.
- Any other connection (a terminated name, no SNI, not TLS) is handed to
  `Accept` with the bytes read replayed (`StdConn.pending`), so the TLS
  server, JA4 and the connection id see it as before.
- `Close` of the listener closes the piped connections and waits for the
  router's goroutines.

Limits: no SecRule, rate limit, CDN or request log for a passthrough
domain; TCP only (a QUIC handshake falls back to TCP); port 443 fixed. The
edge refuses to terminate such a domain: its QUIC handshake fails with
`unrecognized_name`, a request coalesced from another domain, or on a
connection made before the switch to passthrough, gets `421` from
`domain`.

### Bandwidth of the connections

With `SZ_DATAPLANE_URI` set, the edge tells its dataplane the resource of
each connection, at the TLS handshake (`configForClient`), once the QUIC one is
done, or when it passes the connection through, and then that it closed; the
dataplane counts the bytes
([5.1](05-dataplane-ebpf.md#51-bandwidth-of-a-resource)). A connection of a
setting without a resource id is not told.

The bandwidth is counted by **connection id**: 64 random bits the edge draws
when a connection opens, TCP or QUIC. It is not the Connection ID of the QUIC
packets, and the client never sees it. The kernel only knows the address of a
packet, so it counts by `ip:port`; the dataplane adds up the addresses of an
id.

```mermaid
flowchart TB
    tcp["TCP :443<br/>network.StdListener"]
    udp["UDP :443<br/>network.QuicListener (quic-go)"]
    tcp --> sni{{"Domain in PASSTHROUGH mode?<br/>(SNI)"}}
    sni -- "yes" --> passed["passed<br/>SNI → namespace"]
    sni -- "no" --> hello
    udp --> hello["configForClient<br/>SNI → namespace"]
    hello -- "accepted" --> term["flowTracker.follow"]
    hello -- "unknown or blocked" --> refused["Handshake refused,<br/>not told"]
    hello -- "accepted" --> chain["TLS or QUIC handshake,<br/>middleware chain (3.4)"]
    passed --> origin["Tenant origin"]
    passed --> tracker
    term --> tracker["flowTracker<br/>open connections, own goroutine"]
    tracker -- "TrackConnections:<br/>connection id, client ip:port,<br/>TCP or QUIC, resource, tenant,<br/>ids of the closed ones" --> dataplane["szdataplane"]
```

**QUIC over UDP.** UDP has no connection the kernel knows of, and QUIC encrypts
what it carries. Neither side needs more than it has: the kernel sees the
addresses and the size of every datagram, the edge the name the client asks
for. The address and port of the client is where they meet, and the edge says
which connection it belongs to:

```mermaid
sequenceDiagram
    participant C as Client (HTTP/3)
    participant K as tcx, maps
    participant Q as szedge (quic-go)
    participant D as szdataplane

    C->>K: UDP: Initial (ClientHello)
    K->>K: key = client ip:port, UDP
    K->>K: not in flows: add to pending
    K->>Q: datagram
    Q->>Q: ConnContext: a context that lives as long as the connection
    Q->>Q: configForClient: SNI → resource
    Q->>Q: handshake done: the address is not forged
    Q-)D: TrackConnections: id, client ip:port, QUIC, resource, tenant
    D->>K: add the key to flows, take what pending held
    loop while the connection is open
        C->>K: encrypted datagrams
        K->>K: flows: add the size of the IP packet
        K->>Q: datagram
        Q->>K: datagrams, merged by GSO
        K->>K: flows: add skb size + headers of each datagram
        K->>C: datagrams
    end
    opt the client moves to another network
        C->>K: datagrams from a new ip:port
        K->>K: new key, not in flows: add to pending
        K->>Q: datagram
        Q->>Q: quic-go validates the address, RemoteAddr changes
        Q-)D: TrackConnections: same id, new ip:port
        D->>K: add the new key to flows, take what pending held
    end
    Q->>Q: closed: the context ends, the edge forgets it
    Q-)D: TrackConnections: the id, closed
    Note over D: forgets the key after 5 s without a packet
```

- **Nothing is decrypted.** The eBPF programs read the IP and UDP headers only.
  The QUIC headers, acknowledgements, retransmissions and padding are part of
  the datagrams, so they are counted.
- **One connection, one resource.** A client socket keeps its port for the connection,
  and a request for another host gets `421`, so every stream of the connection
  is of the same resource.
- **Merged datagrams.** quic-go hands the kernel several datagrams at once
  (UDP GSO), which tcx sees as one `skb` with one IP and one UDP header. The
  program adds those of the others: `skb->len - 14 + (gso_segs - 1) × (IP +
  UDP headers)`. GRO, on the way in, is counted the same way.
- **One socket, several connections.** A client may open several QUIC
  connections from one UDP socket. They have one key, so the edge tells the
  oldest one only, and the next one when it closes (`flowTracker.peers`). Of two
  TCP connections of one key the newest is told: the client dropped the other.
- **The end of the connection.** UDP has no FIN. The edge learns it from the context
  of the quic-go connection (`network.HelloConn`), and tells the dataplane. A
  key it is told nothing of is taken for closed after 3 minutes without a packet.
- **Forged addresses.** A QUIC connection is told once it is accepted
  (`ClientConn.OnOpen`): a ClientHello alone may come from a forged address, and a
  flood of them would fill the dataplane. `pending` has what it carried before.
- **Connection migration.** A client that changes network goes on with the
  same connection from another address. Every 5 s, and when a connection
  closes, the edge compares `quic.Conn.RemoteAddr` with the address it told
  (`flowTracker.followMoves`), and tells the new one with the same id. What
  came from it meanwhile is in `pending`, so it is counted. quic-go changes the
  address only once it validated it: a forged one takes no bandwidth.
- **Limits.** An address the client left between two looks is missed, and so is
  what `pending` dropped, being full. The Connection ID of the packets is not
  used: the ones to the client carry an ID the client chose, often empty.

### Upstream TLS (custom CA, mTLS)

`certificates.UpstreamTLS` ([internal/dmz/dmzproxy/space/certificates/upstream.go](../internal/dmz/dmzproxy/space/certificates/upstream.go))
builds the `tls.Config` the namespace dials its HTTPS upstreams with, from
`ingress.tls`:

- `upstream_cas` (CA certificates of usage `UPSTREAM`): the `RootCAs`, in
  place of the system ones.
- `upstream_certificates` (usage `UPSTREAM_CLIENT`, with key): the client
  certificate (mTLS), picked with `certs.PickClient` and sent with the chain
  of its issuers.

Both are opened with `SZ_DATA_KEY`. TLS 1.2 at least. Without either the
config is nil (the system roots, no client certificate). It fails closed:
when the key is missing or a certificate does not open, the setting is
rejected (3.7): the namespace keeps the setting it runs, or is not served,
so its upstreams are never dialed without the CAs or the client
certificate it asks for.

## 3.7 Spaces

[internal/dmz/dmzproxy/space](../internal/dmz/dmzproxy/space/) keeps what the
edge runs, and has a package per domain:

| Package | Contents |
|---|---|
| `space` | `Space`, what a namespace runs, its `Builder`, and the `Registry` loading, swapping and unloading the spaces |
| `space/sources` | The settings by where they come from: `proxy.yaml`, `szctl`, centraldata (3.8) |
| `space/central` | `Sink`, run by the leader: the tables of centraldata, as settings |
| `space/directory` | Who holds each namespace and custom domain, and the settings waiting for one |
| `space/tenant` | What a tenant may take of the edge, and takes |
| `space/certificates` | The sealed certificates of a setting |
| the others | One per part of a `Space`, listed below |

`space.Registry` maps each **namespace**
(`ingress.resource.namespace`, a DNS label; a setting without one, stored
before it, is keyed by its `ingress.resource.domain`, lower case, no
trailing dot) to its `Space`, which owns all the edge runs for it.

A host resolves to its namespace (`Registry.Namespace`, `space/directory/hosts.go`):

- `<namespace>.<SZ_EDGE_DOMAIN>` (one label before the edge domain) →
  `<namespace>`, when a resource holds it;
- else the custom domain of a loaded setting (`ingress.resource.domain`)
  → its namespace. A domain belongs to one namespace: a second setting
  claiming it is not loaded (logged); a setting that changes its domain
  releases the old one.

  The names under `SZ_EDGE_DOMAIN` are the namespaces': a custom domain
  under it is not loaded, but the one of a setting without a namespace,
  served only while no resource holds the namespace it names. The internal
  domains are served with the certificate of
  `--cert_file` (a wildcard `*.<SZ_EDGE_DOMAIN>`); the certificate of a
  resource is served for its custom domain only (`Registry.GetCertificate`).

A `Space` ([space.go](../internal/dmz/dmzproxy/space/space.go)) is
built from one setting and never changed after: a reload builds another one
and puts it in its place, an unload deletes it. Two namespaces share nothing
but the edge itself, so loading, unloading or filling one leaves the others
as they are.

| Field of `Space` | Package | Contents |
|---|---|---|
| `Setting` | | The normalized setting, rebuilt from the synced ones (3.8) |
| `Routes` | `routes` | Sorted locations |
| `Upstreams` | `upstream` | The reverse proxies, by upstream server and protocol (3.6) |
| `Passthrough` | | The upstream addresses in passthrough mode, in place of the proxies |
| `Cert` | | The certificate of the custom domain, checked against that domain; none in passthrough mode |
| `Scripts` | `scripts` | The Lua programs of the hooks |
| `SecRules` | `secrules` | Compiled `Entry{Eval, Rule}`, active only, sorted by priority |
| `Limiters` | `secratelimits` | The limiters, with their counters |
| `WAF` | `secrulesets` | The WAF instance |
| `CDNRules`, `TrafficRules` | `cdnrules`, `trafficrules` | The CDN and traffic rules, sorted by priority |
| `Rooms` | `rooms` | The waiting rooms, with their queues |
| `Clients`, `Ranges`, `Classical` | `blocklist` | What the TLS handshake refuses: the clients the limiters block, the ranges of the IP block rules, and whether the clients without a post-quantum key exchange are blocked |

- **One `Space` per request.** `domain` looks it up once and pins it on the
  request; a request that a reload overlaps ends on the setting it started
  with. The handshake looks it up by the server name.
- **A reload keeps what is running**: the counters of the limiters (same rule
  id, limit and window), the clients they block, the queues and keys of the
  waiting rooms (same id), the warm Lua states and the connections to the
  upstreams. Building changes nothing of the `Space` in place, so a setting
  that fails, or is only checked (`Registry.Check`), leaves no trace.
- **Another tenant starts anew**: when a namespace is given to another
  tenant, nothing of the previous one is taken over.

The CDN cache is the one store the namespaces share: each tenant has its keys
and a share of it (see [04-rule-engine.md](04-rule-engine.md#44-cdn-rules)).

### Quota of a tenant

The spaces of a tenant share one `Tenant`
([tenant.go](../internal/dmz/dmzproxy/space/tenant/tenant.go)), so its domains
add up: more of them do not raise what it may take. A setting without a
`metadata.tenantId` of its own (none, or `tnt_default`) counts by namespace.
The quotas are the same for every tenant, set by the env of the edge, and each
edge counts on its own.

| Env | Bounds, for each tenant on each edge | Unset | Past it |
|---|---|---|---|
| `SZ_CDN_CACHE_SHARE` | Percent of `SZ_CDN_CACHE_SIZE`, with `memory://` | 25 | The tenant evicts its oldest entries |
| `SZ_TENANT_MAX_REQUESTS` | Requests served at once | no limit | `503` with `Retry-After: 1`, and a warning in the log at most every 10s |
| `SZ_TENANT_MAX_UPSTREAM_CONNS` | Connections to its upstreams, the idle ones, the WebSockets and the passthrough included | no limit | An idle one is closed to make room; when none is, `502`, and a passthrough connection is closed. A warning in the log at most every 10s |
| `SZ_TENANT_MAX_ROOM_PLACES` | Sum of `maxConcurrent` of the active waiting rooms | 1,000,000 | The setting is not loaded |
| `SZ_TENANT_MAX_LIMITERS` | Active rate limiters | 500 | The setting is not loaded |

- **Requests.** `domain` counts a request from the moment its `Space` is known
  until the chain returns. On the standard and QUIC engines the response is
  sent by then, so a long one (a download, server-sent events, a WebSocket)
  keeps its place until it ends. Hertz sends the response after the chain: it
  counts neither the time a slow client takes to read it, nor a WebSocket once
  upgraded.
- **Connections.** Each dial takes a place before it starts, and the connection
  gives it back when it is closed (`szhttp.DialIn`, the `Conns` of
  `szhttp.UpstreamDial`): TCP and HTTP/3 on every engine, WebSocket and
  passthrough. A tenant with no place left closes its idle connections, one
  upstream after another until there is room (`Tenant.Acquire`), so an upstream
  it used before does not keep out the next one. A request that finds no room fails at once, while one past
  `SZ_UPSTREAM_MAX_CONNS` waits: set the quota above `SZ_TENANT_MAX_REQUESTS`,
  so that the requests alone never reach it.
- **Settings.** A setting past the quota is refused before any of it is built
  ([tenants.go](../internal/dmz/dmzproxy/space/tenant/tenants.go)): the namespace
  keeps the `Space` it runs, or is not served if it runs none. The setting is
  `WAITING` with the reason (`szctl get settings`), and loads by itself once
  the tenant takes less. `szctl` refuses to store one (`RESOURCE_EXHAUSTED`).
- **Order.** The quota goes to the settings loaded first. When the settings of
  a tenant are over it together, two edges may serve different ones.

## 3.8 Cluster (Olric)

[pkg/cluster](../pkg/cluster/):

- `NewCluster` creates Olric with the `local` config. If the config is
  `Clustered()` (both `SZ_MEMBERSHIP_ADDRESS` and `SZ_DISCOVERY_ADDRESS`
  are set), it sets `Peers` and binds memberlist to the discovery address.
- Olric itself binds `SZ_OLRIC_ADDRESS`, the port centraldata publishes
  to, and names the node after its IP. Unset, a lone edge binds
  `127.0.0.1:3320`, out of reach; a clustered one a private IP of the
  host on 3320 ([bind.go](../pkg/cluster/bind.go)). An unspecified host
  (`0.0.0.0`, `::`, empty), here and in `SZ_DISCOVERY_ADDRESS`, takes a
  private IP too: left to Olric, it would fall back to a public IP on a
  host without a private one, so the edge fails to start instead. A
  public IP set explicitly is bound, with a warning.
- The port takes the password of `SZ_OLRIC_PASSWORD`
  ([secure.go](../pkg/cluster/secure.go)): without it a client reads and
  writes the DMaps. Olric hands the password to its own client, so the
  nodes of a cluster and the subscriber of each edge authenticate too;
  centraldata publishes with it. The memberlist gossip is encrypted and
  authenticated with `SZ_GOSSIP_KEY` (AES-GCM): a node without the key
  cannot join. Each one left unset is warned about. Olric serves no TLS
  and sends the password in clear: keep the port on a private network, or
  behind a TLS proxy for `olrics://` (see
  [2.3](02-getting-started.md#23-environment-variables)).
- Olric has no compare-and-swap, so it must not hold state a leader
  writes; that goes to Consul, where the writes are fenced (see below).
- `Cluster.Ready()` is closed once Olric accepts connections, clustered or
  not, and `Cluster.Node()` names the process (`<hostname>-<6 chars>`).
- `NewCluster(conf, lrus...)` bounds the DMaps of `lrus` to `MaxInuse`
  bytes per node, evicting the least recently used entries
  ([dmap.go](../pkg/cluster/dmap.go)): the DMap `sz.cdn` of the CDN cache,
  `SZ_CDN_CACHE_SIZE` MiB per node, used when `SZ_CDN_CACHE_URI=olric://`
  (see
  [4.4](04-rule-engine.md#44-cdn-rules)).

### Syncing memory between edges

`cluster.SyncMap[T]` ([syncmap.go](../pkg/cluster/syncmap.go),
[syncmap_run.go](../pkg/cluster/syncmap_run.go)) keeps a map of proto
values the same on every edge of the cluster, without putting Olric on the
request path. Measured on one node, an embedded Olric `Get` takes ~500 ns
against ~20 ns for a `sync.Map` `Load` (~1.3 µs against 2 ns on a hot key
read in parallel), and a key owned by another node costs a network round
trip on top.

| Operation | What it does |
|---|---|
| `Load`, `Range` | Read the local `szsync.Map` only: lock-free, never Olric |
| `Store(ctx, key, v)`, `Delete(ctx, key)` | Apply locally, `Put` the record in the DMap `<name>`, then `Publish` it on the Olric PubSub channel `sentinez.sync.<name>` |
| `Start(ctx)` | Wait for `Cluster.Ready()`, subscribe, then load the whole DMap (`Scan` + `Get`) |
| every 30s | Reconcile: take the DMap records newer than the local ones, write back the local ones the DMap lacks, holds older or without all their parts |
| `Close()` | Stop syncing; the local values stay |

- **Ordering.** Each write is a record `{version, origin, deleted,
  payload}`. `version` comes from a hybrid logical clock: wall nanoseconds
  that never go back and move past every version the node applied, so a
  node's next write orders after what it saw even with clock drift. Ties
  break on `origin` (the node). A record applies only if it is newer:
  last writer wins, and every node converges to the same value.
- **Lost messages.** Olric PubSub is at most once: a node that is not
  subscribed (restart, partition) misses the message. `Start` subscribes
  before it loads, so nothing written in between is lost, and the periodic
  reconcile repairs the rest, within 30s.
- **Concurrent writes.** Two nodes writing a key at once may leave the
  older record in the DMap (the `Put`s race); the reconcile of the node that
  holds the newer one writes it back.
- **Deletes** are tombstones: kept 24h in the DMap (`EX`) and locally, so an
  older value cannot come back.
- **Writes before `Start`** stay local; the first load shares them.
- **Large values** are stored in parts
  ([syncmap_parts.go](../pkg/cluster/syncmap_parts.go)): an entry of Olric
  must fit its table of 1 MiB. The parts are written first, under keys with
  the version of the record, and the reconcile deletes those of the replaced
  values. The table is not larger because Olric has one size for all its
  DMaps, `sz.cdn` included, and a table per partition: with data in every
  partition of one DMap, 1 MiB tables take 262 MiB of Go heap, 4 MiB ones
  1045 MiB.

What it is not for: counters (two increments at once lose one: use
Olric `Incr` instead), and state that must be strictly ordered across nodes
(clock drift beyond the HLC bound can reorder concurrent writes): that goes
to Consul with fencing.

`OnChange(fn(key, prev, next))` reports each change of a key on the node,
whether written there, received or reconciled; `prev`/`next` is `nil` when
the key had or has no value. Calls are serialized in the order changes
apply. Inside `fn`, `Origin(key)` returns the node that wrote the change
and whether it is this one (the debug logs of the centraldata map tell
"written here as the leader" from "synced from the leader <node>").

### Settings between edges

A `Space` (routes, reverse proxies, CDN rules, SecRules, limiters, WAF)
holds compiled values that cannot cross the network (`coraza.WAF`, proxies
with their transports, limiters with their counters). So the edges sync
the **source**, the raw `edgepb.Setting`, and each node compiles its own
spaces from it ([internal/dmz/dmzproxy/space/sync.go](../internal/dmz/dmzproxy/space/sync.go)):

- `Registry` holds a `SyncMap` `sentinez.dmz.edge.settings` keyed by
  `metadata.tenant_id`, the id of the `proxy.yaml`. A setting without one is
  loaded on its edge only, with a warning, and so is one with the default
  `tnt_default`: that id is for local use only (a dev edge, a single
  edge), never for a setting meant to reach the cluster. A resource without
  `ingress.resource.id` gets one derived from its namespace
  (`normalize.ResourceId`: `rsrc_` and 32 hex digits of its SHA-256),
  the same on every edge, so the events of two such resources stay apart.
  The request context starts with `tnt_default` / `rsrc_default`
  (`szhttp.NewBaseContext`); `DomainBased` replaces them with the ids of
  the setting, so only a request rejected before it is logged with them.
- `Registry.Sync(ctx, server, local...)` starts the map (waits for Olric,
  loads the cluster's settings), then shares `local`. `SyncMap.Store`
  skips a value equal to the one it holds (same deterministic encoding), so
  a restart does not make every edge rebuild it.
- On each change (`OnChange`), the node normalizes a copy
  (`normalize.NormalizeEdgeSetting`) and rebuilds the `Space` of its
  namespace (`ingress.resource.namespace`, else `domain`), which requests still route by. A namespace
  that changed name, or a deleted resource, is unloaded first.
- The new `Space` is built in full before it takes the place of the previous
  one, in one atomic store. When a part of it fails (proxies, secrules,
  scripts, limiters, WAF, certificate; logged with every error), the
  namespace keeps the `Space` it runs, or is not served (`403` at
  `DomainBased`) if it runs none: it never runs with a security part missing
  or a mix of two versions. A server
  certificate that is not valid now (expired, or of another domain) is the
  exception: it is logged and the rest is loaded without it, so its expiry
  holds back no change of the resource, and the custom domain gets the
  certificate of `--cert_file`, if any.
- A namespace belongs to one resource: a second resource claiming it is
  not loaded (logged), and cannot unload it. A setting refused because its
  namespace or its custom domain is held waits for it
  (`space/directory/unserved.go`): it is loaded once the holder releases it,
  so the order two resources exchange a domain in does not matter. So does one over
  the [quota of its tenant](#quota-of-a-tenant).
- A request reads the local map of spaces once, at `domain` (~20 ns); Olric
  is never on the request path.

Rate-limiter counters and JA4 fingerprints are not synced: each edge limits
its own share of the traffic, and a TLS connection only lands on one edge.

### Zone leader election

[pkg/cluster/leader](../pkg/cluster/leader/) elects the one edge that leads
its zone (`SZ_ZONE`). Olric is not used for this: its own docs call its
locks approximate (a lock lives on one partition owner, with no replica or
quorum by default and no monotonic token), so they cannot guarantee a single
leader. The election goes through a Consul session lock instead, which
Consul serves from its Raft log.

| Configuration | Behavior |
|---|---|
| `conf.Clustered()` + `SZ_CONSUL_URI` + `SZ_ZONE` | Campaigns on the Consul key `sentinez/dmz/edge/leader/<zone>`; the zone is lowercased like the `szrand` id prefix, so `SGN` and `sgn` share one key |
| `conf.Clustered()` without `SZ_CONSUL_URI` | Startup fails (`errNoConsul`): a cluster never runs without an election |
| `conf.Clustered()` without `SZ_ZONE` | Startup fails (`errNoZone`) |
| Not clustered | Standalone, Consul or not: the node leads at once (term 1) and never loses. What it does as the leader (the centraldata it writes to its own Olric) reaches no other edge, so it never takes the lock of a zone from a cluster |

`conf.Clustered()` ([config.go](../api/proto/sentinez/types/setting/v1/config.go))
is true when both `SZ_MEMBERSHIP_ADDRESS` and `SZ_DISCOVERY_ADDRESS` are
set; `cluster.newConfig` uses the same check to join peers.

A term:

1. `consul.Client.Acquire` ([common/sznet/consul/lock.go](../staging/src/github.com/sentinez/common/sznet/consul/lock.go))
   creates a session (TTL 15s, renewed by its holder) and blocks until it
   holds the key. Each wait on a held lock is capped at 2s, so a follower
   notices shutdown well within the runner's 15s stop timeout.
2. The winner reads the `LockIndex` of the key with a consistent read: it
   becomes `Term.Index`, which grows each time the lock changes hands. The
   lock value is the node id (`<hostname>-<6 random chars>`); it is compared
   so the index belongs to this node.
3. `Elector.Run(ctx, task)` publishes the term (`Elector.Leader()` returns
   it) and runs `task(ctx, term)`.
4. The term ends when the lock is lost (`Lost()` closed, after 3 monitor
   retries), the task returns an error, or `ctx` ends. The elector clears
   `Leader()` **before** canceling the task's `ctx`, waits for the task,
   releases the lock, then campaigns again (after 5s if the term failed).

A task returning `nil` keeps the leadership until it is lost;
`Run(ctx, nil)` only holds it.

Failover:

- Graceful stop: the lock is released and another node leads within
  milliseconds.
- Crash or lost link to Consul: the session expires after its TTL, then
  Consul's lock-delay (15s) applies, so the zone has no leader for about 30s.

**Fencing.** A deposed leader can still act for a moment (GC pause,
partition) before it sees `Lost()`. Every write the leader makes to shared
state must carry `term.Index`, and the store must reject an index lower than
the highest it has seen. The elector cannot enforce this on its own;
`consul.Client.PutFenced` ([common/sznet/consul/fenced.go](../staging/src/github.com/sentinez/common/sznet/consul/fenced.go))
does, for Consul KV:

- The value is stored as JSON `{"token": <term.Index>, "value": ...}`
  (`consul.Fenced[T]`, read back with `consul.GetFenced[T]`).
- Each write reads the key (consistent read), fails with `consul.ErrFenced`
  if the stored token is higher than the writer's (equal is the same
  leader), then
  writes with a CAS on the `ModifyIndex` it read, so the check and the write
  are atomic. A CAS lost to another writer is retried a few times (`_casRetries`).
- Olric is not fenced: it has no compare-and-swap (only `Put` `NX`/`XX`,
  `GetPut`, `Incr` and an approximate `Lock`), so a token check there could
  still be raced. Shared state the leader writes lives in Consul instead.

**Zone records.** The leader keeps its zone under
`sentinez/dmz/edge/zone/<zone>/` ([zone.go](../pkg/cluster/leader/zone.go)),
every write through `PutFenced` with `term.Index`:

- `Elector.PublishStatus()` ([status.go](../pkg/cluster/leader/status.go))
  writes `<zone>/status` at once, then every 10s. It is the `Task` the edge
  runs.
- `Elector.Publish(name, value)` writes `<zone>/<name>` once per term,
  retried every 10s until written, for zone-wide records to come.
- `leader.All(tasks...)` ([task.go](../pkg/cluster/leader/task.go)) runs
  several tasks in one term; the first failure cancels the others and ends
  the term.

The `status` record:

| Field | Value |
|---|---|
| `zone` | Lowercased `SZ_ZONE` |
| `node`, `term` | The leader and its `term.Index` |
| `updated_at` | UTC time of the write; a record older than ~10s means no leader is writing |

A fenced write (`ErrFenced`) ends the term: a newer leader wrote the record,
so the node gives up the lock and campaigns again. Other errors (Consul
unreachable) are logged and retried at the next tick. A standalone edge
writes no `status` (`PublishStatus` returns `nil`): it only leads.

**Wiring.** The `SentinezEdge` app of [cmd/szedge/v1/server/server.go](../cmd/szedge/v1/server/server.go)
injects the `Elector` into `edge.SentinezEdgeServer` (`Inject(edge.NewSentinezEdgeServer, leader.New)`)
and serves `SentinezEdgeServer.Lead` beside `SentinezEdgeServer.Start`: the tasks of the leader need
the stores of the edge, which another app's fx container cannot reach.
`Lead` runs `leader.All(e.PublishStatus(), followCentralData)`: only the
leader follows centraldata ([07-controlplane.md](07-controlplane.md)), and
its follower stops with the term. `Shutdown` waits for `Lead`, then stops in
order: the HTTP server (two thirds of the time left at most), the chain, the
log exporter, so that the events of the last requests are exported, and the
cluster.

**Deploy.** [deploy/docker/cluster/docker-compose.yaml](../deploy/docker/cluster/docker-compose.yaml)
runs three edges in zone `HAN` (host ports 7444–7446) and two Consul
servers that join the `sentinez.consul` of the main compose: three servers,
one Raft quorum, each edge asking its own, and the centraldata the leader
follows (`sentinez.apps.centraldata` of the main compose,
`deploy/docker/centraldata.env`: it registers
`sentinez.apps.centraldata:9003` and publishes to the Olric servers of the
edges). `make sz.edge.image.build sz.centraldata.image.build`, then
`make compose.edge.up`. `make compose.edge.leader` prints the lock holder
and the zone `status`, `make compose.edge.consul` the Raft peers; stop the
leading edge and another one leads once its session expires, kill one
Consul server and the lock still holds. Without a Consul quorum no zone can
elect a leader. The edges gossip on `:7777` and join through one seed
(`SZ_MEMBERSHIP_ADDRESS`); their Olric servers listen on
`sentinez.dmz.edge.0N:3320` (`SZ_OLRIC_ADDRESS`), both bound to the private
IP of the container. `SZ_OLRIC_PASSWORD` and `SZ_GOSSIP_KEY` come from the
shared env in Consul (`make consul.env.put`). The lone `sentinez.dmz.edge`
of the main compose is not clustered, so it does not campaign, whatever
its zone, and its Olric binds `127.0.0.1` inside its container. The two
Consul servers leave the Raft when stopped (`leave_on_terminate`), so after
`make compose.edge.down` `sentinez.consul` leads alone again; killing both
leaves it without a quorum until they are back. The edges run with
`LOG_LEVEL: debug` ([docker-entrypoint.sh](../cmd/szedge/v1/docker-entrypoint.sh)
reads it, `info` by default), which shows the sync:
`docker logs sentinez.dmz.edge.02 2>&1 | grep "edge: centraldata"`.

## 3.9 SentinezEdgeService gRPC

`edgepb.SentinezEdgeService` ([internal/dmz/dmzgrpc/api.go](../internal/dmz/dmzgrpc/api.go),
package `dmzgrpc`) manages the settings the edge serves: `ListSettings`,
`GetSetting`, `PutSetting` and `DeleteSetting`, beside `Status`. `szctl` is its
client; how a setting is stored, checked and handed to the edges is in
[16-szctl.md](16-szctl.md). It is packaged as `edge.SentinezEdgeService`
([pkg/apps/edge/sentinez_edge_service.go](../pkg/apps/edge/sentinez_edge_service.go)),
and `main` starts it as the `server.GRPC` app on `SZ_EDGE_GRPC_ADDRESS`,
`127.0.0.1:8443` by default. With `SZ_TLS_*` it requires the internal mTLS and
the certificate of `szctl`, or of `szshell`, which only reads
([authorize.go](../pkg/apps/edge/authorize.go)); without them it only
listens on loopback. `SZ_EDGE_ADVERTISE_ADDRESS` registers the service in
Consul, where `szshell` finds the edges ([17](17-shell.md)).

## 3.10 Choosing the engine

The engine is picked at startup with the `--engine` flag (default `quic`);
`dmzproxy.NewEngine`, called by `dmzproxy.NewProxy`, switches on `conf.Flag.Engine`:

| `--engine` | Constructor | Server | Protocols |
|---|---|---|---|
| `quic` (default) | `dmzproxy.Quic` | `quichttpx.Server` | HTTP/3 (UDP) + HTTP/1.1/2 (TCP), needs a certificate |
| `hertz` | `dmzproxy.Hertz` | `httphz.XServer` | HTTP/1.1/2 (TCP only) |
| `std` | `dmzproxy.Standard` | `stdhttpx.Server` (`net/http`) | HTTP/1.1/2 (TCP only) |

```sh
./cmd/szedge/v1/bin/main --engine=hertz ...
```

Values outside `std|hertz|quic` are rejected by protovalidate when flags are
parsed; an empty value falls back to `Standard`. The startup log shows the
engine in use (`https[quic] running on 0.0.0.0:7443`). The std and quic
servers share the timeouts of `pkg/network/httpx/timeouts.go`, on both
schemes: 10s to read the request headers, 120s idle between keep-alive
requests, and no whole-request read or write timeout, so uploads, downloads
and SSE stream for as long as they last. A request body must instead make
progress: each read waits at most 30s for the next bytes
(`httpx.BodyReadTimeout`, a read deadline moved on per read through
`http.ResponseController`). `stdhttpx.Server` uses `ConnContext` for
`OnStdConnect`. The edge `Server.Start` always
opens both the TCP and the UDP listener, whichever engine is used.
