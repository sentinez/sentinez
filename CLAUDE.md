# CLAUDE.md

Sentinéz is a Go security platform (WAF / edge proxy with OWASP CRS rule-based filtering, rate limiting, and a web console). Requires Go 1.27+, Node 26+, protobuf/buf, make. The repo is mirrored to GitLab (`ci_sync_repo.yaml`).

## Layout

This is a **multi-module monorepo** using `replace` directives in the root [go.mod](go.mod); there is no go.work.

| Path | Purpose |
|---|---|
| `cmd/` | Service entrypoints: `szapiserver`, `szrealtime`, `szedge/v1`, `szdataplane/v1`, `szgreeter/v1`, `szcentraldata/v1`, `szcollector/v1`, `szmcp` (the MCP server, `pkg/apps/integration/mcp.Server` on szrunner like the others, on the net/http server of `pkg/network/httpx/std`: the tools of `integration/mcp` over streamable HTTP at `SZ_ADDRESS` (default `defaults.MCPAddress`, loopback: no auth yet) + `mcp.Path`; config beside it, meta `api/proto/sentinez/integration/mcp/v1`). `szapiserver` also runs the periodic jobs of `pkg/apps/cron`, listed in `cron.Jobs`; they call the control plane RPCs as the service `cron`, so only the methods whose `x_method` lists `CONTROL_PLANE_SERVICE`. |
| `internal/` | Root-module private code: `sentinezhttp` (the HTTP side; `apiserver`: the net/http side of szapiserver, Swagger handler, the notification SSE (`sse.go` at `defaults.SSEPath`) and HTTP middleware, importing nothing of the edge; the rest is the edge: engines `Quic`/`Hertz`/`Standard`, the TLS JA4 and OnConnect hooks, `NewHandler` building the chain, the `SentinezEdgeService` gRPC; `econtext`: `Extra(ctx)`, the edge `ContextExtra` of a request, kept in the untyped `X()` slot of `szhttp.Context`, and `SetUpstreamHeader`; `handlers` (edge HTTP chain plugins, listed in `handlers/handlers.go` and linked by `core/szhttp/chains.Build`), `envhandlers` (`Env` the plugins provision themselves from), `memory` (`memory/blocklist`: the clients a namespace blocks, refused in the TLS handshake by `pkg/apps/dmz/edge` `configForClient` and counted in aggregate (`refusals.go`): those a limiter of every request (`szrule.MatchesAll`) blocks, by client IP (`szlimiter.ClientAddr`) behind a bitset, and the IP ranges of its block secrules matching by IP alone (`secrules.BlockedPrefixes` on `szrule.IPPrefixes`))), `sentineztransp` (the eBPF side of szdataplane: `Context` loads the objects, attaches XDP and reads / writes the maps; served by `pkg/apps/dmz/dataplane.Server`), `defaults` (fallback listen addresses, `SSEPath`) |
| `pkg/` | Root-module shared packages: `apps/{gateway,controlplane,cron,dmz,integration}` (service wiring: `gateway/{apiserver,realtime}`, `controlplane` (`Handlers`, the control plane handlers a process serves, built once the Consul proxy.yaml is imported, and `Handlers.Local`, their in-process clients on one conn; `{centraldata,collector,greeter}`), `dmz/{edge,dataplane}`, `integration/mcp`), `registrar/v1` (the registrars of the domain services on the API server, used by `apps/gateway/apiserver`), `network`, `pools`, `protocol`, `cluster` (embedded Olric) |
| `pkg/scale` | Enterprise features (package `scale`): private nested repo checked out over the public stubs, see below |
| `api/` | Separate module (`sentinez/api`): protobuf sources under `proto/sentinez/`: `apps/<domain>/v1` (domain services, REST via grpc-gateway: `analytic`, `centraldata`, `communication`, `console`, `delivery`, `greeter`, `iam`, `security`; gRPC only: `collector`), `dmz/{edge,dataplane}/v1` (edge `Setting`/`Context`, dataplane), `gateway/{apiserver,realtime}/v1`, `integration/mcp/v1` (meta of szmcp), `types/` (shared messages: `v1` known/model/options, `setting/v1`, `security/v1` (Go `secpb`: rule expressions & actions, SecRule engine & events, ruleset setting (CRS + managed), generated ruleset rules (`RulesetRule`) & events), `delivery/v1` CDN and traffic rules & events, `net/http/v1` request/event, `observe/v1` (Go `observepb`: audit log, notification payload)); `docs/v1/*.swagger.json` (generated OpenAPI; no centraldata), `buf.gen.yaml`, generated clients, third_party; only generated code and docs, the hand-written gRPC clients of the domain services live in `controlplane/pkg/clients` |
| `staging/src/github.com/sentinez/` | Separately-versioned modules (published to their own repos): |
| ↳ `core` | Runtime framework (only top-level packages/folders are `sz`-prefixed; nested ones are not, e.g. `szhttp/chains`, `szgrpc/grpcgateway`); it imports no edge nor domain proto, only the shared `types/*`: `szrunner`, `szhttp` (`Context.X()` an untyped slot for the data of the host, the edge one read by `internal/sentinezhttp/econtext`), `szgrpc` (`client`: Consul discovery, dial/mTLS `connection`; `grpcgateway.LocalConn`: in-process conn, unary and streams, running the server interceptors; `validate`: protovalidate interceptors), `szbytestr` (header/value byte constants), `szcontext` (`WithHello`/`GetHello`: the `Hello`, JA4 and namespace, the TLS handshake keeps on its connection), `szflag` (flags shared by the services), `szmcp` (Model Context Protocol on mark3labs/mcp-go: a tool implements `Handler[In, Out]` (`Spec`: name, description, `Effect` hint; `Handle` on typed argument / result structs, whose json / jsonschema tags give the schema), `NewTool` adapts it, `New` serves the tools over streamable HTTP (`Handler`); the business logic never imports mcp-go); private `internal/{brand,render}` (`brand`: startup banner, the logo of `_logo/sz.png`; `render`: error-page templ templates) |
| ↳ `core/modules` | Separate module (`github.com/sentinez/core/modules`, nested in `core`, which it requires; `core` never imports it): the security engines on the framework: `szlimiter`, `szmodsec` (Coraza), `szrule`, `szcrs` (OWASP CRS: rule files per version, paranoia levels, anomaly scores, setting), `szruleset` (provider-agnostic Coraza runtime: `Loader` of generated rules with a `Rewrite` hook, `NewWAF`, `Rulesets` per request), `szcrypto` (`certs`: TLS certificate picking and chains; `pow`), `szscript` (the Lua runtime, below) |
| ↳ `core/modules/szscript` | Lua runtime of the edge (package `szscript`, gopher-lua): sandbox (`internal/sandbox`), hooks declared by `---@stage http.request|response/<stage>` (the stage names map to the chain plugin ids in `_stages` of `internal/hooks`, exposed by `szscript.Stages()` and checked against `plugins()` by `internal/sentinezhttp/handlers/script_stages_test.go`), `ctx`, `log` and `re` APIs and the `SZ_` action constants of the rule scripts (`internal/api`, whose `Run` calls the hooks of a stage and `Invoke` the `match`/`key` function of a secrule or limiter script); the declarative rule form (`ParseMatch`/`MatchSource`, a `Node` tree of conditions), which `core/modules/szrule/rulescript` maps to the protobuf expr + action; the host implements `exchange.Exchange` and passes a `phase.Phase` (`szscript/{exchange,phase}`); LuaLS types in `meta/sentinez.lua`. The edge side: `internal/sentinezhttp/memory/scripts` (hooks compiled per namespace; `Rule`/`KeyRule` convert a rule script to its expr at load, so no Lua runs for a secrule or limiter) and `internal/sentinezhttp/handlers/hook.go` (the chain wrap, private to `handlers` like `stage.go`) |
| ↳ `pkg` | Utility libs (top-level packages/folders are `sz`-prefixed; nested ones are not, e.g. `szprotobuf/protox`, `szstorage/dbx/postgres`): `szlog` (zap + OTLP), `szstorage`, `sztracer` (`StageError`), `szqueue`, `sznormalize` (`NormalizeEdgeSetting`: ids, durations and string values the edge setting lacks; `EdgeSetting`: tenant resource → edge setting), `szsdklog` (edge traffic log exporter), `szkafka` (Kafka producer and batch consumer), `szconsul` (Consul client: KV, session lock, fenced writes, service registry), `sztoken` (user JWTs under `SZ_SECRET_KEY`, service tokens under `SZ_SERVICE_KEY`), `szseal` (AES-256-GCM of the stored secrets under `SZ_DATA_KEY`), `szuri` (parses the `SZ_*_URI` values: `scheme://host:port[,host:port...]`, the scheme picks TLS, e.g. `kafkas`, `olrics`; the `SZ_*_ADDRESS` values are listen `host:port`), `sztls` (`SZ_TLS_*` files → `tls.Config`, shared by gRPC, Kafka and Olric; `sztlstest` test CA), `szconfig`, `szerror`, `szstore`, `sztopic`, `szjson`, `szperms`, `szcron`, etc. |
| ↳ `controlplane` | Domain services: `iam`, `console` (the tenants, their resources, members and CA certificates; the edge clusters, written by super admins only, and the routes of the domains to them), `security`, `delivery` (the traffic rules of the resources), `analytic`, `centraldata`, `communication` (notifications of the tenants: table `communication.notifications`, an in-process `Hub`, the gRPC-only `Notify` RPC, open to `CONTROL_PLANE_SERVICE` only, stores then pushes; streamed to the console as SSE by the apiserver), `greeter`, `collector` (ingests the edge events from Kafka into the analytic event tables), plus `pkg/{headers,passkey,pools,clients,identity}` (`pools`: the collector message pools, one package per event; `clients`: the gRPC clients of the domain services, over Consul or `NewLocal*` over `grpcgateway.LocalConn`; `identity`: their mTLS names) |
| ↳ `bpf` | eBPF programs (cilium/ebpf) |
| ↳ `contrib/httphz` | HTTP helpers |
| ↳ `tools` | Code gen / rule parser tooling, and `cmd/szservicetoken` (signs the service token of an edge with `SZ_SERVICE_KEY`) |
| ↳ `integration` | Integrations with external protocols, imported by no other module, only by the root `cmd/szmcp`: `mcp` (the Sentinez MCP server: `New` serves the tools of `mcp/tools`, each a `szmcp.Handler`, for now `Hello`; served by `pkg/apps/integration/mcp` for `cmd/szmcp`) |
| `ui/` | pnpm + turbo workspace: `apps/{console,web,template,recept}` (recept: Astro index, pkg.go.dev-like, of the YAML / Lua security rule packages of `apps/recept/pkg`, see its README), `packages/{ui,proto,eslint-config,tsconfig}` |
| `deploy/` | caddy, nginx, docker, monitoring configs, `ruleroot` (CRS rules), `hosts` (the local domain names, for /etc/hosts) |
| `_submodules/` | git submodules: coreruleset, googleapis, grpc-gateway, opentelemetry-proto, protovalidate (`git submodule update --init --recursive`) |
| `hack/` | Dev scripts (lint, proto lint, gobump, timescale up/down, mkcert, rule parsing, gitlab sync) |

