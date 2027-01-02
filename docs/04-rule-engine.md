# 4. Rule engine & WAF

Sentinéz has two independent request-filtering mechanisms:

1. **SecRule / CDN rules** — user-defined expressions evaluated by
   `defense/szrule` (fast, no external dependency).
2. **Rulesets (WAF)** — the OWASP Core Rule Set running on Coraza, loaded
   from pre-generated Go code in `defense/szmodsec/gen`.

## 4.1 Expression model

Defined in
[types/security/v1/rule.proto](../api/proto/sentinez/types/security/v1/rule.proto):

```mermaid
flowchart TB
    expr["Expression"]
    expr -- "or_condition[]:<br/>one group matches (OR)" --> group["AndCondition<br/>matches when the three below do"]
    group --> rules["rules[]<br/>every rule matches (AND)"]
    group --> or["or_condition[]<br/>one group matches (OR)"]
    group --> and["and_condition[]<br/>every group matches (AND)"]
    rules --> cond["Rule.condition<br/>source, key, operator, value"]
    or -. "nested" .-> group
    and -. "nested" .-> group
```

Semantics ([defense/szrule/rule_expr.go](../staging/src/github.com/sentinez/defense/szrule/rule_expr.go)):

- `execOrCond(nil) == true` — an empty expression **always matches**.
- An `AndCondition` matches when all its `rules` match **and** its child
  `or_condition` (if any) matches **and** every one of its `and_condition`
  matches (each is an `AndCondition`, with its rules and groups).
  `(a or b) and (c or d)` is `{or_condition: [a, b], and_condition:
  [{or_condition: [c, d]}]}`: an `and` holds as many or groups as it needs,
  the first in `or_condition`, the others in `and_condition`.
- `ValidateExpression` allows 256 conditions and 8 levels of groups
  (`or_condition` and `and_condition` both count a level).
- An edge older than `and_condition` ignores it, so such a rule matches
  more than it says (a `BLOCK` blocks more): deploy the edges before a rule
  uses it.
- IDs/names of matching rules are appended to `secpb.MatchedRules` (if one
  is passed in). The name is `szrule.ExprString` of the expression: its Lua
  condition (`ctx:path() == "/login" and ctx:header("X-Debug") ~= ""`, from
  `rulescript.ToCondition`), or a text form (`path matches "("`) for one a
  script cannot write (an invalid regex). Groups keep their parentheses:
  `ctx:path() == "/a" and (ctx:method() == "GET" or ctx:method() == "PUT")`.

API:

```go
eval := szrule.NewEval(expr)            // compile once
ok := eval(ctx szhttp.RequestContext, matched *secpb.MatchedRules)
```

## 4.2 Field sources and operators

Matchers live in
[defense/szrule/rule_match.go](../staging/src/github.com/sentinez/defense/szrule/rule_match.go).

