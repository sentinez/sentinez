# 3. Edge proxy (`szedge`)

Edge là thành phần chịu tải chính: nhận HTTPS từ Internet, áp các lớp bảo vệ,
rồi reverse-proxy tới origin của tenant.

Mã nguồn liên quan:

| Đường dẫn | Vai trò |
|---|---|
| [cmd/szedge/v1/main.go](../../cmd/szedge/v1/main.go) | Entry point; pprof ở `SZ_PPROF_ADDRESS`, tắt khi không đặt |
| [pkg/apps/edge/](../../pkg/apps/edge/) | `SentinezEdgeServer` (Start/Lead/Shutdown), `SentinezEdgeService` (gRPC), config, flags, nạp YAML |
| [internal/dmz/dmzproxy/proxy.go](../../internal/dmz/dmzproxy/proxy.go) | `Proxy`, data plane mà `SentinezEdgeServer` chạy: engine, chain, listener, TLS handshake, store và log exporter, từ `Start` tới `Shutdown` |
| [internal/dmz/dmzproxy/engine.go](../../internal/dmz/dmzproxy/engine.go) | Constructor HTTP engine, `NewEngine` chọn theo `--engine`: `Quic` (mặc định, HTTP/3 + HTTP/1.1/2), `Hertz` hoặc `Standard` (`net/http`) |
| [internal/dmz/dmzproxy/handlers/](../../internal/dmz/dmzproxy/handlers/) | Các plugin của chain middleware |
| [internal/dmz/dmzproxy/transport_*.go](../../internal/dmz/dmzproxy/) | TLS handshake (`configForClient`), hook JA4 và OnConnect |
| [internal/dmz/dmzproxy/space/](../../internal/dmz/dmzproxy/space/) | Bộ nhớ runtime: mỗi namespace một `Space`, sở hữu route, proxy, rule, limiter và WAF của nó (3.7) |
| [pkg/cluster/](../../pkg/cluster/) | Olric embedded + `SyncMap[T]` (memory đồng bộ giữa các edge) |
| [pkg/cluster/leader/](../../pkg/cluster/leader/) | Bầu leader theo zone (session lock của Consul) |
| [contrib/httphz](../../staging/src/github.com/sentinez/contrib/httphz/) | Server Hertz + `szhttp.Context` + reverse proxy |
| [pkg/network/](../../pkg/network/) | Listener TCP (`StdListener`/`StdConn`, có ID) và QUIC (`QuicListener`), transport `net/http` |
| [pkg/network/httpx/](../../pkg/network/httpx/) | `Context` + `ReverseProxy` `net/http` dùng chung; server ở `std/` (`stdhttpx`) và `quic/` (`quichttpx`) |

## 3.1 Khởi động

```mermaid
flowchart LR
    run["main: run()<br/>runner.Run(ctx, apps...)"]
    run --> edgeApp["server.SentinezEdge"]
    run --> grpcApp["server.GRPC"]
    run --> pprof["server.Pprof<br/>SZ_PPROF_ADDRESS<br/>tắt khi không đặt"]
    edgeApp -- "Inject" --> create["leader.New<br/>edge.NewSentinezEdgeServer"]
    edgeApp -- "Serve" --> start["server.Start"]
    edgeApp -- "Serve" --> lead["server.Lead<br/>leader theo zone, xem 3.8"]
    grpcApp -- "Inject" --> svc["edge.NewSentinezEdgeService"]
    grpcApp -- "Serve" --> grpc["service.Start<br/>gRPC trên<br/>SZ_EDGE_GRPC_ADDRESS"]
```

```mermaid
flowchart TB
    create(["edge.NewSentinezEdgeServer(conf)"])
    create --> load["edgeyaml.LoadSetting<br/>setting thô của proxy.yaml"]
    load --> proxy["dmzproxy.NewProxy<br/>space.NewRegistry, singleton<br/>cluster, SyncMap setting<br/>sdklog.New, exporter của event"]
    proxy --> flows["newFlowTracker<br/>báo kết nối cho dataplane<br/>nil khi không có SZ_DATAPLANE_URI<br/>Proxy.OnConn: flows.follow"]
    proxy --> engine{{"NewEngine<br/>--engine"}}
    engine -- "hertz" --> hz["Hertz<br/>httphz.NewServer<br/>OnHertzConnect"]
    engine -- "quic" --> qc["Quic<br/>quichttpx.NewServer<br/>OnStandardConnect"]
    engine -- "std, khác" --> st["Standard<br/>stdhttpx.NewServer<br/>OnStandardConnect"]
```

```mermaid
flowchart TB
    start(["SentinezEdgeServer.Start()<br/>dmzproxy.Proxy.Start()"])
    start --> sync["Registry.Sync, tối đa 30 s<br/>đợi Olric<br/>nạp setting của cluster<br/>chia sẻ setting này"]
    sync -. "mỗi thay đổi" .-> rebuild["Dựng lại<br/>route, reverse proxy, CDN<br/>SecRule, limiter, WAF"]
    sync --> chain["dmzproxy.NewHandler<br/>chain middleware (3.4)<br/>Server.Handle"]
    chain --> proxies["trustedProxies<br/>SZ_TRUSTED_PROXIES"]
    proxies --> tls["newTLSConfig<br/>tối thiểu TLS 1.3, certificate<br/>configForClient<br/>onConn"]
    tls --> tcp["TCP: network.StdListen<br/>passthrough: xem 3.6"]
    tls --> udp["UDP: network.QuicListen<br/>cùng địa chỉ"]
    tcp --> serve["Server.ListenAndServe<br/>SZ_ADDRESS<br/>mặc định 0.0.0.0:443"]
    udp --> serve
```

Certificate được nạp vào `tls.Config` **trước** khi tạo listener: `QuicListen`
clone config (qua `http3.ConfigureTLSConfig`, hàm này cũng thêm ALPN `h3`),
nên certificate thêm vào sau sẽ không bao giờ được dùng. QUIC không có chế độ
plaintext, nên engine QUIC báo lỗi `quic: tls certificate required` khi không
cấu hình certificate.

`Proxy.Shutdown` dừng engine trong tối đa hai phần ba thời gian của nó, đóng
listener, ghi nốt các lần từ chối, đóng chain, flush exporter, rồi rời
cluster. Nó có thể chạy trước hoặc song song với `Start`: việc sync bị hủy và
`Start` trả `http.ErrServerClosed`, runner coi đó là dừng bình thường.

### Engine QUIC (mặc định)

[pkg/network/httpx/quic/server.go](../../pkg/network/httpx/quic/server.go)
(`quichttpx.Server`) phục vụ trên cùng một địa chỉ:

- **HTTP/3 qua UDP** bằng `quic-go/http3` (`ServeListener`, idle timeout
  120s).
- **HTTP/1.1 và HTTP/2 qua TCP** bằng `net/http` (`ServeTLS`, idle 120s,
  read-header 10s). Mọi response TCP đều có header `Alt-Svc`
  (`http3.Server.SetQUICHeaders`) để client chuyển sang HTTP/3 ở request sau
  — client luôn vào TCP trước, nên bắt buộc phải phục vụ cả hai listener.

Khi một server lỗi thì server kia bị đóng. `Shutdown` tắt cả hai cùng lúc,
để các request đang chạy hoàn tất cho tới khi context hết hạn, rồi mới cắt
các request còn lại; `ListenAndServe` trả về sau đó. Request ở cả hai giao thức đi qua cùng `http.ServeMux`
và cùng chain middleware, dùng `httpx.Context` chung. `AcceptReverse` dùng
`network.NewAltSvcTransport(opts)`
([altsvc.go](../../pkg/network/altsvc.go)): upstream được gọi qua TCP
(HTTP/1.1 hoặc HTTP/2) cho tới khi nó quảng bá HTTP/3 bằng `Alt-Svc`, sau đó
qua HTTP/3. HTTP/3 lỗi thì upstream quay về TCP trong 5 phút, và request
được gửi lại qua TCP khi việc đó an toàn: header của nó chưa hề gửi đi hoặc
upstream từ chối mà chưa xử lý, method là `GET`, `HEAD`, `OPTIONS` hoặc
`TRACE`, hoặc có `Idempotency-Key`; và body còn gửi lại được. Ngược lại
client nhận lỗi. Request bị client huỷ thì không gây ra cả hai điều trên.

### Engine Hertz

Server Hertz ([httphz/server.go](../../staging/src/github.com/sentinez/contrib/httphz/server.go))
bật ALPN, H2C, HTTP/2 (`AddProtocol("h2", ...)`), stream body, dùng transport
`net/std` fork từ Hertz. Mọi route đều đi vào `NoRoute(handler)` — tức một
handler duy nhất cho mọi path. Chỉ dùng listener TCP (`opt.StdListener`).

## 3.2 Fingerprint & context kết nối

Mỗi kết nối TLS được cấp một `szcontext.Hello` rỗng trước khi handshake.
`dmzproxy.RememberHello` (callback `GetConfigForClient` gọi) điền vào đó JA4
fingerprint và namespace của server name: nó nằm trên chính kết nối, nên không
có cache toàn cục, lock hay TTL, và mất theo kết nối. Nó đi vào context của
request (`szcontext.WithHello`), và `httpx.NewContext` / `httphz.NewContext`
lấy JA4 và `X().Namespace` từ `szcontext.GetHello`. TCP và QUIC chỉ khác nhau
ở chỗ giữ `Hello`:

| | TCP (HTTP/1.1, HTTP/2) | QUIC (HTTP/3) |
|---|---|---|
| Giữ `Hello` ở | một field của `*network.StdConn` do `network.StdListener.Accept` tạo (`StdConn.Hello()`) | một value của context kết nối, do `quic.Transport.ConnContext` trong `network.QuicListen` đặt |
| `RememberHello` tìm nó bằng `network.ConnHello(chi)`, từ | `chi.Conn.(*network.StdConn)` | `szcontext.GetHello(chi.Context())` |
| Vào context của request | `OnStandardConnect` / `OnHertzConnect` (`WithOnStdConnect`) bóc lớp `TLSConn → tls.Conn → network.StdConn` | không cần hook: http3 tạo context của request từ `conn.Context()` |
| Ký tự đầu JA4 | `t` | `q` |

**Chi tiết QUIC**

- `QuicListen` tự tạo `quic.Transport` trên một UDP socket (thay cho
  `quic.ListenAddr`) để đặt được `ConnContext`. quic-go dẫn xuất context
  truyền cho `crypto/tls` (`tls.ClientHelloInfo.Context`) và context trả về
  từ `quic.Conn.Context` từ context mà `ConnContext` trả về, nên handshake và
  các request thấy cùng một `Hello`. `QuicListener.Close` đóng transport (kéo theo
  listener) và UDP socket, vì quic-go không đóng socket mà nó không tự tạo.
- `Hello` không gắn theo QUIC Connection ID: client tự chọn ID này, và có thể
  dùng lại để chạm tới `Hello` của kết nối khác. Là một value của context kết
  nối, nó không phụ thuộc địa chỉ client, nên vẫn giữ nguyên khi kết nối
  migrate.
- `ja4plus` (v0.0.3) chọn ký tự giao thức theo `LocalAddr().Network()`; với
  QUIC giá trị này là `"udp"` nên nó ghi `d` (DTLS). Với handshake `"udp"`,
  `RememberHello` đưa cho `ja4plus` một bản sao `ClientHelloInfo` có conn báo
  `"quic"`, nên nó ghi `q` như spec JA4 yêu cầu. Edge không phục vụ DTLS.
- Test: [transport_quic_test.go](../../internal/dmz/dmzproxy/transport_quic_test.go)
  chạy handshake QUIC thật và kiểm tra fingerprint `q13…` trên `Hello` của
  context kết nối.

**Nhóm trao đổi khoá**

