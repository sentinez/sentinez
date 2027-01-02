# 8. API & Protobuf

Module `github.com/sentinez/sentinez/api` ([api/](../../api/)) là nguồn sự thật
cho mọi kiểu dữ liệu: cấu hình service, cấu hình edge, rule, event log và
API REST/gRPC.

## 8.1 Cấu trúc thư mục proto

```
api/proto/sentinez/
├── apps/<domain>/v1/        # domain service (REST qua grpc-gateway)
│   ├── <domain>.proto       #   service + request/response
│   └── model.proto          #   model DB (x_message.database_model)
│                            #   apiserver, realtime: chỉ khai báo x_meta
├── dmz/
│   ├── edge/v1/             # SentinezEdgeService, Setting (proxy.yaml), Context
│   └── dataplane/v1/        # DataPlaneService
├── integration/
│   └── mcp/v1/              # chỉ x_meta của szmcp
└── types/                   # kiểu dùng chung
    ├── v1/                  # known.proto (enum), model.proto (Pages, Metadata), options.proto
    ├── setting/v1/          # Config, Flag, enum Sz (biến môi trường)
    ├── security/v1/         # Expression, Condition, Operator, action; SecRule runtime & event; ruleset (setting, đầu ra rule parser, event)
    ├── delivery/v1/         # CDN rule, TrafficRule, TrafficRuleEvent
    ├── net/http/v1/         # Request, RequestEvent, Event
    ├── net/transport/v1/    # Protocol, BandwidthEvent, BlockEvent
    └── observe/v1/          # AuditLog; Notification (title, type, message), NotiType
```

Go package: `github.com/sentinez/sentinez/api/proto/sentinez/<path>;<alias>pb`
(vd. `settingpb`, `secpb`, `edgepb`, `iampb`).

Quy tắc `buf lint` ([api/buf.yaml](../../api/buf.yaml)): `STANDARD`, enum zero
value hậu tố `_UNSPECIFIED`, service hậu tố `Service`, không cho request và
response trùng type, và tên của chúng theo RPC (`ListNotifications` →
`ListNotificationsRequest`/`ListNotificationsResponse`).

## 8.2 Custom option (`types/v1/options.proto`)

| Extension | Đặt trên | Trường | Dùng để |
|---|---|---|---|
| `x_meta` (52001) | File | `service_name`, `service_key` | Định danh service: banner console, tên logger, key Consul, `GetMeta<Name>()` |
| `x_message` (51001) | Message | `database_model`, `export_field`, `scanner` | Sinh hằng tên cột `<Msg>_<Field>` / `X<Msg>_<Field>`; `scanner` sinh thêm row scanner bên dưới |
| `x_field` (53001) | Field | `flatten`, `ignore`, `codec`, `nullable`, `audit` | Cách một field của model DB ánh xạ ra cột, xem bên dưới; `audit.tenant_id` / `audit.resource_id` đánh dấu id tenant hoặc resource mà audit log lấy |
| `x_method` (50001) | RPC | `public`, `internal`, `audit`, `audit_no_owner`, `permission`, `roles[]`, `feature`, `no_role` | Sinh `Get<Service><Method>() *XMethod` cho phân quyền; `audit` ghi audit log mỗi lần gọi, kèm các field mà một lần update đã đổi nếu service ghi lại bằng `auditchange.Set`; `permission`, `roles`, `feature` và `no_role` cho biết member nào được gọi, `internal` là chỉ service nội bộ được gọi ([7.2](07-controlplane.md)) |

`Zone`: `DEMILITARIZED` (edge, dataplane), `INTERNAL` (domain service),
`PRIVATE_API` (apiserver, realtime), `PUBLIC_API`.

Plugin xử lý các option này là `protoc-gen-go-sz`
([tools/internal/sz/sz.go](../../staging/src/github.com/sentinez/tools/internal/sz/sz.go)),
sinh file `*_sz.pb.go`.

### Row scanner được sinh

Với message có `x_message.scanner = true`
([tools/internal/sz/scanner.go](../../staging/src/github.com/sentinez/tools/internal/sz/scanner.go)),
mọi field kiểu message lồng nhau được flatten thành cột `<field>_<nested>`
(ví dụ `metadata_created_at`, `owner_tenant_id`), và plugin sinh:

| Hàm | Làm gì |
|---|---|
| `<Msg>Columns() []string` | Các cột được lưu, theo thứ tự scan |
| `<Msg>Values(m) ([]any, error)` | Giá trị của `m` theo cùng thứ tự, để insert |
| `ScanOne<Msg>(row) (*<Msg>, error)` | Scan một dòng (bất kỳ `Scan(dest ...any) error`: `pgx.Row`, `dbx.Row`) |
| `Scan<Msg>(rows) ([]*<Msg>, error)` | Scan mọi dòng (`Next`/`Scan`/`Err`: `pgx.Rows`, `dbx.Rows`) |

Cách scan một field, đặt bằng `x_field`:

