# 1. Tổng quan kiến trúc

## 1.1 Sentinéz là gì

Sentinéz là một reverse proxy bảo mật đặt trước origin server của khách hàng
(tenant). Mỗi request đi qua edge sẽ được gắn request ID, xác định tenant theo
subdomain, kiểm tra cache, rate limit, rule tuỳ biến (SecRule), bộ OWASP CRS
(Coraza WAF), rồi mới được chuyển tới origin. Phía sau là các service quản trị
(control plane) cung cấp REST API cho web console.

Phiên bản hiện tại: `v0.0.1-beta`
([core/core.go](../../staging/src/github.com/sentinez/core/core.go)). README gốc
cảnh báo chưa đảm bảo tương thích ngược trước v1.0.0.

## 1.2 Sơ đồ thành phần

```mermaid
flowchart TB
    visitor([Người truy cập])
    admin([Admin])

    subgraph dmz["Edge (DMZ)"]
        dataplane["szdataplane (eBPF)<br/>chặn IP, đếm băng thông"]
        edge["szedge<br/>HTTP/1.1, 2, 3, chain bảo mật"]
        olric[("Cụm Olric,<br/>nhúng trong các edge")]
    end
    origin["Origin của tenant"]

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
    edge <-- "setting" --> olric
    admin --> console -- "REST" --> api
    api <--> db
    db -- "thay đổi của các dòng" --> central
    central -- "thay đổi" --> olric
    central -- "Sync, mọi dòng<br/>tới leader của zone" --> edge
    edge -- "event HTTP" --> kafka
    dataplane -- "băng thông" --> kafka
    kafka --> collector --> db
```

Mũi tên đậm là đường đi của một request; response đi ngược lại theo đường đó.

- Sơ đồ không vẽ Consul: service discovery, khoá bầu leader của zone và
  `proxy.yaml`. Edge vẫn chạy được khi không có Consul (standalone), với
  `proxy.yaml` trên máy.
- `szdataplane` là tuỳ chọn: không có nó thì edge nhận request trực tiếp.
- `szshell` cũng là tuỳ chọn: nó chạy shell của console, nằm ngoài đường đi của
  request ([17](17-shell.md)).
- `szrealtime` (WebSocket `/ws`, broadcast tin nhắn), `szmcp` và `szgreeter`
  chạy độc lập.

## 1.3 Các binary (`cmd/`)

