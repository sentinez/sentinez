# CLAUDE.md

Sentinéz is a Go security platform (WAF / edge proxy with OWASP CRS rule-based filtering, rate limiting, and a web console). Requires Go 1.27+, Node 26+, protobuf/buf, make. The repo is mirrored to GitLab (`ci_sync_repo.yaml`).

## Layout

This is a **multi-module monorepo** using `replace` directives in the root [go.mod](go.mod); there is no go.work.

| Path | Purpose |
|---|---|
| `cmd/` | Service entrypoints, one `sz<name>` per binary (`szapiserver` also runs the cron jobs of `pkg/apps/cron`; `szmcp` is the MCP server; `szshell` runs the shells of the console in sandboxes, [docs/17-shell.md](docs/17-shell.md)) |
| `internal/` | Root-only code: `dmz`, `defaults` |
| `internal/dmz` | One folder per layer, each package named as its folder: `dmzproxy` (edge engines, chain `handlers`, `space`: what each namespace runs), `dmzgrpc` (gRPC service of the edge), `dmztransport` (eBPF side), `dmzsync` (keeps the edge equal to the tables of centraldata) |
| `pkg/` | Root shared packages: service wiring (`apps/<name>`, one per service `cmd/sz<name>`, plus `apps/{controlplane,cron}`), `appconfig`, `registrar`, `interceptor`, `network`, `cluster`, `pools`, `option`, `challenge`, `mmdb`, `settingstore` |
| `pkg/scale` | Enterprise features (package `scale`): private nested repo checked out over the public stubs, see below |
| `api/` | Module of the protobuf sources (`proto/sentinez/`) and generated code and docs |
| `staging/src/github.com/sentinez/` | Separately-versioned modules (published to their own repos): |
| ↳ `core` | Runtime framework (`szrunner`, `szhttp`, `szgrpc`, `szmcp`, ...); imports no edge nor domain proto |
| ↳ `defense` | Security engines (limiter, Coraza, rules, CRS, certs, PoW); `core` never imports it |
| ↳ `defense/szscript` | Lua runtime of the edge |
| ↳ `common` | Utility libs; only top-level folders are `sz`-prefixed (`szlog`, `szmsg/platform/kafka`, `szstorage/dbx`, ...) |
| ↳ `controlplane` | Domain services (`iam`, `platform`, `security`, `delivery`, `analytic`, `centraldata`, `comms`, `collector`, ...) |
| ↳ `bpf` | eBPF programs (cilium/ebpf) |
| ↳ `contrib/httphz` | HTTP helpers |
| ↳ `tools` | Code gen / rule parser tooling, and `cmd/szservicetoken` (signs the service token of an edge with `SZ_SERVICE_KEY`) |
| ↳ `integration` | Integrations with external protocols, imported by no other module, only by the root `cmd/szmcp` and `cmd/szctl`: `mcp` (the Sentinez MCP server: `New` serves the tools of `mcp/tools`, each a `szmcp.Handler`, for now `Hello`; served by `pkg/apps/mcp` for `cmd/szmcp`); `ctl` (the commands of `szctl`: `New` returns the cobra root of `cmd/szctl`, which manages the settings of the edges through `SentinezEdgeService`, see [docs/16-szctl.md](docs/16-szctl.md)) |
| `ui/` | pnpm + turbo workspace: `apps/{console,web,template,recept}` (recept: Astro index, pkg.go.dev-like, of the YAML / Lua security rule packages of `apps/recept/pkg`, see its README), `packages/{ui,proto,eslint-config,tsconfig}` |
| `deploy/` | caddy, nginx, docker, monitoring configs, `ruleroot` (CRS rules), `hosts` (the local domain names, for /etc/hosts) |
| `_submodules/` | git submodules: coreruleset, googleapis, grpc-gateway, opentelemetry-proto, protovalidate (`git submodule update --init --recursive`) |
| `hack/` | Dev scripts (lint, proto lint, gobump, timescale up/down, mkcert, rule parsing, gitlab sync) |

Per-package detail: [docs/agents/layout.md](docs/agents/layout.md).

Naming: binaries live in `cmd/sz<name>`; `dmz` = edge/dataplane, in the protos, host names and `internal/dmz`. WAF rules are `SecRule` (never `RuleBased`); rate limits and CRS rulesets are `SecRateLimit`/`SecRuleset`. Identifiers, tables, topics and routes of these: [docs/agents/naming.md](docs/agents/naming.md). Read [docs/agents/delivery.md](docs/agents/delivery.md) before touching CDN, waiting room or traffic rules, or chart measures.

## Commands

