# 8. API & Protobuf

The `github.com/sentinez/sentinez/api` module ([api/](../api/)) is the
source of truth for every data type: service config, edge config, rules,
log events and the REST/gRPC API.

## 8.1 Proto layout

```
api/proto/sentinez/
├── apps/<domain>/v1/        # domain services (REST via grpc-gateway)
│   ├── <domain>.proto       #   service + request/response
│   └── model.proto          #   DB model (x_message.database_model)
│                            #   apiserver, realtime: x_meta only
├── dmz/
│   ├── edge/v1/             # SentinezEdgeService, Setting (proxy.yaml), Context
│   └── dataplane/v1/        # DataPlaneService
├── integration/
│   └── mcp/v1/              # x_meta of szmcp only
└── types/                   # shared types
    ├── v1/                  # known.proto (enums), model.proto (Pages, Metadata), options.proto
    ├── setting/v1/          # Config, Flag, Sz enum (environment variables)
    ├── security/v1/         # Expression, Condition, Operator, actions; SecRule runtime & event; rulesets (setting, parser output, event)
    ├── delivery/v1/         # CDN rule, TrafficRule, TrafficRuleEvent
    ├── net/http/v1/         # Request, RequestEvent, Event
    ├── net/transport/v1/    # Protocol, BandwidthEvent, BlockEvent
    └── observe/v1/          # AuditLog; Notification (title, type, message), NotiType
```

Go packages: `github.com/sentinez/sentinez/api/proto/sentinez/<path>;<alias>pb`
(e.g. `settingpb`, `secpb`, `edgepb`, `iampb`).

`buf lint` rules ([api/buf.yaml](../api/buf.yaml)): `STANDARD`, enum zero
values suffixed `_UNSPECIFIED`, services suffixed `Service`, request and
response types must differ and be named after their RPC
(`ListNotifications` → `ListNotificationsRequest`/`ListNotificationsResponse`).

## 8.2 Custom options (`types/v1/options.proto`)

| Extension | On | Fields | Purpose |
|---|---|---|---|
| `x_meta` (52001) | File | `service_name`, `service_key` | Service identity: console banner, logger name, Consul key, `GetMeta<Name>()` |
| `x_message` (51001) | Message | `database_model`, `export_field`, `scanner` | Generates column-name constants `<Msg>_<Field>` / `X<Msg>_<Field>`; `scanner` also generates the row scanners below |
| `x_field` (53001) | Field | `flatten`, `ignore`, `codec`, `nullable`, `audit` | How a field of a database model maps to columns, see below; `audit.tenant_id` / `audit.resource_id` mark the tenant or resource id an audit log takes |
| `x_method` (50001) | RPC | `public`, `internal`, `audit`, `audit_no_owner`, `permission`, `roles[]`, `feature`, `no_role` | Generates `Get<Service><Method>() *XMethod` for authorization; `audit` logs each call, and the fields an update changed when its service records them with `auditchange.Set`; `permission`, `roles`, `feature` and `no_role` say which members may call it, `internal` that only the internal services may ([7.2](07-controlplane.md)) |

`Zone`: `DEMILITARIZED` (edge, dataplane), `INTERNAL` (domain services),
`PRIVATE_API` (apiserver, realtime), `PUBLIC_API`.

These options are processed by the `protoc-gen-go-sz` plugin
([tools/internal/sz/sz.go](../staging/src/github.com/sentinez/tools/internal/sz/sz.go)),
which emits `*_sz.pb.go` files.

### Generated row scanners

For a message with `x_message.scanner = true`
([tools/internal/sz/scanner.go](../staging/src/github.com/sentinez/tools/internal/sz/scanner.go)),
every nested message field is flattened into `<field>_<nested>` columns
(e.g. `metadata_created_at`, `owner_tenant_id`), and the plugin generates:

| Function | Does |
|---|---|
| `<Msg>Columns() []string` | The stored columns, in scan order |
| `<Msg>Values(m) ([]any, error)` | The values of `m` in the same order, for an insert |
| `ScanOne<Msg>(row) (*<Msg>, error)` | Scans one row (any `Scan(dest ...any) error`: `pgx.Row`, `dbx.Row`) |
| `Scan<Msg>(rows) ([]*<Msg>, error)` | Scans every row (`Next`/`Scan`/`Err`: `pgx.Rows`, `dbx.Rows`) |

How a field is scanned, set with `x_field`:

