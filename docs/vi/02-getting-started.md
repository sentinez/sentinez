# 2. Bắt đầu phát triển

## 2.1 Yêu cầu

- Go 1.27+ (`go.mod` đặt `go 1.27.1`)
- Node 26 + pnpm (cho `ui/` và sinh TypeScript từ proto)
- `protoc` / `buf`, các plugin trong
  [tools/tools.go](../../staging/src/github.com/sentinez/tools/tools.go)
  (`protoc-gen-go`, `protoc-gen-go-grpc`, `protoc-gen-grpc-gateway`,
  `protoc-gen-openapiv2`, `protoc-gen-go-sz`, ...)
- `make`, Docker (PostgreSQL, Consul)
- Với dataplane: Linux có quyền root, clang/llvm để biên dịch eBPF
- Với edge chạy local: `mkcert` để tạo chứng chỉ

```sh
git clone https://github.com/sentinez/sentinez.git \
  $GOPATH/src/github.com/sentinez/sentinez
git submodule update --init --recursive
```

Script sinh code proto (`api/proto/**/generate.sh`) yêu cầu repo nằm dưới
`$GOPATH/src/github.com/sentinez/sentinez`.

## 2.2 Build & chạy

```sh
make                       # build tất cả: edge, dataplane, apiserver, realtime, greeter, centraldata
make sz.<svc>.build        # apiserver | realtime | edge | dataplane | greeter | centraldata
make sz.<svc>.run          # build + chạy với --env_file=cmd/<svc>/.env
make sz.<svc>.image.build  # docker image: apiserver | edge | greeter | centraldata
```

Binary được đặt ở `cmd/<svc>/bin/` (hoặc `cmd/<svc>/v1/bin/`). Đổi tên binary
bằng `SENTINEZ_OUT=...`, đổi tag image bằng `TAG=...`.

### Hạ tầng phụ trợ

```sh
make compose.up            # postgres:16 (5432), consul (8500), apiserver, edge
sudo tee -a /etc/hosts < deploy/hosts  # một lần: các domain mà config dùng
bash hack/timescale-up.sh  # chỉ bật sentinez.timescale (TimescaleDB) và sentinez.consul
```

### API server

```sh
cp cmd/szapiserver/.env.example cmd/szapiserver/.env   # chỉnh lại giá trị
make sz.apiserver.run
# REST:    http://sentinez.apps.apiserver:8080/...
# Swagger: http://sentinez.apps.apiserver:8080/swagger/
```

Khi khởi động, các repository tự tạo bảng (`CREATE TABLE IF NOT EXISTS` +
`ALTER TABLE ... ADD COLUMN IF NOT EXISTS`), không cần migration riêng.

### MCP server

```sh
cp cmd/szmcp/.env.example cmd/szmcp/.env
make sz.mcp.run
# MCP (streamable HTTP): http://127.0.0.1:9004/mcp
# Claude Code: claude mcp add --transport http sentinez http://127.0.0.1:9004/mcp
```

Chưa có xác thực: chỉ để trên loopback. Các client khác và các tool xem ở
[15-mcp.md](15-mcp.md).

### Edge proxy

```sh
./hack/mkcert-local.sh     # tạo cert *.sentinez.vn (xem lưu ý dưới)
# /etc/hosts: the names of deploy/hosts (sentinez.vn, example.sentinez.vn)
make sz.edge.run
```

`make sz.edge.run` truyền `--cert_file`, `--cert_key_file`,
`--proxy_config=./cmd/szedge/v1/proxy.yaml`, `--env_file`, `--engine=quic`.
Request được phục vụ
bằng cấu hình có `ingress.resource.domain` trùng host của nó (bỏ port): request
tới `badcheese.is.s6z.io.vn` dùng `domain: badcheese.is.s6z.io.vn`. pprof tắt trừ khi đặt `SZ_PPROF_ADDRESS` (ví dụ `127.0.0.1:6060`).
`SZEDGE_ENV` chọn file env khác (mặc định `cmd/szedge/v1/.env`).

`make sz.edge.standalone` là `sz.edge.run` với
`cmd/szedge/v1/.env.standalone`: một edge đơn lẻ phục vụ `proxy.yaml`, không
cần Consul, centraldata, Kafka hay OTLP, Olric nhúng ở `127.0.0.1:3320`.
`proxy.yaml` chỉ được đọc một lần lúc khởi động: sửa xong phải restart edge.

> `hack/mkcert-local.sh` đặt cert vào `cmd/szedge/v1/`; truyền chúng qua
> `--cert_file`/`--cert_key_file`.

### Dataplane (eBPF)

```sh
sudo make -f hack/net/dev/Makefile setup   # tạo netns client/gateway, veth, NAT
make sz.dataplane.run                      # sudo ip netns exec gateway ...
```

Xem [05-dataplane-ebpf.md](05-dataplane-ebpf.md).

