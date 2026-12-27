# 6. Gateway: API server & realtime

## 6.1 API server (`szapiserver`)

| Path | Role |
|---|---|
| [cmd/szapiserver/main.go](../cmd/szapiserver/main.go) | Builds `controlplane.NewHandlers` once, then runs two apps on them: the apiserver (`grpcgateway.NewServer`, `apiserver.New`) and the cron jobs (`cron.New(handlers, cron.Jobs()...)`, [7.6](07-controlplane.md#cron-periodic-jobs)) |
| [pkg/apps/controlplane/](../pkg/apps/controlplane/) | `NewHandlers(ctx, conf)`: imports the `proxy.yaml` of Consul into the platform and security services (`proxyimport.go`, a failure is only a warning), then builds the six handlers; `Handlers.Local` their clients over one `grpcgateway.LocalConn` |
| [pkg/apps/gateway/apiserver/apiserver.go](../pkg/apps/gateway/apiserver/apiserver.go) | `Server.Start/Shutdown`, `Visit`, `VisitToEndpoint` |
| [pkg/apps/gateway/apiserver/initialize.go](../pkg/apps/gateway/apiserver/initialize.go) | Middleware, Swagger, service registration |
| [pkg/registrar/v1/](../pkg/registrar/v1/) | Registrars for Analytic, Comms, Platform, Greeter, IAM, Security, Traffic |
| [internal/sentinezhttp/apiserver/](../internal/sentinezhttp/apiserver/) | Middleware: `Logging`, `CORS`, `BodyLimit`, `Injection` (SQLi/XSS), `Scope` |
| [internal/sentinezhttp/apiserver/swagger.go](../internal/sentinezhttp/apiserver/swagger.go) | Serves OpenAPI JSON + Swagger UI, redirects `/` and `/swagger` to `/swagger/` |
| [internal/sentinezhttp/apiserver/sse.go](../internal/sentinezhttp/apiserver/sse.go) | Relays `CommsService.ServerStreamNotification` as server-sent events at `defaults.SSEPath` (see [Notification stream](#notification-stream-sse)) |
| [core/szgrpc/grpcgateway/](../staging/src/github.com/sentinez/core/szgrpc/grpcgateway/) | `XServer` (HTTP mux + runtime mux, HTTP/1.1/2 + HTTP/3), `ServiceRegistrar` |

### Initialization

```go
srv.server.Use(apiserver.Logging)
srv.server.Use(apiserver.BodyLimit(apiserver.MaxBodyBytes))
srv.server.Use(apiserver.CORS(passkey.ClientOrigins(conf)))
srv.server.Use(apiserver.Scope(
    apiserver.Injection, "/analytic", "/comms",
    "/greeter", "/iam", "/platform",
))
apiserver.RegisterSwaggerRoutes(srv.server.HTTPMux())
srv.useNotifications() // SSE, on h.Comms
// h: the controlplane.Handlers of main, shared with cron; a repo init
// error of NewHandlers aborts startup.
srv.Visit(ctx,
    registrar.NewAnalytic(h.Analytic, audit),
    registrar.NewComms(h.Comms, audit),
    registrar.NewGreeter(h.Greeter, audit),
    registrar.NewIAM(h.IAM, audit),
    registrar.NewSecurity(h.Security, audit),
    registrar.NewTraffic(h.Traffic, audit),
    registrar.NewPlatform(h.Platform, audit),
)
```

`Injection` runs only under the `Scope` prefixes (`_scope` of
`initialize.go`); `/security` and `/traffic` are left out because the
expressions of their rules legitimately carry attack patterns.
`TestScopeCoversRoutes` checks every prefix of the OpenAPI paths is either
screened or one of these two, and that no `_scope` entry is stale.

`XServer.ListenAndServe(addr, opts...)` listens on `SZ_ADDRESS` (default
`defaults.APIServerAddress`, `:9000` inside `grpcgateway`). Listeners and TLS
config come from the `szhttp` options when set (`WithStdListener`,
`WithQuicListener`, `WithTLSConfig`). With a certificate
(`--cert_file`/`--cert_key_file`, or one in the TLS config) it serves HTTPS
over TCP and HTTP/3 over UDP on the same address, advertising HTTP/3 with
`Alt-Svc`; without one it serves plain HTTP. `Shutdown` stops both.

A `ServiceRegistrar` can attach a service to `runtime.ServeMux` in two ways:

| Method | Mechanism | In use |
|---|---|---|
| `Accept(ctx, server)` | Registers the Go handler on an in-process `grpcgateway.LocalConn` and calls `RegisterXxxHandlerClient`, so the server interceptors (recovery, validation, audit, authorization) still run | **Yes** (`Visit`) |
| `AcceptFromEndpoint(ctx, server, conf)` | `grpcgateway.RegisterServiceFromEndpoint`: calls `RegisterXxxHandlerFromEndpoint` once with the target `consul:///<service key>`, resolved by `discovery.Builder`, balanced round robin, mTLS with `SZ_TLS_*` (nodes verified as their `identity`) | No (`VisitToEndpoint` is never called) |

So the apiserver is currently a **monolith**: IAM/Tenant/Security/Analytic/
Comms/Greeter run inside the apiserver process and share one
PostgreSQL pool. Moving a registrar from `Visit` to `VisitToEndpoint` serves
its service from the nodes in Consul instead; the others stay in process.

`grpcgateway.LocalConn` dispatches unary calls and streams to the handlers
without a transport. Its options add interceptors after `recovery` and
`validate`: `WithUnaryInterceptors`, `WithStreamInterceptors`
(`interceptor.LocalOptions(roles)` adds `Authorize` and `AuthorizeStream`). A
stream runs its handler in a goroutine and passes copies of the messages
over channels; the header, trailer and status behave as on a transport
(`Header()` is nil when the stream ended without one). Stream requests are
validated as they are received. `Close` cancels the open streams and waits
for their handlers; later streams fail with `Unavailable`.

### HTTP request pipeline

```mermaid
flowchart TB
    req([Request]) --> mid["extendHeader → Logging → BodyLimit → CORS<br/>→ Injection (but /security, /delivery)"] --> mux{{"httpMux"}}
    mux -- "/api/" --> spec["OpenAPI JSON<br/>api/docs/v1, embedded"]
    mux -- "/, /swagger" --> redirect["301 /swagger/"]
    mux -- "/swagger/" --> ui["Swagger UI<br/>api/docs/swagger, embedded"]
    ui -- "*.json: 307" --> spec
    mux -- "GET /comms/notifications/stream" --> sse["Notification SSE<br/>sse.go"]
    mux -- "the rest" --> gw["grpc-gateway<br/>runtime.ServeMux"]
```

- `Logging`: reads the whole body (so it can be logged on error), calls the
  handler, debug-logs when status ≥ 400, then writes an `httppb.IngressEvent` (kind
  `LOG_TYPE_HTTP_INGRESS`) through `szlog`.
- `CORS(origins)`: only an `Origin` listed in `SZ_CLIENT_ORIGIN` (one, or
  several separated by commas) is reflected with `Allow-Credentials: true`;
  its preflight gets `204` with methods `GET, HEAD, POST, PUT, DELETE` and
  headers `Content-Type, Accept, Authorization`. Any other origin gets no
  CORS header, and so does every origin when the variable is unset.
- The gateway error handler maps `szerror.ErrNotFound/ErrInvalidData/
  ErrUnimplemented` to the matching gRPC status before converting to HTTP.

grpc-gateway forwards the `Authorization` header as gRPC metadata
`authorization`; handlers read it with `headers.GetAuth(ctx)`.

### Notification stream (SSE)

`GET /comms/notifications/stream[?tenantIds=…]`
(`defaults.SSEPath`, registered by `handlers.RegisterServerSentEvents` in
`useNotifications` of `initialize.go`):

- The handler forwards the `Authorization` header as metadata and opens
  `ServerStreamNotification` through `client.NewLocalComms`: a
  `grpcgateway.LocalConn` with `interceptor.LocalOptions(roles)`, so the stream
  is authorized by `AuthorizeStream` as a networked call would be. It has
  no audit interceptor: the method does not set `x_method.audit`, so
  opening a stream is not logged.
  `Server.Shutdown` closes that conn before the HTTP server: an open stream
  would otherwise keep its connection busy until the shutdown deadline.
- It waits for the stream headers before answering: a refused call becomes
  its HTTP status (401, 403…) through `runtime.HTTPStatusFromCode`.
- Then `200 text/event-stream`, `Cache-Control: no-cache, no-transform`
  (a compressing proxy, e.g. the console's, would otherwise hold the events
  in its gzip buffer) and `X-Accel-Buffering: no`. Each notification is an
  event `id: <id>` / `event: notification` / `data: <protojson>`; an idle
  stream gets a `: ping` comment every 15s.
- `/comms` is under the `Injection` scope, which only inspects the
  request, so the stream still flushes.

## 6.2 Realtime (`szrealtime`)

| Path | Role |
|---|---|
| [pkg/apps/gateway/realtime/realtime.go](../pkg/apps/gateway/realtime/realtime.go) | Registers route `/ws` and listens |
| [pkg/apps/gateway/realtime/handlers/realtime.go](../pkg/apps/gateway/realtime/handlers/realtime.go) | WebSocket upgrade, message read loop |
| [pkg/network/wsz/](../pkg/network/wsz/) | `WebSocket` server and client `Manager` |

Flow: a client connects to `GET /ws?id=<clientId>` → upgrade
(gorilla/websocket, see below) → `Manager.AddClient(id, conn)` →
every received message is broadcast to all clients as `From <id>: <msg>` →
on read error, `RemoveClient`. A missing `id` → `InvalidData` error.

A client is its connection: `id` is only the name shown in its messages, not
checked, and several clients may share one. Each client has one writer
goroutine and a queue of 64 messages; one whose queue is full, or that takes
over 10s to receive a message, is disconnected and delays no other. A
message over 64 KiB closes the connection of its sender (close code 1009).

The upgrade checks the `Origin` header: only those of `SZ_CLIENT_ORIGIN`, as
for CORS, are accepted, any other gets `403`. A request without `Origin` (not a
browser) is accepted unless it has cookies. The gateway does not authenticate
its clients.

On stop, `wsz.WebSocket.Shutdown` stops listening, then `Manager.Shutdown`
closes the connections with a close frame (code 1001).

## 6.3 Service discovery (Consul)

[core/szgrpc/client/](../staging/src/github.com/sentinez/core/szgrpc/client/):

| Package | Role |
|---|---|
| `consul` | Wrapper over `hashicorp/consul/api`: `Register` (HTTP check), `RegisterWithTTL`, `SendHeartbeat`, `Discover` (healthy only) |
| `resolver` | Caches instances for 10s per name, round-robin selection; per-key circuit breakers |
| `discovery` | Singleton `GetDiscovery(opt)` (an error when `SZ_CONSUL_URI` is invalid): `Register` (ID = UUID, TTL), `Heartbeat`, `Discover` → one `host:port`, `Instances` → all of them, uncached. `Builder` is the gRPC resolver of `consul:///<service key>` (`Target`): it looks the instances up every 10s and on `ResolveNow` |
| `connection` | `Conn(addr)` insecure gRPC; `ConnWith`, `TLS` (internal mTLS of `SZ_TLS_*`) |

The clients of the domain services, which know their protos and names,
live in the control plane module:
[controlplane/pkg/](../staging/src/github.com/sentinez/controlplane/pkg/):

| Package | Role |
|---|---|
| `identity` | Names of the internal mTLS: the CN of each service certificate (`sentinez.apps.<domain>`, without the version of the service key) |
| [clients](../staging/src/github.com/sentinez/controlplane/pkg/clients/clients.go) | `NewIAM`, `NewCentralData`, `NewComms` (via Consul), `NewLocalGreeter`, `NewLocalComms` (over a `grpcgateway.LocalConn`; `NewLocalComms` takes its options, e.g. `interceptor.LocalOptions(roles)`, and returns the conn to close) |

On the server side, `szgrpc.Server.Serve` calls `Register` (TTL 15s,
retries through a circuit breaker, heartbeat every 10s) **only if** the
server was built with `szgrpc.WithDiscorvery(true)`, as collector,
centraldata and the `Start` of the control plane modules do.

IAM uses `clients.NewLocalGreeter` to call Greeter in process in its
`Status` RPC.