| Field | Column |
|---|---|
| scalar, enum | scanned straight into the field |
| `google.protobuf.Timestamp` / `Duration` | `time.Time` / `time.Duration`, converted |
| other message, no codec | flattened into its fields' columns |
| `codec = COLUMN_CODEC_PROTO` | one column of binary protobuf (`proto.Unmarshal`), e.g. `Resource.server` |
| `codec = COLUMN_CODEC_PROTOJSON` | one column of protobuf JSON (`protojson.Unmarshal`, unknown fields discarded), e.g. `SecRuleset.setting` |
| `codec = COLUMN_CODEC_DRIVER` | one column the driver scans into the field (e.g. JSONB), e.g. `SecRule.expr`, `SecRuleEvent.action` |
| `ignore = true` | not stored, left out (e.g. `SecRule.action_value`, `expr_preview`) |
| `nullable = true` | a singular scalar whose column may be `NULL`, scanned as the zero value (e.g. `Owner.tenant_id`, `Tenant.name`) |

`flatten` (older) only splits the field constants of a nested message;
with `scanner` every nested message is flattened anyway. The plugin fails
on a oneof member, on `nullable` set on a non-scalar, and on a `codec` set
on a non-message field. Tests:
[tools/example/example_scanner_test.go](../staging/src/github.com/sentinez/tools/example/example_scanner_test.go).

## 8.3 Code generation

Each domain directory has a `generate.sh` that runs `protoc` with include
paths `api/proto` and `api/third_party/{googleapis,grpc-gateway,protovalidate}`:

| Plugin | Output |
|---|---|
| `protoc-gen-go` | `*.pb.go` |
| `protoc-gen-go-grpc` (`require_unimplemented_servers=false`) | `*_grpc.pb.go` |
| `protoc-gen-grpc-gateway` | `*.pb.gw.go` |
| `protoc-gen-validate` | `*.pb.validate.go` |
| `protoc-gen-go-sz` | `*_sz.pb.go` |
| `protoc-gen-go-vtproto` (`features=marshal+unmarshal+size`) | `*_vtproto.pb.go` |
| `protoc-gen-openapiv2` | `api/docs/v1/<domain>.swagger.json` |

The `pool` vtproto feature is on for the pooled events only, each named by
a `--go-vtproto_opt=pool=<import path>.<Message>` in its `generate.sh`:
`security.v1.SecRuleEvent`, `SecRulesetEvent` and `MatchedRules`,
`delivery.v1.CDNRuleEvent`, `TrafficRuleEvent` and `WaitingRoomEvent`,
`net.http.v1.IngressEvent` and `EgressEvent`, `observe.v1.AuditLog`. It generates `ResetVT`
(`Reset` that keeps the capacity of the repeated fields), and
`<Msg>FromVTPool`/`ReturnToVTPool` on a pool of the message.

TypeScript for the UI: `cd api && buf generate` with `ts-proto`
([api/buf.gen.yaml](../api/buf.gen.yaml)) → `ui/packages/proto/ts-proto`.

Some fields carry `// @gotags: yaml:"..."` comments so that
`protoc-go-inject-tag` adds YAML struct tags.

[api/docs.go](../api/docs.go) embeds `docs/v1` (OpenAPI) and `docs/swagger`
(static Swagger UI) for the apiserver to serve.

## 8.4 REST endpoint table

Base URL: the apiserver address (`:8080` in `.env.example`). Auth: header
`Authorization: Bearer <JWT>`.