### UI

```sh
cd ui && pnpm install && pnpm dev   # turbo dev cho console/web
```

Console gọi `/api`, server Next.js chuyển tiếp tới `API_BASE_PATH`
(chỉ có ở server, mặc định `http://sentinez.apps.apiserver:8080`).

## 2.3 Biến môi trường

Tên biến là các giá trị của enum `Sz` trong
[types/setting/v1/config.proto](../../api/proto/sentinez/types/setting/v1/config.proto).
Đọc qua `common/szconfig.LoadEnv` (dùng `godotenv`), truy cập bằng
`conf.Get(settingpb.Sz_...)` hoặc `config.GetEnv(...)`.

Có hai dạng, theo loại biến:

- **`SZ_*_URI`, nơi service kết nối tới:**
  `scheme://[user:password@]host:port[,host:port...][/path][?query]`,
  parse bằng `common/sznet/uri`. Scheme quyết định có TLS hay không: `https`,
  `kafkas`, `olrics`. Certificate client của mTLS lấy từ các file
  `SZ_TLS_*`. Giá trị không có scheme (chỉ `host:port`) bị từ chối lúc
  khởi động.
- **`SZ_*_ADDRESS`, nơi service listen:** `[host]:port`. Server bật TLS bằng
  các file `SZ_TLS_*`, không phải bằng địa chỉ.

| Dạng | Biến | TLS |
|---|---|---|
| URI | `SZ_POSTGRES_URI`, `SZ_TIMESCALE_URI` | `?sslmode=verify-full&sslrootcert=...&sslcert=...&sslkey=...` (pgx) |
| URI | `SZ_CONSUL_URI` | `https://`, kèm các env `CONSUL_CACERT`, `CONSUL_CLIENT_CERT`, `CONSUL_CLIENT_KEY` của Consul client |
| URI | `SZ_OTLP_INTERNAL_URI`, `SZ_OTLP_EXTERNAL_URI` | `https://` (chỉ TLS phía server) |
| URI | `SZ_KAFKA_URI` | `kafkas://`: mTLS với `SZ_TLS_*`, không có thì TLS tin các root của hệ thống |
| URI | `SZ_OLRIC_URI` | `olrics://`, tới một TLS proxy đặt trước mỗi node: Olric không tự phục vụ TLS |
| Address | `SZ_ADDRESS`, `SZ_DISCOVERY_ADDRESS`, `SZ_MEMBERSHIP_ADDRESS`, `SZ_OLRIC_ADDRESS` | `SZ_TLS_*` (centraldata); memberlist và Olric thì không có |

