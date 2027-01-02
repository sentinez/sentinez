# 14. Release test plan

These are the checks a release must pass before it is tagged
([13-release.md](13-release.md), step 3). 14.2 lists the automated gates,
and 14.3 lists the manual tests on a running system. Record each run in 14.5.

## 14.1 Environment

Use a fresh checkout on Linux. Follow
[02-getting-started.md](02-getting-started.md) to set it up:

- `make compose.up`: Postgres/TimescaleDB, Consul, Kafka, ClickHouse and the
  OTLP collector.
- `sudo tee -a /etc/hosts < deploy/hosts`.
- Certificates for the edge: `./hack/mkcert-local.sh`.
- A **new** database. One created before 0.0.1 is not supported: the
  schema sync only adds, it renames, retypes and drops nothing.
- The services, each started with `make sz.<svc>.run`: apiserver, realtime,
  greeter, collector, centraldata and edge. The dataplane is only needed for
  `DPL`.
- The console: `cd ui && pnpm install && pnpm dev` (http://localhost:3000).
- An upstream on `sentinez.upstream:80` that echoes the request, headers
  included. For example:
  `docker run --rm -p 80:8080 mendhak/http-https-echo`.

In the edge tests, `$EDGE` is the domain of the setting under test, reached
on the edge's listen address. The tests use the shipped
[cmd/szedge/v1/proxy.yaml](../cmd/szedge/v1/proxy.yaml), whose domain is
`badcheese.is.s6z.io.vn`. To run without the internet, point the domain of
that file at a local upstream.

## 14.2 Automated gates

| Id | Command | Pass when |
|---|---|---|
| A-01 | `make release.check` | It exits 0. It runs gofmt, golangci-lint in every module, `buf lint`, `go test` in every module, and builds every service |
| A-02 | `cd ui && pnpm lint && pnpm typecheck && pnpm build` | All three exit 0 (lint runs with `--max-warnings 0`) |
| A-03 | `go test -race ./internal/dmz/dmzproxy ./internal/dmz/dmzproxy/handlers/... ./pkg/apps/edge/... ./pkg/apps/dataplane/...` (root) | No race is reported |
| A-04 | `make bench` | No benchmark of the request path regresses by more than 10% against the README table |
| A-05 | `cd api && buf breaking --against '.git#branch=main'` | Not a gate for 0.0.1 (there is no earlier release). Record the result for later releases |

The tests already guard these contracts:

- The Lua stage names map onto the edge chain:
  `internal/dmz/dmzproxy/handlers/script_stages_test.go`.
- The shipped `proxy.yaml` imports into the control plane:
  `pkg/apps/controlplane/proxyimport_test.go`.
- The edge setting is normalized: `common/szdef/normalize`.

## 14.3 Manual tests

Each test lists its steps and the result it expects. Run them in order,
because later tests reuse the state that earlier ones create.

### INS: install and start

| Id | Steps | Expected |
|---|---|---|
| INS-01 | `make` | Every binary is built under `cmd/<svc>/bin` or `cmd/<svc>/v1/bin` |
| INS-02 | Start apiserver without `SZ_DATA_KEY` | It does not start, and the log names the missing key |
| INS-03 | Start apiserver with `SZ_CONSUL_URI` set to an address nobody listens on | It does not start |
| INS-04 | Start every service | Each banner shows the release version (`core.Version`). The tables are created in the new database |
| INS-05 | Open http://sentinez.apps.apiserver:8080/swagger/ | The Swagger UI lists the IAM, tenant, security and analytic services |
| INS-06 | `make consul.proxy.put`, then restart apiserver and edge | The apiserver imports the file under the tenant `admin`. The edge reads its setting from Consul |
| INS-07 | Start the edge with `SZ_KAFKA_URI=sentinez.kafka:9092` (no scheme), then centraldata with `SZ_OLRIC_URI=sentinez.dmz.edge.01:3320` | Neither starts; the log names the URI without a scheme |
| INS-08 | Start a lone edge without `SZ_OLRIC_ADDRESS`, then `ss -ltn` | Olric listens on `127.0.0.1:3320` only |
| INS-09 | Start the clustered edges of deploy/docker/cluster, then `ss -ltn` in a container | Olric (3320) and memberlist (7777) listen on the private IP of the container, not on `0.0.0.0` |
| INS-10 | Edge with `SZ_OLRIC_PASSWORD`: `redis-cli -p 3320 PING` from its host, then `redis-cli -p 3320 -a <password> PING` | The first is refused (`Authentication required`), the second answers `PONG` |
| INS-11 | Two clustered edges with different `SZ_GOSSIP_KEY` | The second does not join; with the same key it does |

### EDG: edge routing

| Id | Steps | Expected |
|---|---|---|
| EDG-01 | `curl -k https://$EDGE/local/anything` | The upstream receives `/anything` (from `proxyRewrite`) along with `X-Forwarded-*`, `X-Real-IP` and `Host` |
| EDG-02 | Request with a `Host` that no setting has | `403` page from `domain` |
| EDG-03 | `curl -k --http3 https://$EDGE/local/` | Served over HTTP/3. A JA4 fingerprint is in the log of the request |
| EDG-04 | Make every upstream of a location unreachable | `502` page |
| EDG-05 | Request with an id in the log | The log line has the request id, `tenant_id` and `resource_id`, and GeoIP fields for a public IP |
| EDG-06 | `SZ_TENANT_MAX_REQUESTS=2`, two tenants on one edge, an upstream that takes 5 s to answer: send 3 requests at once to two domains of the first, then one to a domain of the second | Two of the first tenant are served, the third gets a `503` page with `Retry-After`. The one of the second is served. One more of the first is served once the two end |
| EDG-07 | `SZ_TENANT_MAX_UPSTREAM_CONNS=4`, two domains of one tenant with an origin each, and one of another tenant; an origin that takes 2 s to answer: send 6 requests at once to the first domain, one to each other domain meanwhile, then one to the second domain once they end | Four of the six are served, two get `502`, and so does the second domain; the other tenant is served. Once they end the second domain is served: it takes the place of an idle connection |

### SEC: SecRule, limiter and CRS

| Id | Steps | Expected |
|---|---|---|
| SEC-01 | `curl -k https://$EDGE/block` (a GET) | `403`. The rule "(Path AND Method) OR IP" matches |
| SEC-02 | `curl -k -X POST https://$EDGE/block` | Not blocked by that rule |
| SEC-03 | `curl -k -H 'X-Forwarded-For: 1.1.1.1' https://$EDGE/`, without `SZ_TRUSTED_PROXIES` | Not blocked by the IP branch: the header of a client that is no trusted proxy is ignored. With `SZ_TRUSTED_PROXIES=127.0.0.1` and the request from the loopback, `403` from the IP branch |
| SEC-04 | Open `https://$EDGE/login` in a browser | Proof-of-work page. After the checkbox, the page loads and a `pow-pass` cookie is set. The next GET in the hour skips the challenge |
| SEC-05 | Send 101 requests in under 5 s from one IP: `for i in $(seq 101); do curl -sk -o /dev/null -w '%{http_code}\n' https://$EDGE/local/; done \| sort \| uniq -c` | The 101st request gets `429`. The IP is limited for `timeout` (5 s) from the first `429`, even if it keeps sending, then served again |
| SEC-06 | Keep SEC-05 going from a second IP | The second IP is not limited (the limit is per key). Two IPv6 addresses of the same /64 share one limit |
| SEC-07 | `curl -k "https://$EDGE/local/?q=<script>alert(1)</script>"` with the CRS `mode: ENGINE_MODE_ON` | `403` page. A `LOG_TYPE_SECRULESET` event is logged |
| SEC-08 | SEC-07 with `mode: ENGINE_MODE_DETECTION_ONLY` | Reaches the upstream, and the event is still logged |
| SEC-09 | Exclude the rule that SEC-07 hit for `/local`, in `proxy.yaml`; restart the edge | SEC-07 reaches the upstream |
| SEC-10 | Run SEC-07 with `version: CRS_VERSION_V4_16_0` | Same result as SEC-07 |
| SEC-11 | `curl -k -X POST --data 'q=<script>alert(1)</script>' https://$EDGE/local/`, then a clean POST of 1 MiB | The first gets the `403` page. The upstream receives the second body whole |
| SEC-12 | With `CATEGORY_DATA_LEAKAGES_SQL` in `categories` and `outbound: 4`, an upstream answering a `text/html` body a response rule matches (e.g. a SQL error message, CRS 951xxx) | The client gets the error page of the interruption, never the upstream body |
| SEC-13 | `curl http://127.0.0.1:6060/debug/pprof/` on the edge host, without `SZ_PPROF_ADDRESS` | Connection refused: pprof is off. With `SZ_PPROF_ADDRESS=127.0.0.1:6060`, the pprof index, and from another host still refused |
| SEC-14 | A secrule `script` of `if not ctx:tls_pqc() then return SZ_BLOCK end` on one domain; request it with `curl --curves X25519MLKEM768` (OpenSSL 3.5+), then with `curl --curves X25519`, then another domain with the latter | The first is served. The second fails in the handshake (`handshake failure`), and the edge logs `refused ... handshakes of classical clients`. The other domain is served. Once the rule is removed, so is the first one |

### CDN: cache

| Id | Steps | Expected |
|---|---|---|
| CDN-01 | GET the same cacheable URL twice | The second response has `X-Cache: HIT`, and the upstream sees one request |
| CDN-02 | GET `/login` twice | No `X-Cache: HIT`. The challenge of SEC-04 still applies |
| CDN-03 | The same URL with another `Accept-Encoding` | A miss (a separate cache key) |
| CDN-04 | `POST` the same cached URL twice | No `X-Cache: HIT`: the upstream sees both requests |
| CDN-05 | GET a cached URL with `Authorization: Bearer x`, then without, the origin sending no `public` | The second response is no `HIT` of the first |
| CDN-06 | GET a URL the origin answers with `Cache-Control: max-age=5`, again after 6 s | The second response is a miss |
| CDN-07 | GET a cached URL with 10,000 different queries (`?r=1`, `?r=2`, ...) | The memory of the edge stays under `SZ_CDN_CACHE_SIZE` plus its baseline; the first queries are evicted |
| CDN-08 | Two edges with `SZ_CDN_CACHE_URI=olric://` (or the same `redis://`): GET a cached URL on the first, then on the second | The second edge answers `X-Cache: HIT`, the upstream sees one request |
| CDN-09 | `SZ_CDN_CACHE_URI=redis://...`, stop Redis, GET a cached URL | The response comes from the upstream, no error; one warning per minute in the edge log |
| CDN-10 | GET a cached URL twice, with the collector running; open Analytic → Logs → CDN rule of the domain | Two events: the first `Miss`, the second `Hit`, each with the first matched rule and its status; a `404` answer is a `Bypass`. The histogram splits by cache status |
| CDN-11 | A traffic rule `header X-Beta == "1"` → `MODIFY_HEADER X-Variant: beta` on a cached URL: GET it with `X-Beta: 1`, then without | The second response is no `HIT` of the first: the plain variant. Each gets a `HIT` of its own variant when repeated |
| CDN-12 | Two tenants on one edge, `SZ_CDN_CACHE_SIZE=16`: GET a cached URL of the first, then 10,000 different queries of a cached URL of the second, then the URL of the first again | The last request is a `HIT`: the second tenant evicted its own entries only |
| CDN-13 | GET a cached URL of a domain, delete the resource, create the same domain for another tenant with another origin, GET the URL within the hour | No `HIT`: the response of the new origin |

### ROOM: waiting room

| Id | Steps | Expected |
|---|---|---|
| ROOM-01 | `make sz.edge.standalone` with a `waitingRooms` room active, `maxConcurrent: 1`; open the site in two browsers | The first gets in. The second gets the `503` waiting page with its position, `Retry-After`, `X-Queue-Position` and the gopher run game |
| ROOM-02 | Leave the first browser idle for `sessionDuration` | The second gets in within one `refreshInterval`, without a reload while it waits |
| ROOM-03 | Waiting, press space or tap the game | The gopher jumps; the score and best (kept in `localStorage`) show below it. The position still updates |
| ROOM-04 | Waiting, with JavaScript off | The page reloads itself every `refreshInterval` (meta refresh) |
| ROOM-05 | Edit or drop the `sz-room-<id>` cookie | A new ticket at the end of the line |
| ROOM-06 | In the console, add a waiting room of `maxConcurrent: 1` whose condition is the path prefix `/checkout`, above a room of the whole site; open `/checkout` in two browsers, then `/` in a third | The second `/checkout` visitor waits; the third gets in through the room of the whole site, its own `sz-room-<id>` cookie |
| ROOM-07 | With ROOM-01 and the collector running, open Analytic → Logs → Waiting room of the domain | One `Admitted` event for the first browser (no position), a `Queued` one with its position on each waiting page of the second; the first browser coming back with its ticket logs nothing |
| ROOM-08 | `SZ_TENANT_MAX_ROOM_PLACES=100`, a tenant with two domains, each with an active room of `maxConcurrent: 60`; then set the first one to 40 | One domain is served. The setting of the other is `WAITING` (`szctl get settings`), with the quota in its reason and in the log of the edge, and is served once the first is lowered. `szctl apply` of a third room over the quota is refused |

### LUA: scripting hooks

| Id | Steps | Expected |
|---|---|---|
| LUA-01 | The shipped `script_example`; request `/local/` | The upstream receives `X-Edge: sentinez`. With debug logs on, the `tag` line is in the log of the request |
| LUA-02 | Hook `http.request/secrule` with a function that calls `ctx:respond(418, "teapot")`, then request `/block` | `418 teapot`. The SecRule stage is skipped, so there is no `403` |
| LUA-03 | Hook `http.response/router` with a function that calls `ctx:set_response_header("X-Seen", "1")` | The response has `X-Seen: 1` |
| LUA-04 | A function that loops forever | Each request is served after at most about 50 ms of script time. The script error is logged and the chain goes on. With `---@on_error block` in the script, the request gets a `503` instead |
| LUA-05 | `---@stage http.request/sec_rate_limit` (the old name) | The edge logs `edge: load '<domain>': … @stage: unknown stage "sec_rate_limit", one of caching, secratelimit, …` and loads none of the namespace's scripts, keeping the ones it held before. The rest of the namespace still loads |
| LUA-06 | `os.execute`, `io.open` or `require` in a script | Not available (sandbox) |
| LUA-07 | A secrule `script` of `if ctx:method() == "GET" and (ctx:path():sub(1, 2) == "/a" or ctx:path():sub(1, 2) == "/b") then return SZ_BLOCK end`; request `GET /a`, `GET /c`, `POST /a` | Only `GET /a` is blocked. The `secrule: matched` event names the rule by its Lua condition, parentheses kept |
| LUA-08 | A secrule `script` using `re.match(ctx:path(), "^/wp-")`, `ctx:ip_in("10.0.0.0/8")`, `ctx:has_header("X-Debug")` or `ctx:tls()` | It loads and matches as the same `expr` (`MATCHES`, an IP CIDR, a header presence, TLS) would |
| LUA-09 | A secrule `script` with a local variable, a loop, or an invalid `re.match` pattern | The setting is refused with an error wrapping `not declarative`, and the previous chain stays |
| LUA-10 | A secrule `expr` of two or groups, the second in `andCondition` (the shipped "Challenge GET/HEAD on /a or /b") | `GET /a/x` is challenged; `GET /c` and `POST /a/x` are not |
| LUA-11 | A secrule `script` of `if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then return SZ_CHALLENGE end`; request `/login` with `curl --curves X25519MLKEM768` (OpenSSL 3.5+), then with `curl --curves X25519` | The first is served, the second gets the challenge page (`403`) |

### CLS: cluster

| Id | Steps | Expected |
|---|---|---|
| CLS-01 | Two edges with `SZ_MEMBERSHIP_ADDRESS`, `SZ_DISCOVERY_ADDRESS`, `SZ_CONSUL_URI` and the same `SZ_ZONE` | They join. One is the leader: `sentinez/dmz/edge/zone/<zone>/status` is written |
| CLS-02 | Stop the leader | The other edge takes over the status key |
| CLS-03 | A setting with a non-default `tenantId` | It is synced between the edges. A setting with `tnt_default` is not (by design) |
| CLS-04 | `szctl apply -f <file> --wait` through one edge, with every edge in `--endpoints` | Every edge serves the setting, without a restart |
| CLS-05 | Stop the leader, then `szctl apply` again | Stored at once, served once another edge leads |
| CLS-06 | Restart every edge | The settings of `szctl` are served from the first request |
| CLS-07 | `szctl apply` on a resource of the console | Refused; its traffic does not change |
| CLS-08 | `szctl` with a certificate other than `sentinez.szctl` | `PermissionDenied`, except `status` |
| CLS-09 | `szctl delete setting <resource>` of one also in `proxy.yaml` | The setting of the file is served again |
| CLS-10 | With `make compose.shell.up` (gVisor), open a shell on edge.02 in the console: `szctl status`, `szctl apply` of a changed setting, `edge-curl <domain>` | The status is the one of edge.02, the write is `PermissionDenied`, the response is the one of edge.02 |
| CLS-11 | In that shell, reach the Internet, Consul, edge.01 and the host; then close it | Nothing answers. `docker ps -a` and `docker network ls` show nothing named `sentinez-shell-*` |

### API: control plane through REST and the console

| Id | Steps | Expected |
|---|---|---|
| API-01 | Start szapiserver on an empty database with `SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL` and `SZ_ADMIN_PASSWORD`, then `PUT /iam/login` with them | A JWT of a user who is a super admin of `tnt_sentinez` |
| API-02 | `POST /iam/account` (new local user), then log in | Both succeed. A second sign-up with the same email is refused |
| API-03 | Register a passkey in the console at http://localhost:3000, log out, log in with it | Both succeed |
| API-04 | Create a tenant and a resource (domain) as user A. List resources as user B, who is not a member | B does not see A's resource (calls are scoped to the caller's tenants) |
| API-05 | Add B as a member of A's tenant | B now sees the resource |
| API-06 | SecRule CRUD (`/security/secrule(s)`) and the console page `security/sec-rule` | Create, get, update, list and delete all work. The condition editor builds valid expressions |
| API-07 | Rate limit and ruleset CRUD (`/security/sec{ratelimit,ruleset}(s)`) and their console pages | As API-06 |
| API-08 | Upload a CA certificate to a resource | Stored sealed: the PEM is not readable in the table. It reads back through the API |
| API-09 | Update a resource, then open the activity page | An audit entry shows the caller and the changed fields |
| API-10 | Call an endpoint that is not public without a token, then with an expired one | `401` |
| API-11 | `POST /platform/edge/cluster` as a super admin, then as a tenant admin | The first creates the cluster, the second gets `403`. Every signed-in user lists it (`GET /platform/edge/clusters`) |
| API-12 | `PUT /platform/edge/route` for a domain: weighted targets summing to 90, then to 100; then `DELETE /platform/edge/cluster` of a targeted cluster | `400` for 90, the route is stored for 100; the delete is refused while the route targets the cluster |
| API-13 | `GET /platform/edge/nodes` and `POST /platform/edge/shell` as a super admin, then as a tenant member | The running edges, a URL and a ticket; `403` for the member. The audit log has both |
| API-14 | Stop `szshell`, or unset `SZ_SHELL_URI`, then open a shell | `503`; the other endpoints work |