Naming: binaries live in `cmd/sz<name>`; `pkg/apps/gateway` = API/realtime gateway, `dmz` = demilitarized zone (edge/dataplane), greeter = internal service. WAF rules are called `SecRule` (proto: API model `apps.security.v1.SecRule`, runtime `types.security.v1.SecRule` (also the proxy.yaml form), edge wrapper `dmz.edge.v1.SecRule`; REST `/security/secrule(s)`, console route `security/sec-rule`, Go packages `secrule`/`secrules`); the old `RuleBased` name is retired. Rate limits and OWASP CRS rulesets follow the same `Sec` scheme: API models `apps.security.v1.SecRateLimit`/`SecRuleset` (RPCs `…SecRateLimit(s)`/`…SecRuleset(s)`, analytic `ListSecRateLimitEvents`/`ListSecRulesetEvents`), runtime ruleset setting `types.security.v1.Setting` (`status`, `provider` `PROVIDER_OWASP`/`PROVIDER_MANAGED`, OWASP CRS block `crs` of type `Crs` with version enum `CRSVersion`, `managed` of type `Managed`), event `types.security.v1.SecRulesetEvent`; tables `security.sec{rules,ratelimits,rulesets}` and `analytic.sec{rules,ratelimits,rulesets}[.events]`, topics `sentinez.event.http.sec{rule,ratelimit,ruleset}`, enums `*_SECRULE`/`*_SECRATELIMIT`/`*_SECRULESET` (`LogType`, `EventKind`, `RuleType`), id prefixes `srule_`/`srlim_`/`srs_`. REST `/security/sec{ratelimit,ruleset}(s)` and `/analytic/events/sec{rule,ratelimit,ruleset}`, request fields `secratelimit(s)`/`secruleset(s)`, Go packages `secratelimit`/`secruleset` (security repos), `secrulesetevents` (collector), `pools/secruleset`, `internal/sentinezhttp/memory/{secrules,secratelimits,secrulesets}`, console routes `security/sec-{rule,ruleset,rate-limit}` and `analytic/logs/sec-{rule,ruleset,rate-limit}`. The edge `Security.ruleset` field (proxy.yaml) and the handler plugins in `internal/sentinezhttp/handlers/secure` keep their names. Rule actions are split per side (`types/security/v1`): a SecRule takes `SecurityAction` (`SecurityActionType`: block, log, challenge, set_tag; `RATE_LIMIT` for the rate limit events only), a traffic rule `TrafficAction` (`TrafficActionType`: modify_header, redirect, route_to); each side validates its enum (protovalidate). The delivery of a resource (edge `dmz.edge.v1.Delivery`, proxy.yaml `delivery`: `cdn`, `waitingRoom`, `trafficRules`; the old `TrafficControl` and the `types.cdn.v1`/`types.traffic.v1` packages are merged into it) is served by the delivery service (`apps.delivery.v1`, Go `deliverypb`, `DeliveryService`, module `controlplane/apps/delivery/v1` (`deliveryfac`/`deliveryhdl`/`deliverysvc`/`deliveryrepos`), identity `sentinez.apps.delivery`, REST `/delivery/...`); its runtime types live in `types.delivery.v1` (Go `deliveryrulepb`: `CDN`/`CDNRule`, `TrafficRule`, `TrafficRuleEvent`). Traffic rules (runtime `types.delivery.v1.TrafficRule`, the fields of a SecRule with a `TrafficAction`, id prefix `trule_`) are stored by the delivery service (API model `apps.delivery.v1.TrafficRule`, table `delivery.trafficrules`, REST `/delivery/trafficrule(s)`), synced by centraldata and set by the edge central sink as `Delivery.traffic_rules` beside the waiting room (the `waiting_room` of the resource, a `dmz.edge.v1.WaitingRoom`); the `delivery.trafficRules` of `proxy.yaml` is imported into it by name; edge store `internal/sentinezhttp/memory/trafficrules`, plugins of `internal/sentinezhttp/handlers/delivery` (`TrafficRule`, stage `trafficrule` before `router`, logs one `types.delivery.v1.TrafficRuleEvent` per matched request (`LOG_TYPE_TRAFFICRULE`, id prefix `trevt_`, action the redirect else that of the matched rule of the higher priority) to topic `sentinez.event.http.trafficrule`, table `analytic.trafficrules.events` (collector `trafficruleevents`, `EVENT_KIND_TRAFFICRULE` keyed by action, `ListTrafficRuleEvents` at `/analytic/events/trafficrule`, console `analytic/logs/traffic-rule`); `WaitingRoom`, stage `waitingroom`), console tab `delivery/{traffic-rule,waiting-room,cdn}`. Domain protos are under `api/proto/sentinez/apps/<domain>/v1`.