```sh
make                         # build all default services (outputs to cmd/<svc>/bin/)
make sz.apiserver.run        # build + run API server
make sz.apiserver.admin.reset # give the super admin of SZ_ADMIN_* its role and password back
make sz.realtime.run
make sz.edge.run             # edge proxy (SZEDGE_ENV picks the env file)
make sz.edge.standalone      # lone edge on proxy.yaml, no Consul/Kafka (v1/.env.standalone)
make sz.dataplane.run        # runs inside the `gateway` netns (sudo)
make sz.greeter.run
make sz.mcp.run              # MCP server, streamable HTTP at 127.0.0.1:9004/mcp
make sz.shell.run            # shells of the console on an edge (sz.shell.sandbox.image.build first)
make compose.shell.up        # the same in a container, with the edges of compose.edge.up
make sz.ctl.build            # szctl, CLI of the edge settings (sz.ctl.cert: its mTLS cert)
make sz.<svc>.build          # build only: apiserver, realtime, edge, dataplane, greeter, centraldata, collector
make sz.<svc>.image.build    # docker image (apiserver, edge, greeter, centraldata, collector)
make compose.up / compose.down
make consul.proxy.put        # put cmd/szedge/v1/proxy.yaml at Consul key sentinez/proxy.yaml (szapiserver imports it at startup)
make test.cover              # go test ./... -cover in every module (hack/gotest.sh)
make test.vm                 # kernel tests, then the real edge and dataplane, in a VM (hack/vm; needs KVM)
make bench                   # edge request path benchmarks -> README table (hack/bench.sh, BENCH_COUNT)
make lint                    # golangci-lint in every module of hack/gomodules.sh, plus buf lint
make lint.core | lint.defense | lint.common | lint.controlplane | lint.proto
make nil                     # nilaway in the root (internal/, pkg/) and every staged module (hack/make/nil.mk)
make nil.staging | nil.root | nil.core | nil.common | nil.controlplane | nil.defense | ...
make fmt                     # fmt.go + fmt.proto
make fmt.go                  # gofmt -w every tracked .go file (fmt.go.check: list, fail if any)
make fmt.proto               # buf format
make scale.checkout          # clone the private scale repo (SCALE_REPO) into pkg/scale/
make sz.edge.build SCALE=1   # build with the enterprise tag (SZ_GOTAGS)
```

The root [Makefile](Makefile) only holds `default` and `include`s: repo-wide targets live in `hack/make/{test,proto,lint,fmt,docker}.mk` (run from `$(SZ_ROOT)`, defined in the root Makefile), service targets in `cmd/sz<name>/Makefile`, `bufgen` in `api/Makefile`.

Because modules are separate, `go test ./...` at the root does **not** cover `staging/` modules — `make test.cover` loops over them (module list in `hack/gomodules.sh`, shared with `hack/golint.sh` and CI); for one package run tests inside its module directory, e.g. `cd staging/src/github.com/sentinez/common && go test ./szlog/...`. After changing deps in a staged module, run `go mod tidy` in that module and the root (replace directives keep them in sync).

Enterprise features live in a private repo whose URL is never committed (`SCALE_REPO`, from the env or the gitignored `hack/make/scale.local.mk`), checked out as `pkg/scale/` (a nested git repo, gitignored here) inside the root module, so it may import `internal/`. Its files are `//go:build enterprise`; each exported function has a public `pkg/scale/*_oss.go` stub (`//go:build !enterprise`), the only tracked files besides `pkg_import.go`. Add the stub with every new scale function, or the OSS build breaks, then `make scale.track` (git skips new files under the nested repo until they are in the index).

## UI (`ui/`)

See [ui/CLAUDE.md](ui/CLAUDE.md). Read the `console-page` skill in `ui/.claude/skills/` before touching any `page.tsx`/`view.tsx`/`loading.tsx`.

## Go style guide

Full rules live in [hack/.agent/skills/go-style-guide/SKILL.md](hack/.agent/skills/go-style-guide/SKILL.md) (based on the Uber Go Style Guide); read it before writing or reviewing Go. Scaffolding skills are alongside it in `hack/.agent/skills/` (`create-service`, `create-handler`, `create-module`, `create-repo`, `create-factory`), `audit-edge` (resumable edge audit; its ledger is the gitignored `_audit/edge/PROGRESS.md`), and `chart-metrics` (a measure of an event from the edge to the rollups, percentiles and a console metrics page). Key points:

**Enforced by `.golangci.yaml`** (this wins over the skill's softer 99-char limit): `lll` 80 columns (tab = 4), `funlen` 35 lines per function, plus errcheck, govet, misspell, revive (context-as-argument, error-naming, error-strings, indent-error-flow, superfluous-else, unused-parameter, receiver-naming, etc.), staticcheck, and the project ruleguard rules of `hack/lint/rules.go` via gocritic (no costly call in a `szlog.Debug*` argument: pass a `fmt.Stringer` or use `szlog.DebugFn`; `szcolor` only in debug logs; no `WriteString(a + b)`); formatted with gofmt + goimports. Each module keeps the rules' dsl in its go.mod through `internal/ruleguard/deps.go` (root: the rules file itself).

**Always**
- Identifiers are spelled `Id`, not `ID` (`resourceId`, `tenantId`), matching the protobuf names.
- Never panic in production code; `os.Exit`/`log.Fatal` only in `main()`.
- No fire-and-forget goroutines: each has a stop and a wait.
- Table-driven tests with testify; fields `give*`/`want*`.

## Conventions

- `controlplane` business logic and the analytic repos import no database implementation (`internal/arch`): read [docs/agents/controlplane.md](docs/agents/controlplane.md) before adding a repo, storage code or an event engine.
- Every Go file starts with the Apache 2.0 license header (`// Copyright 2026 Duc-Hung Ho.`).
- Lint is golangci-lint per module; CI runs `hack/golint.sh` and `hack/protolint.sh`.
- Services are bootstrapped through `core/szrunner`: `szrunner.New(conf, scope)` then `r.Run(ctx, szrunner.NewApp(setup)...)` from a `run() error` called by `main()` (only `main` exits), one isolated fx container per app (several apps per binary allowed, e.g. `szedge`). Blocking server loops go in `Context.Serve`, non-blocking setup in `OnStart`. `New` also initialises logging/OTLP.
- Logging goes through `common/szlog` (zap). OTLP log export lives in `common/szlog/otlp.go` (`SetupOTLP`, `OTLPConfig`), wired from `core/szrunner/runner.go`.
- Commit style: conventional commits (`chore:`, `refactor:`, `feat:`), PR number suffix on main.
- CI (`.github/workflows`): `ci_lint`, `ci_test` (`hack/gotest.sh`, every module), `ci_sync_repo`.