### EVT: events and analytics

| Id | Steps | Expected |
|---|---|---|
| EVT-01 | Edge with `SZ_KAFKA_URI`; replay SEC-01, SEC-05 and SEC-07, plus some normal traffic | Messages arrive on the `sentinez.event.http.*` topics (Kafka UI :8088) |
| EVT-02 | Collector running | The rows are in `analytic.*.events`. Each id is prefixed with `SZ_ZONE` |
| EVT-03 | Console `analytic/logs/sec-rule`, `sec-ruleset` and `sec-rate-limit` | The events of EVT-01 are listed. Top values and filters work |
| EVT-04 | Histogram zoom from hours to minutes to seconds | The buckets match the event counts at each resolution |
| EVT-05 | Upstream latency card of the resource page | Shows the upstream latency of EDG-01 |
| EVT-06 | Edge with only `SZ_OTLP_EXTERNAL_URI` | The traffic logs reach the OTLP collector |
| EVT-07 | Console `analytic/dashboards`: a dashboard with a panel of each type, over ranges from 5 minutes to 30 days | The charts match the logs of the same range; no P50, P95 or P99 metric is offered |
| EVT-08 | Early in a month (after 02:00 UTC on the 1st), with events of the month before: start `szapiserver`, then restart it | `analytic.recaps` has one row per tenant with a resource, still one after the restart. The tenants with requests got one notification each |
| EVT-09 | Console `analytic/recap`: open the page, a month, then a year that is over | 12 month cards, then the card of the year. The numbers of a month match its charts; the months not ready cannot be opened |