## Commands

```sh
make                         # build all default services (outputs to cmd/<svc>/bin/)
make sz.apiserver.run        # build + run API server
make sz.realtime.run
make sz.edge.run             # edge proxy (SZEDGE_ENV picks the env file)
make sz.edge.standalone      # lone edge on proxy.yaml, no Consul/Kafka (v1/.env.standalone)
make sz.dataplane.run        # runs inside the `gateway` netns (sudo)
make sz.greeter.run
make sz.mcp.run              # MCP server, streamable HTTP at 127.0.0.1:9004/mcp
make sz.<svc>.build          # build only: apiserver, realtime, edge, dataplane, greeter, centraldata, collector
make sz.<svc>.image.build    # docker image (apiserver, edge, greeter, centraldata, collector)
make compose.up / compose.down
make consul.proxy.put        # put cmd/szedge/v1/proxy.yaml at Consul key sentinez/proxy.yaml (szapiserver imports it at startup)
make test.cover              # go test ./... -cover in every module (hack/gotest.sh)
make bench                   # edge request path benchmarks -> README table (hack/bench.sh, BENCH_COUNT)
make lint                    # golangci-lint in every module of hack/gomodules.sh, plus buf lint
make lint.core | lint.pkg | lint.controlplane | lint.proto
make nil                     # nilaway in the root (internal/, pkg/) and every staged module (hack/make/nil.mk)
make nil.staging | nil.root | nil.core | nil.pkg | nil.controlplane | nil.core.modules | ...
make fmt                     # fmt.go + fmt.proto
make fmt.go                  # gofmt -w every tracked .go file (fmt.go.check: list, fail if any)
make fmt.proto               # buf format
make scale.checkout          # clone the private scale repo (SCALE_REPO) into pkg/scale/
make sz.edge.build SCALE=1   # build with the enterprise tag (SZ_GOTAGS)
```