| Method | Path | RPC | Lowest role |
|---|---|---|---|
| GET | `/greeter/say` | `GreeterService.SayHello` | public |
| GET | `/greeter/status` | `GreeterService.Status` | public |
| PUT | `/iam/login` | `IdentityAccessManagementService.Login` | public |
| POST | `/iam/account` | `...CreateAccount` | public |
| GET | `/iam/accounts` | `...ListAccounts` | any user |
| GET | `/iam/users` | `...ListUsers` | any user |
| GET | `/iam/user` | `...GetUser` | any user |
| DELETE | `/iam/user/{id}` | `...DeleteUser` | `SUPER_ADMIN` |
| GET | `/iam/status` | `...Status` | any user |
| GET | `/iam/passkey/register/challenge` | `...PasskeyRegisterChallenge` | public |
| GET | `/iam/passkey/link/challenge` | `...PasskeyLinkChallenge` | any user |
| POST | `/iam/passkey/register/verify` | `...PasskeyRegisterVerify` | public |
| GET | `/iam/passkey/login/challenge` | `...PasskeyLoginChallenge` | public |
| PUT | `/iam/passkey/login/verify` | `...PasskeyLoginVerify` | public |
| GET | `/platform/status` | `PlatformService.Status` | public |
| GET | `/platform/resources` | `PlatformService.ListResource` | `ASSOCIATE` |
| POST | `/platform/resource` | `PlatformService.CreateResource` | `LEADER` |
| PUT | `/platform/resource` | `PlatformService.UpdateResource` | `LEADER` |
| DELETE | `/platform/resource` | `PlatformService.DeleteResource` | `LEADER` |
| GET | `/platform/resource` | `PlatformService.GetResource` | `ASSOCIATE` |
| GET | `/platform/resource/{resource_domain}` | `PlatformService.GetResourceByDomain` | `ASSOCIATE` |
| POST | `/security/secrule` | `SecurityService.CreateSecRule` | `MEMBER` |
| GET | `/security/secrule/{id}` | `SecurityService.GetSecRule` | `ASSOCIATE` |
| PUT | `/security/secrule/{id}` | `SecurityService.UpdateSecRule` | `MEMBER` |
| DELETE | `/security/secrule/{id}` | `SecurityService.DeleteSecRule` | `MEMBER` |
| GET | `/security/secrules` | `SecurityService.ListSecRules` | `ASSOCIATE` |
| GET | `/security/status` | `SecurityService.Status` | public |
| GET | `/analytic/activities` | `AnalyticService.ListActivities` | `ASSOCIATE` |
| GET | `/analytic/events/http-ingress` | `AnalyticService.ListHttpIngressEvents` | `ASSOCIATE` |
| GET | `/analytic/events/http-egress` | `AnalyticService.ListHttpEgressEvents` | `ASSOCIATE` |
| GET | `/analytic/events/secrule` | `AnalyticService.ListSecRuleEvents` | `ASSOCIATE` |
| GET | `/analytic/events/secratelimit` | `AnalyticService.ListSecRateLimitEvents` | `ASSOCIATE` |
| GET | `/analytic/events/secruleset` | `AnalyticService.ListSecRulesetEvents` | `ASSOCIATE` |
| GET | `/analytic/events/trafficrule` | `AnalyticService.ListTrafficRuleEvents` | `ASSOCIATE` |
| GET | `/analytic/events/histogram` | `AnalyticService.GetEventHistogram` | `ASSOCIATE` |
| GET | `/analytic/events/top-values` | `AnalyticService.GetEventTopValues` | `ASSOCIATE` |
| GET | `/analytic/events/http-egress/latency` | `AnalyticService.GetEgressLatency` | `ASSOCIATE` |
| GET | `/analytic/chart/sources` | `AnalyticService.ListChartSources` | any user |
| POST | `/analytic/chart/query` | `AnalyticService.QueryChart` | `ASSOCIATE` |
| POST | `/analytic/dashboard` | `AnalyticService.CreateDashboard` | `MEMBER` |
| GET | `/analytic/dashboard/{id}` | `AnalyticService.GetDashboard` | `ASSOCIATE` |
| PUT | `/analytic/dashboard/{id}` | `AnalyticService.UpdateDashboard` | `MEMBER` |
| DELETE | `/analytic/dashboard/{id}` | `AnalyticService.DeleteDashboard` | `MEMBER` |
| GET | `/analytic/dashboards` | `AnalyticService.ListDashboards` | `ASSOCIATE` |
| GET | `/analytic/recaps` | `AnalyticService.ListRecaps` | `ASSOCIATE` |
| GET | `/analytic/recap/{id}` | `AnalyticService.GetRecap` | `ASSOCIATE` |
| GET | `/analytic/recap/year/{year}` | `AnalyticService.GetYearRecap` | `ASSOCIATE` |
| GET | `/comms/say` | `CommsService.SayHello` | public |
| GET | `/comms/status` | `CommsService.Status` | public |
| GET | `/comms/notifications` | `CommsService.ListNotifications` | `ASSOCIATE` |
| POST | `/comms/notifications/read` | `CommsService.MarkNotificationsRead` | `ASSOCIATE` |
| GET | `/comms/notifications/stream` | `CommsService.ServerStreamNotification`, as SSE (not grpc-gateway, see [6.1](06-gateway.md#notification-stream-sse)) | `ASSOCIATE` |

The role is the one the `x_method` option of the RPC declares: `public` needs no
token, `any user` only a token. The interceptor enforces it, and denies an RPC
that declares none (see
[07-controlplane.md](07-controlplane.md#72-authentication--authorization)).

`GetEgressLatency` queries latency aggregated by upstream over `EventSelection`
(returning total requests, avg and max microseconds). `EventSelection`
is the shared message representing resource, request, filter, and time bounds
criteria.

`GetEventHistogramResponse`, `GetUniqueVisitorHistogramResponse`, and
`ListVisitorsResponse` return `from`, `to`, and `truncated` (true when the range
holds more than 1000 buckets and earlier buckets were truncated).

Paging uses `types.v1.Pages{index, size, total}`; over REST pass it as query
`page.index=1&page.size=20&page.total=true`.

## 8.5 Key data types

### `setting.v1.Config`

The runtime config passed to every constructor:

```proto
message Config {
  XMeta meta = 1;                // from the service's x_meta
  Flag flag = 2;                 // command-line flags
  map<string, string> env = 3;   // SZ_* variables
}
```

Go helpers `conf.Get(key)` / `conf.GetDefault(key, def)` read from `env`.

### `dmz.edge.v1.Setting`

Edge config for one namespace — see
[03-edge.md](03-edge.md#35-proxyyaml-configuration).

### `dmz.edge.v1.ContextExtra`

`ContextExtra{namespace, ...matched ids/names, tags, route_location,
upstream, upstream_timestamp, upstream_latency_micros, set_headers}`: the
per-request edge state `szhttp.Context.X()` returns. The router (`router`)
sets the three `upstream` fields around the reverse proxy call, for the
egress log. There is no `dmz.edge.v1.Context` any more: the rest of the
request state is fields of the context (see
[03-edge.md](03-edge.md#33-szhttpcontext)).

### Log events

| Type | Logger kind | Emitted by |
|---|---|---|
| `net.http.v1.IngressEvent` | `LOG_TYPE_HTTP_INGRESS` | Edge `logging` node, apiserver `Logging` middleware |
| `net.http.v1.EgressEvent` | `LOG_TYPE_HTTP_EGRESS` | Edge `logging` node, for a request proxied to its upstream origin; same `id` as its ingress event. Field `headers` records the request headers set on the upstream |
| `net.transport.v1.BandwidthEvent` | `LOG_TYPE_BANDWIDTH` | Dataplane, for each resource and protocol with traffic, every 10 s |
| `net.transport.v1.BlockEvent` | `LOG_TYPE_IPBLOCK` | Dataplane, when it blocks an IP, drops its packets and lifts the block; a system log, not sent to Kafka |
| `security.v1.SecRuleEvent` | `LOG_TYPE_SECRULE` | Edge `secrule` stage, for the rules a request matched |
| `security.v1.SecRulesetEvent` | `LOG_TYPE_SECRULESET` | Edge `secruleset` stage when a transaction is interrupted |
| `delivery.v1.TrafficRuleEvent` | `LOG_TYPE_TRAFFICRULE` | Edge `trafficrule` stage, for the traffic rules a request matched: `action` is the redirect, else the action of the matched rule of the higher priority |
| `delivery.v1.CDNRuleEvent` | `LOG_TYPE_CDNRULE` | Edge `caching` stage, for a GET a CDN rule matched, with its cache status `HIT`, `MISS` or `BYPASS` |
| `delivery.v1.WaitingRoomEvent` | `LOG_TYPE_WAITINGROOM` | Edge `waitingroom` stage |
| `security.v1.SecRuleEvent` | `LOG_TYPE_SECRATELIMIT` | Edge rate limit stage, for a limited request |
| `observe.v1.AuditLog` | `LOG_TYPE_AUDIT` | apiserver audit middleware |

`ContextExtra` (`dmz/edge/v1/context.proto`), kept in the `X()` slot of
`szhttp.Context` and read with `econtext.Extra(ctx)`, records per-request
edge metadata
including `set_headers` (field 20), populated via `econtext.SetUpstreamHeader`
when the edge mutates or injects headers forwarded to an origin.

Events are reused through pools in
`pkg/pools/{ingress,egress,secrule,secruleset,trafficrule,matchedrule}`: each wrapper keeps
its message, and `Release` calls `ResetVT` so the repeated fields keep
their capacity. `LogCloser` returns the object to its pool after logging.
The collector has its own pools, see
[07-controlplane.md](07-controlplane.md#event-pools).