### CDT: centraldata

| Id | Steps | Expected |
|---|---|---|
| CDT-01 | centraldata over mTLS with the edge pointed at it; create a SecRule for the domain in the control plane | The edge loads the setting from the synced tables (see the limits in 12.3) |
| CDT-02 | A client without a valid certificate | The mTLS connection is refused |

### UI: console

| Id | Steps | Expected |
|---|---|---|
| UI-01 | Visit every sidebar page (`tests/e2e/screenshots.mjs` visits them all) | No page errors. The tab spinner covers each switch |
| UI-02 | Switch between Vietnamese and English | Every visible string is translated, with no raw keys |
| UI-03 | Stop apiserver, then open the console | Sign-in with the sample user works (the proxy answers 502) |
| UI-04 | Mobile width (375 px) | The sidebar collapses, and no page scrolls sideways |
| UI-05 | `ui/apps/web` (`pnpm build && pnpm start`) | The public site renders, and the docs pages work |
| UI-07 | Log in, pick a tenant | The console opens `/d/console/home`. Ctrl+K / ⌘K opens the page search; the pages opened last are listed under it |
| UI-06 | `/d/operations/edge` as `admin`, then as a tenant member | The admin sees "Add cluster" on the canvas (and on the empty page) and the route button of each domain row; adding a cluster and setting a route redraw the canvas. The member sees neither |
| UI-08 | `/d/operations/shell` as `admin`: open a shell, resize the window, Ctrl-C, paste, switch the theme, disconnect, reopen; then sign in as a tenant member | The terminal follows each. The member has no Operations group, and the page refuses them |

