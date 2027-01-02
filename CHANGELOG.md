# Changelog

All notable changes to Sentinéz are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow
[Semantic Versioning](https://semver.org/). Until 1.0.0, any minor or patch
release may break the API, the protos, `proxy.yaml` or the database schema.

The release process is in [docs/13-release.md](docs/13-release.md), the test
plan in [docs/14-test-plan.md](docs/14-test-plan.md).

## [0.0.1] - Unreleased

The first release. It ships every service, the staged Go modules and the
web console at one version.

### Edge proxy (`szedge`)

- Caddy-style handler chain: tracer, logging, domain-based namespaces, CDN
  cache, rate limiter, waiting room, static files, SecRules,
  OWASP CRS rulesets, traffic rules, router.
- HTTP/1.1, HTTP/2 and HTTP/3 (QUIC) listeners. Upstreams over HTTP and HTTPS,
  and HTTP/3 to upstreams that advertise it with `Alt-Svc`.
- SecRule engine: expressions over the path, method, IP, headers, query,
  body, JA4 and TLS fields. Actions: `BLOCK`, `CHALLENGE` (proof-of-work
  page with a `pow-pass` cookie), `LOG` and `SET_TAG`.
- Traffic rules (`delivery.trafficRules`), with the expressions of the
  SecRules: `REDIRECT` answers the request, `MODIFY_HEADER` sets headers sent
  to the upstream, `ROUTE_TO` picks the location that serves it.
- Rate limiters scoped per key, each selected by an ingress expression.
- Waiting rooms (`delivery.waitingRooms`, rows of the delivery service
  managed from the console): each room has an optional condition, a
  priority and at most `maxConcurrent` active visitors per edge; a request
  goes to the first matching room by priority. The others wait behind a
  self-refreshing `503` page (with a gopher run mini-game to pass the
  time, the page polling with `HEAD` and reading `X-Queue-Position`), with
  a ticket in the `sz-room-<id>` cookie, and are admitted in the order they
  came. The error pages fit a narrow screen (viewport, wrapping request
  id).
- Lua rule scripts: a secrule or a rate limiter may set `script` in place of
  `expr` (and `action`). A secrule script defines `match(ctx)` returning an
  action constant (`return SZ_BLOCK`) or `{type = SZ_SET_TAG, params = ...}`;
  a limiter script defines `key(ctx)`, true for the requests to count. The
  edge converts the script to its expression when it loads
  (`defense/szrule/rulescript`) and runs no Lua for a rule: a script outside of
  the declarative form is refused. Every condition of an expression has its
  Lua form: `re.match` for a regex, `ctx:ip_in` for a CIDR, `ctx:body()`,
  `ctx:ja4()`, `ctx:tls()`, `ctx:tls_group()`, `ctx:tls_pqc()`, and
  `ctx:has_header`/`ctx:has_query` for a presence; the hooks may call them too.
- `AndCondition.and_condition`: an `and` holds as many `or` groups as it
  needs, so `(a or b) and (c or d)` is one expression. A script converts to
  an expression and back with no group multiplied out into branches
  (`szscript.Node` replaces the list of branches; 256 conditions at most
  instead of 64 branches), and `ExprString` keeps the parentheses. The CRS
  exclusions and overrides translate each `or` group to SecLang rules raising
  a `TX` flag, so their rules grow linearly too (999 per setting at most).
  An edge older than the field ignores it: deploy the edges first.
- OWASP CRS 4.16.0 and 4.17.0 on Coraza. Paranoia and detection levels,
  anomaly thresholds, rule exclusions scoped by expressions. With body
  access, a request with more than 128 KiB of body to inspect, the content
  of its files aside, is refused with a `413`.
- CDN cache with `X-Cache: HIT`, keeping what RFC 9111 lets a shared cache
  keep (GET only, `Vary`, credentials, freshness capped at 1h), in a bounded
  store: the memory of the edge, the Olric cluster of the edges or a Redis
  Cluster (`SZ_CDN_CACHE_URI`, `SZ_CDN_CACHE_SIZE`). A tenant is served only
  what it cached, and holds at most `SZ_CDN_CACHE_SHARE` percent of the memory
  (25 unset): past it, it evicts its own entries. Set 100 on an edge of one
  tenant.
- Quotas of a tenant on each edge, all its domains together: the requests
  served at once (`SZ_TENANT_MAX_REQUESTS`, no limit unset, `503` past it),
  the connections to its upstreams (`SZ_TENANT_MAX_UPSTREAM_CONNS`, no limit
  unset: past it the idle ones are closed, then `502`), the visitors its
  waiting rooms admit (`SZ_TENANT_MAX_ROOM_PLACES`, 1,000,000 unset) and its
  rate limiters (`SZ_TENANT_MAX_LIMITERS`, 500 unset). A setting past the last
  two waits, and the one before it stays. A waiting room takes no memory when
  it loads, whatever its `maxConcurrent`.
- Lua hooks around the chain stages, declared with
  `---@stage http.request|response/<stage>`. The stages are `caching`,
  `secratelimit`, `waitingroom`, `staticassets`, `secrule`, `secruleset`,
  `trafficrule` and `router`. Each call has a 50 ms limit; a script that fails
  is skipped, or answers `503` with `---@on_error block`.
- Clustering through embedded Olric, and zone leader election through Consul.
- JA4 fingerprints, GeoIP-enriched request logs, and upstream latency.
- The ingress events carry the key exchange group of the TLS connection
  (`tls_group`, e.g. `X25519MLKEM768`), to filter, count and chart how much of
  the traffic is post-quantum.
- The rules match on that key exchange: the sources `FIELD_SOURCE_TLS_GROUP`
  (the IANA name) and `FIELD_SOURCE_TLS_PQC` (post-quantum or not), in Lua
  `ctx:tls_group()` and `ctx:tls_pqc()`. Tag, challenge or rate limit the
  classical clients with them. Upgrade the edges before a rule uses them.
- A block rule that is `not ctx:tls_pqc()` and nothing else is applied in the
  TLS handshake: a client without a post-quantum key exchange is refused before
  it sends its request, and counted in the log of the edge. Roll it out with
  `LOG`, then `CHALLENGE`, then `BLOCK`.
- Traffic events are sent to Kafka (raw protos) or OTLP.
- Settings come from `proxy.yaml` or the Consul key `sentinez/proxy.yaml`,
  plus the tables `szcentraldata` syncs. TLS modes are available, including
  passthrough.
- `szctl` manages the settings of the resources of an edge, or of a cluster,
  over gRPC without a restart: whole settings as `proxy.yaml`, or one rule.
  They are kept in Consul, or beside `proxy.yaml` without it, and win over
  `proxy.yaml`; the resources of the console are read-only.
  `SZ_EDGE_GRPC_ADDRESS` opens the service off loopback, with the internal
  mTLS only. `SZ_EDGE_ADVERTISE_ADDRESS` registers it in Consul, and the
  certificate `sentinez.apps.shell` only reads it, the values of the upstream
  headers hidden.
- `szshell` runs terminals in sandboxes, each on one edge it only reads:
  containers on gVisor, without network but to that edge, for an hour at most.
  Super admins open them in the console (Operations > Shell), or with
  `OpenEdgeShell`, once the API server has `SZ_SHELL_URI`. Their
  image (`deploy/shell`) has bash, `szctl` set on that edge, and `edge-curl`,
  which sends a request to it whatever the DNS says. `make compose.shell.up`
  runs it in a container beside the edges of `deploy/docker/cluster`.
- The domain is validated in the TLS handshake: a server name with no
  terminated setting (unknown, none, or passthrough) fails with
  `unrecognized_name` before any request is read.
- Namespaces: a resource has a `namespace` (a DNS label, unique, fixed once
  set) the edge keys its stores by, and is served at
  `<namespace>.<SZ_EDGE_DOMAIN>` with the `--cert_file` wildcard; its
  `domain` becomes an optional custom domain resolved to the namespace. The
  handshake resolves the namespace once per connection. Resources stored
  before it keep their domain as namespace.
- The namespaces are isolated on the edge: each one owns its routes, rules,
  limiters, WAF, waiting rooms, blocked clients and connections to its
  upstreams, shares none of them, and starts anew when it is given to another
  tenant. A reload replaces them as one, and a request ends on the setting it
  started with. `SZ_UPSTREAM_MAX_CONNS` bounds the connections of a namespace
  to an upstream: those routing to one origin each open up to it.
- The client IP is the peer of the connection. `X-Forwarded-For` and
  `X-Real-IP` count only from the proxies of `SZ_TRUSTED_PROXIES` (none by
  default): set it when a load balancer or a CDN is in front of the edge.
- An upstream is never dialed at a link-local (cloud metadata), unspecified
  or multicast address. `SZ_UPSTREAM_DENY` adds CIDRs, or `private` for
  loopback and the private networks.
- An edge refuses a setting holding fields it does not know, written by a
  newer control plane, and keeps the one in force.
- The `sentinez/edge` image holds no certificate: the default one is mounted
  at run time (`SZ_EDGE_CERT`, `SZ_EDGE_KEY`), and `.dockerignore` keeps keys,
  certificates and `.env` files out of the build context.

### Dataplane (`szdataplane`)

- eBPF programs (XDP and tcx, Linux 6.6 or later): they drop the blocked IPs
  and count the bytes of each connection to the edge, both ways.
- IP blocking in XDP, IPv4 and IPv6: `SZ_DATAPLANE_BLOCKLIST`, the operator
  RPCs `BlockIP`, `UnblockIP` and `ListBlockedIPs`, and the IPs that send too many
  packets or open too many connections a second (off by default). The
  `SZ_DATAPLANE_ALLOWLIST` is never dropped. Each block is logged when it
  begins, drops packets and ends.
- Bandwidth of each resource: with `SZ_DATAPLANE_URI`, the edge tells the
  dataplane the resource of its connections (HTTP/1.1, HTTP/2, HTTP/3 and
  passthrough), and an event per resource, protocol and 10 seconds goes to
  Kafka. It counts the IP packets, so it is higher than the HTTP bodies.
  It is counted by an id the edge gives each connection, so a QUIC client
  that moves to another network stays the same connection. A dataplane that
  restarts goes on with what it had of the connections not told yet.
- The TCP conn id is the kernel socket cookie.

### Control plane and gateway

- `szapiserver`: REST through grpc-gateway, Swagger, CORS and an audit log
  of the control plane calls that records the fields an update changed.
- `szrealtime`: WebSocket gateway. Browsers connect only from the origins of
  `SZ_CLIENT_ORIGIN`; without it, they are all refused.
- IAM: local accounts, JWT and passkeys (WebAuthn). Calls are scoped to the
  tenants of the caller. There is no built-in account: the first super admin is
  a user made at startup of `SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL` and
  `SZ_ADMIN_PASSWORD`, and `szapiserver --reset_super_admin` gives it its role and
  password back.
- Roles: each RPC declares in its proto the permission it needs (`READ` or
  `WRITE`) and the roles granted it; any other member gets `403`. A
  `MEMBER` writes the rules and the dashboards, an `ASSOCIATE` only reads,
  and a `PARTNER` (an integration) does what an admin of the tenant switches
  on for it, feature by feature.
- The tenant `tnt_sentinez`, created at startup, runs the platform: the role
  of a member there holds in every tenant, and it alone has super admins, who
  manage the edges, their shells, the bots, the plans and the users. Only they
  change its members, and the last one of them stays.
- Platform: tenants, members, and resources (domains) with CA certificates
  sealed by `SZ_DATA_KEY`.
- Security: CRUD for SecRules, rate limits (`SecRateLimit`) and rulesets
  (`SecRuleset`), a rule catalog, and import of `proxy.yaml`.
- Delivery: CRUD for traffic rules, CDN rules and waiting rooms.
- Analytic: event lists, histograms over resolution windows, top values,
  egress latency and activities. Traffic rule events, CDN rule events
  (keyed by `HIT`, `MISS`, `BYPASS`) and waiting room events (`ADMITTED`,
  `QUEUED` with the position) are logged by the edge, ingested by
  `szcollector` and listed at `/analytic/events/trafficrule`,
  `/analytic/events/cdnrule` and `/analytic/events/waitingroom`.
- Ingress metrics: the ingress events carry the request and response bytes
  and the time the edge took (`duration_micros`). The chart rollups keep
  cumulative duration buckets, so `QueryChart` gives `P50`, `P90`, `P95`
  and `P99` besides the sum, average, min and max.
- Custom charts and dashboards, and a monthly and yearly recap of each
  tenant.
- Notifications per tenant (`comms`), listed over REST and streamed as
  server-sent events. With several `szapiserver` replicas, a notification
  only reaches the streams of the replica that stored it.
- Periodic jobs in `szapiserver`: the recaps, and the notification of each
  new one.
- `szcollector`: moves the edge events from Kafka into the analytic event
  tables.
- `szcentraldata`: syncs the chosen tables to the edges over mTLS.
- `szgreeter`: internal service.
- `szmcp`: MCP server over streamable HTTP, on loopback by default as it has
  no authentication. It serves one example tool, `hello`.
- Generated row scanners for the database models. Each repository creates
  its own tables; there are no migrations.

### Web console (`ui/`)

- Next.js console with Vietnamese and English (i18n). It has tenant, domain,
  member and settings pages.
- Pages for SecRules, rulesets and rate limits. The rule condition editor is
  built from the condition schema.
- Delivery pages of a domain: traffic rules, CDN rules and waiting rooms.
- Analytic log explorer: zoomable histograms (hours, then minutes, then
  seconds), top values and an activity page.
- Ingress metrics page (`analytic/metrics/ingress`): requests and their
  peak rate, bandwidth (from the dataplane, else the HTTP bodies: a label
  says which), status and duration percentiles over time, in
  buckets narrower than the logs (5 minutes over 24 hours) so a short peak
  stands out, and the slowest and heaviest paths.
- The share of the requests by key exchange (post-quantum, classical or
  unknown) on the ingress metrics page; the ingress logs show the group of a
  request and filter on it.
- Metrics pages for the egress and for the events of each security and
  delivery rule type, custom dashboards, recap pages with images to share,
  and a directory of known bots.
- Notifications drawer, light and dark themes.
- A click on a series of a chart legend shows it alone; the groups of the
  sidebar (Metrics, Logs) fold, and stay folded across the pages.
- Sign-in with a sample user when the backend is out of reach.
- Public website app (`ui/apps/web`); its engineering pages draw the Mermaid
  diagrams of the docs.
- Index of YAML and Lua security rule packages (`ui/apps/recept`).

### Go modules

These modules are published from `staging/` at 0.0.1: `core`, `defense`,
`common`, `controlplane`, `contrib/pkg`, `contrib/httphz`, `tools`, `bpf`
and `integration`.

### Known issues

See [docs/12-known-issues.md](docs/12-known-issues.md). The ones that matter
for a deployment are:

- `szrealtime` does not authenticate its clients: outside of a browser,
  anyone who reaches its port reads and sends every message
  ([#672](https://github.com/sentinez/sentinez/issues/672)). Keep port `7778`
  off untrusted networks.
- An edge shared by tenants must set `SZ_UPSTREAM_DENY=private`: by default a
  tenant may point an upstream at the private network of the edge.
- The schema sync never renames or retypes columns, so a database created
  before 0.0.1 is not supported and must be recreated.
- A standalone (not clustered) edge gets no control plane changes, and the
  edge does not reload `proxy.yaml`.

[0.0.1]: https://github.com/sentinez/sentinez/releases/tag/v0.0.1