| Biến | Dùng ở | Ý nghĩa |
|---|---|---|
| `SZ_HOSTNAME` | IAM | RP ID cho WebAuthn (`sentinez.vn`) |
| `SZ_ADDRESS` | tất cả | Địa chỉ listen; nếu rỗng mỗi service dùng hằng trong [internal/defaults](../../internal/defaults/defaults.go): edge `0.0.0.0:443` (TCP và UDP/HTTP/3), apiserver `0.0.0.0:9000`, realtime `0.0.0.0:7778`, dataplane và greeter `0.0.0.0:9001` |
| `SZ_SECRET_KEY` | IAM | Khoá HMAC ký JWT, **phải là base64** |
| `SZ_DATA_KEY` | apiserver | Khoá AES-256 (32 byte ngẫu nhiên, **base64**, `openssl rand -base64 32`) dùng để mã hoá PEM và private key của CA certificate trong database. Bắt buộc: apiserver không khởi động nếu thiếu. Mất hoặc đổi khoá thì các certificate đã lưu không đọc lại được |
| `SZ_CLIENT_ORIGIN` | IAM, apiserver, realtime, shell | Origin của console: origin WebAuthn được phép và là origin duy nhất CORS và WebSocket của realtime, shell cho phép (không đặt: shell từ chối mọi trình duyệt). Nhiều giá trị: cách nhau bằng dấu phẩy |
| `SZ_POSTGRES_URI` | controlplane | URI PostgreSQL (pgxpool), `postgres://user:password@host:5432/db?sslmode=...`; với apiserver, thêm [`max_parallel_workers_per_gather=0`](07-controlplane.md) |
| `SZ_TIMESCALE_URI`, `SZ_CLICKHOUSE_URI` | — | Khai báo nhưng chưa dùng |
| `SZ_CONSUL_URI` | gateway, gRPC, edge | Consul agent, `http(s)://host:port` hoặc `unix:///path`, cho service discovery; ở edge dùng để bầu leader theo zone ([3.8](03-edge.md#bầu-leader-theo-zone)), bắt buộc khi edge chạy cụm |
| `SZ_MEMBERSHIP_ADDRESS` | edge | Peer memberlist `host:port` để join cluster; đi cùng `SZ_DISCOVERY_ADDRESS` thì edge được tính là chạy cụm |
| `SZ_DISCOVERY_ADDRESS` | edge | `host:port` bind memberlist; host không cụ thể (`0.0.0.0`, `::`, rỗng) thì lấy một IP private của máy, giống `SZ_OLRIC_ADDRESS`; sai định dạng thì dùng cổng `3322` |
| `SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL`, `SZ_ADMIN_PASSWORD` | IAM | Super admin đầu tiên: user được tạo từ chúng khi khởi động nếu `tnt_sentinez` chưa có super admin nào, sau đó không đọc nữa ([7.3](07-controlplane.md#super-admin-đầu-tiên)) |
| `SZ_OTLP_INTERNAL_URI` | tất cả | Collector OTLP/gRPC cho log hệ thống, `http://host:4317` (`https://` để có TLS); không đặt thì không push |
| `SZ_OTLP_EXTERNAL_URI` | edge, apiserver | Collector OTLP/gRPC cho log traffic của edge (node `logging` trong func chains) và audit log, `http(s)://host:4317`; không đặt thì không push |
| `SZ_KAFKA_URI` | edge, apiserver, dataplane, collector | Kafka mà edge đẩy thẳng event traffic tới (apiserver đẩy audit log), dạng proto thô (`common/szmsg/platform/kafka`), và collector đọc từ đó: `kafka://host:9092[,host:9092...]`, hoặc `kafkas://` để có TLS (mTLS với `SZ_TLS_*`, không có thì tin các root của hệ thống); được ưu tiên hơn `SZ_OTLP_EXTERNAL_URI` |
| `SZ_ZONE` | edge | Zone nơi node được deploy (vd `ap-southeast-1a`); làm tiền tố cho mọi id sinh từ `szrand` `NewULID`/`NewNanoId` (id request và event của handler chain: `<zone>-req_<ulid>`, `<zone>-srevt_<ulid>`, `<zone>-rsevt_<ulid>`; không đặt: `req_<ulid>`). Primary key (`NewUUID`) không bao giờ gắn zone. Cũng là zone mà edge tranh quyền leader; bắt buộc khi có `SZ_CONSUL_URI` |
| `SZ_SERVICE_KEY` | centraldata, dataplane, `szservicetoken` | Khoá HMAC (base64) ký và kiểm tra token service. Chỉ nơi kiểm tra và ký token giữ, edge không bao giờ giữ; đừng đặt vào shared env |
| `SZ_SERVICE_TOKEN` | edge | Token service edge trình cho centraldata và dataplane của nó (`szservicetoken -name <CN>`); có giá trị thì edge leader theo dõi centraldata |
| `SZ_TLS_CA`, `SZ_TLS_CERT`, `SZ_TLS_KEY` | centraldata, edge, dataplane, apiserver, collector | File PEM của CA nội bộ, certificate và key của service, cho mTLS edge → centraldata ([7.6](07-controlplane.md#thiết-lập-mtls-nội-bộ-edge--centraldata)), và là certificate client của `kafkas://` và `olrics://`. Đủ cả ba hoặc không có cái nào: để trống là plaintext (chỉ dùng khi phát triển) |
| `SZ_OLRIC_URI` | centraldata | Các node Olric của cluster edge mà centraldata publish thay đổi tới, `olric://host:3320[,host:3320...]`; `olrics://` đi qua TLS proxy đặt trước mỗi node (Olric không tự phục vụ TLS), kèm certificate `SZ_TLS_*` nếu có |
| `SZ_OLRIC_ADDRESS` | edge | `host:port` Olric bind, cổng centraldata publish tới. Olric đặt tên node theo IP của host, các node khác dial vào IP đó. Không đặt: `127.0.0.1:3320` với edge chạy một mình, `<IP private>:3320` với edge chạy cụm. Host không cụ thể (`0.0.0.0`, `::`, rỗng) cũng lấy một IP private (RFC 6890) của máy; máy không có IP private thì edge không khởi động, thay vì để Olric bind vào IP public. IP public được đặt tường minh thì vẫn bind, kèm cảnh báo |
| `SZ_OLRIC_PASSWORD` | edge, centraldata | Mật khẩu của cổng Olric trên edge: Olric từ chối kết nối không `AUTH` bằng mật khẩu này, và tự đưa nó cho client nội bộ, nên các node trong cụm và subscriber của mỗi edge cũng xác thực. Centraldata publish bằng mật khẩu này. Edge và centraldata phải cùng giá trị; mật khẩu gửi dạng rõ, nên cổng vẫn phải nằm trong mạng riêng. Không đặt: không có mật khẩu, kèm cảnh báo khi cổng không phải loopback |
| `SZ_GOSSIP_KEY` | edge | Khoá AES (base64 của 16, 24 hoặc 32 byte, `openssl rand -base64 32`) mã hoá và xác thực gossip memberlist của cụm edge: node không có khoá không join được. Các edge trong cụm phải cùng giá trị; không đặt: gossip dạng rõ, kèm cảnh báo |
| `SZ_TRUSTED_PROXIES` | edge | Các proxy đứng trước edge (load balancer, CDN) mà `X-Forwarded-For` / `X-Real-IP` của chúng chỉ ra client, CIDR hoặc IP cách nhau bởi dấu phẩy (`10.0.0.0/8,192.0.2.7`). Chỉ request đến từ một proxy này mới được đọc header, và client là hop ngoài cùng bên phải của `X-Forwarded-For` không phải proxy tin cậy. Không đặt: không proxy nào, IP client của rule IP, rate limit và event là peer của kết nối |
| `SZ_UPSTREAM_MAX_CONNS` | edge | Số kết nối tối đa edge mở tới một upstream, tính cả kết nối idle được giữ lại (1 đến 65535); một upstream ghi đè bằng `max_conns` của nó. Mỗi namespace có kết nối riêng, nên các namespace cùng route tới một upstream mỗi cái mở tối đa tới ngưỡng. Vượt ngưỡng, request chờ một kết nối rảnh: tới khi request kết thúc với engine `std` / `quic`, 5s rồi `502` với `hertz`. Không đặt: `256` |
| `SZ_UPSTREAM_DENY` | edge | Các địa chỉ edge từ chối dial tới upstream, kiểm tra sau khi tên của upstream được phân giải: CIDR, IP và `private` (loopback, RFC 1918, `100.64.0.0/10`, `fc00::/7`) cách nhau bởi dấu phẩy, ví dụ `private,198.51.100.0/24`. Đặt `private` với edge dùng chung cho nhiều tenant. Địa chỉ link-local (metadata service của cloud), unspecified và multicast luôn bị từ chối. Không đặt: chỉ những địa chỉ đó, nên origin của edge tự host có thể nằm trong mạng riêng |
| `SZ_CDN_CACHE_URI` | edge | Store của CDN cache: không đặt hoặc `memory://`, bộ nhớ của edge; `olric://`, cụm Olric của các edge (dùng chung, không mở kết nối client); `redis://host:port[,host:port]` hoặc `rediss://` (TLS, mTLS với `SZ_TLS_*`), các seed của một Redis Cluster, `user:password@` để xác thực, `?pool_size=N` kết nối mỗi node (mặc định 4). Xem [4.4](04-rule-engine.md#44-cdn-rule) |
| `SZ_CDN_CACHE_SIZE` | edge | Số MiB tối đa CDN cache giữ: cả cache với `memory://`, phần của mỗi node với `olric://` (1 đến 1048576). Không đặt: `256` |
| `SZ_CDN_CACHE_SHARE` | edge | Phần trăm tối đa của `SZ_CDN_CACHE_SIZE` mà một tenant giữ với `memory://` (1 đến 100): vượt mức thì tenant đẩy entry của chính nó. Đặt `100` cho edge chỉ có một tenant. Không đặt: `25` |
| `SZ_TENANT_MAX_REQUESTS` | edge | Số request tối đa của một tenant mà một edge phục vụ cùng lúc, tính gộp mọi domain: vượt mức thì request nhận `503` kèm `Retry-After`. Không đặt: không giới hạn |
| `SZ_TENANT_MAX_UPSTREAM_CONNS` | edge | Số kết nối tối đa của một edge tới các upstream của một tenant, tính gộp mọi domain, gồm cả kết nối idle, WebSocket và TLS passthrough. Vượt mức thì edge đóng các kết nối idle; không còn kết nối idle nào thì request nhận `502`, còn kết nối passthrough bị đóng. Hãy đặt cao hơn `SZ_TENANT_MAX_REQUESTS`: mỗi request dùng một kết nối. Không đặt: không giới hạn |
| `SZ_TENANT_MAX_ROOM_PLACES` | edge | Số khách tối đa mà các phòng chờ active của một tenant nhận cùng lúc, tức tổng `maxConcurrent`: setting vượt mức không được nạp (xem [03-edge.md](03-edge.md#hạn-mức-của-một-tenant)). Không đặt: `1000000`, khoảng 85 MB khi đầy |
| `SZ_TENANT_MAX_LIMITERS` | edge | Số rate limiter active tối đa của một tenant: setting vượt mức không được nạp. Không đặt: `500` |
| `SZ_DATAPLANE_URI` | edge | Dataplane đứng trước edge, `http://host:port` hoặc `https://` (mTLS với `SZ_TLS_*`): edge báo cho nó resource của các kết nối, kèm `SZ_SERVICE_TOKEN`. Không đặt: không đếm băng thông ([5.5](05-dataplane-ebpf.md#55-cấu-hình)) |
| `SZ_DATAPLANE_INTERFACE` | dataplane | Interface mạng để gắn chương trình eBPF. Không đặt: `veth0` |
| `SZ_DATAPLANE_EDGE_PORT` | dataplane | Cổng edge phía sau đang nghe, TCP và UDP. Không đặt: `443` |
| `SZ_DATAPLANE_BLOCKLIST`, `SZ_DATAPLANE_ALLOWLIST` | dataplane | Các mạng luôn bị chặn, và không bao giờ bị chặn: CIDR hoặc IP cách nhau bằng dấu phẩy. Allowlist thắng ([5.2](05-dataplane-ebpf.md#52-chặn-ip)) |
| `SZ_DATAPLANE_FLOOD_PACKETS`, `SZ_DATAPLANE_FLOOD_CONNECTIONS` | dataplane | Số gói, và số kết nối mới, tối đa một IP gửi tới edge trong một giây; vượt quá thì bị chặn trong `SZ_DATAPLANE_FLOOD_BLOCK` giây (60). Không đặt hoặc `0`: không giới hạn |
| `SZ_EDGE_DOMAIN` | edge, apiserver | Domain nội bộ của edge: resource có namespace `abc` được phục vụ tại `abc.<SZ_EDGE_DOMAIN>` bằng certificate của `--cert_file` (wildcard `*.<SZ_EDGE_DOMAIN>`). Không đặt: chỉ tên miền riêng. Apiserver nhận cùng giá trị và từ chối tên miền riêng nằm dưới nó |
| `SZ_PPROF_ADDRESS` | edge | `net/http/pprof`, `host:port`. Không có auth và các dump (heap, goroutine, command line) chứa bộ nhớ của edge: chỉ để ở loopback (`127.0.0.1:6060`); địa chỉ ngoài loopback vẫn được mở nhưng kèm cảnh báo. Không đặt: tắt |
| `SZ_EDGE_GRPC_ADDRESS` | edge | gRPC service mà `szctl` quản lý setting qua đó ([16](16-szctl.md)), `host:port`. Không đặt: `127.0.0.1:8443`. Edge không khởi động nếu địa chỉ ngoài loopback mà không có `SZ_TLS_*` |
| `SZ_EDGE_ADVERTISE_ADDRESS` | edge | `host:port` để các service khác tới được gRPC service đó, đăng ký trong Consul (cần `SZ_CONSUL_URI`). Không đặt: edge không đăng ký |
| `SZ_SHELL_URI` | apiserver | gRPC service của `szshell`, nơi mở shell cho console, `http://host:port` hoặc `https://` (mTLS với `SZ_TLS_*`, chứng chỉ tên `sentinez.apps.apiserver`). Không đặt: không có shell |
| `SZ_SHELL_GRPC_ADDRESS` | shell | gRPC service để apiserver mở shell, `host:port`. Không đặt: `127.0.0.1:9006`. szshell không khởi động nếu địa chỉ ngoài loopback mà không có `SZ_TLS_*` |
| `SZ_SHELL_PUBLIC_URL` | shell | Địa chỉ trình duyệt dùng để tới WebSocket, `wss://host[:port]` (`ws://` với localhost); bắt buộc |
| `SZ_SHELL_IMAGE` | shell | Image của sandbox. Không tự pull: phải có sẵn trên máy (`make sz.shell.sandbox.image.build`) |
| `SZ_SHELL_RUNTIME` | shell | Docker runtime của sandbox. Không đặt: `runsc` (gVisor). szshell không khởi động nếu Docker không có runtime này; `runc` chỉ dành cho phát triển |
| `SZ_SHELL_CONTAINER` | shell | Tên container mà szshell chạy trong đó. Không đặt: nó chạy thẳng trên máy, và sandbox tới được các cổng đang mở của máy |
| `SZ_SYNC_TABLES` | centraldata | Các bảng (cách nhau bằng dấu phẩy) centraldata đồng bộ tới edge; để trống thì dùng bộ mặc định |
| `SZ_SYNC_KEY` | centraldata, edge | Khoá HMAC (base64, tối thiểu 32 byte) ký các thay đổi centraldata publish; edge kiểm tra bằng cùng giá trị |

Một số service (edge, dataplane, realtime) chỉ nạp danh sách biến cụ thể; các
service khác nạp toàn bộ enum `Sz`.

### Biến của từng service

Mỗi service đọc gì, từ environment (`cmd/<service>/.env`, hoặc `--env-file`)
hoặc từ Consul. Các biến này không có flag; flag của service chỉ chỉ ra file
env và, với edge và apiserver, proxy config và certificate. `SZ_CONSUL_URI`
luôn được đọc.

| Service | Đọc |
|---|---|
| apiserver (`szapiserver`) | `SZ_ADDRESS`, `SZ_CONSUL_URI`, `SZ_POSTGRES_URI`, `SZ_ANALYTIC_CACHE_SIZE`, `SZ_HOSTNAME`, `SZ_CLIENT_ORIGIN`, `SZ_SECRET_KEY`, `SZ_DATA_KEY`, `SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL`, `SZ_ADMIN_PASSWORD`, `SZ_EDGE_DOMAIN`, `SZ_OTLP_INTERNAL_URI`, `SZ_KAFKA_URI` và `SZ_OTLP_EXTERNAL_URI` (audit log), `SZ_SHELL_URI`, `SZ_TLS_*` (`kafkas://`, `szshell`) |
| realtime (`szrealtime`) | `SZ_ADDRESS`, `SZ_HOSTNAME`, `SZ_CLIENT_ORIGIN`, `SZ_SECRET_KEY`, `SZ_OTLP_INTERNAL_URI` |
| edge (`szedge`) | `SZ_ADDRESS`, `SZ_EDGE_GRPC_ADDRESS`, `SZ_EDGE_ADVERTISE_ADDRESS`, `SZ_TRUSTED_PROXIES`, `SZ_UPSTREAM_MAX_CONNS`, `SZ_UPSTREAM_DENY`, `SZ_CDN_CACHE_URI`, `SZ_CDN_CACHE_SIZE`, `SZ_CDN_CACHE_SHARE`, `SZ_TENANT_MAX_REQUESTS`, `SZ_TENANT_MAX_UPSTREAM_CONNS`, `SZ_TENANT_MAX_ROOM_PLACES`, `SZ_TENANT_MAX_LIMITERS`, `SZ_EDGE_DOMAIN`, `SZ_PPROF_ADDRESS`, `SZ_CONSUL_URI`, `SZ_ZONE`, `SZ_MEMBERSHIP_ADDRESS`, `SZ_DISCOVERY_ADDRESS`, `SZ_OLRIC_ADDRESS`, `SZ_OLRIC_PASSWORD`, `SZ_GOSSIP_KEY`, `SZ_SECRET_KEY`, `SZ_DATA_KEY`, `SZ_KAFKA_URI`, `SZ_OTLP_INTERNAL_URI`, `SZ_OTLP_EXTERNAL_URI`, `SZ_DATAPLANE_URI`, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY`, `SZ_TLS_CA`, `SZ_TLS_CERT`, `SZ_TLS_KEY` |
| dataplane (`szdataplane`) | `SZ_ADDRESS`, `SZ_CONSUL_URI`, `SZ_DATAPLANE_INTERFACE`, `SZ_DATAPLANE_EDGE_PORT`, `SZ_DATAPLANE_BLOCKLIST`, `SZ_DATAPLANE_ALLOWLIST`, `SZ_DATAPLANE_FLOOD_PACKETS`, `SZ_DATAPLANE_FLOOD_CONNECTIONS`, `SZ_DATAPLANE_FLOOD_BLOCK`, `SZ_KAFKA_URI`, `SZ_SERVICE_KEY`, `SZ_HOSTNAME`, `SZ_SECRET_KEY`, `SZ_OTLP_INTERNAL_URI`, `SZ_TLS_CA`, `SZ_TLS_CERT`, `SZ_TLS_KEY` |
| centraldata (`szcentraldata`) | `SZ_ADDRESS`, `SZ_CONSUL_URI`, `SZ_POSTGRES_URI`, `SZ_SECRET_KEY`, `SZ_SERVICE_KEY`, `SZ_SYNC_KEY`, `SZ_SYNC_TABLES`, `SZ_OLRIC_URI`, `SZ_OLRIC_PASSWORD`, `SZ_TLS_CA`, `SZ_TLS_CERT`, `SZ_TLS_KEY` |
| collector (`szcollector`) | `SZ_ADDRESS`, `SZ_CONSUL_URI`, `SZ_KAFKA_URI`, `SZ_POSTGRES_URI`, `SZ_TLS_CA`, `SZ_TLS_CERT`, `SZ_TLS_KEY` (`kafkas://`) |
| greeter (`szgreeter`) | `SZ_ADDRESS`, `SZ_CONSUL_URI` |
| mcp (`szmcp`) | `SZ_ADDRESS`, `SZ_CONSUL_URI` |
| shell (`szshell`) | `SZ_ADDRESS`, `SZ_CLIENT_ORIGIN`, `SZ_CONSUL_URI`, `SZ_SHELL_GRPC_ADDRESS`, `SZ_SHELL_PUBLIC_URL`, `SZ_SHELL_IMAGE`, `SZ_SHELL_RUNTIME`, `SZ_SHELL_CONTAINER`, `SZ_TLS_CA`, `SZ_TLS_CERT`, `SZ_TLS_KEY`, `SZ_OTLP_INTERNAL_URI` |

Bắt buộc, nếu không service không khởi động: `SZ_DATA_KEY` (apiserver), và
`SZ_ZONE` cùng `SZ_CONSUL_URI` (edge), và mọi biến `SZ_*_URI` đã đặt phải
đúng dạng URI. Centraldata không có `SZ_OLRIC_URI` thì không publish gì; có
thì `SZ_SYNC_KEY` là bắt buộc.

Không đặt vào shared env mà để trong `.env` của đúng service đó:
`SZ_SERVICE_KEY` (centraldata, dataplane), `SZ_SERVICE_TOKEN` và các file `SZ_TLS_*`
(mỗi service có certificate riêng).

### Config từ Consul

Khi có `SZ_CONSUL_URI`, mọi service đọc thêm biến của mình từ Consul KV, một
lần lúc khởi động (`pkg/appconfig`; service chỉ khai báo flags và danh sách key
cần đọc trong `config/config.go`).

| Key trên Consul | Dành cho |
|---|---|
| `sentinez/env/SZ_KEY` | mọi service |
| `sentinez/env/<service_key>/SZ_KEY` | một service, ví dụ `sentinez/env/sentinez.dmz.edge.v1/SZ_KAFKA_URI` (`service_key` nằm trong proto của service, `x_meta`) |

- **Thứ tự ưu tiên:** ENV (gồm cả `.env`) thắng, rồi tới key của service, rồi
  tới key chung. Giá trị rỗng coi như chưa đặt.
- **Chỉ ENV mới đặt được** `SZ_CONSUL_URI`, `SZ_ADDRESS`,
  `SZ_MEMBERSHIP_ADDRESS`, `SZ_DISCOVERY_ADDRESS`, `SZ_OLRIC_ADDRESS` và
  `SZ_ZONE`: đó là cách
  tới Consul, hoặc giá trị khác nhau theo từng instance. Key như vậy trên Consul
  bị bỏ qua kèm cảnh báo, key lạ cũng vậy.
- **Khi lỗi:** có `SZ_CONSUL_URI` mà không tới được Consul thì service không
  khởi động. Không có URI thì mọi thứ như cũ.
- **Bí mật:** `SZ_SECRET_KEY`, `SZ_DATA_KEY`, `SZ_ADMIN_PASSWORD` và
  `SZ_POSTGRES_URI` có thể để trên Consul, nhưng KV của Consul không mã hoá:
  hãy bảo vệ bằng ACL của Consul. Đổi giá trị thì phải restart service.
- **Edge:** đọc `proxy.yaml` từ key `sentinez/proxy.yaml` trên Consul (chính key
  apiserver import, `make consul.proxy.put`); không có `SZ_CONSUL_URI`, hoặc
  thiếu key, thì đọc file của `--proxy_config`.

Phần ENV dùng chung cho mọi service nằm ở
[deploy/consul/shared.env.example](../../deploy/consul/shared.env.example); phần
khác nhau giữa các instance (`SZ_ADDRESS`, `SZ_CONSUL_URI`, và với edge là
`SZ_ZONE`, `SZ_MEMBERSHIP_ADDRESS`, `SZ_DISCOVERY_ADDRESS`,
`SZ_OLRIC_ADDRESS`) vẫn để trong
`cmd/<service>/.env` (xem `.env.example` của service).

Các key của `shared.env`:

| Key | Đọc bởi | Ý nghĩa |
|---|---|---|
| `SZ_HOSTNAME` | apiserver, realtime, dataplane, edge | Domain của console, relying party của WebAuthn (`sentinez.vn`) |
| `SZ_CLIENT_ORIGIN` | apiserver, realtime | Origin của console: origin WebAuthn được phép và là origin duy nhất CORS cho qua |
| `SZ_SECRET_KEY` | apiserver, realtime, dataplane, edge, centraldata | Khoá HMAC ký JWT, base64 |
| `SZ_DATA_KEY` | apiserver, edge | Khoá AES-256 mã hoá CA certificate trong database, base64 (`openssl rand -base64 32`). Hai service phải cùng giá trị; mất khoá thì các certificate đã lưu không đọc lại được |
| `SZ_SYNC_KEY` | centraldata, edge | Khoá HMAC (base64) ký các thay đổi centraldata publish; edge bỏ những gì không ký bằng khoá này. Chỉ hai service này dùng chung |
| `SZ_OLRIC_PASSWORD` | centraldata, edge | Mật khẩu của cổng Olric trên edge |
| `SZ_GOSSIP_KEY` | edge | Khoá AES của gossip memberlist giữa các edge, base64 |
| `SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL`, `SZ_ADMIN_PASSWORD` | apiserver | Super admin đầu tiên |
| `SZ_POSTGRES_URI` | apiserver, centraldata, collector | URI PostgreSQL |
| `SZ_ANALYTIC_ENGINE` | collector, apiserver | Engine lưu event analytic: `timescale` (mặc định), trên `SZ_POSTGRES_URI` |
| `SZ_ANALYTIC_CACHE_SIZE` | apiserver | Số MiB RAM tối đa để giữ kết quả query analytic (mặc định 128, `0`: tắt cache), xem [07-controlplane.md](07-controlplane.md#analytic-cache-kết-quả-đọc) |
| `SZ_TIMESCALE_URI`, `SZ_CLICKHOUSE_URI` | không ai | Có khai báo nhưng chưa dùng |
| `SZ_KAFKA_URI` | edge, apiserver, dataplane, collector | Kafka mà event traffic của edge và audit log được đẩy vào, và collector đọc từ đó, `kafka://` hoặc `kafkas://` |
| `SZ_OTLP_INTERNAL_URI` | tất cả | OTLP/gRPC collector của log hệ thống, `http://` hoặc `https://` |
| `SZ_OTLP_EXTERNAL_URI` | edge | OTLP/gRPC collector của log traffic edge, `http://` hoặc `https://` |

`SZ_SERVICE_KEY` cố ý không có trong file: chỉ centraldata, dataplane (và người
vận hành ký token) giữ, nên đặt trong `.env` của hai service đó. Mỗi service chỉ đọc các
key trong danh sách của nó ([Biến của từng service](#biến-của-từng-service));
các key khác bị bỏ qua. Đặt key vào `sentinez/env/<service_key>/` để cho một
service giá trị khác.

```sh
cp deploy/consul/shared.env.example deploy/consul/shared.env   # git bỏ qua file này; chỉnh giá trị
make consul.env.put                                            # một lần, cho mọi service
make consul.env.put ENV_FILE=cmd/szedge/v1/.env SERVICE=sentinez.dmz.edge.v1  # một service
```

`hack/consul-env-put.sh` đẩy các dòng `SZ_*` của file lên Consul (không in
giá trị) và bỏ qua các key chỉ ENV mới được đặt. Sau đó xoá các key đã chuyển
khỏi file `.env`.

## 2.4 Command-line flags

Định nghĩa trong
[types/setting/v1/flags.proto](../../api/proto/sentinez/types/setting/v1/flags.proto),
parse bằng `pflag` trong `core/szflag`, khai báo theo service trong
`pkg/apps/**/config`. Giá trị được validate bằng protovalidate.

| Flag | Mặc định | Ràng buộc | Service |
|---|---|---|---|
| `--mode`, `-m` | `dev` | `dev\|prod\|sandbox` | tất cả |
| `--log_level` | `debug` | `debug\|info\|warn\|error` | tất cả |
| `--env_file` | tuỳ service | — | tất cả (`""` = không đọc file) |
| `--proxy_config` | `./proxy.yaml` | — | edge |
| `--cert_file` | `""` | — | edge, apiserver (có certificate thì apiserver phục vụ HTTPS và HTTP/3; không có thì edge chỉ phục vụ certificate của centraldata) |
| `--cert_key_file` | `""` | — | edge, apiserver |
| `--engine` | `quic` | `std\|hertz\|quic` | edge (HTTP server, xem [03-edge.md](03-edge.md#310-chọn-engine)) |

`--mode` còn quyết định tiền tố tên bảng DB (`dev_sentinez_iam_users`, ...)
và bật log của fx khi bằng `dev`.

## 2.5 Kiểm thử & lint

```sh
make test.cover            # go test ./... -cover (mọi module)
cd staging/src/github.com/sentinez/core && go test ./...    # một module
make lint                  # golangci-lint cho root, core, defense, common, controlplane, httphz, tools + buf lint
make fmt.proto             # buf format -w
```

Test hiện có tập trung ở: `defense/szlimiter`, `defense/szrule`, `defense/szmodsec/ruleparser`,
`controlplane/apps/iam` (handler, service với mock),
`common/{szconfig,szerror,szlog,szcodec/protobuf,szsecurity/{perms,token,seal}}`, `pkg/apps/edge`,
`pkg/apps/apiserver`.

Quy tắc lint (`.golangci.yaml`): `lll` 80 cột (tab = 4), `funlen` 35 dòng,
`errcheck`, `govet`, `misspell`, `revive`, `staticcheck`, `gofmt`,
`goimports`. Style guide đầy đủ ở
[hack/.agent/skills/go-style-guide/SKILL.md](../../hack/.agent/skills/go-style-guide/SKILL.md).

## 2.6 Sinh code

| Việc | Lệnh |
|---|---|
| Go + gateway + validate + sz + OpenAPI | `cd api/proto/sentinez/<domain>/v1 && ./generate.sh` |
| TypeScript cho UI | `cd api && buf generate` (plugin `ts-proto` → `ui/packages/proto/ts-proto`) |
| Template trang lỗi | `cd staging/.../core/internal/render && templ generate` |
| Rule CRS → Go | `bash hack/ruleparser.sh` (cần `szruleparser` trong PATH) |
| eBPF → Go | `cd staging/.../bpf/sentinez && go generate .` |
| Copy proto bên thứ ba | `bash hack/copy_proto3pt.sh` |
| Copy file `.data` của CRS | `bash hack/copy_rule_data.sh` |
| Mock | `mockery` |
