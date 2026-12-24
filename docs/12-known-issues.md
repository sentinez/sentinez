# 12. Known issues

This list was compiled while reading the code at commit `47e5f876` and
reviewed again at `d64307d3`, `83b43464` and, for the edge, `0fe7512e`. Each entry gives the location and the
consequence so it can be turned into an issue. Entries marked *(needs
verification)* are inferred from the code and have not been reproduced.
Remove an entry once it is fixed.

## 12.1 Logic bugs (affect behavior)

| # | Location | Problem |
|---|---|---|
| L1 ([#395](https://github.com/sentinez/sentinez/issues/395)) | [controlplane/pkg/schema](../staging/src/github.com/sentinez/controlplane/pkg/schema/) since `28dd2173` *(needs verification)* | The timestamp columns of the iam, tenant, security and activities tables were renamed (`created_at` → `metadata_created_at` / `owner_created_at`) and `security.secrules.action` went from `JSONB` to `TEXT`, but the schema sync never renames or retypes: on a database created before, the generated scanners select columns that do not exist. Drop the tables (dev) or migrate them by hand |
| L2 ([#432](https://github.com/sentinez/sentinez/issues/432)) | [comms handler](../staging/src/github.com/sentinez/controlplane/apps/comms/v1/handler/comms.go) | A notification stream resolves the tenants of the caller once, when it opens: a user removed from a tenant keeps receiving its notifications until the stream reconnects, one added does not get them until then |
| L3 ([#462](https://github.com/sentinez/sentinez/issues/462)) | [recept package-search.tsx](../ui/apps/recept/src/components/package-search.tsx) | `kind in KINDS` also accepts the keys of `Object.prototype`: `/search?kind=constructor` crashes the search page |
| L4 ([#463](https://github.com/sentinez/sentinez/issues/463)) | recept `pages/pkg/[...path].astro` | Sections, kind groups and rules share one id space: a rule named like a section or a kind gets a duplicate anchor id |
| L10 ([#582](https://github.com/sentinez/sentinez/issues/582)) | [internal/sentinezhttp/memory/certificates.go](../internal/sentinezhttp/memory/certificates.go) `buildCertificate` | The certificate is checked against the namespace, not the domain: the whole setting is refused |
| L11 ([#583](https://github.com/sentinez/sentinez/issues/583)) | [internal/sentinezhttp/memory/central.go](../internal/sentinezhttp/memory/central.go) `liveResource` | The status of a resource is ignored: a disabled one is still served |
| L12 ([#586](https://github.com/sentinez/sentinez/issues/586)) | [internal/sentinezhttp/memory/load.go](../internal/sentinezhttp/memory/load.go) `load` | A claim refused while the old resource holds the domain is never retried |
| L13 ([#587](https://github.com/sentinez/sentinez/issues/587)) | [defense/szcrypto/certs/certs.go](../staging/src/github.com/sentinez/defense/szcrypto/certs/certs.go) `pick` | The first valid certificate is kept past its expiry, whatever its renewal |
| L14 ([#588](https://github.com/sentinez/sentinez/issues/588)) | [internal/sentinezhttp/memory/load.go](../internal/sentinezhttp/memory/load.go) `build` | Once the certificate has expired, no change of the resource (block rules included) is applied |
| L15 ([#589](https://github.com/sentinez/sentinez/issues/589)) | [internal/sentinezhttp/memory/central.go](../internal/sentinezhttp/memory/central.go) `setting` | The sink uses its own last result as the base: a deleted ruleset never goes away |
| L16 ([#591](https://github.com/sentinez/sentinez/issues/591)) | [internal/sentinezhttp/memory/secrulesets/secrulesets.go](../internal/sentinezhttp/memory/secrulesets/secrulesets.go) `crsMap` | An unset CRS version, the default of the console, is an error instead of the latest version |
| L17 ([#592](https://github.com/sentinez/sentinez/issues/592)) | [defense/szcrs/waf_setting.go](../staging/src/github.com/sentinez/defense/szcrs/waf_setting.go) `thresholdVars` | Threshold 0 is 10 inbound, the proto and the console say 5 |
| L18 ([#593](https://github.com/sentinez/sentinez/issues/593)) | [defense/szcrs/waf_setting.go](../staging/src/github.com/sentinez/defense/szcrs/waf_setting.go) `setupDirectives` | The response categories can be enabled but never see a response body |
| L19 ([#594](https://github.com/sentinez/sentinez/issues/594)) | [defense/szrule/rule_match.go](../staging/src/github.com/sentinez/defense/szrule/rule_match.go) `matchSourceQuery` | The keys `query` and `header` mean presence, so a rule on a parameter of that name never matches it |
| L20 ([#595](https://github.com/sentinez/sentinez/issues/595)) | [pkg/network/httpx/context.go](../pkg/network/httpx/context.go) `HasHeader` | A presence rule on `x-debug` or `X-API-Key` never matches |
| L21 ([#597](https://github.com/sentinez/sentinez/issues/597)) | [defense/szrule/rule_match.go](../staging/src/github.com/sentinez/defense/szrule/rule_match.go) `matchIP` | A non-canonical IPv6 or an IPv4-mapped prefix never matches |
| L22 ([#600](https://github.com/sentinez/sentinez/issues/600)) | [pkg/network/httpx/quic/server.go](../pkg/network/httpx/quic/server.go) `serve`, `Shutdown` | Every restart of the default engine cuts the TCP requests in flight; the log exporter closes before the server |
| L23 ([#601](https://github.com/sentinez/sentinez/issues/601)) | [core/szgrpc/grpc.go](../staging/src/github.com/sentinez/core/szgrpc/grpc.go) `Shutdown` | `GracefulStop` has no bound: one stalled call on :8443 keeps the edge from stopping |
| L24 ([#604](https://github.com/sentinez/sentinez/issues/604)) | [internal/sentinezhttp/memory/central.go](../internal/sentinezhttp/memory/central.go) `Replace`, `Apply` | A row of an unknown type fails the whole snapshot, again and again |
| L25 ([#605](https://github.com/sentinez/sentinez/issues/605)) | [internal/sentinezhttp/handlers/contents/caching.go](../internal/sentinezhttp/handlers/contents/caching.go) `logMatched` | MISS and BYPASS events have the domain and path of the upstream |
| L26 ([#607](https://github.com/sentinez/sentinez/issues/607)) | [internal/sentinezhttp/memory/limiters.go](../internal/sentinezhttp/memory/limiters.go) `newLimiterEntry` | `timeWindow: 0s` in `proxy.yaml` loads, then divides by zero on each request |
| L27 ([#608](https://github.com/sentinez/sentinez/issues/608)) | [pkg/network/altsvc.go](../pkg/network/altsvc.go) `RoundTrip` | A POST may run twice, and one aborted request turns HTTP/3 off for that upstream |
| L28 ([#610](https://github.com/sentinez/sentinez/issues/610)) | [pkg/apps/dmz/edge/centraldata.go](../pkg/apps/dmz/edge/centraldata.go) `followCentralData` | The settings are not fenced by the leader term *(needs verification)* |
| L29 ([#611](https://github.com/sentinez/sentinez/issues/611)) | [pkg/apps/dmz/edge/sentinez_edge.go](../pkg/apps/dmz/edge/sentinez_edge.go) `Shutdown` | A nil engine panics and hides the configuration error that stopped the start |

## 12.2 Security

| # | Location | Problem |
|---|---|---|
| S6 ([#390](https://github.com/sentinez/sentinez/issues/390)) | [pkg/network/httpx/context.go](../pkg/network/httpx/context.go), realtime WebSocket | `CheckOrigin` always returns `true` |
| S8 ([#464](https://github.com/sentinez/sentinez/issues/464)) | [recept lib/pkg.ts](../ui/apps/recept/src/lib/pkg.ts) | The package doc is rendered by `marked` and inserted with `set:html`, raw HTML passing through: a comment of a `pkg/` file can put live markup (scripts) on the package page |
| S13 ([#572](https://github.com/sentinez/sentinez/issues/572)) | [contrib/httphz/request_context.go](../staging/src/github.com/sentinez/contrib/httphz/request_context.go) `Path` | Hertz only: rules on PATH see the raw path, `/%61dmin` and `//admin` pass a block of `/admin` |
| S14 ([#573](https://github.com/sentinez/sentinez/issues/573)) | [controlplane/apps/platform/v1/service/service.go](../staging/src/github.com/sentinez/controlplane/apps/platform/v1/service/service.go) `claimDomain` | A resource without a namespace may claim `<other>.<SZ_EDGE_DOMAIN>` and receive the traffic of that tenant |
| S15 ([#574](https://github.com/sentinez/sentinez/issues/574)) | [pkg/network/httpx/context.go](../pkg/network/httpx/context.go) `Path` | std/quic: `/x/%2e%2e/admin` and `/%2Fadmin` pass the rules and the routing on `/admin` |
| S16 ([#575](https://github.com/sentinez/sentinez/issues/575)) | [defense/szruleset/handlers.go](../staging/src/github.com/sentinez/defense/szruleset/handlers.go) `processRequestConnection` | Coraza v3.8.1 ignores the query after a raw `#`, the upstream does not |
| S17 ([#576](https://github.com/sentinez/sentinez/issues/576)) | [pkg/network/httpx/request.go](../pkg/network/httpx/request.go) `queryValue` | Query and header conditions see the first value only and skip pairs with `;` or a bad escape |
| S18 ([#577](https://github.com/sentinez/sentinez/issues/577)) | [internal/sentinezhttp/handlers/contents/caching.go](../internal/sentinezhttp/handlers/contents/caching.go) `makeKey` | Responses varied by a traffic rule are cached under the plain key |
| S19 ([#578](https://github.com/sentinez/sentinez/issues/578)) | [defense/szcrs/waf_loader.go](../staging/src/github.com/sentinez/defense/szcrs/waf_loader.go) `setupDirectives` | No rule on `REQBODY_ERROR`: a malformed multipart reaches the upstream uninspected |
| S20 ([#579](https://github.com/sentinez/sentinez/issues/579)) | [defense/szscript/internal/sandbox/sandbox.go](../staging/src/github.com/sentinez/defense/szscript/internal/sandbox/sandbox.go) `NewState` | A Lua pattern on a multi-MB body overflows the Go stack and ends the process; a slower one times out and the request passes |
| S21 ([#580](https://github.com/sentinez/sentinez/issues/580)) | [contrib/httphz/request_context.go](../staging/src/github.com/sentinez/contrib/httphz/request_context.go) `ServerName` | Hertz over h2: no SNI/Host check, one tenant can fill the CDN cache of another |
| S22 ([#581](https://github.com/sentinez/sentinez/issues/581)) | [contrib/httphz/request_context.go](../staging/src/github.com/sentinez/contrib/httphz/request_context.go) `Body` | Hertz only: `Body()` ignores `BodyLimit`, a client chooses how much is buffered |
| S23 ([#584](https://github.com/sentinez/sentinez/issues/584)) | [pkg/network/passthrough.go](../pkg/network/passthrough.go) `passthrough` | A passthrough upstream that is the edge itself loops until the descriptors run out |
| S24 ([#585](https://github.com/sentinez/sentinez/issues/585)) | [pkg/network/transporter.go](../pkg/network/transporter.go) `StandardTransporter` | SSRF: an upstream may point at the edge host, its private network or the metadata service |
| S25 ([#590](https://github.com/sentinez/sentinez/issues/590)) | [defense/szcrs/waf_expr.go](../staging/src/github.com/sentinez/defense/szcrs/waf_expr.go) `ipLink`, `valueLink` | A very long exclusion list ends the SecLang parsing without an error: no CRS rule is loaded |
| S26 ([#596](https://github.com/sentinez/sentinez/issues/596)) | [defense/szrule/rule_match.go](../staging/src/github.com/sentinez/defense/szrule/rule_match.go) `matchSourceHost` | The case, port or trailing dot of the Host header bypasses a HOST rule |
| S27 ([#598](https://github.com/sentinez/sentinez/issues/598)) | [pkg/network/httpx/reverse_proxy.go](../pkg/network/httpx/reverse_proxy.go) `NewReverseProxy` | `Connection: X-Real-Ip` removes the headers the edge set for the upstream |
| S28 ([#599](https://github.com/sentinez/sentinez/issues/599)) | [contrib/httphz/proxy/ws_reverse_proxy.go](../staging/src/github.com/sentinez/contrib/httphz/proxy/ws_reverse_proxy.go) | Hertz only: spoofed client address, and upstream connections never closed |
| S29 ([#602](https://github.com/sentinez/sentinez/issues/602)) | [pkg/szmsg/platform/kafka/kafka.go](../staging/src/github.com/sentinez/pkg/szmsg/platform/kafka/kafka.go) `NewProducer` | During a Kafka outage the events buffer by count, not bytes; an event over 1 MB is dropped silently |
| S30 ([#603](https://github.com/sentinez/sentinez/issues/603)) | [internal/sentinezhttp/memory/proxies.go](../internal/sentinezhttp/memory/proxies.go) `upstreamServers` | One server used over HTTP and HTTPS: every location uses the first protocol |
| S31 ([#606](https://github.com/sentinez/sentinez/issues/606)) | [defense/szcrs/waf_expr.go](../staging/src/github.com/sentinez/defense/szcrs/waf_expr.go) `stringLink` | `%0A` in the path makes a request match an exclusion anchored with `^` |
| S32 ([#609](https://github.com/sentinez/sentinez/issues/609)) | [internal/sentinezhttp/handlers/routing/standard.go](../internal/sentinezhttp/handlers/routing/standard.go) | The decoded path is logged unescaped: `%0a` forges log lines |
| S33 ([#612](https://github.com/sentinez/sentinez/issues/612)) | [pkg/network/wsz/manager.go](../pkg/network/wsz/manager.go) | Connections are keyed by an id the client chooses, so one replaces another |

## 12.3 Unfinished features

- [#393](https://github.com/sentinez/sentinez/issues/393) A standalone edge gets no control plane changes: they reach the
  edge only through `szcentraldata`, which the zone leader of a clustered
  edge follows (Consul, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY`). Otherwise the
  edge reads `proxy.yaml` once at startup and never reloads it.
- [#395](https://github.com/sentinez/sentinez/issues/395) Old DBs keep the redundant single `resource_id` index: the
  composite index `(resource_id, <time>)` was added to every event table, but
  schema sync never drops indexes (same cause as L1: no migrations).
- [#396](https://github.com/sentinez/sentinez/issues/396) [deploy/docker/docker-compose.yaml](../deploy/docker/docker-compose.yaml)
  creates the event topics with 3 partitions and disables topic auto-create,
  so the producer's `DefaultTopicPartitions` (6) never applies in that
  setup.
- [#398](https://github.com/sentinez/sentinez/issues/398) The zone leader writes the zone status
  (`sentinez/dmz/edge/zone/<zone>/status`) and follows centraldata; nothing
  reads the status.
- [#401](https://github.com/sentinez/sentinez/issues/401) `pkg/szstorage/dbx/platform/clickhouse` is an empty
  package; `SZ_TIMESCALE_URI`, `SZ_CLICKHOUSE_URI` are declared but unused.
- [#402](https://github.com/sentinez/sentinez/issues/402) `DataPlaneService` has no handler.
- [#403](https://github.com/sentinez/sentinez/issues/403) `wsz.WebSocket.Shutdown` is a no-op (`httpx/std.Shutdown` is a
  placeholder).
- [#405](https://github.com/sentinez/sentinez/issues/405) IAM: a user who signed up with a passkey cannot add a password
  (there is no "link" RPC for `LOCAL`). The console has `PasskeyLink()` in
  `lib/api/iam/passkey.ts` but no page calls it.
- [#521](https://github.com/sentinez/sentinez/issues/521) IAM: a user cannot change their email. `UpdateUser` only renames the
  user; a change of email needs a confirmation link sent to the new address,
  then the user and its accounts updated in one transaction.

## 12.4 Release and tooling

These were found while preparing 0.0.1 ([13-release.md](13-release.md)).
R1 blocks the release.

| # | Location | Problem |
|---|---|---|
| R1 ([#383](https://github.com/sentinez/sentinez/issues/383)) | `go.mod` of `core`, `defense`, `pkg`, `controlplane`, `contrib/httphz`, `tools` | The modules require `sentinez/api v0.0.0`, the zero pseudo-version `v0.0.0-00010101000000-…` of `contrib/pkg` and `pkg`, or pseudo-versions of monorepo commits. Go ignores the `replace` of a dependency, so `go get` of these modules fails outside the repo. Before tagging, bump the requires to the release version (13.2) |
| R4 ([#386](https://github.com/sentinez/sentinez/issues/386)) | `cmd/sz*/Makefile`, `sz.<svc>.image.build` | Images are only tagged `$(TAG):latest`; a versioned tag has to be added by hand with `docker tag` |
| R5 ([#387](https://github.com/sentinez/sentinez/issues/387)) | [hack/gomodules.sh](../hack/gomodules.sh) | `bpf` is published but not listed, so lint, `go mod tidy`, tests, CI and `make release.check` all skip it (`integration` is listed now) |
