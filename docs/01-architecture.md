# 1. Architecture overview

## 1.1 What Sentinéz is

Sentinéz is a security reverse proxy that sits in front of a customer's
(tenant's) origin server. Each request that passes through the edge gets a
request ID, is mapped to a tenant by subdomain, and is checked against the
cache, rate limits, custom rules (SecRule) and the OWASP CRS (Coraza WAF)
before it is forwarded to the origin. Behind it, management services (the
control plane) expose a REST API for the web console.

Current version: `v0.0.1-beta`
([core/core.go](../staging/src/github.com/sentinez/core/core.go)). The root
README warns that backward compatibility is not guaranteed before v1.0.0.

## 1.2 Component diagram

```mermaid
flowchart TB
    visitor([Visitor])
    admin([Admin])

    subgraph dmz["Edge (DMZ)"]
        dataplane["szdataplane (eBPF)<br/>blocks IPs, counts bandwidth"]
        edge["szedge<br/>HTTP/1.1, 2, 3, security chain"]
        olric[("Olric cluster,<br/>embedded in the edges")]
    end
    origin["Tenant origin"]

    subgraph control["Control plane"]
        console["Web console (Next.js)"]
        api["szapiserver :8080<br/>IAM, Platform, Security, Delivery,<br/>Analytic, Comms, cron"]
        central["szcentraldata"]
        collector["szcollector"]
    end
    kafka[["Kafka"]]
    db[("PostgreSQL + TimescaleDB")]

    visitor ==> dataplane ==> edge ==> origin
    edge -- "TrackConnections" --> dataplane
    edge <-- "settings" --> olric
    admin --> console -- "REST" --> api
    api <--> db
    db -- "row changes" --> central
    central -- "changes" --> olric
    central -- "Sync, all rows<br/>to the zone leader" --> edge
    edge -- "HTTP events" --> kafka
    dataplane -- "bandwidth" --> kafka
    kafka --> collector --> db
```

Thick arrows are the path of a request; the response takes it back.

- Consul is left out of the diagram: service discovery, the lock of the zone
  leader and `proxy.yaml`. An edge runs without it, standalone, on its local
  `proxy.yaml`.
- `szdataplane` is optional: without it the edge takes the requests directly.
- `szshell` is optional too: it runs the shells of the console, apart from the
  path of the requests ([17](17-shell.md)).
- `szrealtime` (WebSocket `/ws`, message broadcast), `szmcp` and `szgreeter`
  run on their own.

## 1.3 Binaries (`cmd/`)

| Binary | Entry point | Service type (`szrunner.App[T]`) | Role |
|---|---|---|---|
| `szapiserver` | [cmd/szapiserver/main.go](../cmd/szapiserver/main.go) | `apiserver.Server`, `cron.Server` | HTTP gateway from REST to control-plane gRPC handlers; serves Swagger UI. Also runs the periodic jobs of `pkg/apps/cron` on the same handlers ([7.6](07-controlplane.md#cron-periodic-jobs)) |
| `szrealtime` | [cmd/szrealtime/main.go](../cmd/szrealtime/main.go) | `realtime.Realtime` | WebSocket server that broadcasts messages between clients |
| `szedge/v1` | [cmd/szedge/v1/main.go](../cmd/szedge/v1/main.go) | `edge.SentinezEdgeServer` | HTTPS edge proxy (TLS 1.3, HTTP/2) running the security chain |
| `szdataplane/v1` | [cmd/szdataplane/v1/main.go](../cmd/szdataplane/v1/main.go) | `dataplane.Server` | Attaches the XDP and tcx programs to `SZ_DATAPLANE_INTERFACE` (`veth0`), counts the bandwidth of each resource, serves `DataPlaneService` to the edge |
| `szgreeter/v1` | [cmd/szgreeter/v1/main.go](../cmd/szgreeter/v1/main.go) | `greeter.Greeter` | Sample gRPC service (SayHello/Status) |
| `szcentraldata/v1` | [cmd/szcentraldata/v1/main.go](../cmd/szcentraldata/v1/main.go) | `centraldata.CentralData` | Keeps the synced tables in memory, serves them to the edges (`Sync` stream) and publishes their changes on Olric ([7.6](07-controlplane.md#centraldata-sync-of-the-tables-to-the-edges)) |
| `szcollector/v1` | [cmd/szcollector/v1/main.go](../cmd/szcollector/v1/main.go) | `collector.Collector`, `ingest.Ingest` | Consumes the events of the edges and the dataplanes from Kafka and inserts them in the analytic tables ([7.6](07-controlplane.md#collector-edge-event-ingest)) |
| `szmcp` | [cmd/szmcp/main.go](../cmd/szmcp/main.go) | `mcp.Server` | MCP server: the tools of `integration/mcp` over streamable HTTP at `127.0.0.1:9004/mcp` ([15](15-mcp.md)) |
| `szshell/v1` | [cmd/szshell/v1/main.go](../cmd/szshell/v1/main.go) | `shell.Server` | Runs the shells of the console, each in a sandbox on one edge it only reads ([17](17-shell.md)) |
| `szctl` | [cmd/szctl/main.go](../cmd/szctl/main.go) | — | CLI that manages the settings of the edges over gRPC ([16](16-szctl.md)) |

Every binary follows the same pattern:

```go
func main() {
    if err := run(); err != nil {
        szlog.Fatal(err)
    }
}

func run() error {
    conf, err := config.Config()
    if err != nil {
        return err
    }

    r, err := szrunner.New(conf, core.Code)
    if err != nil {
        return err
    }

    return r.Run(context.Background(), szrunner.NewApp(app))
}

func app(c *szrunner.Context[T]) {
    c.Inject(config.Config, <constructor>...)   // fx.Provide
    c.Serve(func(ctx, *T) error { ... })        // blocking main loop
    c.OnStop(func(ctx, *T) error { ... })
}
```

A binary can run several apps by passing several `szrunner.NewApp(...)` to
`Main`; `szedge` runs the HTTPS proxy and its gRPC API this way.

See [09-core-shared.md](09-core-shared.md#91-coreszrunner) for `runner`.

## 1.4 Monorepo layout

The repo is **multi-module**, wired with `replace` directives in the root
[go.mod](../go.mod) (there is no `go.work`):

| Module | Path | Depends on |
|---|---|---|
| `github.com/sentinez/sentinez` (root) | `/` | all modules below |
| `github.com/sentinez/sentinez/api` | `api/` | — (protos + clients) |
| `github.com/sentinez/core` | `staging/.../core` | `api`, `common` |
| `github.com/sentinez/defense` | `staging/.../defense` | `api`, `core`, `common` |
| `github.com/sentinez/common` | `staging/.../common` | `api` |
| `github.com/sentinez/controlplane` | `staging/.../controlplane` | `api`, `core`, `defense`, `common` |
| `github.com/sentinez/contrib/httphz` | `staging/.../contrib/httphz` | `api`, `core`, `common`, Hertz |
| `github.com/sentinez/bpf` | `staging/.../bpf` | cilium/ebpf |
| `github.com/sentinez/tools` | `staging/.../tools` | `api`, `defense`, `common` |
| `github.com/sentinez/integration` | `staging/.../integration` | `api`, `core`, `common` |

Modules under `staging/` are pushed to their own repos
`github.com/sentinez/<name>` with `git subtree split` (see
[11-deploy-ci.md](11-deploy-ci.md#114-publishing-staging-modules)).

Top-level directories:

| Directory | Contents |
|---|---|
| `cmd/` | Per-service entry points, Dockerfiles, `.env.example`, `proxy.yaml` |
| `internal/` | Root-module private code: `dmz`, `defaults` |
| `internal/dmz` | One folder per layer: `internal/dmz/dmzproxy` (edge HTTP side), `internal/dmz/dmzgrpc` (gRPC service of the edge), `internal/dmz/dmztransport` (eBPF side of the dataplane), `internal/dmz/dmzsync` (keeps the edge equal to the tables of centraldata) |
| `pkg/` | Service wiring (`apps/{apiserver,realtime,edge,dataplane,centraldata,collector,greeter,mcp,controlplane,cron}`; `apps/cron`: the periodic jobs of szapiserver; `apps/controlplane`: the control plane `Handlers` of a process, built once, and their in-process clients `Handlers.Local`), MaxMind lookups (`mmdb`), networking (`network`), object pools (`pools`), `appconfig`, `registrar`, `interceptor`, `cluster`, `option`, `challenge`, `settingstore` |
| `api/` | Protos, generated code, gRPC clients, embedded OpenAPI/Swagger |
| `staging/` | Separately published modules |
| `ui/` | pnpm + turbo workspace (Next.js console, web, shared packages) |
| `deploy/` | Docker Compose, Caddy, nginx, Prometheus/Grafana, CRS rules (`ruleroot`) |
| `hack/` | Dev scripts: lint, rule generation, netns, certs, GitLab sync |
| `_submodules/` | coreruleset, googleapis, grpc-gateway, opentelemetry-proto, protovalidate |
| [sentinez.go](../sentinez.go) | Embeds the CRS v4.16.0 / v4.17.0 `*.data` files via `embed.FS` |

## 1.5 Main data flows

### End-user request (data path)

1. The edge listens on the same address over TCP (HTTP/1.1, HTTP/2) and UDP
   (HTTP/3 / QUIC). TCP responses carry `Alt-Svc`, so clients move to HTTP/3
   on later requests. A TCP accept is wrapped as a `network.StdConn{Id}`
   (the socket cookie, for the logs); a QUIC connection gets an empty
   `szcontext.Hello` on its context from `quic.Transport.ConnContext`.
2. TLS ClientHello → `dmzproxy.RememberHello` computes the JA4 fingerprint
   (`t…` for TCP, `q…` for QUIC) and keeps it, with the namespace of the
   server name, on the connection (`szcontext.Hello`).
3. `OnStandardConnect` (TCP) puts that `Hello` into the request `context`;
   HTTP/3 needs no hook, its requests derive from the connection context (see
   [03-edge.md](03-edge.md#32-fingerprints--connection-context)).
4. The server (`quichttpx` by default) calls the handler → an `httpx.Context`
   is taken from a pool and given the fingerprint.
5. The middleware chain runs in order `tracing → logging → domain → caching →
   secratelimit → waitingroom → staticassets → secrule → secruleset → trafficrule → router` (see [03-edge.md](03-edge.md)).
6. `router` finds the location by longest prefix, rewrites the path, sets
   headers and reverse-proxies to the upstream.

### Admin operation (control path)

1. The console calls REST `http://<apiserver>:8080/...` with the header
   `Authorization: Bearer <JWT>`.
2. The grpc-gateway `runtime.ServeMux` turns it into an **in-process** gRPC
   call (`RegisterXxxHandlerServer`) to the control-plane handler.
3. The `authz.Unary` interceptor checks the token and the control plane of
   the RPC (denying by default), then the handler calls service →
   repository → PostgreSQL; the service checks the role of the caller in the
   tenant (`authz.Authorizer`, see
   [07-controlplane.md](07-controlplane.md#72-authentication--authorization)).

The changes reach the edges through `szcentraldata`: it follows the tables of
PostgreSQL, sends every row to the edge that leads its zone (`Sync`), then
publishes each change on Olric; the leader shares the settings with the other
edges (see
[07-controlplane.md](07-controlplane.md#centraldata-sync-of-the-tables-to-the-edges)).
A standalone edge gets none of them: it reads `proxy.yaml` once at startup.
See [12-known-issues.md](12-known-issues.md).

## 1.6 Main technologies

| Area | Library |
|---|---|
| DI / lifecycle | `go.uber.org/fx` |
| Edge HTTP | `quic-go/quic-go` (`http3`) + `net/http` by default; `cloudwego/hertz` (+ `hertz-contrib/http2`, `reverseproxy`) as an alternative |
| REST ↔ gRPC | `grpc-ecosystem/grpc-gateway/v2` |
| WAF | `corazawaf/coraza/v3` + OWASP CRS v4.16/v4.17 |
| TLS fingerprint | `exaring/ja4plus` |
| Distributed state | `olric-data/olric` (embedded, memberlist) |
| eBPF | `cilium/ebpf` (`bpf2go`) |
| DB | `jackc/pgx/v5` + `Masterminds/squirrel` |
| Auth | `golang-jwt/jwt/v5` (HS256), `go-webauthn/webauthn` (passkey), bcrypt |
| Discovery | HashiCorp Consul + `sony/gobreaker` |
| Logging | `zap` + OpenTelemetry bridge (OTLP/gRPC) |
| Validation | `buf.build/go/protovalidate` |
| Error pages | `a-h/templ` |
| UI | Next.js 16, React 19, Tailwind 4, `ts-proto` |
