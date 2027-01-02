# 9. Framework & thư viện dùng chung

## 9.1 `core/szrunner`

[core/szrunner](../../staging/src/github.com/sentinez/core/szrunner/) bọc
`uber/fx` để chuẩn hoá vòng đời service và chạy nhiều app trong cùng một
binary.

| API | Mô tả |
|---|---|
| `New(conf, scope)` | Tạo console logger cho gRPC, đặt log level theo `--log_level`, cài OTLP exporter; trả về `*Runner` và error |
| `Runner.Run(ctx, apps...)` | Khởi động các app theo thứ tự, chạy đến khi `ctx` kết thúc, nhận `SIGINT/SIGTERM` hoặc một `Serve` lỗi, rồi dừng chúng theo thứ tự ngược; trả về các lỗi đã gộp |
| `NewApp[T](setup...)` | Tạo `*App`; `T` được suy ra từ `setup func(*Context[T])` |
| `Context.Inject(fns...)` | `fx.Provide` |
| `Context.Invoke(fn)` | `fx.Invoke` |
| `Context.OnStart(func(ctx, *T) error)` | Hook khởi động; chạy đồng bộ theo thứ tự đăng ký và không được block |
| `Context.Serve(func(ctx, *T) error)` | Vòng lặp chính (block), chạy sau khi mọi app đã khởi động; `http.ErrServerClosed` được coi là thoát bình thường, lỗi khác dừng toàn bộ runner |
| `Context.OnStop(func(ctx, *T) error)` | Hook dừng; chạy theo thứ tự đăng ký ngược |

Mỗi app có fx container riêng, nên các app trong cùng process có thể cùng
provide một kiểu (ví dụ `config.Config`). Hook dừng của mọi app dùng chung
15 s: mỗi app được chia đều phần thời gian còn lại, nên một app bị treo vẫn
chừa thời gian cho app sau. Sau đó `Run` chờ các vòng `Serve` trả về tối đa 5 s. Ở mode
khác `dev`, log của fx bị tắt (`fx.NopLogger`).

OTLP: log hệ thống đẩy về `SZ_OTLP_INTERNAL_URI`, không đặt thì
không push; service name = `meta.service_key`. Exporter được shutdown sau khi
mọi app đã dừng. Log traffic của edge (node `logging` trong func chains) được
đẩy thẳng vào Kafka khi đặt `SZ_KAFKA_URI` (event proto thô, mỗi log
type một topic, xem `common/szmsg/platform/kafka`), nếu không thì qua provider OTLP riêng trên
`SZ_OTLP_EXTERNAL_URI`; exporter do edge server sở hữu và flush trong
`Shutdown`. Không đặt biến nào thì không push. URI OTLP có dạng
`http://host:port`, hoặc `https://` để dùng TLS (`szlog.OTLPConfigOf`);
giá trị khác thì service không khởi động.

## 9.2 `core/szhttp` và `core/szhttp/chains`

- `szhttp.Server`: `ListenAndServe`, `Shutdown`, `Use(middleware)`,
  `Handle(RequestHandler)`, `AcceptReverse(target, tlsConf)` (`tlsConf` để gọi target https, nil là mặc định). Server Hertz
  (`contrib/httphz`) bọc handler bằng middleware của `Use` một lần khi khởi
  động, nên gọi `Use` trước hay sau `Handle` đều được.
- `ServerOption`: `WithCertificate`, `WithTLSConfig`, `WithServerName`,
  `WithOnStdConnect`, `WithStdListener` (TCP), `WithOnQuicConnect`,
  `WithQuicListener` (`http3.QUICListener`).
- `DecoreServer(conf, s)`: decorator in banner (`brand.INFO`) trước
  khi listen.
- Helper trả lỗi: `Forbidden`, `BadRequest`, `NotFound`, `TooManyRequests`,
  `InternalServerError` (render templ).