The root [Makefile](Makefile) only holds `default` and `include`s: repo-wide targets live in `hack/make/{test,proto,lint,fmt,docker}.mk` (run from `$(SZ_ROOT)`, defined in the root Makefile), service targets in `cmd/sz<name>/Makefile`, `bufgen` in `api/Makefile`.

Because modules are separate, `go test ./...` at the root does **not** cover `staging/` modules — `make test.cover` loops over them (module list in `hack/gomodules.sh`, shared with `hack/golint.sh` and CI); for one package run tests inside its module directory, e.g. `cd staging/src/github.com/sentinez/pkg && go test ./szlog/...`. After changing deps in a staged module, run `go mod tidy` in that module and the root (replace directives keep them in sync).

Enterprise features live in a private repo whose URL is never committed (`SCALE_REPO`, from the env or the gitignored `hack/make/scale.local.mk`), checked out as `pkg/scale/` (a nested git repo, gitignored here) inside the root module, so it may import `internal/`. Its files are `//go:build enterprise`; each exported function has a public `pkg/scale/*_oss.go` stub (`//go:build !enterprise`), the only tracked files besides `pkg_import.go`. Add the stub with every new scale function, or the OSS build breaks, then `make scale.track` (git skips new files under the nested repo until they are in the index).

## UI (`ui/`)