`szhttp.Request.TLSGroup()` là nhóm trao đổi khoá (key exchange group) của kết
nối, 0 khi không có TLS. Nó không nằm trong `Hello` được: `GetConfigForClient`
chạy trước khi nhóm được chọn. Engine `std` và `quic` đọc nó từ
`tls.ConnectionState` của request; Hertz giữ nó trên `TLSConn` từ request đầu
tiên, vì đọc state phải lấy lock và sao chép cả struct. Session được resume có
nhóm của chính handshake đó.

[core/szhttp/tls_group.go](../../staging/src/github.com/sentinez/core/szhttp/tls_group.go)
cho tên IANA của nhóm (`TLSGroupName`) và cho biết nó có phải hậu lượng tử
không (`IsPostQuantum`). Go chọn `X25519MLKEM768` với mọi client đề nghị nó;
JA4 không cho biết client nào làm vậy, vì nó không hash các nhóm lẫn key share.
Stage `logging` ghi tên này vào `IngressEvent.tls_group`, còn rule so khớp được
cả hai (`TLS_GROUP`, `TLS_PQC`, xem [04-rule-engine.md](04-rule-engine.md)).
Sau một proxy terminate TLS, nhóm là của proxy, giống như JA4.

Khi một rule chặn chỉ là "không hậu lượng tử" và không gì khác
(`Space.Classical`), `configForClient` từ chối các client không hỗ trợ
nhóm hybrid nào của edge, kể cả proxy tin cậy. Nó trả cho chúng một config chỉ
có các nhóm hybrid: không có nhóm chung nên handshake lỗi `handshake_failure`,
còn trả về error thì thành `internal_error`. Các client khác giữ nguyên config.
Số lần từ chối được đếm trong log của edge (`refusals.go`). Xem
[04-rule-engine.md](04-rule-engine.md#rule-chặn-được-áp-dụng-ngay-ở-handshake)
về các rule liên quan và cách triển khai.

## 3.3 `szhttp.Context`

Interface trừu tượng hoá request/response
([core/szhttp/context.go](../../staging/src/github.com/sentinez/core/szhttp/context.go)),
gồm `RequestContext` (đọc/ghi header, query, path, body, IP, JA4, ...) +
`ResponseWriter` + `X()` trả về `edgepb.ContextExtra` (chứa `namespace`).
Phần còn lại của trạng thái request (status, JA4, thời điểm bắt đầu) là các
field thường của context; không có protobuf nào sao chép request.

`HasHeader(k)` / `HasQuery(k)` cho biết request có một header hay query param
mà không dựng `Headers()` / `Queries()` (context std tra header trong map và
tra key trong raw query). `HeaderValues(k)` / `QueryValues(k)` trả mọi giá trị,
`Header(k)` / `Query(k)` giá trị đầu tiên: rule đọc tất cả. Tên header không phân
biệt hoa thường. Các điều kiện tồn tại của rule và `ctx:has_header` /
`ctx:has_query` của Lua dùng chúng.

Có ba cài đặt:

| Cài đặt | File | Dùng khi |
|---|---|---|
| `httphz.Context` | `contrib/httphz/request_context.go` | Edge (Hertz) |
| `httpx.Context` | `pkg/network/httpx/context.go` | Edge chế độ `Quic` (HTTP/3 và TCP) và `Standard`, realtime |
| `httpreq.RequestContext` | `defense/internal/httpreq/context_value.go` | Đánh giá rule trên `httppb.Request` (hiện chỉ test dùng) |

Context được lấy từ `sync.Pool` và trả lại trong `Close()`, giữ lại map
`X.SetHeaders` (đã xoá rỗng) cho request kế tiếp.

`RequestIP()` (mọi engine) là peer của kết nối (`RemoteAddr`), trừ khi
peer đó là một proxy tin cậy trong `SZ_TRUSTED_PROXIES`
(`szhttp.TrustedProxies`, mặc định không có). Khi đó client là hop ngoài
cùng bên phải của `X-Forwarded-For` không phải proxy tin cậy, các hop bên
trái do client tự chọn; không có `X-Forwarded-For` thì lấy `X-Real-IP`.
Không dùng `ClientIP()` của Hertz, vốn tin header của mọi peer. IP được
tính một lần mỗi request. Engine CRS (`szruleset`) cũng lấy nó làm
`REMOTE_ADDR`, nên CRS, secrule và rate limit thấy cùng một client.

**Body của request.** `Body()` đọc body của request một lần mỗi request:
`BodyLimit()` byte đầu tiên, do stage `domain` đặt bằng `bodyLimitBytes` trong
setting WAF của namespace (0 = mặc định, `szcrs.DefaultBodyLimitBytes`,
12.5 MiB, cũng là `SecRequestBodyLimit` của setting không đặt giá trị). Các
byte đã đọc được trả lại trước phần còn lại của stream, nên upstream nhận
nguyên vẹn body. `ctx:body()`, nguồn `BODY` của rule và WAF đều đọc qua
`Body()`. Trên Hertz, request được trả lời khi `Body()` mới đọc một phần body
thì kết nối HTTP/1.1 của nó bị đóng, để phần còn lại không bị hiểu là request
kế tiếp.

<a id="canonical-path"></a>
**Path chuẩn.** Stage `domain` đặt path của request về dạng chuẩn
(`szhttp.CanonicalPath`): bỏ dot segment, `%2e` cũng là dấu chấm, và gộp các
`/` lặp. Các escape khác giữ nguyên, nên upstream vẫn nhận `%2F` trong tên
object. Path mà mỗi server hiểu một kiểu được trả `400`: escape sai, hoặc dot
segment nằm cạnh `/` được mã hoá (`/x/..%2Fadmin`), cạnh `\`
(`/x/..\admin`, IIS) hoặc trước `;` (`/x/..;/admin`, Tomcat), hai ký tự sau dù
có mã hoá hay không. Path parameter khác giữ nguyên (`/a;b=c`). `Path()`, thứ rule và
route so khớp, là path đó đã decode và gộp `/` lần nữa (`/%2Fadmin` khớp
`/admin`); `EscapedPath()` là path gửi lên upstream và nằm trong cache key.

**Response writer.** Mọi response, dù được proxy hay do edge tự ghi, đều đi
qua một writer của context (`httpx/response.go`), writer này ghi lại status
và:

- `CaptureResponse()` giữ body được ghi từ lúc đó cho `ResponseBody()`
  (CDN cache khi miss, WAF), tối đa 4 MiB; body lớn hơn được stream qua và
  `ResponseBody()` trả về `nil`. Không gọi thì body chỉ đi tới client.
- `HoldResponse(decide)` giữ response lại thay vì gửi, khi chưa có phần nào
  được gửi: khi status và header được ghi, `decide(status)` trả về `HoldBody`
  (giữ cả body; body vượt 4 MiB thì được gửi), `HoldRelease` (gửi và stream)
  hoặc `HoldDrop`. `ReleaseResponse()` gửi phần đang giữ, `DropResponse()`
  bỏ nó (trả false khi đã gửi một phần) để stage tự trả lời. `101` luôn được
  gửi, các `1xx` khác bị bỏ.

Trên Hertz các hàm này không làm gì: fasthttp giữ body của response và chỉ
gửi response khi handler đã trả về, nên response vốn đã được giữ; `decide`
không bao giờ được gọi, WAF kiểm tra response sau `next`, và `DropResponse`
reset nó.

Context trong pool bỏ buffer body lớn hơn 64 KiB. `SetPath` sao chép path vì caller
có thể truyền buffer lấy từ pool.

**Cấp phát trên đường đi của request.** Các getter `[]byte` của
`httpx.Context` (`Host`, `Path`, `Method`, `QueryStr`, `URI`, `RemoteAddr`,
header) là view không sao chép của các string mà `net/http` đang giữ
(`contrib/pkg/bytesconv`, `S2b`): chỉ được đọc, và `httpx.Context` cài marker
`szhttp.ImmutableRequest`. Những gì sống lâu hơn request (event log, được
exporter gửi bất đồng bộ) lấy string qua `szhttp.Keep(ctx, b)`: không sao
chép với context bất biến, `string(b)` với context dùng lại buffer (Hertz).
Tên và giá trị header response do edge tự đặt được intern
(`httpx/intern.go`), và log debug được chắn bằng `szlog.Enabled` để tham số
không bị box khi level tắt.

Benchmark của đường đi này (`make bench`, trung vị trong
[README](../../README.md#benchmarks)): request bị chặn ở một stage, CDN hit,
rate limiter và static asset tốn 0 tới 18 lần cấp phát.

## 3.4 Chain middleware

Dựng trong [internal/dmz/dmzproxy/handlers/handlers.go](../../internal/dmz/dmzproxy/handlers/handlers.go) bằng
`chains.Build(envhandlers.NewEnv(mem, opts...), wrap, plugins()...)`, với
`wrap` là `Stage` bọc quanh các hook Lua của stage (xem bên dưới). Mỗi
plugin cài `chains.Plugin` (`ID()`, `Handle(ctx, next)`) và, nếu cần
dependency, `Provision(*envhandlers.Env)`:
[Env](../../internal/dmz/dmzproxy/envhandlers/envhandlers.go) resolve option một lần và cấp
`Registry`, secret key và logger sự kiện (`Env.Logger(kind)`), nên plugin không nhận tham số constructor. Mỗi plugin được bọc bởi
`wrapStage` ([internal/dmz/dmzproxy/handlers/stage.go](../../internal/dmz/dmzproxy/handlers/stage.go)) để gắn `ID()` của plugin vào lỗi
(`sztracer.StageError{Stage, Elapsed, Err}`) và log một lần duy nhất ở stage
gây lỗi; tên stage là hằng exported (vd `secure.SecRuleId`). Panic của plugin cũng được stage của nó bắt: log một lần kèm stage và stack, rồi trả trang `500`, nên các plugin bên ngoài (vd `logging`) vẫn ghi lại request; `http.ErrAbortHandler`, khi reverse proxy huỷ response, được panic lại cho server. Edge đóng chain
(`Chain.Close`) khi shutdown.

| Thứ tự | Stage (plugin id) | Plugin | Hành vi |
|---|---|---|---|
| 0 | `tracing` | `tracing.Tracer` | Sinh request ID `sz:req:<xid>` nếu context chưa có |
| 1 | `logging` | `logging.Logging` | Gọi `next` trước, sau đó (kể cả khi client hoặc origin ngắt response giữa chừng) log `httppb.IngressEvent` (JSON, kind `LOG_TYPE_HTTP_INGRESS`, chiều ingress) và, nếu `router` đã proxy request, một `httppb.EgressEvent` cho chặng proxy → upstream origin (kind `LOG_TYPE_HTTP_EGRESS`: upstream, status của origin, content type/length, latency, cùng các header do edge thiết lập gửi tới upstream qua `econtext.SetUpstreamHeader`, được sắp xếp theo tên và lược bỏ header nhạy cảm). Một event giữ 8 KiB cho mỗi giá trị (path, query, user agent, một header), sau đó là `[truncated]`, và 32 KiB header, khi đó dòng cuối là `[truncated]: <n> bytes`; các event của rule cũng cắt như vậy |
| 2 | `domain` | `secure.DomainBased` | Domain và namespace của nó được kiểm tra ở TLS handshake (`configForClient` của `dmzproxy`, `Registry.Terminates`, xem 3.7): server name không ra namespace nào có setting đã nạp, không có SNI, hoặc namespace ở `TLS_MODE_PASSTHROUGH` thì handshake lỗi `unrecognized_name`, trước mọi request. Handshake giữ namespace trên connection (`szcontext.Hello`, cùng JA4), transport đặt nó vào `X().Namespace`. Stage: host (bỏ port, chữ thường) khác SNI → `421` (connection coalescing); không có TLS thì tự phân giải host (`Registry.Namespace`), không ra → `403`; không có setting (bị xoá sau handshake) → `403`; namespace chuyển sang `TLS_MODE_PASSTHROUGH` sau đó → `421` (xem 3.6). Gán tenant/resource id của setting và ghim `Space` của namespace vào request (`SetScope`); mọi stage sau đọc nó bằng `space.Of(ctx)`, nên reload giữa chừng không đổi thứ request đang chạy (3.7). Tenant đã có `SZ_TENANT_MAX_REQUESTS` request cùng lúc → `503` kèm `Retry-After: 1` ([Hạn mức của một tenant](#hạn-mức-của-một-tenant)) |
| 3 | `caching` | `contents.Caching` | Nếu có CDN rule active cho namespace và expression khớp: tra cache theo tenant, resource và namespace, rồi `method+scheme+host+path đã escape+query+Accept-Encoding`, cộng các header forwarded host và scheme và những gì traffic rule và script thay đổi ở request; hit → trả response với `X-Cache: HIT`; chỉ `GET`, không có body và không có header đổi method; miss → chạy tiếp và lưu response mà shared cache được giữ, theo thời gian fresh của nó, tối đa 1h (xem [04-rule-engine.md](04-rule-engine.md#44-cdn-rule)). Một `GET` khớp rule log một `deliveryrulepb.CDNRuleEvent` (`LOG_TYPE_CDNRULE`): rule khớp đầu tiên, status của response và cache status, `HIT`, `MISS` (đã lưu) hoặc `BYPASS` (không lưu được) |
| 4 | `secratelimit` | `secure.SecLimiter` | với mỗi limiter, theo priority như `secrule`: `ingress.expr` khớp thì đếm theo IP client, `ingress.script` (`key(ctx)`, chuyển thành expr lúc nạp) cũng vậy, xem [04-rule-engine.md](04-rule-engine.md#45-rate-limiter)); `limiter.Allow(key)` vượt → `429` |
| 5 | `waitingroom` | `delivery.WaitingRoom` | Nếu một phòng chờ active của namespace (`delivery.waitingRooms`, package `space/rooms`, hàng đợi `common/szruntime/queue`) khớp request, phòng đầu tiên theo priority giảm dần (phòng không có `expr` khớp mọi request): tối đa `maxConcurrent` khách active của phòng đó trên mỗi edge, mỗi khách giữ chỗ tới khi không gửi request nào trong `sessionDuration` (mặc định 5m). Những khách khác nhận một vé trong cookie `sz-room-<id phòng>` (HMAC với key ngẫu nhiên của mỗi room, nên restart hay edge khác sẽ bắt đầu lại) và trang chờ `503` kèm vị trí, `Retry-After` và một mini-game gopher chạy, script của trang poll lại trang bằng `HEAD` mỗi `refreshInterval` (mặc định 10s), đọc vị trí từ header `X-Queue-Position` và tải lại khi response không còn là trang chờ (không có JavaScript thì meta refresh); vé được nhận theo thứ tự, vé đã được nhận mà không quay lại trong 3 lần refresh sẽ mất chỗ. Client bỏ cookie sẽ lấy vé mới mỗi request: nên dùng kèm limiter. Cache hit (`caching`) chạy trước stage này. Console quản lý các phòng ở các trang Phân phối → Phòng chờ của domain, là các row của delivery service (`delivery.waitingroomrules`) mà central sink đặt thay cho các phòng của `proxy.yaml`. Khách được cho vào bằng vé mới (`ADMITTED`) và mỗi trang chờ đã trả (`QUEUED`, kèm vị trí) log một `deliveryrulepb.WaitingRoomEvent` (`LOG_TYPE_WAITINGROOM`); các request của một vé đã được vào không log |
| 6 | `staticassets` | `contents.StaticAssets` | Nếu path có đuôi tĩnh (`.css .js .png ...`), set `Cache-Control: public, max-age=3600, immutable` cho response 2xx mà origin không gửi `Cache-Control`, dùng `private` thay `public` khi request có `Cookie` hoặc `Authorization`, để `caching` không bao giờ lưu trang riêng của người dùng dưới path như vậy; set trước khi response được gửi (`OnResponseHeader`; trên Hertz thì sau phần còn lại của chain), nên client và `caching` thấy cùng một giá trị |
| 7 | `secrule` | `secure.SecRule` | Duyệt các SecRule active (`expr` + `action`, hoặc script `match(ctx)` được chuyển thành chúng lúc nạp) theo priority giảm dần và áp dụng các action khớp, xem [04-rule-engine.md](04-rule-engine.md#43-secrule) |
| 8 | `secruleset` | `secure.SecRuleset` | Coraza transaction: `ExecIngress` (phase 1–2 trên header và `Body()` của request, rồi giữ response) → chạy tiếp → `ExecEgress` (phase 3–4 trên response đang giữ). Interrupt ở bất kỳ phía nào được trả trang lỗi theo status của nó, client không bao giờ nhận response của upstream. Cuối cùng log `secpb.SecRulesetEvent` (`LOG_TYPE_SECRULESET`) nếu bị interrupt, xem [04-rule-engine.md](04-rule-engine.md#xử-lý-trong-request) |
| 9 | `trafficrule` | `delivery.TrafficRule` | Duyệt các traffic rule active của `delivery.trafficRules` (package `space/trafficrules`) theo priority giảm dần: `REDIRECT` khớp đầu tiên trả lời request, `MODIFY_HEADER` và `ROUTE_TO` của các rule khác được áp dụng, xem [04-rule-engine.md](04-rule-engine.md#traffic-rule). Console cấu hình chúng ở trang Delivery → Traffic rule của domain, là các row của delivery service (`delivery.trafficrules`) mà centraldata đặt vào `delivery.trafficRules`. Request khớp ít nhất một rule log một `deliveryrulepb.TrafficRuleEvent` (`LOG_TYPE_TRAFFICRULE`): các rule đã khớp, và action là redirect, nếu không thì action của rule khớp có priority cao nhất |
| 10 | `router` | `routing.StandardRouter` | Kết thúc chain: tìm route, rewrite path, set header, gọi `ReverseProxy.Serve` của proxy tới upstream thuộc namespace; không có → `502` |

Các stage sau `domain` còn chạy hook Lua của namespace: wrap của chain là
`wrapStage(id, hooks.wrap(id, h))`, với `hooks` thuộc
[internal/dmz/dmzproxy/handlers/hook.go](../../internal/dmz/dmzproxy/handlers/hook.go); cả hai wrap
đều private trong package `handlers`. Script của
setting (`scripting.scripts`, được compile vào
[internal/dmz/dmzproxy/space/scripts](../../internal/dmz/dmzproxy/space/scripts/)) gắn một hàm
global vào trước hoặc sau một stage bằng `---@stage http.request/<stage>` hoặc
`http.response/<stage>`, với các tên `caching`, `secratelimit`, `waitingroom`,
`staticassets`, `secrule`, `secruleset`, `trafficrule` và `router`. Hook `before` có thể trả
lời request, khi đó stage bị bỏ qua; hook `after` chạy khi stage và các
stage sau nó đã trả về. Script lỗi hoặc quá 50 ms, kể cả bên trong một Lua
pattern, được log rồi bỏ qua (thời gian chờ body mà client gửi chậm không
tính, engine giới hạn việc chờ đó); nếu có `---@on_error block` thì request nhận
`503` thay vì đi tiếp. Xem
[README của szscript](../../staging/src/github.com/sentinez/defense/szscript/README.md).

Response lỗi (`400/403/404/429/500`) được render bằng template `templ`
([core/internal/render](../../staging/src/github.com/sentinez/core/internal/render/))
kèm `X-Request-ID`; nếu render lỗi thì fallback text thuần.

### Waiting room

Stage `waitingroom` giới hạn số khách active của mỗi phòng chờ của một
namespace trên một edge và xếp hàng những khách còn lại; request vào phòng
đầu tiên theo priority mà expression của nó khớp. Mọi thứ nằm trong bộ nhớ của edge: không
Olric, không Consul, không goroutine.

```mermaid
sequenceDiagram
    participant B as Trình duyệt
    participant R as delivery.WaitingRoom
    participant M as space/rooms.Room
    participant Q as queue.Queue
    participant U as Upstream
    B->>R: GET / (cookie sz-room-<id>?)
    R->>R: Rooms.Match: phòng đầu tiên có expr khớp
    R->>M: Admit(req, now)
    M->>M: kiểm tra HMAC của vé
    alt vé hợp lệ
        M->>Q: Visit(ticket, now)
    else không có hoặc giả
        M->>Q: Enter(now)
    end
    alt được vào
        R->>U: next (phần còn lại của chain)
        U-->>B: response (+ Set-Cookie nếu vé mới)
    else phải chờ
        R-->>B: 503, Retry-After, X-Queue-Position, trang chờ
        loop mỗi refreshInterval
            B->>R: HEAD / (script của trang)
            R-->>B: 503 + X-Queue-Position (cập nhật vị trí tại chỗ)
        end
        B->>R: GET / (tải lại khi response không còn là 503)
    end
```

| Tầng | Ở đâu | Vai trò |
|---|---|---|
| Setting | `dmz.edge.v1.Delivery.waiting_rooms` | `types.delivery.v1.WaitingRoomRule`: `id`, `name`, `expr`, `status`, `priority`, `maxConcurrent`, `sessionDuration`, `refreshInterval`, `message`; từ `proxy.yaml` (`delivery.waitingRooms`) hoặc các row của delivery service (`delivery.waitingroomrules`, central sink đặt vào); `normalize.NormalizeEdgeSetting` điền 5m và 10s, và id mà phòng của `proxy.yaml` thiếu, suy ra từ tên của nó để reload vẫn giữ hàng đợi |
| Build | [space/rooms/build.go](../../internal/dmz/dmzproxy/space/rooms/build.go) | `rooms.Build`: các phòng `STATUS_ACTIVE` theo priority giảm dần (`rulechain.Build`), mỗi phòng có eval của `expr`, các duration đã parse, `Claim` = 3 × `refreshInterval`; room sai làm cả setting bị từ chối, như limiter sai |
| Phòng | [space/rooms](../../internal/dmz/dmzproxy/space/rooms/) | Các `Room` của một `Space` theo thứ tự; `Match` trả phòng đầu tiên có expr khớp request. Khi reload, phòng cùng id lấy lại hàng đợi và key HMAC từ `Space` trước, và `Apply` chỉ gọi `SetLimits` khi `Space` mới vào thay, nên hàng chờ còn nguyên khi setting đổi; phòng bị bỏ, không active, hoặc thuộc namespace bị gỡ hay chuyển sang tenant khác thì mất hàng đợi |
| Hàng đợi | [common/szruntime/queue](../../staging/src/github.com/sentinez/common/szruntime/queue/) | Hai bộ đếm `issued` và `admitted`, cùng `active` (vé đã vào → lúc mất chỗ). Vé đang chờ không tốn gì: bộ nhớ chỉ tăng theo số khách đã vào (tối đa `maxConcurrent`), và phòng không chiếm gì khi nạp. Chỗ hết hạn được dọn trên đường đi của request, tối đa mỗi giây một lần |
| Vé | cookie `sz-room-<id phòng>` | `<số>.<hex HMAC-SHA256>` với key ngẫu nhiên 32 byte mỗi room, nên restart hay edge khác không nhận; `HttpOnly`, `SameSite=Lax`, `Secure` khi có TLS. Chỉ đặt khi cấp vé mới, thêm sau các cookie của upstream (`chains.BeforeResponse`) |
| Stage | [handlers/delivery](../../internal/dmz/dmzproxy/handlers/delivery/room.go) | Không có phòng khớp: `next`, sau khi eval các phòng. Được vào: `next`. Phải chờ: `szhttp.WaitingRoom` |
| Trang | [core/internal/render](../../staging/src/github.com/sentinez/core/internal/render/) | `waitingroom.templ` compile một lần với marker (`pages.go`); mỗi request chỉ chép và điền request id, message, vị trí và refresh, không cấp phát. `503`, `Cache-Control: no-store`, `Retry-After`, `X-Queue-Position` |
| Client | script của trang | Poll `HEAD` mỗi `refreshInterval`: `503` có `X-Queue-Position` thì cập nhật vị trí, còn lại thì tải lại trang. Không có JavaScript thì meta refresh trong `<noscript>` tải lại. Một mini-game canvas (sprite gopher CC0 của egonelbre/gophers) giúp khách đỡ chán, điểm cao nhất lưu trong `localStorage` |

Luật nhận vé, trong `queue`:

- Khách mới (`Enter`) chỉ được vào ngay khi không ai đang chờ và còn chỗ;
  nếu không thì lấy vé kế tiếp, nên không ai chen hàng.
- Một lượt ghé (`Visit`) trước hết nhận các vé đang chờ theo thứ tự khi còn
  chỗ. Vé được nhận như vậy có `Claim` (3 lần refresh) để quay lại; khách
  đã vào và quay lại thì giữ chỗ thêm `sessionDuration` kể từ request cuối.
- Vé đã hết chỗ thì vào lại như khách mới, ở cuối hàng.
- `SetLimits` áp dụng `maxConcurrent` mới ngay: giảm xuống thì không ai
  được nhận cho tới khi đủ chỗ hết hạn.

Giới hạn: hàng chờ theo từng edge và nằm trong bộ nhớ (restart hay edge khác
bắt đầu hàng mới); client bỏ cookie sẽ lấy vé mới mỗi request, nên dùng kèm
rate limiter; cache hit (`caching`) được trả trước room; lần poll `HEAD`
thấy khách đã được vào sẽ tới upstream một lần trước khi tải lại.

## 3.5 Cấu hình `proxy.yaml`

File YAML có khoá gốc `setting`, được chuyển sang JSON rồi
`protojson.Unmarshal` vào `edgepb.Setting`
([pkg/apps/edge/yaml/config.go](../../pkg/apps/edge/yaml/config.go)).
Vì vậy tên trường theo **camelCase JSON của proto** và enum viết dạng chuỗi.
Ví dụ đầy đủ: [cmd/szedge/v1/proxy.yaml](../../cmd/szedge/v1/proxy.yaml).

```yaml
setting:
  metadata:
    tenantId: tnt_acme           # id of this proxy.yaml (default tnt_default: local only, not synced)
  ingress:
    resource:
      name: badcheese              # tên hiển thị
      namespace: badcheese         # phục vụ tại badcheese.<SZ_EDGE_DOMAIN>
      domain: badcheese.is.s6z.io.vn # tên miền riêng (tùy chọn khi có namespace)
      id: rsrc_shop                # id của resource (mặc định suy ra từ namespace)
      locations:
        - location: /api           # prefix khớp
          proxyRewrite: /          # thay prefix trước khi forward (mặc định = location)
          proxyPass:
            - server: api.example.com
              protocol: PROXY_PROTOCOL_HTTPS   # hoặc PROXY_PROTOCOL_HTTP
              maxConns: 128                    # số kết nối tối đa (mặc định SZ_UPSTREAM_MAX_CONNS)
          balanceStrategy: BALANCE_STRATEGY_ROUND_ROBIN
          proxySetHeaders:
            X-Real-IP: $remote_addr
  security:
    ruleset:                # các ruleset của namespace
      status: STATUS_ACTIVE
      provider: PROVIDER_OWASP   # PROVIDER_OWASP (mặc định) | PROVIDER_MANAGED
      crs:                       # OWASP CRS, mỗi namespace một cấu hình
        mode: ENGINE_MODE_ON       # ENGINE_MODE_OFF | ENGINE_MODE_DETECTION_ONLY | ENGINE_MODE_ON
        version: CRS_VERSION_V4_17_0   # CRS_VERSION_V4_16_0 | CRS_VERSION_V4_17_0; không đặt = mới nhất
        paranoiaLevel: 1           # 1 (ít false positive nhất) .. 4 (chặt nhất)
        detectionParanoiaLevel: 2  # log tới mức này, chặn tới paranoiaLevel; 0 = bằng nhau
        threshold:                 # điểm anomaly để chặn, 0 = mặc định của CRS (5 / 4)
          inbound: 5
          outbound: 4
          earlyBlocking: true
        categories:                # nhóm rule được bật, rỗng = tất cả
          - CATEGORY_RCE           # 932
          - CATEGORY_XSS           # 941
          - CATEGORY_SQLI          # 942
        request:
          bodyAccess: true         # kiểm tra request body
          bodyLimitBytes: 13107200 # 12.5 MiB tính cả file, 0 = mặc định
          allowedMethods: [GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS]
          # allowedContentTypes: [application/json]   # rỗng = giá trị setup.conf
        exclusions:                # tinh chỉnh false positive
          - tags: [attack-sqli]    # bỏ rule SQLi dưới /api/search
            expr:                  # cùng cú pháp với secrules
              orCondition:
                - rules:
                    - condition:
                        source: FIELD_SOURCE_PATH
                        operator: OPERATOR_PREFIX
                        value: /api/search
          - targets:               # không có expr = cả namespace
              - ruleId: 942100
                variable: ARGS:password
        overrides:                 # trạng thái từng rule
          - id: 920420
            state: RULE_STATE_DISABLED        # chỉ gỡ dưới /webhook
            expr:
              orCondition:
                - rules:
                    - condition:
                        source: FIELD_SOURCE_PATH
                        operator: OPERATOR_PREFIX
                        value: /webhook
          - id: 942430
            state: RULE_STATE_DETECTION_ONLY  # chỉ log, không tính điểm
          - id: 942130
            state: RULE_STATE_ENABLED         # ép bật dù trên paranoiaLevel
      # managed:                 # dùng với provider: PROVIDER_MANAGED
      #   mode: ENGINE_MODE_DETECTION_ONLY
    secrules:                   # SecRule
      - name: "Block /block"
        status: STATUS_ACTIVE
        expr:
          orCondition:
            - rules:
                - condition:
                    source: FIELD_SOURCE_PATH
                    operator: OPERATOR_EQ
                    value: "/block"
        action:
          type: SECURITY_ACTION_TYPE_BLOCK
    limiters:
      - timeWindow: 5s
        maxRequests: 500
        timeout: 5s
  delivery:
    cdn:
      - rule:
          name: cache GET
          status: STATUS_ACTIVE
          expr: { orCondition: [ { rules: [ { condition: { source: FIELD_SOURCE_METHOD, operator: OPERATOR_EQ, value: GET } } ] } ] }
  personal: {}
```

Ghi chú:

- `security.ruleset` là một `types.security.v1.Setting`
  ([setting.proto](../../api/proto/sentinez/types/security/v1/ruleset_setting.proto)):
  `status`, `provider`, khối OWASP CRS `crs` (`Crs`) và ruleset
  `managed` (`Managed`). Edge chạy CRS khi `provider` là
  `PROVIDER_OWASP` hoặc không đặt; `PROVIDER_MANAGED` chưa được nạp. Trong
  `crs`, `version` chọn bộ rule nhúng trong binary (cả hai
  có đủ các nhóm, trừ `DATA_LEAKAGES_RUBY` không có trong v4.16.0). Không
  đặt version nghĩa là bản mới nhất. `threshold` bằng 0 hoặc không
  đặt là mặc định của CRS, 5 cho inbound và 4 cho outbound: một match
  critical là đủ để chặn request. `paranoiaLevel` và
  `detectionParanoiaLevel` giới hạn 0–4; rule ID trong `exclusions` và
  `overrides` phải nằm trong 900000–999999.
- Khi bật `request.bodyAccess`, body được đọc theo định dạng của
  `Content-Type` (form, multipart, JSON, XML); body WAF không parse được bị từ
  chối với `400`, cũng như form hoặc JSON có hơn 1000 tham số mà Coraza không
  kiểm tra hết (rule 200002, 200003 và 200005, chỉ ghi log khi
  `ENGINE_MODE_DETECTION_ONLY`).
- WAF kiểm tra tối đa 128 KiB body, bất kể `bodyLimitBytes`: các rule tốn
  khoảng 9 ms CPU cho mỗi KB khi bật mọi category. Body lớn hơn bị từ chối với
  `413` trước khi CRS đọc nó (rule 200022), cũng như JSON vượt 256 KiB sau khi
  mỗi giá trị được đặt tên bằng cả đường dẫn của nó (rule 200023). Nội dung
  file trong body multipart không tính, còn field và header của các phần thì
  có; file gửi thẳng làm body cũng bị tính. Khi `ENGINE_MODE_DETECTION_ONLY`,
  request vẫn đi qua, có ghi log, và body không được kiểm tra tiếp.
- Body multipart có hơn 1000 phần bị từ chối với `400` (rule 200024): Coraza
  ghi một file tạm cho mỗi phần có tên file. Khi `ENGINE_MODE_DETECTION_ONLY`,
  request vẫn đi qua, có ghi log, và body không được kiểm tra.
- Query có hơn 1000 tham số cũng bị từ chối với `400` (rule 200004), với mọi
  `categories` và dù có bật `request.bodyAccess` hay không.
- `exclusions[].expr` và `overrides[].expr` giới hạn mục đó trong các request
  khớp biểu thức; không có thì áp dụng cho cả namespace. Chúng được dịch sang
  SecLang nên không nhận nguồn `BODY`, `JA4`, `TLS`, `TLS_GROUP` và `TLS_PQC`.
- Giá trị `categories` ánh xạ 1:1 với file CRS: nhóm request
  `COMMON_EXCEPTIONS` (905), `METHOD_ENFORCEMENT` (911), `SCANNER_DETECTION`
  (913), `PROTOCOL_ENFORCEMENT` (920), `PROTOCOL_ATTACK` (921),
  `MULTIPART_ATTACK` (922), `LFI` (930), `RFI` (931), `RCE` (932), `PHP`
  (933), `GENERIC` (934), `XSS` (941), `SQLI` (942), `SESSION_FIXATION`
  (943), `JAVA` (944); nhóm response `DATA_LEAKAGES` (950),
  `DATA_LEAKAGES_SQL` (951), `DATA_LEAKAGES_JAVA` (952), `DATA_LEAKAGES_PHP`
  (953), `DATA_LEAKAGES_IIS` (954), `WEB_SHELLS` (955), `DATA_LEAKAGES_RUBY`
  (956). Tất cả đều có tiền tố `CATEGORY_`. Nhóm response chỉ thấy
  body khi `categories` ghi tên ít nhất một nhóm; danh sách rỗng thì chúng chỉ
  chạy trên status và header. Khi đó edge giữ mọi response `text/plain`,
  `text/html` và `text/xml` tới khi hết, tối đa 4 MiB (dài hơn thì được stream
  mà không kiểm tra), và kiểm tra 512 KiB đầu: byte đầu tiên tới muộn hơn, trang
  mà upstream stream sẽ tới cùng một lúc. Các loại khác, kể cả
  `text/event-stream`, và body nén không được kiểm tra.
- `overrides[].state`: `RULE_STATE_DISABLED` có thể giới hạn theo `location`;
  `RULE_STATE_DETECTION_ONLY` và `RULE_STATE_ENABLED` luôn áp dụng cho cả
  namespace.
- Rule được viết thẳng bằng type runtime (`SecRule`, `cdn.Rule`,
  `Expression`): `source/operator/status` nhận tên enum, tên lạ làm parse
  lỗi. `NormalizeEdgeSetting` đổi `value` dạng số và bool thành chuỗi, và
  sinh ID còn thiếu `srule_<uuid>` / `cond_<nanoid>`.
- Biến hỗ trợ trong `proxySetHeaders`
  ([core/szhttp/variable](../../staging/src/github.com/sentinez/core/szhttp/variable/variable.go)):
  `$host`, `$remote_addr`, `$scheme`, `$request_uri`,
  `$proxy_add_x_forwarded_for`. Chỉ hỗ trợ khi **toàn bộ giá trị** là một biến;
  chuỗi khác chứa `$` gây lỗi khi route. Header key không hợp lệ (RFC 7230) bị
  bỏ qua với cảnh báo. `$remote_addr` là `RequestIP()`.
  `$proxy_add_x_forwarded_for` chỉ là peer của kết nối, trừ khi peer là
  proxy tin cậy (`SZ_TRUSTED_PROXIES`): khi đó là `X-Forwarded-For` đến
  (hoặc client của `X-Real-IP`) rồi tới peer. Chuỗi do client tự gửi không
  bao giờ tới upstream.
- Edge luôn set thêm `X-Forwarded-Prefix: <location>`.

## 3.6 Routing

[internal/dmz/dmzproxy/space/routes/routes.go](../../internal/dmz/dmzproxy/space/routes/routes.go):

- `Build(server)`: `Table` của một namespace. Nó sao chép location, bỏ qua
  (kèm cảnh báo) location không có `proxyPass`, lọc header hợp lệ, đặt
  `proxyRewrite` mặc định, **sắp xếp giảm dần theo độ dài `location`** để
  khớp longest-prefix như nginx.
- `Table.Match(ctx)`: tìm location đầu tiên khớp path
  **theo ranh giới segment** (`/api` khớp `/api` và `/api/x` nhưng không khớp
  `/apix`; location kết thúc bằng `/` khớp mọi path bên dưới), đặt path mới =
  `rewrite + (path − location)` mà không lặp `/` ở chỗ nối, set header, trả về
  upstream kế tiếp trong `proxyPass` theo **round robin** (mỗi location một
  bộ đếm atomic; là `balanceStrategy` duy nhất, dùng cả khi không khai báo).

Ví dụ:

| location | proxyRewrite | Request path | Path gửi đi |
|---|---|---|---|
| `/` | `/` | `/about` | `/about` |
| `/api` | `/v1` | `/api/users` | `/v1/users` |
| `/api` | `/` | `/api/users` | `/users` |
| `/api` | `/` | `/api` | `/` |
| `/api` | `/v1/` | `/api/users` | `/v1/users` |
| `/api` | — | `/apix` | không khớp `/api` |

Mỗi lần nạp dựng các proxy của một namespace
([internal/dmz/dmzproxy/space/upstream](../../internal/dmz/dmzproxy/space/upstream/upstream.go)), mỗi
`upstream.server` và giao thức một proxy (server nằm sau một location HTTP và
một location HTTPS được dial theo giao thức của từng location), qua `server.AcceptReverse(target, opts)`.
`opts.TLS` là upstream TLS của setting (bên dưới), nil nếu không có;
`opts.MaxConns` giới hạn số kết nối tới upstream, tính cả kết nối idle:
`max_conns` của upstream (upstream đầu tiên của server và giao thức đó), nếu
không thì `SZ_UPSTREAM_MAX_CONNS` (`256` khi không đặt).

Proxy thuộc riêng namespace của nó, không bao giờ dùng chung với namespace
khác: request của một namespace không chiếm kết nối mà namespace khác đang
chờ. Vì vậy các namespace cùng route tới một origin, mỗi cái mở tối đa theo
giới hạn của mình; hãy tính origin theo tổng, hoặc hạ giới hạn xuống.
`opts.Conns` giới hạn tổng số kết nối tới mọi upstream của một tenant
([Hạn mức của một tenant](#hạn-mức-của-một-tenant)). Reload
giữ proxy của các upstream không đổi (cùng server, giao thức và giới hạn,
setting không có upstream TLS) cùng kết nối của chúng; các proxy khác được
dựng lại, và kết nối idle của proxy mà một lần reload hoặc gỡ namespace bỏ đi
bị đóng (`ReverseProxy.CloseIdleConnections`), thay vì chờ idle timeout.

- Hertz (`proxyhz.ReverseProxy`): 2 client (TLS / plain), mỗi client giới
  hạn `MaxConns` kết nối (`WithMaxConns`): request chờ 5s một kết nối rảnh
  (`WithMaxConnWait`), rồi lỗi `502`; director viết lại
  URI bằng `JoinURLPath` và set `Host` = host upstream. Request có
  `Upgrade: websocket` chuyển sang `WSReverseProxy`, target
  (`upstream + URI`) được dựng riêng cho từng request. Nó kiểm tra handshake
  của client trước khi dial, gửi upstream các header của request (cả header
  edge đặt, địa chỉ peer nối vào `X-Forwarded-For`), và đóng kết nối upstream
  khi request kết thúc. Upstream không trả lời thì `502`.
- `net/http` (`httpx.ReverseProxy`, dùng cho engine `Quic` và `Standard`):
  `httputil.NewSingleHostReverseProxy` với `http.RoundTripper` truyền vào
  (`network.StandardTransporter(opts)`, dial timeout 30s, `MaxConnsPerHost`
  bằng giới hạn và giữ idle chừng ấy kết nối, nên đợt request sau dùng lại
  kết nối của đợt trước; vượt giới hạn, request chờ tới khi context của nó
  kết thúc. Engine `Quic` dùng `network.NewAltSvcTransport(opts)`: transport
  đó qua TCP, HTTP/3 với bản clone TLS 1.3 của `opts.TLS`, multiplex trên
  một kết nối). Nó ghi vào response writer của context (3.3), writer này ghi
  lại status, giữ lại hoặc giữ chờ body cho stage cần; `Unwrap` giữ `Flush`/`Hijack`
  cho streaming và upgrade.

Cả hai xoá header hop-by-hop và các header client nêu tên trong `Connection`,
nhưng không bao giờ xoá header mà edge đã đặt cho request (`X().SetHeaders`):
`szhttp.ConnectionWithout` bỏ tên đó khỏi `Connection` trước.

Upstream không bao giờ được dial tới địa chỉ mà không upstream nào có:
link-local (metadata service của cloud), unspecified, multicast
(`szhttp.UpstreamGuard`, là `Guard` của `szhttp.UpstreamDial`).
`SZ_UPSTREAM_DENY` thêm các CIDR, hoặc `private` cho loopback và mạng riêng,
nên đặt với edge dùng chung cho nhiều tenant. Địa chỉ được kiểm tra sau khi
phân giải, trên TCP, HTTP/3, websocket và passthrough, nên tên miền đổi địa chỉ
(DNS rebinding) cũng bị từ chối; request nhận `502`.

### TLS mode

`ingress.resource.tls_mode` (`edgepb.TlsMode`, cột `tls_mode` của tenant)
quy định cách edge mang TLS của một domain tới origin:

| Mode | Edge | Upstream |
|---|---|---|
| `UNSPECIFIED` (mặc định) | Terminate TLS, chạy chain | Theo `protocol` của từng upstream |
| `TERMINATE` | Terminate TLS, chạy chain | `http://` cho mọi upstream; không dựng upstream TLS |
| `REENCRYPT` | Terminate TLS, chạy chain | `https://` cho mọi upstream, với upstream TLS bên dưới |
| `PASSTHROUGH` | Chuyển nguyên luồng TCP, không xử lý HTTP | Các upstream server ở cổng `443` |

`targetOf` đổi mode (không có thì lấy protocol của upstream) thành protocol
rồi dựng URL target.

**Passthrough** được quyết định ở listener TCP, trước mọi handshake
([pkg/network/passthrough.go](../../pkg/network/passthrough.go)). Với
`WithPassthrough(fn)`, `StdListen` tự accept (`sniRouter`) và đọc client
hello của từng kết nối trong goroutine riêng (`peekServerName`: một
`tls.Server` trên bản tee của conn, dừng ở `GetConfigForClient` khi đã có
SNI; timeout 10s).

- `fn` (`Registry.Passthrough`) tra SNI ra các địa chỉ upstream của
  namespace (`Space.Passthrough`, mỗi server một lần, theo thứ tự
  location). Kết nối đó được dial lần lượt (cái đầu tiên trả lời, mỗi cái
  10s) rồi nối hai chiều, có half-close.
- Upstream dẫn ngược về edge (domain hay địa chỉ của chính nó, kể cả qua NAT
  hoặc load balancer) sẽ tạo vòng lặp: client hello quay lại với cùng
  random, nên một hello đang được chuyển tiếp sẽ bị đóng (có log) thay vì
  được dial lần nữa.
- Kết nối khác (tên được terminate, không SNI, không phải TLS) được trả cho
  `Accept`, các byte đã đọc được phát lại (`StdConn.pending`), nên server
  TLS, JA4 và conn id thấy nó như trước.
- `Close` của listener đóng các kết nối đang nối và đợi goroutine của router.

Giới hạn: domain passthrough không có SecRule, rate limit, CDN hay log
request; chỉ TCP (handshake QUIC thất bại, client quay về TCP); cổng 443 cố
định. Edge không terminate domain đó: handshake QUIC của nó lỗi
`unrecognized_name`, request dùng chung kết nối từ domain khác, hoặc trên kết
nối mở trước khi chuyển sang passthrough, nhận `421` từ `domain`.

### Băng thông của các kết nối

Khi có `SZ_DATAPLANE_URI`, edge báo cho dataplane resource của từng kết nối,
lúc handshake TLS (`configForClient`), khi handshake QUIC đã xong, hoặc khi chuyển
tiếp nguyên kết nối (passthrough), rồi báo khi nó đóng; dataplane là bên đếm byte
([5.1](05-dataplane-ebpf.md#51-băng-thông-của-một-resource)). Kết nối của
setting không có resource id thì không được báo.

Băng thông được tính theo **connection id**: 64 bit ngẫu nhiên do edge cấp khi
kết nối mở, cả TCP lẫn QUIC. Đây không phải Connection ID trong gói QUIC, và
client không bao giờ thấy nó. Kernel chỉ biết địa chỉ của gói tin nên đếm theo
`ip:port`; dataplane cộng các địa chỉ của cùng một id lại.

```mermaid
flowchart TB
    tcp["TCP :443<br/>network.StdListener"]
    udp["UDP :443<br/>network.QuicListener (quic-go)"]
    tcp --> sni{{"Domain ở chế độ PASSTHROUGH?<br/>(SNI)"}}
    sni -- "có" --> passed["passed<br/>SNI → namespace"]
    sni -- "không" --> hello
    udp --> hello["configForClient<br/>SNI → namespace"]
    hello -- "chấp nhận" --> term["flowTracker.follow"]
    hello -- "không biết hoặc bị chặn" --> refused["Từ chối handshake,<br/>không báo"]
    hello -- "chấp nhận" --> chain["Handshake TLS hoặc QUIC,<br/>chain middleware (3.4)"]
    passed --> origin["Origin của tenant"]
    passed --> tracker
    term --> tracker["flowTracker<br/>các kết nối đang mở, goroutine riêng"]
    tracker -- "TrackConnections:<br/>connection id, ip:port client,<br/>TCP hoặc QUIC, resource, tenant,<br/>id các kết nối đã đóng" --> dataplane["szdataplane"]
```

**QUIC trên UDP.** Với UDP, kernel không biết kết nối nào cả, còn QUIC mã hoá nội
dung nó chở. Mỗi bên chỉ cần phần mình đã có: kernel thấy địa chỉ và kích thước
của mọi datagram, edge thấy tên miền client yêu cầu. Hai bên gặp nhau ở địa
chỉ và cổng của client, và edge cho biết địa chỉ đó thuộc kết nối nào:

```mermaid
sequenceDiagram
    participant C as Client (HTTP/3)
    participant K as tcx, map
    participant Q as szedge (quic-go)
    participant D as szdataplane

    C->>K: UDP: Initial (ClientHello)
    K->>K: key = ip:port client, UDP
    K->>K: chưa có trong flows: cộng vào pending
    K->>Q: datagram
    Q->>Q: ConnContext: context sống cùng kết nối
    Q->>Q: configForClient: SNI → resource
    Q->>Q: handshake xong: địa chỉ không phải giả mạo
    Q-)D: TrackConnections: id, ip:port client, QUIC, resource, tenant
    D->>K: thêm key vào flows, lấy số pending đang giữ
    loop khi kết nối còn mở
        C->>K: datagram đã mã hoá
        K->>K: flows: cộng kích thước gói IP
        K->>Q: datagram
        Q->>K: các datagram, gộp bằng GSO
        K->>K: flows: cộng kích thước skb + header của từng datagram
        K->>C: các datagram
    end
    opt client đổi mạng
        C->>K: datagram từ ip:port mới
        K->>K: key mới, chưa có trong flows: cộng vào pending
        K->>Q: datagram
        Q->>Q: quic-go xác thực địa chỉ, RemoteAddr thay đổi
        Q-)D: TrackConnections: id cũ, ip:port mới
        D->>K: thêm key mới vào flows, lấy số pending đang giữ
    end
    Q->>Q: đóng: context kết thúc, edge quên kết nối
    Q-)D: TrackConnections: id đã đóng
    Note over D: quên key sau 5 s không có gói nào
```

- **Không giải mã gì.** Chương trình eBPF chỉ đọc header IP và UDP. Header QUIC,
  ACK, dữ liệu gửi lại và padding đều nằm trong datagram nên được tính cả.
- **Một kết nối, một resource.** Socket của client giữ nguyên cổng trong suốt kết
  nối, và request tới host khác nhận `421`, nên mọi stream của kết nối đều
  thuộc cùng một resource.
- **Datagram bị gộp.** quic-go giao cho kernel nhiều datagram một lúc (UDP GSO),
  và tcx thấy chúng là một `skb` chỉ có một header IP và một header UDP. Chương
  trình cộng thêm header của các datagram còn lại: `skb->len - 14 +
  (gso_segs - 1) × (header IP + UDP)`. GRO ở chiều vào cũng tính như vậy.
- **Một socket, nhiều kết nối.** Client có thể mở nhiều kết nối QUIC từ cùng một
  UDP socket. Chúng có chung một key, nên edge chỉ báo kết nối cũ nhất, rồi báo
  kết nối tiếp theo khi nó đóng (`flowTracker.peers`). Với hai kết nối TCP chung
  key thì kết nối mới nhất được báo: client đã bỏ kết nối kia.
- **Khi kết nối đóng.** UDP không có FIN. Edge dựa vào context của kết nối
  quic-go (`network.HelloConn`) và báo cho dataplane. Key không được báo gì thì
  được coi là đã đóng sau 3 phút không có gói nào.
- **Địa chỉ giả mạo.** Kết nối QUIC chỉ được báo khi đã được accept
  (`ClientConn.OnOpen`): riêng một ClientHello có thể đến từ địa chỉ giả mạo, và
  flood bằng chúng sẽ làm đầy dataplane. `pending` giữ phần đã chạy trước đó.
- **Đổi mạng (connection migration).** Client đổi mạng vẫn dùng tiếp kết nối cũ
  từ một địa chỉ khác. Cứ 5 giây, và khi kết nối đóng, edge so
  `quic.Conn.RemoteAddr` với địa chỉ đã báo (`flowTracker.followMoves`), rồi báo
  địa chỉ mới với cùng id. Phần đã đến từ địa chỉ mới trong lúc đó nằm trong
  `pending` nên vẫn được tính. quic-go chỉ đổi địa chỉ sau khi đã xác thực:
  địa chỉ giả mạo không được tính băng thông.
- **Giới hạn.** Địa chỉ mà client đã rời đi giữa hai lần so thì bị bỏ sót, và
  phần `pending` bỏ đi vì đầy cũng vậy. Connection ID trong gói tin không được
  dùng: gói gửi tới client mang ID do client chọn, thường để trống.

### Upstream TLS (CA riêng, mTLS)

`certificates.UpstreamTLS` ([internal/dmz/dmzproxy/space/certificates/upstream.go](../../internal/dmz/dmzproxy/space/certificates/upstream.go))
dựng `tls.Config` mà namespace dùng để gọi các upstream HTTPS, từ
`ingress.tls`:

- `upstream_cas` (CA certificate có usage `UPSTREAM`): làm `RootCAs`, thay cho
  CA của hệ thống.
- `upstream_certificates` (usage `UPSTREAM_CLIENT`, có khoá): chứng chỉ client
  (mTLS), chọn bằng `certs.PickClient` và gửi kèm chain các issuer của nó.

Cả hai được mở bằng `SZ_DATA_KEY`. Tối thiểu TLS 1.2. Không có cả hai thì
config là nil (CA hệ thống, không có chứng chỉ client). Lỗi thì đóng: thiếu
khoá hoặc một chứng chỉ không mở được thì setting bị từ chối (3.7): namespace
giữ setting đang chạy, hoặc không được phục vụ, nên upstream không bao giờ bị
gọi khi thiếu CA hay chứng chỉ client mà nó yêu cầu.

## 3.7 Space

[internal/dmz/dmzproxy/space](../../internal/dmz/dmzproxy/space/) giữ những gì
edge đang chạy, mỗi domain một package:

| Package | Nội dung |
|---|---|
| `space` | `Space`, những gì một namespace chạy, `Builder` dựng nó, và `Registry` nạp, thay, gỡ các space |
| `space/sources` | Setting theo nguồn: `proxy.yaml`, `szctl`, centraldata (3.8) |
| `space/central` | `Sink`, leader chạy: biến các bảng của centraldata thành setting |
| `space/directory` | Ai giữ mỗi namespace và tên miền riêng, và các setting đang chờ |
| `space/tenant` | Mức một tenant được dùng trên edge, và đang dùng |
| `space/certificates` | Các certificate đã mã hoá của một setting |
| còn lại | Mỗi phần của `Space` một package, liệt kê bên dưới |

`space.Registry` ánh xạ mỗi **namespace**
(`ingress.resource.namespace`, một DNS label; setting không có, lưu trước
khi có field này, thì theo `ingress.resource.domain`, chữ thường, bỏ dấu
chấm cuối) tới `Space` của nó, nơi sở hữu mọi thứ edge chạy cho namespace đó.

Host được phân giải ra namespace (`Registry.Namespace`, `space/directory/hosts.go`):

- `<namespace>.<SZ_EDGE_DOMAIN>` (một label trước domain của edge) →
  `<namespace>`, khi có resource giữ namespace đó;
- không thì tên miền riêng của một setting đã nạp
  (`ingress.resource.domain`) → namespace của nó. Mỗi domain thuộc một
  namespace: setting thứ hai nhận cùng domain không được nạp (có log);
  setting đổi domain thì nhả domain cũ.

  Các tên dưới `SZ_EDGE_DOMAIN` thuộc về namespace: tên miền riêng nằm dưới
  nó không được nạp, trừ của setting không có namespace, chỉ được phục vụ
  khi chưa resource nào giữ namespace mà nó nêu. Domain nội bộ được phục vụ
  bằng certificate
  của `--cert_file` (wildcard `*.<SZ_EDGE_DOMAIN>`); certificate của
  resource chỉ dùng cho tên miền riêng của nó (`Registry.GetCertificate`).

Một `Space` ([space.go](../../internal/dmz/dmzproxy/space/space.go))
được dựng từ một setting và không đổi sau đó: reload dựng một `Space` khác
rồi đặt vào chỗ nó, gỡ namespace thì xoá nó. Hai namespace không dùng chung
gì ngoài chính edge, nên nạp, gỡ hay làm đầy một namespace không đụng tới
namespace khác.

| Field của `Space` | Package | Nội dung |
|---|---|---|
| `Setting` | | Setting đã normalize, dựng lại từ setting được đồng bộ (3.8) |
| `Routes` | `routes` | Location đã sắp xếp |
| `Upstreams` | `upstream` | Các reverse proxy, theo upstream server và giao thức (3.6) |
| `Passthrough` | | Địa chỉ upstream ở mode passthrough, thay cho các proxy |
| `Cert` | | Certificate của tên miền riêng, được so với chính tên miền đó; không có ở mode passthrough |
| `Scripts` | `scripts` | Các chương trình Lua của hook |
| `SecRules` | `secrules` | `Entry{Eval, Rule}` đã compile, lọc active, sort theo priority |
| `Limiters` | `secratelimits` | Các limiter, kèm bộ đếm |
| `WAF` | `secrulesets` | Instance WAF |
| `CDNRules`, `TrafficRules` | `cdnrules`, `trafficrules` | CDN rule và traffic rule, sắp theo priority |
| `Rooms` | `rooms` | Các phòng chờ, kèm hàng đợi |
| `Clients`, `Ranges`, `Classical` | `blocklist` | Những gì handshake TLS từ chối: client bị limiter chặn, dải IP của các rule chặn theo IP, và có chặn client không có trao đổi khoá hậu lượng tử hay không |

- **Mỗi request một `Space`.** `domain` tra một lần rồi ghim vào request;
  request gặp reload giữa chừng vẫn kết thúc trên setting lúc bắt đầu.
  Handshake tra theo server name.
- **Reload giữ những gì đang chạy**: bộ đếm của limiter (cùng id rule, hạn
  mức và cửa sổ), các client bị chặn, hàng đợi và key của phòng chờ (cùng
  id), các Lua state đã ấm và kết nối tới upstream. Việc dựng không đổi gì ở
  `Space` đang chạy, nên setting lỗi, hoặc chỉ được kiểm tra
  (`Registry.Check`), không để lại dấu vết.
- **Tenant khác thì bắt đầu lại**: khi namespace chuyển sang tenant khác,
  không thứ gì của tenant trước được giữ lại.

CDN cache là kho duy nhất các namespace dùng chung: mỗi tenant có key riêng và
một phần của nó (xem [04-rule-engine.md](04-rule-engine.md#44-cdn-rule)).

### Hạn mức của một tenant

Các space của một tenant dùng chung một `Tenant`
([tenant.go](../../internal/dmz/dmzproxy/space/tenant/tenant.go)), nên các
domain được tính gộp: thêm domain không tăng phần tenant được dùng. Setting
không có `metadata.tenantId` riêng (không đặt, hoặc `tnt_default`) tính theo
namespace. Hạn mức giống nhau cho mọi tenant, đặt bằng env của edge, và mỗi
edge tự đếm.

| Env | Giới hạn cho mỗi tenant trên mỗi edge | Không đặt | Khi vượt |
|---|---|---|---|
| `SZ_CDN_CACHE_SHARE` | Phần trăm của `SZ_CDN_CACHE_SIZE`, với `memory://` | 25 | Tenant đẩy entry cũ nhất của chính nó |
| `SZ_TENANT_MAX_REQUESTS` | Số request phục vụ cùng lúc | không giới hạn | `503` kèm `Retry-After: 1`, và một dòng cảnh báo trong log, tối đa mỗi 10s một lần |
| `SZ_TENANT_MAX_UPSTREAM_CONNS` | Số kết nối tới các upstream của tenant, gồm cả kết nối idle, WebSocket và passthrough | không giới hạn | Đóng một kết nối idle để lấy chỗ; không còn kết nối idle thì `502`, và kết nối passthrough bị đóng. Một dòng cảnh báo trong log, tối đa mỗi 10s một lần |
| `SZ_TENANT_MAX_ROOM_PLACES` | Tổng `maxConcurrent` của các phòng chờ active | 1.000.000 | Setting không được nạp |
| `SZ_TENANT_MAX_LIMITERS` | Số rate limiter active | 500 | Setting không được nạp |

- **Request.** `domain` đếm một request từ lúc biết `Space` của nó tới khi
  chain trả về. Trên engine standard và QUIC, lúc đó response đã gửi xong, nên
  request dài (tải file, server-sent events, WebSocket) giữ chỗ tới khi kết
  thúc. Hertz gửi response sau khi chain trả về: nó không tính thời gian client
  chậm đọc response, cũng không tính WebSocket sau khi upgrade.
- **Kết nối.** Mỗi lần dial lấy một chỗ trước khi bắt đầu, và kết nối trả chỗ
  khi đóng (`szhttp.DialIn`, `Conns` của `szhttp.UpstreamDial`): TCP và HTTP/3
  trên mọi engine, WebSocket và passthrough. Tenant hết chỗ thì đóng các kết nối idle
  của mình, lần lượt từng upstream cho tới khi có chỗ (`Tenant.Acquire`), nên
  upstream dùng trước không chặn upstream dùng sau. Request không tìm được chỗ
  thì lỗi ngay, còn request vượt `SZ_UPSTREAM_MAX_CONNS` thì chờ: hãy đặt hạn
  mức cao hơn `SZ_TENANT_MAX_REQUESTS`, để riêng request không bao giờ chạm
  tới nó.
- **Setting.** Setting vượt mức bị từ chối trước khi dựng bất cứ phần nào
  ([tenants.go](../../internal/dmz/dmzproxy/space/tenant/tenants.go)): namespace giữ
  `Space` đang chạy, hoặc không được phục vụ nếu chưa có. Setting ở trạng thái
  `WAITING` kèm lý do (`szctl get settings`), và tự nạp khi tenant dùng ít đi.
  `szctl` không lưu setting như vậy (`RESOURCE_EXHAUSTED`).
- **Thứ tự.** Hạn mức thuộc về các setting nạp trước. Khi tổng các setting của
  một tenant vượt mức, hai edge có thể phục vụ những setting khác nhau.

## 3.8 Cluster (Olric)

[pkg/cluster](../../pkg/cluster/):

- `NewCluster` tạo Olric với config `local`. Nếu config là `Clustered()`
  (có cả `SZ_MEMBERSHIP_ADDRESS` và `SZ_DISCOVERY_ADDRESS`) thì đặt `Peers`
  và bind memberlist theo discovery address.
- Bản thân Olric bind `SZ_OLRIC_ADDRESS`, cổng centraldata publish tới,
  và đặt tên node theo IP đó. Không đặt thì edge chạy một mình bind
  `127.0.0.1:3320`, không ai ngoài máy tới được; edge chạy cụm bind một IP
  private của máy trên cổng 3320 ([bind.go](../../pkg/cluster/bind.go)).
  Host không cụ thể (`0.0.0.0`, `::`, rỗng), ở đây và ở
  `SZ_DISCOVERY_ADDRESS`, cũng lấy một IP private: nếu để Olric tự chọn,
  máy không có IP private sẽ bị bind vào IP public, nên edge không khởi
  động thay vì vậy. IP public đặt tường minh thì vẫn bind, kèm cảnh báo.
- Cổng này yêu cầu mật khẩu `SZ_OLRIC_PASSWORD`
  ([secure.go](../../pkg/cluster/secure.go)): không có mật khẩu thì client
  nào cũng đọc/ghi được DMap. Olric tự đưa mật khẩu cho client nội bộ, nên
  các node trong cụm và subscriber của mỗi edge cũng xác thực; centraldata
  publish bằng mật khẩu này. Gossip memberlist được mã hoá và xác thực
  bằng `SZ_GOSSIP_KEY` (AES-GCM): node không có khoá không join được. Biến
  nào không đặt đều có cảnh báo. Olric không phục vụ TLS và gửi mật khẩu
  dạng rõ: giữ cổng trong mạng riêng, hoặc đặt sau một TLS proxy để dùng
  `olrics://` (xem [2.3](02-getting-started.md#23-biến-môi-trường)).
- Olric không có compare-and-swap, nên không được giữ state do leader ghi;
  state đó nằm ở Consul, nơi việc ghi có fencing (xem bên dưới).
- `Cluster.Ready()` được đóng khi Olric nhận kết nối, dù chạy cluster hay
  không, và `Cluster.Node()` là tên của process (`<hostname>-<6 ký tự>`).
- `NewCluster(conf, lrus...)` giới hạn các DMap của `lrus` ở `MaxInuse`
  byte mỗi node, evict entry ít dùng gần đây nhất
  ([dmap.go](../../pkg/cluster/dmap.go)): DMap `sz.cdn` của CDN cache,
  `SZ_CDN_CACHE_SIZE` MiB mỗi node, dùng khi `SZ_CDN_CACHE_URI=olric://`
  (xem
  [4.4](04-rule-engine.md#44-cdn-rule)).

### Đồng bộ memory giữa các edge

`cluster.SyncMap[T]` ([syncmap.go](../../pkg/cluster/syncmap.go),
[syncmap_run.go](../../pkg/cluster/syncmap_run.go)) giữ một map giá trị proto
giống nhau trên mọi edge của cluster, mà không đưa Olric vào đường đi của
request. Đo trên một node, `Get` của Olric embedded mất ~500 ns so với ~20 ns
của `Load` trên `sync.Map` (~1,3 µs so với 2 ns khi đọc song song một key
nóng), và key do node khác giữ còn tốn thêm một round trip mạng.

| Thao tác | Việc nó làm |
|---|---|
| `Load`, `Range` | Chỉ đọc `szsync.Map` local: không lock, không bao giờ qua Olric |
| `Store(ctx, key, v)`, `Delete(ctx, key)` | Áp dụng local, `Put` record vào DMap `<name>`, rồi `Publish` nó lên kênh PubSub Olric `sentinez.sync.<name>` |
| `Start(ctx)` | Đợi `Cluster.Ready()`, subscribe, rồi nạp toàn bộ DMap (`Scan` + `Get`) |
| mỗi 30s | Đối soát: lấy các record trong DMap mới hơn bản local, ghi lại các bản local mà DMap thiếu, giữ bản cũ hơn hoặc thiếu phần |
| `Close()` | Dừng đồng bộ; giá trị local vẫn giữ |

- **Thứ tự.** Mỗi lần ghi là một record `{version, origin, deleted,
  payload}`. `version` lấy từ hybrid logical clock: nano giây theo đồng hồ
  thật, không bao giờ lùi và luôn vượt mọi version node đã áp dụng, nên lần
  ghi tiếp theo của một node luôn xếp sau những gì nó đã thấy dù đồng hồ
  lệch. Hoà thì so `origin` (tên node). Record chỉ được áp dụng nếu mới hơn:
  người ghi sau cùng thắng, và mọi node hội tụ về cùng một giá trị.
- **Mất message.** PubSub của Olric là at most once: node không đang
  subscribe (restart, mạng chia cắt) sẽ lỡ message. `Start` subscribe trước
  rồi mới nạp nên không mất lần ghi nào ở giữa, phần còn lại do đối soát
  định kỳ vá trong vòng 30s.
- **Ghi đồng thời.** Hai node cùng ghi một key có thể để lại record cũ hơn
  trong DMap (hai `Put` tranh nhau); lần đối soát của node giữ bản mới hơn sẽ
  ghi đè lại.
- **Xoá** là tombstone: giữ 24h trong DMap (`EX`) và ở local, để giá trị cũ
  không quay lại.
- **Ghi trước `Start`** chỉ ở local; lần nạp đầu tiên sẽ chia sẻ chúng.
- **Giá trị lớn** được lưu thành nhiều phần
  ([syncmap_parts.go](../../pkg/cluster/syncmap_parts.go)): một entry của
  Olric phải nằm gọn trong table 1 MiB. Các phần được ghi trước, dưới key kèm
  version của record; lần đối soát xoá phần của các giá trị đã bị thay. Không
  tăng cỡ table vì Olric dùng một cỡ cho mọi DMap, kể cả `sz.cdn`, và mỗi
  partition một table: khi một DMap có dữ liệu ở mọi partition, table 1 MiB
  tốn 262 MiB heap Go, table 4 MiB tốn 1045 MiB.

Không dùng cho: bộ đếm (hai lần tăng cùng lúc sẽ mất một: dùng `Incr` của
Olric), và state cần thứ tự chặt giữa các node (đồng hồ lệch quá giới hạn
của HLC có thể đảo thứ tự hai lần ghi đồng thời): state đó nằm ở Consul có
fencing.

`OnChange(fn(key, prev, next))` báo mỗi lần một key đổi giá trị trên node,
dù do ghi tại đó, nhận về hay đối soát; `prev`/`next` là `nil` khi key chưa
có hoặc không còn giá trị. Các lần gọi tuần tự theo đúng thứ tự áp dụng.
Bên trong `fn`, `Origin(key)` trả về node đã ghi thay đổi và đó có phải
chính node này không (log debug của map centraldata phân biệt "written here
as the leader" với "synced from the leader <node>").

### Setting giữa các edge

Một `Space` (route, reverse proxy, CDN rule, SecRule, limiter, WAF) giữ
giá trị đã compile, không gửi qua mạng được (`coraza.WAF`, proxy kèm
transport, limiter kèm bộ đếm). Vì vậy các edge đồng bộ **nguồn** là
`edgepb.Setting` thô, và mỗi node tự compile các space của mình từ đó
([internal/dmz/dmzproxy/space/sync.go](../../internal/dmz/dmzproxy/space/sync.go)):

- `Registry` giữ một `SyncMap` `sentinez.dmz.edge.settings` key theo
  `metadata.tenant_id`, id của `proxy.yaml`. Setting không có id chỉ được
  nạp trên edge của nó, kèm cảnh báo; setting dùng `tnt_default` mặc định
  cũng vậy: id này chỉ dành cho dùng cục bộ (edge dev, edge đơn lẻ), không
  dùng cho setting cần tới cluster. Resource không có `ingress.resource.id`
  được gán id suy ra từ namespace (`normalize.ResourceId`: `rsrc_` và 32
  chữ số hex của SHA-256), giống nhau trên mọi edge, nên event của hai
  resource như vậy không bị gộp chung. Context của request khởi tạo với
  `tnt_default` / `rsrc_default` (`szhttp.NewBaseContext`); `DomainBased`
  thay bằng id của setting, nên chỉ request bị chặn trước đó mới được log
  với id mặc định.
- `Registry.Sync(ctx, server, local...)` khởi động map (đợi Olric, nạp
  setting của cluster), rồi chia sẻ `local`. `SyncMap.Store` bỏ qua giá trị
  bằng giá trị đang giữ (cùng mã hoá tất định), nên restart không làm mọi
  edge dựng lại nó.
- Mỗi lần thay đổi (`OnChange`), node normalize một bản sao
  (`normalize.NormalizeEdgeSetting`) rồi dựng lại `Space` của namespace
  (`ingress.resource.namespace`, không có thì `domain`) mà request vẫn dùng để định tuyến. Namespace đổi tên hoặc
  resource bị xoá thì được gỡ trước.
- `Space` mới được dựng xong toàn bộ rồi mới thay `Space` trước, bằng một
  lần ghi atomic. Khi một phần lỗi (proxy, secrule, script, limiter, WAF,
  certificate; log đủ mọi lỗi), namespace giữ `Space` đang chạy, hoặc không
  được phục vụ (`403` ở `DomainBased`) nếu chưa có: namespace không bao giờ
  chạy thiếu phần bảo mật hay trộn hai phiên bản. Certificate server hiện
  không hợp lệ (hết hạn, hoặc của tên miền khác) là ngoại lệ: có log và phần
  còn lại vẫn được nạp, nên việc hết hạn không giữ lại thay đổi nào của
  resource, và tên miền riêng nhận certificate của `--cert_file`, nếu có.
- Một namespace thuộc về một resource: resource thứ hai nhận cùng namespace
  sẽ không được nạp (có log), và không gỡ được namespace đó. Setting bị từ
  chối vì namespace hoặc tên miền riêng đang có người giữ sẽ chờ
  (`space/directory/unserved.go`): nó được nạp ngay khi bên giữ nhả ra, nên
  thứ tự hai
  resource đổi domain cho nhau không ảnh hưởng. Setting vượt
  [hạn mức của tenant](#hạn-mức-của-một-tenant) cũng vậy.
- Request đọc map các space ở local một lần, tại `domain` (~20 ns); Olric
  không bao giờ nằm trên đường đi của request.

Bộ đếm rate limiter và JA4 fingerprint không được đồng bộ: mỗi edge giới
hạn phần traffic của nó, và một kết nối TLS chỉ đến một edge.

### Bầu leader theo zone

[pkg/cluster/leader](../../pkg/cluster/leader/) bầu ra một edge duy nhất làm
leader cho zone của nó (`SZ_ZONE`). Không dùng Olric cho việc này: chính
docs của Olric gọi lock của nó là "approximate" (lock nằm trên một partition
owner, mặc định không có replica, không có quorum và không có token tăng
dần), nên không đảm bảo được chỉ có một leader. Việc bầu chọn đi qua session
lock của Consul, được Consul ghi qua Raft log.

| Cấu hình | Hành vi |
|---|---|
| `conf.Clustered()` + `SZ_CONSUL_URI` + `SZ_ZONE` | Tranh lock trên key Consul `sentinez/dmz/edge/leader/<zone>`; zone được lowercase giống tiền tố id của `szrand`, nên `SGN` và `sgn` dùng chung một key |
| `conf.Clustered()` mà thiếu `SZ_CONSUL_URI` | Khởi động thất bại (`errNoConsul`): cluster không bao giờ chạy mà không có bầu chọn |
| `conf.Clustered()` mà thiếu `SZ_ZONE` | Khởi động thất bại (`errNoZone`) |
| Không cluster | Standalone, có Consul hay không: node làm leader ngay (term 1) và không bao giờ mất. Việc nó làm khi là leader (centraldata ghi vào Olric riêng của nó) không tới edge nào khác, nên nó không bao giờ giành lock zone của một cluster |

`conf.Clustered()` ([config.go](../../api/proto/sentinez/types/setting/v1/config.go))
trả về true khi có cả `SZ_MEMBERSHIP_ADDRESS` và `SZ_DISCOVERY_ADDRESS`;
`cluster.newConfig` dùng cùng điều kiện này để join peer.

Một term diễn ra như sau:

1. `consul.Client.Acquire` ([common/sznet/consul/lock.go](../../staging/src/github.com/sentinez/common/sznet/consul/lock.go))
   tạo một session (TTL 15s, do node giữ lock gia hạn) và chờ tới khi giữ
   được key. Mỗi lần chờ một lock đang bị giữ tối đa 2s, nên follower nhận
   ra shutdown sớm, trong giới hạn stop timeout 15s của runner.
2. Node thắng đọc `LockIndex` của key bằng consistent read: đó là
   `Term.Index`, tăng mỗi lần lock đổi chủ. Giá trị của lock là node id
   (`<hostname>-<6 ký tự ngẫu nhiên>`), được so sánh để chắc index thuộc về
   node này.
3. `Elector.Run(ctx, task)` công bố term (`Elector.Leader()` trả về nó) và
   chạy `task(ctx, term)`.
4. Term kết thúc khi mất lock (`Lost()` bị đóng, sau 3 lần monitor thử lại),
   khi task trả về lỗi, hoặc khi `ctx` kết thúc. Elector xoá `Leader()`
   **trước** khi cancel `ctx` của task, chờ task dừng, nhả lock rồi tranh
   lại (chờ 5s nếu term thất bại).

Task trả về `nil` thì vẫn giữ quyền leader cho tới khi mất lock;
`Run(ctx, nil)` chỉ giữ quyền leader.

Chuyển leader:

- Dừng bình thường: lock được nhả, node khác lên leader trong vài mili giây.
- Leader chết hoặc mất kết nối Consul: session hết hạn sau TTL, rồi tới
  lock-delay của Consul (15s), nên zone không có leader khoảng 30s.

**Fencing.** Leader cũ vẫn có thể hành động thêm một lúc (GC pause, mạng bị
chia cắt) trước khi thấy `Lost()`. Mọi lần leader ghi state dùng chung phải
gửi kèm `term.Index`, và nơi lưu trữ phải từ chối index nhỏ hơn index lớn
nhất đã thấy. Riêng elector không thể tự đảm bảo điều này;
`consul.Client.PutFenced` ([common/sznet/consul/fenced.go](../../staging/src/github.com/sentinez/common/sznet/consul/fenced.go))
đảm bảo việc đó trên Consul KV:

- Giá trị được lưu dạng JSON `{"token": <term.Index>, "value": ...}`
  (`consul.Fenced[T]`, đọc lại bằng `consul.GetFenced[T]`).
- Mỗi lần ghi đọc key (consistent read), trả `consul.ErrFenced` nếu token
  đang lưu lớn hơn token của người ghi (bằng nhau là cùng một leader), rồi
  ghi bằng CAS trên `ModifyIndex` vừa đọc, nên kiểm tra và ghi là nguyên tử.
  CAS thua một người ghi khác thì thử lại vài lần (`_casRetries`).
- Olric không có fencing: nó không có compare-and-swap (chỉ có `Put`
  `NX`/`XX`, `GetPut`, `Incr` và `Lock` gần đúng), nên kiểm tra token trên đó
  vẫn có thể bị race. State dùng chung do leader ghi nằm ở Consul.

**Bản ghi của zone.** Leader giữ zone của nó dưới
`sentinez/dmz/edge/zone/<zone>/` ([zone.go](../../pkg/cluster/leader/zone.go)),
mọi lần ghi đều qua `PutFenced` với `term.Index`:

- `Elector.PublishStatus()` ([status.go](../../pkg/cluster/leader/status.go))
  ghi `<zone>/status` ngay lập tức, rồi mỗi 10s. Đây là `Task` edge chạy.
- `Elector.Publish(name, value)` ghi `<zone>/<name>` mỗi term một lần, thử
  lại mỗi 10s tới khi ghi được, dành cho các bản ghi zone-wide sau này.
- `leader.All(tasks...)` ([task.go](../../pkg/cluster/leader/task.go)) chạy
  nhiều task trong một term; task đầu tiên lỗi sẽ huỷ các task còn lại và
  kết thúc term.

Bản ghi `status`:

| Trường | Giá trị |
|---|---|
| `zone` | `SZ_ZONE` viết thường |
| `node`, `term` | Leader và `term.Index` của nó |
| `updated_at` | Thời điểm ghi (UTC); bản ghi cũ hơn ~10s nghĩa là không có leader nào đang ghi |

Ghi bị fence (`ErrFenced`) thì kết thúc term: đã có leader mới hơn ghi bản
ghi, nên node nhả lock rồi tranh cử lại. Lỗi khác (không kết nối được
Consul) được log và thử lại ở tick sau. Edge standalone không ghi `status`
(`PublishStatus` trả `nil`): node chỉ giữ quyền leader.

**Wiring.** App `SentinezEdge` của [cmd/szedge/v1/server/server.go](../../cmd/szedge/v1/server/server.go)
inject `Elector` vào `edge.SentinezEdgeServer` (`Inject(edge.NewSentinezEdgeServer, leader.New)`) và
serve `SentinezEdgeServer.Lead` song song `SentinezEdgeServer.Start`: các task của leader cần store
của edge, thứ mà container fx của app khác không với tới. `Lead` chạy
`leader.All(e.PublishStatus(), followCentralData)`: chỉ leader theo
centraldata ([07-controlplane.md](07-controlplane.md)), và follower của nó
dừng khi hết term. `Shutdown` chờ `Lead` xong, rồi dừng theo
thứ tự: HTTP server (tối đa hai phần ba thời gian còn lại), chain, log
exporter, để event của các request cuối vẫn được export, và cluster.

**Deploy.** [deploy/docker/cluster/docker-compose.yaml](../../deploy/docker/cluster/docker-compose.yaml)
chạy ba edge trong zone `HAN` (cổng host 7444–7446) và hai server Consul
join vào `sentinez.consul` của compose chính: ba server, một quorum Raft,
mỗi edge hỏi một server riêng, cùng centraldata mà leader theo
(`sentinez.apps.centraldata` của compose chính,
`deploy/docker/centraldata.env`: nó đăng ký `sentinez.apps.centraldata:9003`
và publish tới Olric server của các edge).
`make sz.edge.image.build sz.centraldata.image.build`, rồi
`make compose.edge.up`. `make compose.edge.leader` in ra node đang giữ lock
và `status` của zone, `make compose.edge.consul` in các peer Raft; dừng edge
đang lead thì edge khác lên leader khi session hết hạn, kill một server
Consul thì lock vẫn giữ. Nếu Consul không đạt quorum thì không zone nào bầu
được leader. Các edge gossip trên `:7777` và join qua một seed
(`SZ_MEMBERSHIP_ADDRESS`); Olric server của chúng nghe trên
`sentinez.dmz.edge.0N:3320` (`SZ_OLRIC_ADDRESS`), cả hai đều bind vào IP
private của container. `SZ_OLRIC_PASSWORD` và `SZ_GOSSIP_KEY` lấy từ shared
env trên Consul (`make consul.env.put`). Edge đơn `sentinez.dmz.edge` của
compose chính không cluster nên không tranh cử, dù ở zone nào, và Olric
của nó bind `127.0.0.1` bên trong container. Hai server
Consul rời Raft khi bị dừng (`leave_on_terminate`), nên sau
`make compose.edge.down` thì `sentinez.consul` lại một mình làm leader; kill
cả hai thì nó mất quorum tới khi chúng chạy lại. Các edge chạy với
`LOG_LEVEL: debug` ([docker-entrypoint.sh](../../cmd/szedge/v1/docker-entrypoint.sh)
đọc biến này, mặc định `info`), để thấy quá trình sync:
`docker logs sentinez.dmz.edge.02 2>&1 | grep "edge: centraldata"`.

## 3.9 gRPC SentinezEdgeService

`edgepb.SentinezEdgeService` ([internal/dmz/dmzgrpc/api.go](../../internal/dmz/dmzgrpc/api.go),
package `dmzgrpc`) quản lý các setting edge phục vụ: `ListSettings`,
`GetSetting`, `PutSetting` và `DeleteSetting`, bên cạnh `Status`. Client của nó
là `szctl`; cách một setting được lưu, kiểm tra và đưa tới các edge nằm ở
[16-szctl.md](16-szctl.md). Nó được đóng gói trong `edge.SentinezEdgeService`
([pkg/apps/edge/sentinez_edge_service.go](../../pkg/apps/edge/sentinez_edge_service.go)),
và `main` khởi chạy nó qua app `server.GRPC` trên `SZ_EDGE_GRPC_ADDRESS`, mặc
định `127.0.0.1:8443`. Có `SZ_TLS_*` thì nó đòi mTLS nội bộ và chứng chỉ của
`szctl`, hoặc của `szshell` nhưng chỉ được đọc
([authorize.go](../../pkg/apps/edge/authorize.go)); không có thì nó chỉ nghe
trên loopback. `SZ_EDGE_ADVERTISE_ADDRESS` đăng ký service này vào Consul, nơi
`szshell` tìm các edge ([17](17-shell.md)).

## 3.10 Chọn engine

Engine được chọn lúc khởi động bằng flag `--engine` (mặc định `quic`);
`dmzproxy.NewEngine`, do `dmzproxy.NewProxy` gọi, switch theo `conf.Flag.Engine`:

| `--engine` | Constructor | Server | Giao thức |
|---|---|---|---|
| `quic` (mặc định) | `dmzproxy.Quic` | `quichttpx.Server` | HTTP/3 (UDP) + HTTP/1.1/2 (TCP), bắt buộc có certificate |
| `hertz` | `dmzproxy.Hertz` | `httphz.XServer` | HTTP/1.1/2 (chỉ TCP) |
| `std` | `dmzproxy.Standard` | `stdhttpx.Server` (`net/http`) | HTTP/1.1/2 (chỉ TCP) |

```sh
./cmd/szedge/v1/bin/main --engine=hertz ...
```

Giá trị ngoài `std|hertz|quic` bị protovalidate từ chối khi parse flag; giá
trị rỗng sẽ fallback về `Standard`. Log khởi động hiển thị engine đang dùng
(`https[quic] running on 0.0.0.0:7443`). Server std và quic dùng chung các
timeout của `pkg/network/httpx/timeouts.go`, cho cả HTTP lẫn HTTPS: 10s để
đọc header của request, idle 120s giữa các request keep-alive, và không có
timeout đọc hay ghi cho cả request, nên upload, download và SSE chạy bao lâu
cũng được. Thay vào đó body của request phải tiến triển: mỗi lần đọc chờ tối
đa 30s cho các byte tiếp theo (`httpx.BodyReadTimeout`, một read deadline
được dời lên sau mỗi lần đọc qua `http.ResponseController`).
`stdhttpx.Server` dùng `ConnContext` cho `OnStdConnect`. `Server.Start` của edge luôn mở cả listener TCP lẫn UDP, bất
kể dùng engine nào.