| Field | Cột |
|---|---|
| scalar, enum | scan thẳng vào field |
| `google.protobuf.Timestamp` / `Duration` | `time.Time` / `time.Duration`, rồi chuyển đổi |
| message khác, không codec | flatten thành các cột của field con |
| `codec = COLUMN_CODEC_PROTO` | một cột protobuf nhị phân (`proto.Unmarshal`), ví dụ `Resource.server` |
| `codec = COLUMN_CODEC_PROTOJSON` | một cột protobuf JSON (`protojson.Unmarshal`, bỏ field lạ), ví dụ `SecRuleset.setting` |
| `codec = COLUMN_CODEC_DRIVER` | một cột driver tự scan vào field (ví dụ JSONB), ví dụ `SecRule.expr`, `SecRuleEvent.action` |
| `ignore = true` | không lưu, bị bỏ qua (ví dụ `SecRule.action_value`, `expr_preview`) |
| `nullable = true` | scalar đơn có cột có thể `NULL`, scan thành zero value (ví dụ `Owner.tenant_id`, `Tenant.name`) |

`flatten` (có từ trước) chỉ tách hằng tên cột của message lồng nhau; với
`scanner` thì mọi message lồng nhau đều được flatten. Plugin báo lỗi khi
gặp field thuộc oneof, `nullable` trên field không phải scalar, và `codec`
trên field không phải message. Test:
[tools/example/example_scanner_test.go](../../staging/src/github.com/sentinez/tools/example/example_scanner_test.go).

## 8.3 Sinh code

Mỗi thư mục domain có `generate.sh` gọi `protoc` với include
`api/proto`, `api/third_party/{googleapis,grpc-gateway,protovalidate}`:

| Plugin | Đầu ra |
|---|---|
| `protoc-gen-go` | `*.pb.go` |
| `protoc-gen-go-grpc` (`require_unimplemented_servers=false`) | `*_grpc.pb.go` |
| `protoc-gen-grpc-gateway` | `*.pb.gw.go` |
| `protoc-gen-validate` | `*.pb.validate.go` |
| `protoc-gen-go-sz` | `*_sz.pb.go` |
| `protoc-gen-go-vtproto` (`features=marshal+unmarshal+size`) | `*_vtproto.pb.go` |
| `protoc-gen-openapiv2` | `api/docs/v1/<domain>.swagger.json` |

Feature `pool` của vtproto chỉ bật cho các event được pool, mỗi message ghi
bằng một `--go-vtproto_opt=pool=<import path>.<Message>` trong
`generate.sh` của nó: `security.v1.SecRuleEvent`, `SecRulesetEvent` và `MatchedRules`,
`delivery.v1.CDNRuleEvent`, `TrafficRuleEvent` và `WaitingRoomEvent`,
`net.http.v1.IngressEvent` và `EgressEvent`, `observe.v1.AuditLog`. Feature này sinh `ResetVT`
(`Reset` nhưng giữ dung lượng các trường repeated), cùng
`<Msg>FromVTPool`/`ReturnToVTPool` trên một pool của message.

TypeScript cho UI: `cd api && buf generate` dùng `ts-proto`
([api/buf.gen.yaml](../../api/buf.gen.yaml)) → `ui/packages/proto/ts-proto`.

Một số trường có comment `// @gotags: yaml:"..."` để `protoc-go-inject-tag`
thêm struct tag YAML.

[api/docs.go](../../api/docs.go) nhúng `docs/v1` (OpenAPI) và `docs/swagger`
(Swagger UI tĩnh) để apiserver phục vụ.

## 8.4 Bảng REST endpoint

Base URL: địa chỉ apiserver (mặc định `:8080` trong `.env.example`). Xác thực:
header `Authorization: Bearer <JWT>`.