- `chains.Plugin{ID, Handle(ctx, next)}`: plugin của chain (kiểu Caddy). Plugin
  là zero value, tự lấy dependency trong `Provision` (`Provisioner[E]`, chỉ
  cài khi cần) và nhận `next` ở mỗi lần gọi; `Cleaner.Cleanup` giải phóng tài
  nguyên. `chains.Build(env, wrap, plugins...)` provision các plugin bằng
  `env`, nối theo thứ tự (bọc bởi `wrap` nếu có) và trả `*Chain` (`Handle`,
  `Close` cleanup theo thứ tự ngược). API cũ `ChainNode`/`Node` không còn
  được dùng.
- `core/szhttp/variable`: biến kiểu nginx cho header proxy.
- `core/szhttp/httpconst`, `core/szbytestr`: hằng header/giá trị (dạng string
  và `[]byte`).

## 9.3 `core/szgrpc`

- `szgrpc.New(opts...)`: `WithXMeta`, `WithDiscorvery(bool)`,
  `WithGRPCServerOption(...)`. `Serve(conf, opts...)` listen TCP
  `SZ_ADDRESS` (`WithAddress(addr)` ghi đè), in banner, tuỳ chọn đăng ký
  địa chỉ listen với Consul. `Shutdown` để các lời gọi
  đang chạy hoàn tất cho tới khi context hết hạn, rồi cắt chúng và trả về lỗi.
- `core/szgrpc/grpcgateway`: xem [06-gateway.md](06-gateway.md).

## 9.4 Các gói `core` khác

Các engine bảo mật và helper của edge nằm trong `defense`, một module
riêng (`github.com/sentinez/defense`) phụ thuộc vào `core`; bản thân
`core`, phần framework, không bao giờ import chúng.

