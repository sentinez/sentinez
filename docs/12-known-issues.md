# 12. Known issues

This list was compiled while reading the code at commit `47e5f876` and
reviewed again at `d64307d3`, `83b43464` and, for the edge, `0fe7512e`
and `3f07f9f6`. Each entry gives the location and the
consequence so it can be turned into an issue. Entries marked *(needs
verification)* are inferred from the code and have not been reproduced.
Remove an entry once it is fixed.

## 12.1 Logic bugs (affect behavior)

| # | Location | Problem |
|---|---|---|
| L30 ([#709](https://github.com/sentinez/sentinez/issues/709)) | [contrib/httphz/proxy/reverse_proxy.go](../staging/src/github.com/sentinez/contrib/httphz/proxy/reverse_proxy.go) `NewReverseProxy` | Hertz: an endless response keeps its upstream connection after the client left; one that is not SSE is read whole into memory |
| L31 ([#716](https://github.com/sentinez/sentinez/issues/716)) | [internal/dmz/dmzhttp/handlers/contents/caching.go](../internal/dmz/dmzhttp/handlers/contents/caching.go) `makeKey` | The CDN key has the first `Accept-Encoding` line only: a client may get an encoding it cannot read |
| L32 ([#718](https://github.com/sentinez/sentinez/issues/718)) | [pkg/cluster/syncmap.go](../pkg/cluster/syncmap.go) `write` | A setting over 1 MiB is applied by the leader of the zone only: Olric refuses it, the other edges keep the old rules |
| L33 ([#719](https://github.com/sentinez/sentinez/issues/719)) | [pkg/settingstore/dir.go](../pkg/settingstore/dir.go) `list` | One unreadable file of the `szctl` directory store blocks every `szctl` setting; a text starting with `"? "` makes one |
| L34 ([#720](https://github.com/sentinez/sentinez/issues/720)) | [pkg/apps/dataplane/meter.go](../pkg/apps/dataplane/meter.go) `follow` | Past about 1450 new connections a second `flows` is full: the next ones, of every tenant, are never counted |
| L35 ([#721](https://github.com/sentinez/sentinez/issues/721)) | [pkg/apps/dataplane/meter.go](../pkg/apps/dataplane/meter.go) `handOver` | Two QUIC connections of one client socket are billed to the resource told last |
| L36 ([#722](https://github.com/sentinez/sentinez/issues/722)) | [pkg/apps/dataplane/meter.go](../pkg/apps/dataplane/meter.go) `track` | The traffic of a connection the edge does not tell is billed to whoever has its ip:port before or after |
| L37 ([#723](https://github.com/sentinez/sentinez/issues/723)) | [pkg/apps/dataplane/firewall.go](../pkg/apps/dataplane/firewall.go) `block` | Blocking `::/64` (`::/16` to `::/80`) drops all of IPv4 |
| L38 ([#725](https://github.com/sentinez/sentinez/issues/725)) | [defense/szscript/rule_cond.go](../staging/src/github.com/sentinez/defense/szscript/rule_cond.go) `contains` | `ctx:ip():find(...)` and other conditions the schema refuses load from a script or `szctl`, and never match |
| L39 ([#726](https://github.com/sentinez/sentinez/issues/726)) | [pkg/network/httpx/context.go](../pkg/network/httpx/context.go) `Header` | std, quic: the rules do not see `Host`, `Transfer-Encoding` nor `Trailer`; CRS 920180 fires on every chunked HTTP/1.1 POST |
| L40 ([#729](https://github.com/sentinez/sentinez/issues/729)) | [internal/dmz/dmzhttp/memory/routes/routes.go](../internal/dmz/dmzhttp/memory/routes/routes.go) `forward` | `$request_uri` is the rewritten path on std and quic, a full URL on Hertz |
| L41 ([#732](https://github.com/sentinez/sentinez/issues/732)) | [pkg/network/httpx/response.go](../pkg/network/httpx/response.go) `WriteHeader` | std, quic: a 1xx of the origin drops the response headers the edge set |
| L42 ([#733](https://github.com/sentinez/sentinez/issues/733)) | [core/szhttp/helper.go](../staging/src/github.com/sentinez/core/szhttp/helper.go) `Cookie` | One malformed cookie hides all the others: the challenge pass and the waiting room ticket are not found |
| L43 ([#734](https://github.com/sentinez/sentinez/issues/734)) | [internal/dmz/dmzhttp/memory/central.go](../internal/dmz/dmzhttp/memory/central.go) `setting` | The scripts and ruleset a console resource takes from `szctl` or `proxy.yaml` go stale |
| L44 ([#735](https://github.com/sentinez/sentinez/issues/735)) | [internal/dmz/dmzhttp/memory/catalog.go](../internal/dmz/dmzhttp/memory/catalog.go) `Catalog` | `szctl delete setting --wait` returns while the edges still serve the setting |
| L45 ([#736](https://github.com/sentinez/sentinez/issues/736)) | [internal/dmz/dmzgrpc/api_put.go](../internal/dmz/dmzgrpc/api_put.go) `prepare` | `PutSetting` accepts fields the edge does not know (version skew) |
| L46 ([#738](https://github.com/sentinez/sentinez/issues/738)) | [pkg/apps/dataplane/firewall.go](../pkg/apps/dataplane/firewall.go) `block` | `BlockIP` with a duration ends a block of `SZ_DATAPLANE_BLOCKLIST` |
| L47 ([#739](https://github.com/sentinez/sentinez/issues/739)) | [defense/szscript/internal/sandbox/pattern.go](../staging/src/github.com/sentinez/defense/szscript/internal/sandbox/pattern.go) | `%f` in a Lua pattern is read as the letter f, and never matches |
| L48 ([#740](https://github.com/sentinez/sentinez/issues/740)) | [docs/04-rule-engine.md](../docs/04-rule-engine.md) | The example of "Lua rule scripts" is refused at load |

## 12.2 Security

| # | Location | Problem |
|---|---|---|
| S34 ([#672](https://github.com/sentinez/sentinez/issues/672)) | [pkg/apps/realtime/handlers/realtime.go](../pkg/apps/realtime/handlers/realtime.go) `handle` | The WebSocket gateway does not authenticate its clients: outside of a browser, anyone who reaches the port reads every message and sends some under any name |
| S35 ([#701](https://github.com/sentinez/sentinez/issues/701)) | [pkg/network/httpx/std/deadline.go](../pkg/network/httpx/std/deadline.go) `Read` | Over HTTP/3, a body stalled for 30 s passes the WAF, the BODY rules and `ctx:body()`: they judge what came, the upstream gets it all |
| S36 ([#702](https://github.com/sentinez/sentinez/issues/702)) | [internal/dmz/dmzhttp/handlers/contents/caching.go](../internal/dmz/dmzhttp/handlers/contents/caching.go) `makeKey` | The CDN key has neither the body of a `GET` nor `X-Forwarded-Host` nor `X-HTTP-Method-Override`: a client poisons the cache of an origin that reads one |
| S37 ([#703](https://github.com/sentinez/sentinez/issues/703)) | [common/szruntime/queue/queue.go](../staging/src/github.com/sentinez/common/szruntime/queue/queue.go) `New` | A waiting room allocates `maxConcurrent` places at load, without an upper bound: a huge one of a tenant runs every edge out of memory |
| S38 ([#704](https://github.com/sentinez/sentinez/issues/704)) | [controlplane/pkg/clients/clients.go](../staging/src/github.com/sentinez/controlplane/pkg/clients/clients.go) `DialCentralData` | A row over 4 MiB, which a member of any tenant can store, stops the sync of centraldata for every tenant |
| S39 ([#705](https://github.com/sentinez/sentinez/issues/705)) | [pkg/network/httpx/response.go](../pkg/network/httpx/response.go) `send` | No write deadline (std, quic): a client that stops reading holds every connection to an upstream, and the others hang |
| S40 ([#706](https://github.com/sentinez/sentinez/issues/706)) | [defense/szruleset/handlers.go](../staging/src/github.com/sentinez/defense/szruleset/handlers.go) `processRequestBody` | With body access, the CRS costs about 9 ms of CPU per KB of body, and neither a time limit nor the client leaving stops it |
| S41 ([#707](https://github.com/sentinez/sentinez/issues/707)) | [defense/szcrs/waf_body.go](../staging/src/github.com/sentinez/defense/szcrs/waf_body.go) `_requestBodyRules` | Without `PROTOCOL_ENFORCEMENT`, a body without a Content-Type passes uninspected past 1000 arguments; Hertz then sends it as a form |
| S42 ([#708](https://github.com/sentinez/sentinez/issues/708)) | [contrib/httphz/proxy/reverse_proxy.go](../staging/src/github.com/sentinez/contrib/httphz/proxy/reverse_proxy.go) `Serve` | Hertz: after a `103` of the origin or a `CONNECT` of a client, a visitor gets the response of another |
| S43 ([#710](https://github.com/sentinez/sentinez/issues/710)) | [defense/szruleset/handlers.go](../staging/src/github.com/sentinez/defense/szruleset/handlers.go) `writeRequestBody` | Coraza creates a temporary file per file part of a multipart body, without a limit |
| S44 ([#711](https://github.com/sentinez/sentinez/issues/711)) | [defense/szscript/program.go](../staging/src/github.com/sentinez/defense/szscript/program.go) `Call` | The 50 ms of a script hook include the wait for the body: a client that sends it slowly skips the hook, or gets 503 |
| S45 ([#712](https://github.com/sentinez/sentinez/issues/712)) | [pkg/network/httpx/reverse_proxy.go](../pkg/network/httpx/reverse_proxy.go) `Serve` | An HTTP upstream that is the edge itself loops without a bound |
| S46 ([#713](https://github.com/sentinez/sentinez/issues/713)) | [contrib/httphz/request_body.go](../staging/src/github.com/sentinez/contrib/httphz/request_body.go) `cut` | Hertz: the unsent rest of a body is read as the next request |
| S47 ([#714](https://github.com/sentinez/sentinez/issues/714)) | [core/szhttp/path.go](../staging/src/github.com/sentinez/core/szhttp/path.go) `dotSegment` | `/x/..;/admin` and `/x/..%5cadmin` pass the PATH rules; an origin such as Tomcat or IIS may serve `/admin` *(needs verification)* |
| S48 ([#715](https://github.com/sentinez/sentinez/issues/715)) | [pkg/network/httpx/quic/server.go](../pkg/network/httpx/quic/server.go) `NewServer` | HTTP/3 has no time limit on the request headers: a client holds streams for free |
| S49 ([#717](https://github.com/sentinez/sentinez/issues/717)) | [internal/dmz/dmzhttp/memory/sync.go](../internal/dmz/dmzhttp/memory/sync.go) `applyCentral` | A console tenant takes the namespace `szctl` manages for another tenant, with its scripts and ruleset |
| S50 ([#724](https://github.com/sentinez/sentinez/issues/724)) | [bpf/sentinez/sz_security.h](../staging/src/github.com/sentinez/bpf/sentinez/sz_security.h) `parse_transport` | QUIC v2 connections are not counted by `SZ_DATAPLANE_FLOOD_CONNECTIONS` |
| S51 ([#727](https://github.com/sentinez/sentinez/issues/727)) | [pkg/pools/exchange/exchange.go](../pkg/pools/exchange/exchange.go) `SetResponseHeader` | A response header a script sets from the request (CORS origin) is cached and given to others |
| S52 ([#728](https://github.com/sentinez/sentinez/issues/728)) | [internal/dmz/dmzhttp/handlers/contents/caching.go](../internal/dmz/dmzhttp/handlers/contents/caching.go) `makeKey` | The CDN key has no namespace: a domain moved to another tenant serves the cached pages of the former one for up to 1h |
| S53 ([#730](https://github.com/sentinez/sentinez/issues/730)) | [pkg/network/httpx/reverse_proxy.go](../pkg/network/httpx/reverse_proxy.go) `Serve` | std, quic: any `Upgrade` is tunneled, not only websocket: the requests inside skip the chain |
| S54 ([#731](https://github.com/sentinez/sentinez/issues/731)) | [contrib/httphz/server.go](../staging/src/github.com/sentinez/contrib/httphz/server.go) `buildHandler` | Hertz: the spaces of an HTTP/2 `:method` or `:path` go raw in the request line sent upstream |
| S55 ([#737](https://github.com/sentinez/sentinez/issues/737)) | [bpf/sentinez/sz_security.h](../staging/src/github.com/sentinez/bpf/sentinez/sz_security.h) `parse_source` | Frames that keep a VLAN tag skip the blocks and the flood limits *(needs verification)* |

## 12.3 Unfinished features

- [#393](https://github.com/sentinez/sentinez/issues/393) A standalone edge gets no control plane changes: they reach the
  edge only through `szcentraldata`, which the zone leader of a clustered
  edge follows (Consul, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY`). Otherwise the
  edge reads `proxy.yaml` once at startup and never reloads it.
- [#398](https://github.com/sentinez/sentinez/issues/398) The zone leader writes the zone status
  (`sentinez/dmz/edge/zone/<zone>/status`) and follows centraldata; nothing
  reads the status.
- [#401](https://github.com/sentinez/sentinez/issues/401) `common/szstorage/dbx/platform/clickhouse` is an empty
  package; `SZ_TIMESCALE_URI`, `SZ_CLICKHOUSE_URI` are declared but unused.
- [#405](https://github.com/sentinez/sentinez/issues/405) IAM: a user who signed up with a passkey cannot add a password
  (there is no "link" RPC for `LOCAL`). The other way works: the account
  settings page of the console adds a passkey (`PasskeyLink()`).
- [#521](https://github.com/sentinez/sentinez/issues/521) IAM: a user cannot change their email. `UpdateUser` only renames the
  user; a change of email needs a confirmation link sent to the new address,
  then the user and its accounts updated in one transaction.

## 12.4 Release and tooling

These were found while preparing 0.0.1 ([13-release.md](13-release.md)).
R1 blocks the release.

| # | Location | Problem |
|---|---|---|
| R1 ([#383](https://github.com/sentinez/sentinez/issues/383)) | `go.mod` of the modules under `staging/` | The modules require each other at `v0.0.1`, which is not tagged yet. Go ignores the `replace` of a dependency, so `go get` of these modules fails outside the repo until the tags of 13.2 are pushed |
| R4 ([#386](https://github.com/sentinez/sentinez/issues/386)) | `cmd/sz*/Makefile`, `sz.<svc>.image.build` | Images are only tagged `$(TAG):latest`; a versioned tag has to be added by hand with `docker tag` |