| Source | Read from | Supported operators |
|---|---|---|
| `PATH` | `ctx.Path()`: the canonical path, decoded, see [03-edge.md](03-edge.md#canonical-path) | EQ, NE, CONTAINS, PREFIX, SUFFIX, MATCHES |
| `BODY` | `ctx.Body()`: the first `bodyLimitBytes` of the WAF setting (12.5 MiB by default), see [03-edge.md](03-edge.md#33-szhttpcontext) | same as above |
| `HOST` | `ctx.Host()` as the edge resolves it: lower case, without port nor trailing dot (`szhttp.NormalizeHost`). The value is normalized the same way (`szrule.HostValue`): a regex with an upper case letter ignores the case, a port in a value is dropped by EQ, NE and SUFFIX and never matches elsewhere | same as above |
| `METHOD` | `ctx.Method()` | IN, NOT_IN (list) + the string group |
| `HEADER` | empty `key`: header **existence** (`ctx.HasHeader`, the name in any case, no header map built); with `key`: compares the header value | Existence: IN/NOT_IN (list) or EQ/NE (single name); a list with IN/EQ needs every name present, with NOT_IN/NE none of them, so a request without any header matches NOT_IN (as the `not ctx:has_header(...)` script of the condition does). Value: list → membership (IN/EQ = present, NOT_IN/NE = absent); string → string group |
| `QUERY` | same as HEADER, for query params (`ctx.HasQuery`) | same as HEADER |
| `IP` | `ctx.RequestIP()` | EQ, NE (IP or CIDR), IN, NOT_IN (list of IPs/CIDRs), however they are written: parsed with `szhttp.ParsePrefix`, an IPv4-mapped one as IPv4 |
| `TLS` | `"true"`/`"false"` | EQ, NE |
| `JA4` | TLS fingerprint | string group; no JA4 → no match |
| `TLS_GROUP` | `szhttp.TLSGroupName(ctx.TLSGroup())`: the IANA name of the key exchange group, e.g. `X25519MLKEM768` or `x25519`, see [03-edge.md](03-edge.md#32-fingerprints--connection-context) | EQ, NE, IN, NOT_IN (list), the case as is; no TLS → no match, NE and NOT_IN included |
| `TLS_PQC` | whether that group is post-quantum, `"true"`/`"false"`; `"false"` without TLS | EQ, NE |

Notes:

- `MATCHES` uses Go `regexp`; compiled regexes are cached globally by pattern
  (`sync.Map`). An invalid pattern never matches.
- `GT/GTE/LT/LTE` compare both sides as numbers (`strconv.ParseFloat`) on
  the string sources (`PATH`, `BODY`, `HOST`, `METHOD`, `JA4`, a `HEADER`
  or `QUERY` value). A side that is not a number never matches.
- Unknown sources never match (`bypass = false`).
- The table is what the matchers evaluate. `szrule.Schema` is narrower, and the
  API, `szctl` and the rule scripts only take a condition it has: a `METHOD`
  with EQ, NE, IN or NOT_IN and one of the methods it lists, the numeric
  operators on a `HEADER` or `QUERY` value only. The value is never empty, but
  for EQ, NE, IN and NOT_IN on `BODY` or a `HEADER` or `QUERY` value: an absent
  one compares as empty.
- Prefer `TLS_PQC` to a list of `TLS_GROUP` names: it stays right when Go adds
  a group. Both are the key exchange of the connection, so behind a proxy that
  terminates TLS they are the one of the proxy. The `caching` stage answers a
  hit before `secratelimit` and `secrule` run: like the others, a rule on them
  only sees the misses.
- Upgrade the edges before a setting uses a new source: an edge refuses a
  setting with a source it does not know, and keeps the one in force.
- The key `header` of a `HEADER` condition, or `query` of a `QUERY` one,
  used to mean no key. A stored condition with it and EQ, NE, IN or NOT_IN
  is migrated to the empty key when the edge loads the setting
  (`presence.IsLegacy`), and the API rejects a new one as ambiguous.
  To compare a parameter named `query`, use `MATCHES` (`^value$`) or any
  other operator, or the script `ctx:query("query") == "value"`.
- A `HEADER` or `QUERY` condition reads every value of the key (header lines
  sent several times, `?a=1&a=2`), as the upstream may read any of them: an
  operator matches when one value does, `NE`/`NOT_IN` when none is equal. A
  query pair that is not a valid encoding (`a=1%zz`, `a=1;b`) is read as is,
  not skipped.
- In YAML, a scalar `value` is matched as a string (numbers and bools are
  converted by `NormalizeEdgeSetting`); the list operators (`IN`/`NOT_IN`)
  take a YAML list, e.g. `value: [GET, HEAD]`.

## 4.3 SecRule

Runtime type: `types.security.v1.SecRule{id, name, description, expr, action,
status, priority, script}`. At the edge
([internal/dmz/dmzproxy/space/secrules/secrule.go](../internal/dmz/dmzproxy/space/secrules/secrule.go)):

- Only `STATUS_ACTIVE` rules are kept.
- Rules are sorted by **descending priority**, stable (equal priorities keep
  declaration order).
- The `secrule` node
  ([internal/dmz/dmzproxy/handlers/secure](../internal/dmz/dmzproxy/handlers/secure/action.go))
  walks the chain in that order and keeps every matching rule:
  - **Terminal** actions end the request; the strongest one matched wins,
    `BLOCK` > `CHALLENGE`, ties going to the higher priority. `BLOCK` stops
    the scan; `CHALLENGE` does not, so a later `BLOCK` still applies to a
    client holding a challenge pass.
  - **Non-terminal** actions of every matched rule are applied, before the
    terminal one. When rules set the same tag, the higher priority wins.
  - **Condition tags**: each `Rule` of the expression may carry `tags`
    (console: the Tags input under each condition, shown for `SET_TAG`).
    For a `SET_TAG` rule, the tags of the conditions a match went through
    (the and groups that matched, not those that failed) are added to
    `ContextExtra.tags` with an empty value, before the actions; a tag
    already set keeps its value, and a `SET_TAG` param of the same key sets
    one. The other actions ignore them, and the console drops them on save.
  - One `secrule: matched` event is logged per request, with the terminal
    action (else the highest priority one) and the tags.

The actions are split in two enums of `types/security/v1`: a SecRule takes a
`SecurityAction` (`SecurityActionType`), a traffic rule (below) a
`TrafficAction` (`TrafficActionType`). Each side validates its enum with
protovalidate (`defined_only`, no `UNSPECIFIED`); `SECURITY_ACTION_TYPE_RATE_LIMIT`
is the action of the rate limit events only, refused on a rule, and a rate
limit takes `BLOCK` or `LOG`. The API model stores the enum
(`apps.security.v1.SecRule.action`) and its `action_params`.

Security actions and their `params` (`SecurityAction.params`, a `Struct`;
numbers and booleans are formatted as strings):

| Action | `params` | Effect |
|---|---|---|
| `BLOCK` | — | `403` page |
| `CHALLENGE` | — | Proof-of-work page until the client holds a `pow-pass` cookie |
| `LOG` | — | Only the matched event |
| `SET_TAG` | key → value | Adds to `ContextExtra.tags` and the matched event, over the condition tags |

```yaml
secrules:
  - name: "Block the admin from outside"
    status: STATUS_ACTIVE
    expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_PATH, operator: OPERATOR_PREFIX, value: "/admin"}}]}]}
    action:
      type: SECURITY_ACTION_TYPE_BLOCK
  - name: "Tag large pages"
    status: STATUS_ACTIVE
    expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_QUERY, key: "page", operator: OPERATOR_GT, value: "100"}}]}]}
    action:
      type: SECURITY_ACTION_TYPE_SET_TAG
      params: {deep_paging: true}
```

### Block rules applied in the handshake

Two kinds of `BLOCK` rules are applied in the TLS handshake too, before the
client sends a request, and so on the CDN cache hits as well:

| The rule matches by | Form | Client refused | Alert |
|---|---|---|---|
| Client IP alone | every branch of the `or` is one `IP` condition, EQ or IN | the peers in these ranges, but the proxies of `SZ_TRUSTED_PROXIES` | `internal_error` |
| No post-quantum key exchange | a branch of the `or` is one `TLS_PQC` condition, EQ `"false"` or NE `"true"` (`not ctx:tls_pqc()`) | the clients supporting none of the hybrids the edge negotiates, the trusted proxies included | `handshake_failure` |

With one more condition in the branch (a path, a method...), another action or
another status than active, the rule is applied to the requests only. Both
kinds stay in the chain as well: a connection opened before the rule was
loaded gets the `403`. A session ticket from before the rule does not get
around it.

A `403` comes too late for the second kind: the client has already sent its
request, cookies and tokens included, over a key exchange that whoever records
the connection may break later. To require a post-quantum key exchange on a
domain:

```lua
function match(ctx)
  if not ctx:tls_pqc() then return SZ_BLOCK end
end
```

Roll it out in three steps, with the same condition:

1. `SZ_LOG`: the matched events, and the key exchange chart of the console,
   show which clients the domain would lose.
2. `SZ_CHALLENGE`: browsers still get in, through the proof-of-work page; the
   bots and API clients that cannot solve it show up.
3. `SZ_BLOCK`: the handshake fails.

Before the last step, know that:

- Chrome and Edge 131+, Firefox 132+ (145+ on Android), Safari 26+, Go 1.24+
  and OpenSSL 3.5+ support a hybrid. Older ones are refused, and so are the
  bots, health probes and API clients built on older TLS libraries.
- An edge behind a proxy that offers no hybrid refuses all of its traffic: the
  connection is the one of the proxy.
- A plain HTTP request has no key exchange: the rule blocks it too, with a
  `403`, as there is no handshake to refuse.
- A refused client sees a TLS error, not a page, and leaves no ingress nor
  secrule event: only a count per namespace in the log of the edge, at most
  every 10 s (`edge: refused 12 handshakes of classical clients (no
  post-quantum key exchange) of "shop" in 10s`).

### Lua rule scripts

A secrule (or a rate limiter, see 4.5) may set `script`, a Lua source, in
place of `expr` and `action`; a rule with both, or with neither, is refused
when the setting loads. A secrule script defines a global `match(ctx)`:

```yaml
secrules:
  - name: "Script: block X-Debug"
    status: STATUS_ACTIVE
    script: |
      ---@param ctx sz.Context
      function match(ctx)
        if ctx:header("X-Debug") == "1" then
          return SZ_BLOCK
        end
        if ctx:path() == "/old" then
          return {type = SZ_SET_TAG, params = {legacy = "yes"}}
        end
      end
```

- `nil` or `false`: the rule does not match.
- A security action constant, as an eBPF program returns `XDP_DROP`:
  `SZ_BLOCK`, `SZ_CHALLENGE`, `SZ_LOG`, `SZ_SET_TAG` (`RATE_LIMIT` is not
  one, nor the traffic actions). Each holds the action name
  (`SZ_BLOCK == "block"`), which a script may return as well.
- A table `{type = SZ_SET_TAG, params = {...}}`: the action with the
  `params` of the table above.

The edge runs no Lua for a rule. When the setting loads,
[szrule/rulescript](../staging/src/github.com/sentinez/defense/szrule/rulescript/rulescript.go)
converts the script to the `expr` + `action` it declares
([scripts.Rule](../internal/dmz/dmzproxy/space/scripts/scripts.go)), and `szrule`
evaluates it like any `expr` rule (priority, terminal ranking, the
`secrule: matched` event, which lists its conditions). The script must be of
the declarative form of `szscript.ParseMatch`: branches of
`if <conditions> then return <action> end` over `ctx:path()`,
`ctx:header(k)`, `ctx:body()`, `ctx:ja4()`... Every condition of an `expr`
has its Lua form: `MATCHES` is `re.match(ctx:path(), "^/a")`, an IP CIDR
`ctx:ip_in("10.0.0.0/8")`, TLS `ctx:tls()`, the key exchange
`ctx:tls_group() == "x25519"` and `ctx:tls_pqc()`, a header or query presence
`ctx:has_header("X-A")` (`not` for NE, NOT_IN), an IN list an `or` of its
values. `not`, `and`, `or` and parentheses nest as deep as the expression
does, up to 256 conditions (`szscript.MaxConditions`): no group is
multiplied out into branches. A script outside of the form (a local, a
loop...) fails the load with an error wrapping `szscript.ErrNotDeclarative`,
and the previous chain stays. So does one with a condition
`szrule.ValidateScripted` refuses, by the schema of the API
(`szrule.ErrInvalidCondition`): `ctx:ip():find("10.", 1, true)` would never
match, nor `ctx:ip() == "ten"`.

For example, to challenge the clients without a post-quantum key exchange on
a sensitive route:

```lua
function match(ctx)
  if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then
    return SZ_CHALLENGE
  end
end
```

`ToScript`/`FromScript` (`ToKeyScript`/`FromKeyScript` for a limiter)
convert both ways. The `---@stage` hooks still run as Lua.

### SecRule shapes

There are three SecRule shapes in the protos:

| Type | Used in |
|---|---|
| `apps.security.v1.SecRule` | API/DB model (control plane), with `owner`, `action` (`SecurityActionType`) + `action_params` |
| `types.security.v1.SecRule` | Edge runtime and YAML input form |
| `types.security.v1.RateLimit` | Rate limiter in `Setting` (a SecRule plus `time_window`, `max_requests`, `timeout`) |

### Traffic rules

A traffic rule, `types.delivery.v1.TrafficRule{id, name, description, expr,
action, status, priority, expr_preview}`, is a SecRule of the traffic: the
same fields, a `TrafficAction` for its action. The delivery service
stores them (API model `apps.delivery.v1.TrafficRule`, table
`delivery.trafficrules`, REST `/delivery/trafficrule(s)`, console tab Delivery →
Traffic rule); centraldata syncs the table, and the edge puts the rows of a
resource in `setting.delivery.trafficRules`, beside the waiting rooms.
`proxy.yaml` sets them under `delivery.trafficRules`, imported into the
delivery service by name. Their ids take the prefix `trule_`
(`NormalizeEdgeSetting` gives one to a rule of `proxy.yaml` without it).
A `REDIRECT` or `ROUTE_TO` needs a `location` on one line. They run no
script.

The `trafficrule` node
([internal/dmz/dmzproxy/handlers/delivery](../internal/dmz/dmzproxy/handlers/delivery/rule.go)),
after `secruleset` and before `router`, keeps the active rules
([space/trafficrules](../internal/dmz/dmzproxy/space/trafficrules/trafficrules.go))
by descending priority, as the SecRules. The first matched `REDIRECT`
answers the request; the headers and routes of the other matched rules all
apply, the higher priority having the last word. A matched request logs
one `TrafficRuleEvent` (`LOG_TYPE_TRAFFICRULE`).

| Action | `params` | Effect |
|---|---|---|
| `REDIRECT` | `location` (required), `status` (301, 302, 303, 307, 308; default 302) | Redirects the client. Without a usable `location` the rule is ignored |
| `MODIFY_HEADER` | header → value | Sets request headers sent upstream. A location's `proxySetHeaders` are applied later and win on the same header |
| `ROUTE_TO` | `location` | Proxies to the `server.locations` entry with that `location` instead of the longest matching prefix; an unknown one falls back to prefix matching |

```yaml
delivery:
  trafficRules:
    - name: "Send old links to the new shop"
      status: STATUS_ACTIVE
      expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_PATH, operator: OPERATOR_PREFIX, value: "/old-shop"}}]}]}
      action:
        type: TRAFFIC_ACTION_TYPE_REDIRECT
        params: {location: "/shop", status: 301}
```

## 4.4 CDN rules

`types.delivery.v1.CDN{rule: CDNRule}` lives in
`setting.delivery.cdn`. As for SecRules, each namespace has its own **chain**
of CDN rules
([internal/dmz/dmzproxy/space/cdnrules](../internal/dmz/dmzproxy/space/cdnrules/cdnrules.go)): only
`STATUS_ACTIVE` rules, sorted by **descending priority**, stable (equal
priorities keep declaration order). The `caching` node caches a request when at
least one rule matches, tried in that order. System paths (`/.sentinez/`)
are never cached. The entries live in the store of `SZ_CDN_CACHE_URI`
([internal/dmz/dmzproxy/space/cdncache](../internal/dmz/dmzproxy/space/cdncache/cdncache.go)),
each bounded so that a client cannot fill the memory of the edge with one
entry per query string:

| `SZ_CDN_CACHE_URI` | Store | Bound | Connections |
|---|---|---|---|
| unset, `memory://` | The memory of this edge, an LRU in 16 shards | `SZ_CDN_CACHE_SIZE` MiB (default 256), and per tenant `SZ_CDN_CACHE_SHARE` percent of it (default 25); an entry over 1/16 of the share is not kept (about 4 MiB by default) | none |
| `olric://` | The DMap `sz.cdn` of the Olric cluster of the edges, shared by them | `SZ_CDN_CACHE_SIZE` MiB per node, LRU (Olric `MaxInuse`); an entry over 1 MiB (an Olric table) is not kept | none: through the Olric node the edge runs, which reaches the other nodes over the connections of the cluster |
| `redis://h:p[,h:p]`, `rediss://` | A Redis Cluster, the hosts its seeds; keys `sz:cdn:<key>` | the `maxmemory` of Redis, set it with an LRU policy | at most `pool_size` (default 4) per node, opened on use, closed after 1 min idle; no replica read, no retry |

In `memory://` a tenant takes no more than its share, whatever the number of
its namespaces: past it, it evicts its own least recently used entries. When
the shares in use fill the cache together (more than four tenants by default),
the least recently used entry of them all is evicted. The entries of a tenant
go when the edge serves its last namespace no more. A setting without a tenant
of its own (none, or `tnt_default`) counts as a tenant by itself. An edge of
one tenant only uses a quarter of its cache: set `SZ_CDN_CACHE_SHARE=100`. A
remote store has no share per tenant, only its bound.

A remote store (Olric, Redis) fails open: a lookup that errs or takes over
200 ms is a miss, the request goes upstream. Entries are written in the
background by one writer per edge, so a miss does not wait for the store
and the writes take one connection; past 64 MiB queued, new entries are
dropped. Before the Olric node is ready, every lookup is a miss.

- The key starts with the tenant, the resource and the namespace: a domain or
  a namespace moved to another tenant is never served what the former one
  cached.
- Key: `method + scheme + host + path + query + Accept-Encoding`, each part
  ended by a NUL byte, so `/a?b=1` and `/ab=1` are two keys (the body is
  stored as encoded by the upstream, e.g. gzip or br). Every
  `Accept-Encoding` line counts, joined by commas.
- The headers an origin may take its public URL from are in the key when the
  request has them, whoever sent them, a client or a proxy in front of the
  edge: `X-Forwarded-Host`, `-Proto`, `-Port`, `-Scheme` and `-Ssl`,
  `Forwarded`, `X-Host`, `X-Original-URL` and `X-Rewrite-URL`. The upstream
  gets them as they came, so a response made for one value is only served to
  the requests with the same. A load balancer that sets them the same on
  every request changes nothing; one that puts the client in `Forwarded`
  (`for=`) gives each client entries of its own: have it send
  `X-Forwarded-For` instead, which is not in the key.
- The key also holds what the edge makes of the request before the upstream:
  the actions of the traffic rules it matches (`MODIFY_HEADER`, `ROUTE_TO`,
  `REDIRECT`, evaluated before the lookup) and the headers the
  `http.request/caching` hooks set. Two requests the edge changes otherwise
  never share an entry; one it does not change has the key above. A response
  to a request a script changed (`ctx:set_header`) or answered in a later
  stage is not stored (`BYPASS`): set such a header in a
  `http.request/caching` hook to keep it cached.
- A response header a script sets (`ctx:set_response_header`) is the one of
  its request, e.g. the `Access-Control-Allow-Origin` of its `Origin`: it is
  never stored. Set in a later stage, the whole response is not
  (`BYPASS`). Set in a `http.request/caching` hook, which runs on the hits
  too, the response is stored without it; a `Cache-Control`, `Vary` or
  `Set-Cookie` set there still counts for whether it may be. When the origin
  sends the same header, `Standard` and `Quic` send both values, Hertz the
  one of the origin on a miss.
- Only `GET` requests are cached; `HEAD` and the unsafe methods (`POST`,
  `PUT`, ...) always reach the upstream. So does (`BYPASS`) a `GET` an
  origin may answer as another request: one with a body, or with
  `X-HTTP-Method-Override`, `X-Method-Override` or `X-HTTP-Method`.
- Only responses a shared cache may replay to other clients are stored
  (RFC 9111): status exactly `200`, a non-empty captured body (bodies over
  4 MiB are not captured), no `Set-Cookie`, no `Cache-Control` directive
  `no-store`, `private` or `no-cache`, and no `Vary` but on
  `Accept-Encoding` (already in the key). The response to a request with
  `Authorization` or `Cookie` is stored only when it says `public`,
  `s-maxage` or `must-revalidate`.
- The entry lives as long as the response is fresh: its `s-maxage`, else
  its `max-age`, else its `Expires` less its `Date`, capped at 1h; 1h when
  it says nothing. A stale one (`max-age=0`, a past `Expires`) is not
  stored.
- `Alt-Svc` is not stored, since the server adds it to every response.
- On a hit the status code is written before the body.

```yaml
delivery:
  cdn:
    - rule:
        name: "Static assets"
        status: STATUS_ACTIVE
        priority: 10
        expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_PATH, operator: OPERATOR_PREFIX, value: "/static/"}}]}]}
    - rule:
        name: "Other GET pages"
        status: STATUS_ACTIVE
        expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_METHOD, operator: OPERATOR_EQ, value: "GET"}}]}]}
```

## 4.5 Rate limiter

[defense/szlimiter](../staging/src/github.com/sentinez/defense/szlimiter/) implements
the **sliding window counter** algorithm:

```
count = curr.count + prev.count × (size − elapsed_in_curr) / size
allow  ⇔ count + n ≤ limit
```

- `SlidingWindow` holds two `LocalWindow`s (prev/curr); `advance` shifts the
  windows using `now.Truncate(size)`.
- `RateLimiter` keeps one `SlidingWindow` per key and a `timeout`
  mechanism: after a key exceeds the limit, every request from that key is
  rejected for `timeout` ms. Other keys are not affected.
- `Window.Sync` is a hook for syncing with a central store in the future
  (currently a no-op).

Configured in `security.limiters[]`: `timeWindow`, `maxRequests`, `timeout`
(`time.ParseDuration` strings). Every limiter needs an `ingress.expr` or an
`ingress.script` (not both): it only counts the requests it selects. An
`expr` limiter counts them under the client IP. A script defines a global
`key(ctx)` returning `true` for the requests to count, converted to its
`expr` when it loads like a secrule script; the request is counted under the
client IP too:

```yaml
limiters:
  - name: "Script: rate limit the login"
    status: STATUS_ACTIVE
    script: |
      ---@param ctx sz.Context
      function key(ctx)
        if ctx:path() == "/login" then
          return true
        end
      end
    timeWindow: 5s
    maxRequests: 20
    timeout: 5s
```

A setting whose `timeWindow` is not over 0, or whose `timeout` is negative, is
refused. A `timeout` of `0s` rejects what exceeds the limit without blocking the
key.

## 4.6 WAF — OWASP CRS on Coraza

### Rule generation

The original CRS (`.conf`) lives in [deploy/ruleroot](../deploy/ruleroot/).
The `szruleparser` tool
([tools/cmd/szruleparser](../staging/src/github.com/sentinez/tools/cmd/szruleparser/main.go)):

1. Parses SecLang with an ANTLR parser
   ([defense/szmodsec/ruleparser](../staging/src/github.com/sentinez/defense/szmodsec/ruleparser/)):
   each statement is a rule; a rule ending in `chain"` is joined with the
   next statement; `ver`, `paranoia-level` and action fields are extracted.
2. Loads the result into `types.security.v1.Rulesets` and renders a Go
   template: each rule becomes a function returning a `*Rule` whose
   `Configuration` is base64-encoded, plus an `XxxOrder` slice that keeps the
   order.
3. Writes `defense/szmodsec/gen[/v4-16-0|/v4-17-0]/*.sentinez_rules.gen.go`.

Regenerate everything with `bash hack/ruleparser.sh`.

### Assembling directives

`szcrs.GenerateRulesets(crs)`
([waf_loader.go](../staging/src/github.com/sentinez/defense/szcrs/waf_loader.go))
maps the CRS setting (`types.security.v1.Crs`) to SecLang directives: engine off →
`SecRuleEngine Off`; an unknown version → `ErrUnsupportedVersion`; the
setting is validated, then a `szruleset.Loader` concatenates, in order:

1. `setup` rules + the directives of the setting (`setupDirectives`) →
2. `REQUEST-901-INITIALIZATION` → 3. request groups of the version, each
loaded when its flag is on → 4. `audit` → 5. `default` →
6. `REQUEST-949-BLOCKING-EVALUATION` → 7. response groups →
8. global exclusions and rule overrides (`globalDirectives`, written last
because they change rules that must already be defined).

The order matters. The loader's `Rewrite` hook (`ruleOverrides`) applies the
rule states: `DETECTION_ONLY` moves the anomaly score of a rule to
`tx.detection_only_*` counters the blocking evaluation never reads, and a rule
forced `ENABLED` above the blocking paranoia level is scored at level 1 and
hoisted in front of its file.

A list of an expression too long for one SecLang line (64 KiB) is split over
several rules. Any other line that long, e.g. thousands of
`allowedContentTypes`, is an `ErrInvalidSetting`: Coraza v3.8.1 stops parsing
there without an error and loads none of the rules after it.

`Flag` is a bitmask (`waf_flag.go`) with one bit per CRS file (905…944,
950…980). Every group has generated rules in both versions (`_versionGroups`),
except `RespDataLeakagesRuby` (956), which CRS 4.16.0 does not have. 959 and
980 are always loaded. The setting turns `SecResponseBodyAccess` on
only when its categories name a response group (`writeResponsePolicy`).

`szcrs.NewWAF(rootFs, crs)` generates the directives and hands them to
`szruleset.NewWAF`, which builds a `coraza.WAF` whose `RootFS` is the set of
`*.data` files embedded in [sentinez.go](../sentinez.go) (`WAF4160()`,
`WAF4170()`).

### Per-request processing

[defense/szruleset](../staging/src/github.com/sentinez/defense/szruleset/) — the
provider-agnostic Coraza runtime (`Loader`, `NewWAF`, `Rulesets`), modeled
on Coraza's HTTP middleware. `szcrs` keeps what is specific to the OWASP CRS
(flags, paranoia levels, setting, `AnomalyScore`, `IsFrameworkRule`):

| Step | Function | Details |
|---|---|---|
| Create transaction | `NewRulesets(ctx, waf)` | Taken from a `sync.Pool`; uses `NewTransactionWithOptions` when the WAF supports a context |
| Ingress | `ExecIngress` | `ProcessConnection` (IP:port), `ProcessURI`, adds all headers + `Host` + `Transfer-Encoding`, `ProcessRequestHeaders`, writes `ctx.Body()` when the body is accessible (the first `bodyLimitBytes`, the stream left whole for the upstream; a longer body still meets `SecRequestBodyLimitAction`, `Reject` = 413), `ProcessRequestBody`. An interruption is an `InterruptedError` with its status (403 by default for a `deny` action). Then holds the response (`HoldResponse`) |
| Response headers | `decideResponse` | Called once the upstream wrote its status and headers: phase 3 (`ProcessResponseHeaders`); an interruption drops the response, a processable body is held, otherwise it is streamed |
| Egress | `ExecEgress` | Phase 3 if not run yet, then phase 4 on the held body (`ResponseBody()`, `ProcessResponseBody`). No interruption: `ReleaseResponse`. An interruption: `DropResponse` and an `InterruptedError`, which `secure.SecRuleset` answers the error page of its status; a body that outgrew 4 MiB was streamed already, so its interruption is only logged |
| Finish | `Final(cb)` | `ProcessLogging`, the event-logging callback, `tx.Close()` |

With body access on, `setupDirectives` adds the rules of
`coraza.conf-recommended` that pick the JSON and XML body processors and refuse
a body that cannot be parsed, and its own that refuse a body of more than 128
KiB to inspect, before any rule of the CRS runs in phase 2
([waf_body.go](../staging/src/github.com/sentinez/defense/szcrs/waf_body.go)).
The rules inspecting the text of an XML body are loaded with its attributes as
a target too, but the RFI ones. With or without body access, rule 200004
refuses in phase 1 a query of more arguments than Coraza collects
(`SecArgumentsLimit`, 1000): the others would reach the upstream uninspected.

WAF event (`secpb.SecRulesetEvent`): matched rule IDs/severities/messages (except
the framework rules, such as the one interrupting on the anomaly score), `score` = data of the interrupting rule (anomaly
score), IP, domain, transaction ID, request ID, time.

### Enabling the WAF for a namespace

Each load builds one WAF per namespace (`secrulesets.Build`) from
`security.ruleset` (version, mode, paranoia levels, thresholds,
categories, exclusions, overrides — see
[03-edge.md](03-edge.md#35-proxyyaml-configuration)). `version` selects the
embedded CRS files: `CRS_VERSION_V4_16_0` or `CRS_VERSION_V4_17_0`. Without
one it is the latest (`catalog.Resolve`).