| Gói | Nội dung |
|---|---|
| `core` | Hằng `Name` (`sentinez/1.0`, dùng làm header `Server`), `Code` (`SZ`), `Version`, prefix request ID, `EnvPattern` |
| `core/szcontext` | `WithHello` / `GetHello` cho `Hello` (JA4, namespace) mà TLS handshake giữ trên kết nối |
| `defense/szcrypto/certs` | `Parse` (chứng chỉ PEM đầu tiên), `Pick(host, pairs, pool)` / `PickClient(pairs, pool)` (cặp khoá còn hạn có ngày hết hạn xa nhất, cho host hoặc làm chứng chỉ client, kèm chain các issuer; `ErrNoValidCertificate`), `ChainOf`, `IsSelfSigned` |
| `defense/szcrypto/pow` | Thử thách proof-of-work |
| `core/szflag` | `Parse(meta, envFile, flags...)`: flag chung `--mode`, `--log_level`, `--env_file` và các `Flag` service thêm vào (`ProxyConfig`, `TLS`, `Engine`), validate bằng protovalidate; usage in banner |
| `core/szmcp` | Model Context Protocol trên `mark3labs/mcp-go`: một tool implement `Handler[In, Out]` (`Spec`: tên, tiêu đề, mô tả, gợi ý `Effect`; `Handle` trên struct tham số / kết quả có kiểu, tag `json` / `jsonschema` của chúng cho ra schema), `NewTool` chuyển đổi nó, `New(name, version, tools...)` phục vụ các tool, `Server.Handler()` qua streamable HTTP. Business logic không bao giờ import mcp-go; xem [15-mcp.md](15-mcp.md) |
| `common/szdef/normalize` | `NormalizeEdgeSetting` (giá trị mặc định của edge setting), `EdgeSetting`/`EdgeResource`/`TenantResource` (resource của tenant ↔ edge setting) |
| `core/internal/brand` | Logo `_logo/sz.png` bằng ký tự khối, bên cạnh là service, key và các dòng khởi động |
| `core/internal/render` | Template `templ` cho trang 400/403/404/429/500, trang challenge proof-of-work và trang chờ (vị trí, mini-game gopher chạy, script poll trang bằng `HEAD` và đọc `X-Queue-Position`); compile một lần với marker, `Append*` chỉ điền các chỗ trống |
| `common/szstorage/dbx` | Xem [07-controlplane.md](07-controlplane.md#71-lớp-lưu-trữ-commonszstoragedbx) |
| `common/szstorage/dbx/platform/timescale` | Hypertable và continuous aggregate, xem [07-controlplane.md](07-controlplane.md#timescaledb-hypertable-và-continuous-aggregate) |
| `common/szstorage/dbx/platform/clickhouse` | Package rỗng (dự kiến) |
| `defense/szlimiter`, `defense/szrule`, `defense/szcrs`, `defense/szruleset`, `defense/szmodsec` | Xem [04-rule-engine.md](04-rule-engine.md) |
| `common/sztracer` | `StageError{Stage, Elapsed, Err}`, `Origin(err)` |
| `common/szruntime/queue` | `Queue`: hàng đợi FIFO của một waiting room (`Limits{Max, Idle, Claim}`, `Enter` cho khách mới, `Visit` cho khách có vé, `SetLimits` khi reload); chỉ các session đã được nhận chiếm bộ nhớ, dọn dần trên đường đi của request |
| `common/szlog/sdklog` | `New(conf, opts...)`: `Exporter` cho log traffic của edge: Kafka trên `SZ_KAFKA_URI`, không thì OTLP trên `SZ_OTLP_EXTERNAL_URI`, nil khi không đặt biến nào; `opts` (`kafka.ConfigOption`) cấu hình producer |
| `common/szmsg/platform/kafka` | Producer Kafka cho event của edge và consumer theo batch, xem [`kafka`](#kafka) |

## 9.5 `common`

| Gói | Nội dung |
|---|---|
| `szlog` | Logging (chi tiết dưới) |
| `szconfig` | `LoadEnv(file, keys...)` nạp `.env` bằng godotenv rồi chụp giá trị `SZ_*` vào map toàn cục; `GetEnv`/`SetEnv` có mutex |
| `szerror` | gRPC status chuẩn hoá — xem [07-controlplane.md](07-controlplane.md#77-mã-lỗi) |
| `szsecurity/perms` | `Allow(XMethod, internal)` |
| `szsync` | `Map[K,V]` (generic `sync.Map`), `Pool[T]` (`NewPool`, `NewPoolCtr`) |
| `szrand` | `RandomString` (crypto/rand), `NewUUID` (khoá bản ghi, không gắn zone), `NewNanoId`, `NewULID` (id request/event) — đều nhận `prefix.Prefix` và nối bằng `prefix.Separator` |
| `szcodec/json` | `Marshal`/`Unmarshal` bằng `bytedance/sonic` |
| `szcodec/protobuf` | Chuyển đổi Timestamp/Duration, `Compare` cho go-cmp, `Validate` |
| `szcodec/protobuf/protox` | `Marshal`/`Unmarshal` nhị phân, `Struct(any)` → `structpb.Struct` |
| `szruntime/cron` | `Start(ctx, interval, job)`: chạy job ngay rồi lặp theo ticker đến khi ctx huỷ. `StartSchedule(ctx, schedule, job)`: chỉ chạy vào các giờ của một `Schedule`, lấy từ biểu thức cron bằng `Parse(spec, loc)`. Bộ lập lịch của `pkg/apps/cron` ([7.6](07-controlplane.md#cron-job-định-kỳ)) |
| `szcolor` | Màu ANSI cho log console |
| `szmsg/topic` | Kiểu `Topic` và tên topic của event traffic edge (`EventHTTPIngress`, `EventHTTPEgress`, `EventHTTPSecRule`, ...) |
| `sznet/uri` | `Parse(s)` cho giá trị của các biến `SZ_*_URI`, `scheme://[user[:password]@]host[:port][,host[:port]...][/path][?query]`: `Scheme` viết thường, `User`, `Hosts`, `Path` đã unescape, `Query`. Thiếu scheme: `ErrNoScheme`. Trên `URI`: `Want(schemes...)` (scheme khác: `*SchemeError`), `Secure(plain, secure)` cho biết scheme có TLS không, `Host()` trả về host duy nhất, `Require()` báo lỗi khi không có host (`ErrNoHost`). `ParsePort(s)` kiểm tra cổng từ 1 tới 65535. Cần package này vì `net/url` chỉ nhận một host |
| `szsecurity/tls` | `Files{CAFile, CertFile, KeyFile}` của `SZ_TLS_*` (`FilesOf(conf)`): `Config()` là config TLS 1.3 của mTLS nội bộ (bắt buộc đủ ba file), `ClientConfig()` trả config đó khi có file nào được đặt, không thì TLS 1.2+ tin các root của hệ thống. `ParseURI(uri, plain, secure, files)` trả `Endpoint{Hosts, TLS}` của một URI mà scheme quyết định TLS (`kafka`/`kafkas`, `olric`/`olrics`). `core/szgrpc/client/connection` dựng credentials gRPC trên nó; `tlstest` cấp certificate cho test |
| `sznet/consul` | Consul client (KV, session lock, ghi có fencing, service registry); `New(uri)` nhận `http(s)://host:port` hoặc `unix:///path` (rỗng: `CONSUL_HTTP_ADDR`, không có thì `127.0.0.1:8500`) và từ chối `host:port` trần |
| `szsecurity/token` | Bearer token của control plane: JWT của user (HS256, `SZ_SECRET_KEY`) và service token của edge (`SZ_SERVICE_KEY`, ký bằng `tools/cmd/szservicetoken`), xem [07-controlplane.md](07-controlplane.md) |
| `szsecurity/seal` | Bộ mã hoá AES-256-GCM cho các bí mật lưu trong database (`SZ_DATA_KEY`), ví dụ CA certificate và key của chúng |

### `szlog`

Hai loại logger:

1. **Console (sugar)** — dùng qua hàm toàn cục `szlog.Info/Debugf/Errorf/
   Fatal...`. Encoder console có màu; level đặt bởi `SetScopeLogLevel`.
2. **Structured event** — `NewLog(name, kind, level)` / `NewLogCloser(...)`
   ghi JSON ra stdout với trường `kind` (`LogType`) và `event` (proto được
   marshal qua `protoreflect`). `LogCloser` gọi `Close()` trên object sau khi
   log (trả về pool).

Cả hai đều được tee sang bridge `otelzap`, nên khi `SetupOTLP` đã chạy, log
được xuất qua OTLP/gRPC (`NewOTLPProvider` + batch processor). Có thể gán
provider riêng cho một logger bằng `WithOTLPProvider(p)`.

Mức log: `debug=0, info=1, warn=2, error=3, fatal=4`; một bản ghi được ghi
khi `level >= verbosity`.

### `kafka`

[common/szmsg/platform/kafka](../../staging/src/github.com/sentinez/common/szmsg/platform/kafka/) làm việc với Kafka qua franz-go.

**Producer** (`NewProducer(Config)`):

- Là một `szlog.EventExporter`, đẩy mỗi event (bytes vtproto) vào topic
  theo `LogType` (`DefaultTopics()`), metadata ở các header
  `sz-kind`/`sz-level`/`sz-msg`/`sz-service`. Không bao giờ block: tối đa
  64 MiB event (hoặc 50.000) chờ Kafka, mỗi event 2 phút; event không vừa
  hoặc bị từ chối thì bị drop, được đếm (`Dropped`) và ghi log cảnh báo,
  tối đa mỗi phút một lần và khi `Shutdown`.
- Khi khởi tạo, nó tạo các topic còn thiếu mà nó ghi vào (qua kadm, timeout
  10 s), với `Partitions` partition (0 thì lấy `DefaultTopicPartitions` = 6,
  cũng là số replica collector tối đa chia nhau một topic) và
  `ReplicationFactor` bản sao (0 thì lấy mặc định của broker). Topic đã tồn
  tại được giữ nguyên. Tạo topic lỗi thì chỉ ghi cảnh báo: producer vẫn
  chạy và drop event cho tới khi topic tồn tại.
- Vì vậy `NewProducer` kết nối broker ngay: khi Kafka không với tới được,
  edge khởi động chậm tối đa 10 s.
- `ParseURI(uri, files)` trả `Endpoint{Brokers, TLS}` của `SZ_KAFKA_URI`:
  `kafka://host:port[,host:port...]` là plaintext, `kafkas://` dial bằng
  TLS (`kgo.DialTLSConfig`), là mTLS của `tls.Files` khi có file, không
  thì tin các root của hệ thống. `ConfigOf(endpoint, service, opts...)`
  dựng `Config`, với các option `WithTopics(map)` (map được chép),
  `WithTopicPartitions(n)`, `WithReplicationFactor(n)`. Consumer nhận cùng
  `Brokers` và `TLS` trong `ConsumerConfig`.

**Consumer** (`NewConsumer(ConsumerConfig)`, `Run(ctx, BatchHandler)`,
`Close()`):

- Tiêu thụ các `Topics` trong consumer group `Group`, đọc từ offset sớm
  nhất khi group chưa commit lần nào.
- Ghi ít nhất một lần: batch chỉ được commit sau khi handler trả nil
  (`AutoCommitMarks` + `MarkCommitRecords`; các đánh dấu được commit định
  kỳ, khi partition bị thu hồi và khi `Close`). Handler lỗi thì thử lại
  đúng batch đó, chờ tăng dần từ 0.5 s đến 30 s, cho tới khi `ctx` kết
  thúc; trong lúc đó không poll batch khác.
- `Close` commit các đánh dấu, rời group và đóng client; gọi nhiều lần vẫn
  an toàn.

Các giới hạn dưới đây chặn bộ nhớ của các record đã fetch mà chưa xử lý,
bất kể topic đang tồn bao nhiêu record; trường nào bằng 0 thì lấy mặc định:

| Trường `ConsumerConfig` | Mặc định | Mặc định của franz-go |
|---|---|---|
| `MaxPollRecords` | 1000 | không giới hạn |
| `FetchMaxBytes` | 16 MiB | 50 MiB |
| `FetchMaxPartitionBytes` | 1 MiB | 1 MiB |
| `MaxConcurrentFetches` | 3 | không giới hạn (mỗi broker một) |
| `FetchMaxWait` | 500 ms | 5 s |
| (giới hạn đọc từ broker) | 2 × `FetchMaxBytes` | 100 MiB |

Mức chặn vào khoảng `MaxConcurrentFetches × FetchMaxBytes` = 48 MiB dữ liệu
nén; sau khi giải nén (producer dùng zstd) sẽ lớn hơn.

## 9.6 `pkg/` (root module)

| Gói | Nội dung |
|---|---|
| `pkg/apps/**/config` | `Config()` singleton: parse flag + nạp env + gắn `XMeta`; `appconfig.Spec` khai báo flag của service và giá trị mặc định của `--env_file` |
| `pkg/apps/mcp` | `Server` của `szmcp`: MCP handler của `integration/mcp` tại `Path` (`/mcp`) trên `pkg/network/httpx/std`, xem [15-mcp.md](15-mcp.md) |
| `pkg/mmdb` | `New(fsys)`: vị trí client (quốc gia, thành phố, ASN) cho các log cần, từ các file MaxMind GeoLite2 `.mmdb` của `fsys` (bản enterprise biên dịch sẵn, `scale.GeoIP`); không có file thì tra cứu không làm gì |
| `pkg/network` | `StdListen` (TCP, `StdConn` có ID; `WithPassthrough` định tuyến TLS theo SNI, xem [03-edge.md](03-edge.md#tls-mode)), `QuicListen` (UDP, cần `WithTLSConfig`, thêm ALPN `h3`, tự tạo `quic.Transport` gắn `szcontext.Hello` của mỗi kết nối vào context của nó; `ConnHello(chi)` tìm `Hello` của một handshake), `StandardTransporter(opts)` (dial timeout 30s, `opts.TLS` cho https, tối đa `opts.MaxConns` kết nối, giữ idle chừng ấy), `NewAltSvcTransport(opts)` (TCP, rồi HTTP/3 khi upstream quảng bá), `GetInterface` |
| `pkg/network/httpx` | Cài đặt `szhttp.Context` và `ReverseProxy` bằng `net/http`, dùng chung cho hai server bên dưới |
| `pkg/network/httpx/std` | `szhttp.Server` trên `net/http` (TCP) |
| `pkg/network/httpx/quic` | `szhttp.Server` phục vụ HTTP/3 (UDP) và HTTP/1.1/2 (TCP) trên cùng địa chỉ, kèm `Alt-Svc` |
| `pkg/network/wsz` | WebSocket server + client manager |
| `pkg/pools/{ingress,egress,secrule,secruleset,trafficrule,matchedrule}` | Pool cho các event của edge (`httppb.IngressEvent`, `httppb.EgressEvent`, `secpb.SecRuleEvent`, `secpb.SecRulesetEvent`, `deliveryrulepb.TrafficRuleEvent`, `secpb.MatchedRules`), reset bằng `ResetVT` |
| `pkg/cluster` | Olric embedded; `SyncMap[T]` đồng bộ map local giữa các edge; địa chỉ bind của Olric và memberlist (`SZ_OLRIC_ADDRESS`, `SZ_DISCOVERY_ADDRESS`: loopback khi chạy một mình, IP private khi chạy cụm, không bao giờ để Olric tự chọn IP public), mật khẩu Olric và khoá gossip (`SZ_OLRIC_PASSWORD`, `SZ_GOSSIP_KEY`), và `Publisher` của centraldata (seed, chuyển sang seed kế tiếp khi lỗi); xem [03-edge.md](03-edge.md#38-cluster-olric) |
| `pkg/cluster/leader` | Bầu leader theo zone qua session lock của Consul; leader ghi zone status vào Consul KV có fencing (`common/sznet/consul` `PutFenced`), xem [03-edge.md](03-edge.md#bầu-leader-theo-zone) |

## 9.7 `contrib/httphz`

Adapter Hertz cho `szhttp`:

- `NewServer(conf)`: `XServer` cài `szhttp.Server` bằng Hertz (TLS, ALPN,
  H2C, HTTP/2, stream body, custom transport).
- `Context`: cài `szhttp.Context` trên `*app.RequestContext`.
- `proxy`: reverse proxy HTTP(S) và WebSocket dựa trên
  `hertz-contrib/reverseproxy`, với option kiểu functional (`WithTLS`,
  `WithTimeout`, `WithStreamResponseBody`, ...).
- `net/std`: transport/connection fork từ Hertz (license CloudWeGo) để lộ
  `TLSConn` cho việc lấy `network.StdConn` gốc.

## 9.8 `tools`

| Công cụ | Mô tả |
|---|---|
| `protoc-gen-go-sz` | Plugin protoc xử lý `x_meta`, `x_message`, `x_field`, `x_method` (hằng tên cột, row scanner, getter của method) |
| `szruleparser` | `-file <crs.conf> -out <dir>` → file Go chứa rule CRS mã hoá base64 |
| [tools.go](../../staging/src/github.com/sentinez/tools/tools.go) | Ghim phiên bản các công cụ: templ, buf, bpf2go, bombardier, protoc-go-inject-tag, grpc-gateway, openapiv2, vtproto, sqlc, mockery, protoc-gen-go(-grpc) |