| Binary | Entry point | Service type (`szrunner.App[T]`) | Vai trò |
|---|---|---|---|
| `szapiserver` | [cmd/szapiserver/main.go](../../cmd/szapiserver/main.go) | `apiserver.Server`, `cron.Server` | HTTP gateway REST → gRPC handler của control plane, phục vụ Swagger UI. Đồng thời chạy các job định kỳ của `pkg/apps/cron` trên cùng các handler ([7.6](07-controlplane.md#cron-job-định-kỳ)) |
| `szrealtime` | [cmd/szrealtime/main.go](../../cmd/szrealtime/main.go) | `realtime.Realtime` | WebSocket server, broadcast tin nhắn giữa các client |
| `szedge/v1` | [cmd/szedge/v1/main.go](../../cmd/szedge/v1/main.go) | `edge.SentinezEdgeServer` | Edge proxy HTTPS (TLS 1.3, HTTP/2) chạy chain bảo mật |
| `szdataplane/v1` | [cmd/szdataplane/v1/main.go](../../cmd/szdataplane/v1/main.go) | `dataplane.Server` | Gắn các chương trình XDP và tcx vào `SZ_DATAPLANE_INTERFACE` (`veth0`), đếm băng thông của từng resource, phục vụ `DataPlaneService` cho edge |
| `szgreeter/v1` | [cmd/szgreeter/v1/main.go](../../cmd/szgreeter/v1/main.go) | `greeter.Greeter` | Service gRPC mẫu (SayHello/Status) |
| `szcentraldata/v1` | [cmd/szcentraldata/v1/main.go](../../cmd/szcentraldata/v1/main.go) | `centraldata.CentralData` | Giữ các bảng được đồng bộ trong bộ nhớ, phục vụ edge (stream `Sync`) và publish thay đổi lên Olric ([7.6](07-controlplane.md#centraldata-đồng-bộ-các-bảng-xuống-edge)) |
| `szcollector/v1` | [cmd/szcollector/v1/main.go](../../cmd/szcollector/v1/main.go) | `collector.Collector`, `ingest.Ingest` | Đọc event của các edge và dataplane từ Kafka rồi ghi vào các bảng analytic ([7.6](07-controlplane.md#collector-thu-nạp-event-của-edge)) |
| `szmcp` | [cmd/szmcp/main.go](../../cmd/szmcp/main.go) | `mcp.Server` | MCP server: các tool của `integration/mcp` qua streamable HTTP tại `127.0.0.1:9004/mcp` ([15](15-mcp.md)) |
| `szshell/v1` | [cmd/szshell/v1/main.go](../../cmd/szshell/v1/main.go) | `shell.Server` | Chạy shell của console, mỗi shell trong một sandbox trên một edge mà nó chỉ đọc ([17](17-shell.md)) |
| `szctl` | [cmd/szctl/main.go](../../cmd/szctl/main.go) | — | CLI quản lý setting của các edge qua gRPC ([16](16-szctl.md)) |

Mọi binary đều theo một khuôn:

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
    c.Serve(func(ctx, *T) error { ... })        // vòng lặp chính, block
    c.OnStop(func(ctx, *T) error { ... })
}
```

Một binary có thể chạy nhiều app bằng cách truyền nhiều `szrunner.NewApp(...)`
vào `Main`; `szedge` chạy HTTPS proxy và gRPC API của nó theo cách này.

Chi tiết `runner` ở [09-core-shared.md](09-core-shared.md#91-coreszrunner).

## 1.4 Cấu trúc monorepo

Repo là **multi-module** dùng `replace` trong [go.mod](../../go.mod) gốc
(không có `go.work`):

| Module | Đường dẫn | Phụ thuộc vào |
|---|---|---|
| `github.com/sentinez/sentinez` (root) | `/` | tất cả module bên dưới |
| `github.com/sentinez/sentinez/api` | `api/` | — (proto + client) |
| `github.com/sentinez/core` | `staging/.../core` | `api`, `common` |
| `github.com/sentinez/defense` | `staging/.../defense` | `api`, `core`, `common` |
| `github.com/sentinez/common` | `staging/.../common` | `api` |
| `github.com/sentinez/controlplane` | `staging/.../controlplane` | `api`, `core`, `defense`, `common` |
| `github.com/sentinez/contrib/httphz` | `staging/.../contrib/httphz` | `api`, `core`, `common`, Hertz |
| `github.com/sentinez/bpf` | `staging/.../bpf` | cilium/ebpf |
| `github.com/sentinez/tools` | `staging/.../tools` | `api`, `defense`, `common` |
| `github.com/sentinez/integration` | `staging/.../integration` | `api`, `core`, `common` |

Các module trong `staging/` được đẩy sang repo riêng
`github.com/sentinez/<tên>` bằng `git subtree split` (xem
[11-deploy-ci.md](11-deploy-ci.md#114-phát-hành-module-staging)).

Thư mục cấp root:

| Thư mục | Nội dung |
|---|---|
| `cmd/` | Entry point từng service, Dockerfile, `.env.example`, `proxy.yaml` |
| `internal/` | Code riêng của root module: `dmz`, `defaults` |
| `internal/dmz` | Mỗi layer một thư mục: `internal/dmz/dmzproxy` (phía HTTP của edge), `internal/dmz/dmzgrpc` (gRPC service của edge), `internal/dmz/dmztransport` (phía eBPF của dataplane), `internal/dmz/dmzsync` (giữ edge khớp với các bảng của centraldata) |
| `pkg/` | Wiring service (`apps/{apiserver,realtime,edge,dataplane,centraldata,collector,greeter,mcp,controlplane,cron}`; `apps/cron`: job định kỳ của szapiserver; `apps/controlplane`: `Handlers` của control plane trong một tiến trình, dựng một lần, và client in-process `Handlers.Local`), tra cứu MaxMind (`mmdb`), mạng (`network`), object pool (`pools`), `appconfig`, `registrar`, `interceptor`, `cluster`, `option`, `challenge`, `settingstore` |
| `api/` | Proto, code sinh ra, client gRPC, OpenAPI/Swagger nhúng |
| `staging/` | Các module phát hành riêng |
| `ui/` | Workspace pnpm + turbo (console Next.js, web, package dùng chung) |
| `deploy/` | Docker compose, Caddy, nginx, Prometheus/Grafana, rule CRS (`ruleroot`) |
| `hack/` | Script dev: lint, sinh rule, netns, cert, sync GitLab |
| `_submodules/` | coreruleset, googleapis, grpc-gateway, opentelemetry-proto, protovalidate |
| [sentinez.go](../../sentinez.go) | Nhúng file `*.data` của CRS v4.16.0 / v4.17.0 qua `embed.FS` |

## 1.5 Luồng dữ liệu chính

### Request của người dùng cuối (data path)

1. Edge lắng nghe trên cùng một địa chỉ qua TCP (HTTP/1.1, HTTP/2) và UDP
   (HTTP/3 / QUIC). Response TCP có `Alt-Svc` để client chuyển sang HTTP/3 ở
   các request sau. TCP accept được bọc thành `network.StdConn{Id}` (socket
   cookie, dùng cho log); kết nối QUIC nhận một `szcontext.Hello` rỗng trên
   context từ `quic.Transport.ConnContext`.
2. TLS ClientHello → `dmzproxy.RememberHello` tính JA4 fingerprint (`t…`
   với TCP, `q…` với QUIC) và giữ nó, cùng namespace của server name, trên
   chính kết nối (`szcontext.Hello`).
3. `OnStandardConnect` (TCP) gắn `Hello` đó vào `context` của request;
   HTTP/3 không cần hook, request của nó dẫn xuất từ context kết nối (xem
   [03-edge.md](03-edge.md#32-fingerprint--context-kết-nối)).
4. Server (mặc định `quichttpx`) gọi handler → tạo `httpx.Context` (lấy từ
   pool), gán fingerprint.
5. Chain middleware chạy theo thứ tự `tracing → logging → domain → caching →
   secratelimit → waitingroom → staticassets → secrule → secruleset → trafficrule → router` (xem [03-edge.md](03-edge.md)).
6. `router` tìm location theo longest-prefix, rewrite path, set header, gọi
   reverse proxy tới upstream.

### Thao tác quản trị (control path)

1. Console gọi REST `http://<apiserver>:8080/...` với header
   `Authorization: Bearer <JWT>`.
2. grpc-gateway `runtime.ServeMux` chuyển thành lời gọi gRPC **in-process**
   (`RegisterXxxHandlerServer`) tới handler của controlplane.
3. Interceptor `authz.Unary` kiểm tra token và control plane của RPC (từ
   chối mặc định), rồi handler gọi service → repository → PostgreSQL; service
   kiểm tra vai trò của người gọi trong tenant (`authz.Authorizer`, xem
   [07-controlplane.md](07-controlplane.md#72-xác-thực--phân-quyền)).

Thay đổi tới edge qua `szcentraldata`: nó theo dõi các bảng của PostgreSQL, gửi
mọi dòng cho edge đang làm leader của zone (`Sync`), rồi publish từng thay đổi
lên Olric; leader chia sẻ setting cho các edge còn lại (xem
[07-controlplane.md](07-controlplane.md#centraldata-đồng-bộ-các-bảng-xuống-edge)).
Edge standalone không nhận được các thay đổi này: nó chỉ đọc `proxy.yaml` một
lần lúc khởi động. Xem [12-known-issues.md](12-known-issues.md).

## 1.6 Công nghệ chính

| Lĩnh vực | Thư viện |
|---|---|
| DI / lifecycle | `go.uber.org/fx` |
| HTTP edge | Mặc định `quic-go/quic-go` (`http3`) + `net/http`; `cloudwego/hertz` (+ `hertz-contrib/http2`, `reverseproxy`) làm phương án thay thế |
| REST ↔ gRPC | `grpc-ecosystem/grpc-gateway/v2` |
| WAF | `corazawaf/coraza/v3` + OWASP CRS v4.16/v4.17 |
| Fingerprint TLS | `exaring/ja4plus` |
| Phân tán state | `olric-data/olric` (embedded, memberlist) |
| eBPF | `cilium/ebpf` (`bpf2go`) |
| DB | `jackc/pgx/v5` + `Masterminds/squirrel` |
| Auth | `golang-jwt/jwt/v5` (HS256), `go-webauthn/webauthn` (passkey), bcrypt |
| Discovery | HashiCorp Consul + `sony/gobreaker` |
| Logging | `zap` + bridge OpenTelemetry (OTLP/gRPC) |
| Validation | `buf.build/go/protovalidate` |
| Template lỗi | `a-h/templ` |
| UI | Next.js 16, React 19, Tailwind 4, `ts-proto` |