Run from `ui/` (pnpm workspace + turbo; versions pinned in `package.json`/`.nvmrc`): `pnpm dev` / `pnpm build` / `pnpm lint` (turbo, all apps), `pnpm format` (prettier). Per app, e.g. `apps/console` (Next.js + turbopack, next-intl, axios, TanStack Table): `pnpm dev`, `pnpm lint` (`--max-warnings 0`), `pnpm typecheck`. There is no JS test runner. Shared components live in `packages/ui` (import `@sentinez/ui/components/<name>`; add shadcn components there with `pnpm dlx shadcn@latest add <name>`), generated TS protos in `packages/proto` (`@sentinez/proto`). Console API clients live in `apps/console/lib/api/<service>/` (skill `swagger-api-client`); pages follow the `console-page` skill in `ui/.claude/skills/`, which you must read before touching any `page.tsx`/`view.tsx`/`loading.tsx`.

shadcn (style `radix-nova`) owns `packages/ui/src/components/*.tsx` and `packages/ui/src/styles/globals.css`: `shadcn init`/`add` regenerates them, so they stay stock and every customization lives in the app: a wrapper component (e.g. `apps/console/components/resizable-sidebar.tsx`, the drag-resizable sidebar width) or classes passed from the parent (`*:data-[slot=…]:…`). A stock class carrying a variant (`ltr:`, `data-vertical:`, `after:start-*`) is undone by the same variant. Nova specifics: `CommandDialog` wraps its own `<Command>`; `Tooltip` relies on the root `TooltipProvider` of `apps/console/components/providers.tsx`; a fixed-position overlay inside a `Dialog` (whose content is translated) is portaled to `body`, e.g. the dnd-kit `DragOverlay` of the query builder, and re-wrapped in a container as wide as the original when it uses container queries. `apps/recept` (Astro) uses the same components and the console theme (`globals.css` + `custom.css`); its `.astro` files style links and buttons with `buttonVariants` / `badgeVariants`, as Astro children cannot go through `asChild`.