### DPL: dataplane (Linux, root)

| Id | Steps | Expected |
|---|---|---|
| DPL-01 | `sudo make -f hack/net/dev/Makefile setup && make sz.dataplane.run` | The XDP and tcx programs attach inside the `gateway` netns |
| DPL-02 | Traffic from the `client` netns through the edge | The edge sees the socket cookie as the TCP conn id |
| DPL-03 | `make test.vm`, or a `sudo` run of the kernel tests ([5.7](05-dataplane-ebpf.md#57-tests)) | They pass, none is skipped |
| DPL-04 | Edge and dataplane in the `gateway` netns, `SZ_DATAPLANE_URI` set and `SZ_DATAPLANE_EDGE_PORT` the port of the edge. From `client`, download a 100 MB file over HTTP/2, then over HTTP/3 | Within a minute the Ingress metrics page shows it under the label "Network traffic", a little over 100 MB each |
| DPL-05 | Stop the dataplane, keep browsing | The edge serves as before and logs that it calls again |
| DPL-06 | `SZ_DATAPLANE_BLOCKLIST` set to the address of `client`, then unset | No answer from the edge, and a `blocked` event in the log of the dataplane; then the edge answers |
| DPL-07 | `SZ_DATAPLANE_FLOOD_CONNECTIONS=50`, then open connections in a loop from `client` | Within a second they time out, with a `blocked` event of cause `connections`; an `unblocked` one follows after `SZ_DATAPLANE_FLOOD_BLOCK` |

## 14.4 Exit criteria

- Every A gate passes.
- Every manual test passes, apart from those marked *known* below. A
  failure that is a known issue ([12-known-issues.md](12-known-issues.md))
  is accepted only if the changelog lists it.
- No new entry in 12.2 (security) is left out of the release notes.

Expected *known* results for 0.0.1:

- A standalone edge does not get control plane changes until it restarts
  (12.3, #393).

## 14.5 Results

Copy this table into the release PR. Mark each row pass, fail (with a
link to an issue) or n/a.

| Group | Tester | Date | Commit | Result | Notes |
|---|---|---|---|---|---|
| A (gates) | | | | | |
| INS | | | | | |
| EDG | | | | | |
| SEC | | | | | |
| CDN | | | | | |
| LUA | | | | | |
| CLS | | | | | |
| API | | | | | |
| EVT | | | | | |
| CDT | | | | | |
| UI | | | | | |
| DPL | | | | | |