| Method | Path | RPC | Vai trò thấp nhất |
|---|---|---|---|
| GET | `/greeter/say` | `GreeterService.SayHello` | public |
| GET | `/greeter/status` | `GreeterService.Status` | public |
| PUT | `/iam/login` | `IdentityAccessManagementService.Login` | public |
| POST | `/iam/account` | `...CreateAccount` | public |
| GET | `/iam/accounts` | `...ListAccounts` | mọi user |
| GET | `/iam/users` | `...ListUsers` | mọi user |
| GET | `/iam/user` | `...GetUser` | mọi user |
| DELETE | `/iam/user/{id}` | `...DeleteUser` | `SUPER_ADMIN` |
| GET | `/iam/status` | `...Status` | mọi user |
| GET | `/iam/passkey/register/challenge` | `...PasskeyRegisterChallenge` | public |
| GET | `/iam/passkey/link/challenge` | `...PasskeyLinkChallenge` | mọi user |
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
| GET | `/analytic/chart/sources` | `AnalyticService.ListChartSources` | mọi user |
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
| GET | `/comms/notifications/stream` | `CommsService.ServerStreamNotification`, dạng SSE (không qua grpc-gateway, xem [6.1](06-gateway.md#stream-thông-báo-sse)) | `ASSOCIATE` |

Vai trò là giá trị option `x_method` của RPC khai báo: `public` không cần token,
`mọi user` chỉ cần token. Interceptor thực thi nó và từ chối RPC không khai báo gì
(xem
[07-controlplane.md](07-controlplane.md#72-xác-thực--phân-quyền)).

`GetEgressLatency` truy vấn độ trễ gom nhóm theo upstream qua `EventSelection`
(trả về tổng request, avg và max micro giây). `EventSelection`
là message dùng chung biểu diễn các tiêu chí lọc resource, request, filter
và khoảng thời gian.

`GetEventHistogramResponse`, `GetUniqueVisitorHistogramResponse`, và
`ListVisitorsResponse` trả về `from`, `to`, và `truncated` (true khi khoảng
thời gian vượt quá 1000 bucket và các bucket trước đó đã bị cắt bớt).

Phân trang dùng `types.v1.Pages{index, size, total}`; qua REST truyền dạng
query `page.index=1&page.size=20&page.total=true`.

## 8.5 Kiểu dữ liệu quan trọng

### `setting.v1.Config`

Cấu hình runtime truyền vào mọi constructor:

```proto
message Config {
  XMeta meta = 1;                // từ x_meta của service
  Flag flag = 2;                 // command-line flags
  map<string, string> env = 3;   // biến SZ_*
}
```

Helper Go `conf.Get(key)` / `conf.GetDefault(key, def)` đọc từ `env`.

### `dmz.edge.v1.Setting`

Cấu hình edge cho một namespace — xem [03-edge.md](03-edge.md#35-cấu-hình-proxyyaml).

### `dmz.edge.v1.ContextExtra`

`ContextExtra{namespace, ...matched ids/names, tags, route_location,
upstream, upstream_timestamp, upstream_latency_micros, set_headers}`: trạng
thái của một request ở edge mà `szhttp.Context.X()` trả về. Router (`router`)
ghi ba trường `upstream` quanh lời gọi reverse proxy, để log egress dùng.
Không còn `dmz.edge.v1.Context`: phần còn lại của trạng thái request là các
field của context (xem [03-edge.md](03-edge.md#33-szhttpcontext)).

### Event log

| Type | Logger kind | Phát bởi |
|---|---|---|
| `net.http.v1.IngressEvent` | `LOG_TYPE_HTTP_INGRESS` | Node `logging` ở edge, middleware `Logging` ở apiserver |
| `net.http.v1.EgressEvent` | `LOG_TYPE_HTTP_EGRESS` | Node `logging` ở edge, với request được proxy tới upstream origin; cùng `id` với event ingress của nó. Trường `headers` ghi nhận các header được gửi tới upstream |
| `net.transport.v1.BandwidthEvent` | `LOG_TYPE_BANDWIDTH` | Dataplane, cho mỗi resource và giao thức có traffic, mỗi 10 giây |
| `net.transport.v1.BlockEvent` | `LOG_TYPE_IPBLOCK` | Dataplane, khi chặn một IP, bỏ gói của nó và gỡ chặn; là log hệ thống, không gửi vào Kafka |
| `security.v1.SecRuleEvent` | `LOG_TYPE_SECRULE` | Stage `secrule` ở edge, cho các rule mà request khớp |
| `security.v1.SecRulesetEvent` | `LOG_TYPE_SECRULESET` | Stage `secruleset` ở edge khi transaction bị interrupt |
| `delivery.v1.TrafficRuleEvent` | `LOG_TYPE_TRAFFICRULE` | Stage `trafficrule` ở edge, cho các traffic rule mà request khớp: `action` là redirect, nếu không thì action của rule khớp có priority cao nhất |
| `delivery.v1.CDNRuleEvent` | `LOG_TYPE_CDNRULE` | Stage `caching` ở edge, cho request GET khớp một CDN rule, kèm trạng thái cache `HIT`, `MISS` hoặc `BYPASS` |
| `delivery.v1.WaitingRoomEvent` | `LOG_TYPE_WAITINGROOM` | Stage `waitingroom` ở edge |
| `security.v1.SecRuleEvent` | `LOG_TYPE_SECRATELIMIT` | Stage rate limit ở edge, cho request bị giới hạn |
| `observe.v1.AuditLog` | `LOG_TYPE_AUDIT` | Middleware audit của apiserver |

`ContextExtra` (`dmz/edge/v1/context.proto`), nằm trong slot `X()` của
`szhttp.Context` và được đọc bằng `econtext.Extra(ctx)`, lưu metadata theo
từng request của edge,
bao gồm `set_headers` (trường 20), được điền qua `econtext.SetUpstreamHeader` khi
edge thêm hoặc sửa đổi header chuyển tiếp tới origin.

Event được tái sử dụng qua pool trong
`pkg/pools/{ingress,egress,secrule,secruleset,trafficrule,matchedrule}`: mỗi wrapper giữ sẵn
message của nó, và `Release` gọi `ResetVT` nên các trường repeated giữ
dung lượng. `LogCloser` tự trả object về pool sau khi log. Collector có
pool riêng, xem [07-controlplane.md](07-controlplane.md#pool-event).