Every chart takes its style (curve, strokes, axes, grid, legend) from `apps/console/lib/chart.ts`, never from its own literals. Chart colors are theme variables: the palette is `--chart-N` of `globals.css` (`CHART_COLORS` in `apps/console/lib/chart.ts`), series with a meaning (HTTP status, rule action) take `STATUS_COLORS` (`components/event-explorer/status.ts`), the Tailwind theme variables (`var(--color-emerald-500)`, …) rather than copied `oklch` values.

Other tooling: `mockery` for mocks, `templ generate` for templ templates, `buf` for protobuf (`cd api && buf generate`).

## Go style guide

Full rules live in [hack/.agent/skills/go-style-guide/SKILL.md](hack/.agent/skills/go-style-guide/SKILL.md) (based on the Uber Go Style Guide); read it before writing or reviewing Go. Scaffolding skills are alongside it in `hack/.agent/skills/` (`create-service`, `create-handler`, `create-module`, `create-repo`, `create-factory`), and `audit-edge` (resumable edge audit; its ledger is the gitignored `_audit/edge/PROGRESS.md`). Key points:

**Enforced by `.golangci.yaml`** (this wins over the skill's softer 99-char limit): `lll` 80 columns (tab = 4), `funlen` 35 lines per function, plus errcheck, govet, misspell, revive (context-as-argument, error-naming, error-strings, indent-error-flow, superfluous-else, unused-parameter, receiver-naming, etc.), staticcheck, and the project ruleguard rules of `hack/lint/rules.go` via gocritic (no costly call in a `szlog.Debug*` argument: pass a `fmt.Stringer` or use `szlog.DebugFn`; `szcolor` only in debug logs; no `WriteString(a + b)`); formatted with gofmt + goimports. Each module keeps the rules' dsl in its go.mod through `internal/ruleguard/deps.go` (root: the rules file itself).

**Interfaces / types**
- Never use pointers to interfaces; assert compliance with `var _ I = (*T)(nil)`.
- Don't embed mutexes (use a named `mu` field); avoid embedding types in public structs.
- Start enums at `iota + 1` unless zero is meaningful.
- Copy slices/maps at API boundaries.
- Use `time.Time`/`time.Duration`; if impossible, put the unit in the name (`IntervalMillis`).
- Always add field tags on marshaled structs.

**Errors**
- Static no-match: `errors.New`; dynamic: `fmt.Errorf`; matchable: exported `ErrXxx` var or `XxxError` type (unexported: `errXxx`).
- Wrap with `%w` only if callers should match; keep context terse (`"new store: %w"`, not `"failed to ..."`).
- Handle an error once: log or return, not both.
- Use comma-ok type assertions. Never panic in production code (only `Must` at init).

**Control flow / process**
- Return early, no needless `else`, narrow scope with `if err := ...; err != nil`.
- `os.Exit`/`log.Fatal` only in `main()`; prefer a `run() error` pattern.
- Avoid `init()` and mutable globals (use dependency injection); prefix unexported globals with `_`.
- No fire-and-forget goroutines: each needs a stop mechanism and a wait (`WaitGroup`/done channel), exposed via `Close`/`Stop`/`Shutdown`. Channels are size 0 or 1.
- Use `defer` for cleanup.

**Style**
- Imports in two groups: stdlib, then everything else. Group related decls only.
- Packages: lowercase, short, singular, no `util`/`common`. Don't shadow builtins.
- Identifiers are spelled `Id`, not `ID` (`resourceId`, `tenantId`, `UserId`), matching the protobuf-generated names (`GetResourceId()`, `Activity_OwnerResourceId`). This overrides the usual Go initialism rule.
- Order: types/consts/vars, `NewXxx`, exported methods, then helpers; roughly call order.
- `var x T` for zero values, `&T{Field: ...}` (named fields) over `new(T)`; return `nil` not `[]T{}`; check `len(s) == 0`.
- No naked bool params (`f(true /* isLocal */)`); use raw string literals; `f`-suffix for printf-style funcs.
- Hot paths only: `strconv` over `fmt`, preallocate `make(map/slice, n)`, hoist `[]byte("...")`.

**Tests**
- Table-driven with subtests: slice `tests`, case `tt`, fields `give*`/`want*`, assertions via testify `require`/`assert`. No branching inside the loop; split into separate tests instead.
- Constructors with 3+ optional params use functional options (an `Option` interface with `apply(*options)`).

## Conventions

- The business logic of `controlplane` (every package but `factory`, `repos/<name>`, the domain roots and `pkg/schema`) may import the helpers of `dbx` (`dbx.Table`, `dbx.Transactor`, `dbx/query`, `dbx/histogram`) but no implementation (`dbx/{postgres,timescale,clickhouse,stmt}`, squirrel, pgx, `pkg/schema`), directly or not (`internal/arch` test): repos are interfaces of package `<domain>repos`, implemented in `repos/<name>` and wired by `factory`; transactions go through `dbx.Transactor.Do` (the repos join the one of their context); a missing row is `szerror.ErrNotFound`.
- Every Go file starts with the Apache 2.0 license header (`// Copyright 2026 Duc-Hung Ho.`).
- Lint is golangci-lint per module; CI runs `hack/golint.sh` and `hack/protolint.sh`.
- Services are bootstrapped through `core/szrunner`: `szrunner.New(conf, scope)` then `r.Run(ctx, szrunner.NewApp(setup)...)` from a `run() error` called by `main()` (only `main` exits), one isolated fx container per app (several apps per binary allowed, e.g. `szedge`). Blocking server loops go in `Context.Serve`, non-blocking setup in `OnStart`. `New` also initialises logging/OTLP.
- Logging goes through `pkg/szlog` (zap). OTLP log export lives in `pkg/szlog/otlp.go` (`SetupOTLP`, `OTLPConfig`), wired from `core/szrunner/runner.go` on branch `feat/OTLP`.
- Commit style: conventional commits (`chore:`, `refactor:`, `feat:`), PR number suffix on main.
- CI (`.github/workflows`): `ci_lint`, `ci_test` (`hack/gotest.sh`, every module), `ci_sync_repo`.
