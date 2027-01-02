# 14. Kế hoạch kiểm thử release

Đây là các bước kiểm tra một bản release phải vượt qua trước khi gắn tag
([13-release.md](13-release.md), bước 3). Mục 14.2 liệt kê các cổng tự động,
mục 14.3 liệt kê các test thủ công trên hệ thống đang chạy. Ghi kết quả mỗi
lần chạy vào 14.5.

## 14.1 Môi trường

Dùng một bản checkout mới trên Linux. Cài đặt theo
[02-getting-started.md](02-getting-started.md):

- `make compose.up`: Postgres/TimescaleDB, Consul, Kafka, ClickHouse và OTLP
  collector.
- `sudo tee -a /etc/hosts < deploy/hosts`.
- Certificate cho edge: `./hack/mkcert-local.sh`.
- Một database **mới**. Không hỗ trợ database tạo trước 0.0.1: schema
  sync chỉ thêm, không đổi tên, đổi kiểu hay xoá gì.
- Các service, mỗi cái chạy bằng `make sz.<svc>.run`: apiserver, realtime,
  greeter, collector, centraldata và edge. Dataplane chỉ cần cho nhóm `DPL`.
- Console: `cd ui && pnpm install && pnpm dev` (http://localhost:3000).
- Một upstream ở `sentinez.upstream:80` trả lại nguyên request, kể cả header.
  Ví dụ: `docker run --rm -p 80:8080 mendhak/http-https-echo`.

Trong các test edge, `$EDGE` là domain của setting đang test, gọi qua địa chỉ
listen của edge. Các test dùng file
[cmd/szedge/v1/proxy.yaml](../../cmd/szedge/v1/proxy.yaml) có sẵn trong repo,
với domain `badcheese.is.s6z.io.vn`. Muốn chạy không cần internet thì trỏ
domain của file này vào một upstream local.

## 14.2 Cổng tự động

| Id | Lệnh | Pass khi |
|---|---|---|
| A-01 | `make release.check` | Exit 0. Target chạy gofmt, golangci-lint trong mọi module, `buf lint`, `go test` trong mọi module, rồi build mọi service |
| A-02 | `cd ui && pnpm lint && pnpm typecheck && pnpm build` | Cả ba exit 0 (lint chạy với `--max-warnings 0`) |
| A-03 | `go test -race ./internal/dmz/dmzproxy ./internal/dmz/dmzproxy/handlers/... ./pkg/apps/edge/... ./pkg/apps/dataplane/...` (ở root) | Không có race nào được báo |
| A-04 | `make bench` | Không benchmark nào của đường xử lý request chậm hơn quá 10% so với bảng trong README |
| A-05 | `cd api && buf breaking --against '.git#branch=main'` | Không phải cổng chặn cho 0.0.1 (chưa có bản release trước). Ghi lại kết quả để dùng cho các bản sau |

Các test sau đã bảo vệ những ràng buộc này:

- Tên stage Lua khớp với chain của edge:
  `internal/dmz/dmzproxy/handlers/script_stages_test.go`.
- File `proxy.yaml` có sẵn import được vào control plane:
  `pkg/apps/controlplane/proxyimport_test.go`.
- Setting của edge được chuẩn hoá: `common/szdef/normalize`.

## 14.3 Test thủ công

Mỗi test ghi các bước làm và kết quả mong đợi. Chạy theo thứ tự, vì các test
sau dùng lại trạng thái mà các test trước tạo ra.

### INS: cài đặt và khởi động

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| INS-01 | `make` | Mọi binary được build ra `cmd/<svc>/bin` hoặc `cmd/<svc>/v1/bin` |
| INS-02 | Chạy apiserver khi không có `SZ_DATA_KEY` | Không khởi động được, log ghi rõ key bị thiếu |
| INS-03 | Chạy apiserver với `SZ_CONSUL_URI` trỏ tới địa chỉ không có ai lắng nghe | Không khởi động được |
| INS-04 | Chạy mọi service | Banner của mỗi service in version release (`core.Version`). Các bảng được tạo trong database mới |
| INS-05 | Mở http://sentinez.apps.apiserver:8080/swagger/ | Swagger UI liệt kê các service IAM, tenant, security và analytic |
| INS-06 | `make consul.proxy.put`, rồi khởi động lại apiserver và edge | Apiserver import file vào tenant `admin`. Edge đọc setting từ Consul |
| INS-07 | Chạy edge với `SZ_KAFKA_URI=sentinez.kafka:9092` (thiếu scheme), rồi centraldata với `SZ_OLRIC_URI=sentinez.dmz.edge.01:3320` | Cả hai không khởi động được; log ghi rõ URI thiếu scheme |
| INS-08 | Chạy một edge đơn lẻ không có `SZ_OLRIC_ADDRESS`, rồi `ss -ltn` | Olric chỉ listen trên `127.0.0.1:3320` |
| INS-09 | Chạy các edge chạy cụm của deploy/docker/cluster, rồi `ss -ltn` trong một container | Olric (3320) và memberlist (7777) listen trên IP private của container, không phải `0.0.0.0` |
| INS-10 | Edge có `SZ_OLRIC_PASSWORD`: `redis-cli -p 3320 PING` trên máy của nó, rồi `redis-cli -p 3320 -a <mật khẩu> PING` | Lệnh đầu bị từ chối (`Authentication required`), lệnh sau trả `PONG` |
| INS-11 | Hai edge chạy cụm với `SZ_GOSSIP_KEY` khác nhau | Edge thứ hai không join được; cùng khoá thì join được |

### EDG: định tuyến của edge

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| EDG-01 | `curl -k https://$EDGE/local/anything` | Upstream nhận `/anything` (do `proxyRewrite`) kèm `X-Forwarded-*`, `X-Real-IP` và `Host` |
| EDG-02 | Gửi request với một `Host` mà không setting nào có | Trang `403` từ `domain` |
| EDG-03 | `curl -k --http3 https://$EDGE/local/` | Được phục vụ qua HTTP/3. Log của request có JA4 fingerprint |
| EDG-04 | Làm cho mọi upstream của một location không truy cập được | Trang `502` |
| EDG-05 | Xem log của một request | Dòng log có request id, `tenant_id`, `resource_id`, và các trường GeoIP nếu là IP public |
| EDG-06 | `SZ_TENANT_MAX_REQUESTS=2`, hai tenant trên một edge, upstream mất 5 giây mới trả lời: gửi 3 request cùng lúc tới hai domain của tenant đầu, rồi một request tới domain của tenant thứ hai | Hai request của tenant đầu được phục vụ, request thứ ba nhận trang `503` kèm `Retry-After`. Request của tenant thứ hai được phục vụ. Khi hai request kia xong, tenant đầu lại được phục vụ |
| EDG-07 | `SZ_TENANT_MAX_UPSTREAM_CONNS=4`, hai domain của một tenant, mỗi domain một origin, và một domain của tenant khác; origin mất 2 giây mới trả lời: gửi 6 request cùng lúc tới domain đầu, trong lúc đó gửi một request tới mỗi domain còn lại, rồi một request tới domain thứ hai khi chúng xong | Bốn trong sáu request được phục vụ, hai nhận `502`, domain thứ hai cũng vậy; tenant kia được phục vụ. Khi chúng xong, domain thứ hai được phục vụ: nó lấy chỗ của một kết nối idle |

### SEC: SecRule, limiter và CRS

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| SEC-01 | `curl -k https://$EDGE/block` (GET) | `403`. Rule "(Path AND Method) OR IP" khớp |
| SEC-02 | `curl -k -X POST https://$EDGE/block` | Rule đó không chặn |
| SEC-03 | `curl -k -H 'X-Forwarded-For: 1.1.1.1' https://$EDGE/`, không đặt `SZ_TRUSTED_PROXIES` | Không bị nhánh IP chặn: header của client không phải proxy tin cậy bị bỏ qua. Với `SZ_TRUSTED_PROXIES=127.0.0.1` và request từ loopback: `403` từ nhánh IP |
| SEC-04 | Mở `https://$EDGE/login` bằng trình duyệt | Trang proof-of-work. Sau khi tick checkbox, trang tải xong và cookie `pow-pass` được đặt. Các GET tiếp theo trong vòng một giờ không bị challenge nữa |
| SEC-05 | Gửi 101 request trong dưới 5 giây từ cùng một IP: `for i in $(seq 101); do curl -sk -o /dev/null -w '%{http_code}\n' https://$EDGE/local/; done \| sort \| uniq -c` | Request thứ 101 nhận `429`. IP bị giới hạn trong `timeout` (5 giây), sau đó được phục vụ lại |
| SEC-06 | Trong lúc SEC-05 đang chạy, gửi request từ một IP thứ hai | IP thứ hai không bị giới hạn (giới hạn tính theo từng key) |
| SEC-07 | `curl -k "https://$EDGE/local/?q=<script>alert(1)</script>"` khi CRS đặt `mode: ENGINE_MODE_ON` | Trang `403`. Một event `LOG_TYPE_SECRULESET` được ghi log |
| SEC-08 | Lặp lại SEC-07 với `mode: ENGINE_MODE_DETECTION_ONLY` | Request tới được upstream, event vẫn được ghi log |
| SEC-09 | Trong `proxy.yaml`, loại trừ rule mà SEC-07 dính cho `/local`; khởi động lại edge | Request của SEC-07 tới được upstream |
| SEC-10 | Chạy SEC-07 với `version: CRS_VERSION_V4_16_0` | Kết quả giống SEC-07 |
| SEC-11 | `curl -k -X POST --data 'q=<script>alert(1)</script>' https://$EDGE/local/`, rồi một POST sạch 1 MiB | Request đầu nhận trang `403`. Upstream nhận nguyên vẹn body của request thứ hai |
| SEC-12 | Với `CATEGORY_DATA_LEAKAGES_SQL` trong `categories` và `outbound: 4`, upstream trả về body `text/html` khớp một rule response (ví dụ thông báo lỗi SQL, CRS 951xxx) | Client nhận trang lỗi của interruption, không bao giờ nhận body của upstream |
| SEC-13 | `curl http://127.0.0.1:6060/debug/pprof/` trên máy chạy edge, không đặt `SZ_PPROF_ADDRESS` | Kết nối bị từ chối: pprof tắt. Với `SZ_PPROF_ADDRESS=127.0.0.1:6060`: trang index của pprof, còn từ máy khác vẫn bị từ chối |
| SEC-14 | `script` của secrule trên một domain: `if not ctx:tls_pqc() then return SZ_BLOCK end`; gửi request bằng `curl --curves X25519MLKEM768` (OpenSSL 3.5+), rồi bằng `curl --curves X25519`, rồi gọi một domain khác bằng lệnh sau | Request đầu được phục vụ. Request sau lỗi ngay ở handshake (`handshake failure`), edge ghi log `refused ... handshakes of classical clients`. Domain khác vẫn được phục vụ. Gỡ rule thì domain đầu cũng được phục vụ lại |

### CDN: cache

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| CDN-01 | GET cùng một URL cache được hai lần | Response thứ hai có `X-Cache: HIT`, upstream chỉ nhận một request |
| CDN-02 | GET `/login` hai lần | Không có `X-Cache: HIT`. Challenge ở SEC-04 vẫn áp dụng |
| CDN-03 | Cùng URL nhưng khác `Accept-Encoding` | Miss (cache key khác) |
| CDN-04 | `POST` hai lần vào cùng một URL được cache | Không có `X-Cache: HIT`: upstream nhận cả hai request |
| CDN-05 | GET một URL được cache với `Authorization: Bearer x`, rồi không có, origin không gửi `public` | Response thứ hai không phải `HIT` của response đầu |
| CDN-06 | GET một URL mà origin trả `Cache-Control: max-age=5`, lại sau 6 s | Response thứ hai là miss |
| CDN-07 | GET một URL được cache với 10.000 query khác nhau (`?r=1`, `?r=2`, ...) | Bộ nhớ của edge không vượt `SZ_CDN_CACHE_SIZE` cộng mức nền; các query đầu bị evict |
| CDN-08 | Hai edge với `SZ_CDN_CACHE_URI=olric://` (hoặc cùng một `redis://`): GET một URL được cache ở edge thứ nhất, rồi ở edge thứ hai | Edge thứ hai trả `X-Cache: HIT`, upstream chỉ nhận một request |
| CDN-09 | `SZ_CDN_CACHE_URI=redis://...`, tắt Redis, GET một URL được cache | Response lấy từ upstream, không lỗi; log edge có một cảnh báo mỗi phút |
| CDN-10 | GET một URL được cache hai lần, collector đang chạy; mở Analytic → Logs → CDN rule của domain | Hai event: lần đầu `Miss`, lần sau `Hit`, mỗi event kèm rule khớp đầu tiên và status; câu trả lời `404` là `Bypass`. Histogram chia theo cache status |
| CDN-11 | Traffic rule `header X-Beta == "1"` → `MODIFY_HEADER X-Variant: beta` trên một URL được cache: GET với `X-Beta: 1`, rồi không có | Response thứ hai không phải `HIT` của response đầu mà là bản thường. Lặp lại mỗi request thì nhận `HIT` đúng bản của nó |
| CDN-12 | Hai tenant trên một edge, `SZ_CDN_CACHE_SIZE=16`: GET một URL được cache của tenant thứ nhất, rồi 10.000 query khác nhau trên một URL được cache của tenant thứ hai, rồi lại URL của tenant thứ nhất | Request cuối là `HIT`: tenant thứ hai chỉ đẩy entry của chính nó |
| CDN-13 | GET một URL được cache của một domain, xoá resource, tạo lại domain đó cho tenant khác với origin khác, GET lại URL trong vòng một giờ | Không có `HIT`: response là của origin mới |

### ROOM: waiting room

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| ROOM-01 | `make sz.edge.standalone` với một phòng `waitingRooms` active, `maxConcurrent: 1`; mở site trên hai trình duyệt | Trình duyệt đầu vào được. Trình duyệt thứ hai nhận trang chờ `503` kèm vị trí, `Retry-After`, `X-Queue-Position` và game gopher chạy |
| ROOM-02 | Để trình duyệt đầu không gửi request trong `sessionDuration` | Trình duyệt thứ hai vào được trong vòng một `refreshInterval`, không tải lại trang trong lúc chờ |
| ROOM-03 | Đang chờ, nhấn space hoặc chạm vào game | Gopher nhảy; điểm và kỷ lục (lưu trong `localStorage`) hiện bên dưới. Vị trí vẫn được cập nhật |
| ROOM-04 | Đang chờ, tắt JavaScript | Trang tự tải lại mỗi `refreshInterval` (meta refresh) |
| ROOM-05 | Sửa hoặc xoá cookie `sz-room-<id>` | Một vé mới ở cuối hàng |
| ROOM-06 | Trên console, thêm một phòng chờ `maxConcurrent: 1` có điều kiện path bắt đầu bằng `/checkout`, priority cao hơn một phòng của cả site; mở `/checkout` trên hai trình duyệt, rồi `/` trên trình duyệt thứ ba | Khách `/checkout` thứ hai phải chờ; khách thứ ba vào qua phòng của cả site, với cookie `sz-room-<id>` riêng |
| ROOM-07 | Với ROOM-01 và collector đang chạy, mở Analytic → Logs → Waiting room của domain | Một event `Admitted` cho trình duyệt đầu (không có vị trí), mỗi trang chờ của trình duyệt thứ hai có một event `Queued` kèm vị trí; trình duyệt đầu quay lại với vé của nó không log gì |
| ROOM-08 | `SZ_TENANT_MAX_ROOM_PLACES=100`, một tenant có hai domain, mỗi domain một phòng active `maxConcurrent: 60`; sau đó hạ phòng của domain đầu xuống 40 | Một domain được phục vụ. Setting của domain kia là `WAITING` (`szctl get settings`), lý do và log của edge nêu hạn mức, và được phục vụ khi domain đầu đã hạ. `szctl apply` thêm một phòng vượt mức thì bị từ chối |

### LUA: hook scripting

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| LUA-01 | Dùng `script_example` có sẵn; gửi request tới `/local/` | Upstream nhận header `X-Edge: sentinez`. Khi bật debug log, dòng `tag` có trong log của request |
| LUA-02 | Hook `http.request/secrule` bằng một hàm gọi `ctx:respond(418, "teapot")`, rồi gửi request tới `/block` | Nhận `418 teapot`. Stage SecRule bị bỏ qua nên không có `403` |
| LUA-03 | Hook `http.response/router` bằng một hàm gọi `ctx:set_response_header("X-Seen", "1")` | Response có `X-Seen: 1` |
| LUA-04 | Một hàm lặp vô hạn | Mỗi request vẫn được phục vụ, script chạy tối đa khoảng 50 ms. Lỗi của script được ghi log và chain chạy tiếp. Có `---@on_error block` trong script thì request nhận `503` |
| LUA-05 | `---@stage http.request/sec_rate_limit` (tên cũ) | Edge ghi log `edge: load '<domain>': … @stage: unknown stage "sec_rate_limit", one of caching, secratelimit, …` và không nạp script nào của namespace, các script đã nạp từ trước được giữ lại. Phần còn lại của namespace vẫn được nạp |
| LUA-06 | Gọi `os.execute`, `io.open` hoặc `require` trong script | Không dùng được (bị sandbox chặn) |
| LUA-07 | `script` của secrule: `if ctx:method() == "GET" and (ctx:path():sub(1, 2) == "/a" or ctx:path():sub(1, 2) == "/b") then return SZ_BLOCK end`; gửi `GET /a`, `GET /c`, `POST /a` | Chỉ `GET /a` bị chặn. Event `secrule: matched` đặt tên rule bằng điều kiện Lua, giữ nguyên ngoặc |
| LUA-08 | `script` của secrule dùng `re.match(ctx:path(), "^/wp-")`, `ctx:ip_in("10.0.0.0/8")`, `ctx:has_header("X-Debug")` hoặc `ctx:tls()` | Nạp được và khớp như `expr` tương ứng (`MATCHES`, CIDR của IP, có header, TLS) |
| LUA-09 | `script` của secrule có biến local, vòng lặp, hoặc pattern `re.match` sai | Setting bị từ chối với lỗi bọc `not declarative`, chain cũ được giữ |
| LUA-10 | `expr` của secrule có hai nhóm `or`, nhóm thứ hai trong `andCondition` (rule "Challenge GET/HEAD on /a or /b" có sẵn) | `GET /a/x` bị challenge; `GET /c` và `POST /a/x` thì không |
| LUA-11 | `script` của secrule: `if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then return SZ_CHALLENGE end`; gửi request `/login` bằng `curl --curves X25519MLKEM768` (OpenSSL 3.5+), rồi bằng `curl --curves X25519` | Request đầu được phục vụ, request sau nhận trang challenge (`403`) |

### CLS: cluster

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| CLS-01 | Hai edge có `SZ_MEMBERSHIP_ADDRESS`, `SZ_DISCOVERY_ADDRESS`, `SZ_CONSUL_URI` và cùng `SZ_ZONE` | Hai edge join với nhau. Một edge làm leader: key `sentinez/dmz/edge/zone/<zone>/status` được ghi |
| CLS-02 | Dừng edge leader | Edge còn lại tiếp quản key status |
| CLS-03 | Một setting có `tenantId` khác mặc định | Setting được đồng bộ giữa các edge. Setting dùng `tnt_default` thì không được đồng bộ (đúng thiết kế) |
| CLS-04 | `szctl apply -f <file> --wait` qua một edge, `--endpoints` gồm mọi edge | Mọi edge phục vụ setting, không cần restart |
| CLS-05 | Dừng leader rồi `szctl apply` lần nữa | Được lưu ngay, được phục vụ khi edge khác làm leader |
| CLS-06 | Restart mọi edge | Setting của `szctl` được phục vụ từ request đầu tiên |
| CLS-07 | `szctl apply` lên một resource của console | Bị từ chối; traffic của nó không đổi |
| CLS-08 | `szctl` dùng chứng chỉ khác `sentinez.szctl` | `PermissionDenied`, trừ `status` |
| CLS-09 | `szctl delete setting <resource>` khi `proxy.yaml` cũng có resource đó | Setting của file được phục vụ trở lại |
| CLS-10 | Với `make compose.shell.up` (gVisor), mở shell trên edge.02 trong console: `szctl status`, `szctl apply` một setting đã đổi, `edge-curl <domain>` | Trạng thái là của edge.02, lệnh ghi bị `PermissionDenied`, response là của edge.02 |
| CLS-11 | Trong shell đó, thử tới Internet, Consul, edge.01 và máy chủ; rồi đóng shell | Không nơi nào trả lời. `docker ps -a` và `docker network ls` không còn gì tên `sentinez-shell-*` |

### API: control plane qua REST và console

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| API-01 | Khởi động szapiserver trên database trống với `SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL` và `SZ_ADMIN_PASSWORD`, rồi `PUT /iam/login` bằng chúng | JWT của một user là super admin của `tnt_sentinez` |
| API-02 | `POST /iam/account` (tạo user local mới), rồi đăng nhập | Cả hai thành công. Đăng ký lần hai với cùng email bị từ chối |
| API-03 | Đăng ký passkey trong console ở http://localhost:3000, đăng xuất, rồi đăng nhập bằng passkey | Cả hai thành công |
| API-04 | User A tạo một tenant và một resource (domain). User B, không phải thành viên, liệt kê resource | B không thấy resource của A (các lời gọi được giới hạn theo tenant của người gọi) |
| API-05 | Thêm B làm thành viên tenant của A | B thấy resource đó |
| API-06 | CRUD SecRule (`/security/secrule(s)`) và trang console `security/sec-rule` | Tạo, xem, sửa, liệt kê và xoá đều chạy đúng. Trình soạn điều kiện tạo ra expression hợp lệ |
| API-07 | CRUD rate limit và ruleset (`/security/sec{ratelimit,ruleset}(s)`) cùng các trang console của chúng | Như API-06 |
| API-08 | Upload một CA certificate cho một resource | Được lưu dạng đã seal, không đọc được PEM trong bảng. Đọc lại qua API thì được |
| API-09 | Sửa một resource, rồi mở trang activity | Có một mục audit ghi người gọi và các trường đã thay đổi |
| API-10 | Gọi một endpoint không public mà không kèm token, rồi kèm một token đã hết hạn | `401` |
| API-11 | `POST /platform/edge/cluster` bằng super admin, rồi bằng admin của tenant | Lần đầu tạo được cluster, lần hai nhận `403`. Mọi user đã đăng nhập đều liệt kê được (`GET /platform/edge/clusters`) |
| API-12 | `PUT /platform/edge/route` cho một domain: target weighted tổng 90, rồi 100; sau đó `DELETE /platform/edge/cluster` của một cluster đang được trỏ tới | `400` với 90, route được lưu với 100; lệnh xoá bị từ chối khi route còn trỏ tới cluster |
| API-13 | `GET /platform/edge/nodes` và `POST /platform/edge/shell` bằng super admin, rồi bằng một member của tenant | Trả về các edge đang chạy, một URL và một ticket; member nhận `403`. Audit log có cả hai |
| API-14 | Dừng `szshell`, hoặc bỏ `SZ_SHELL_URI`, rồi mở shell | `503`; các endpoint khác vẫn chạy |

### EVT: event và analytics

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| EVT-01 | Edge chạy với `SZ_KAFKA_URI`; chạy lại SEC-01, SEC-05 và SEC-07, kèm một ít traffic bình thường | Message xuất hiện trên các topic `sentinez.event.http.*` (Kafka UI :8088) |
| EVT-02 | Collector đang chạy | Các dòng có trong `analytic.*.events`. Mỗi id có tiền tố là `SZ_ZONE` |
| EVT-03 | Các trang console `analytic/logs/sec-rule`, `sec-ruleset` và `sec-rate-limit` | Liệt kê các event của EVT-01. Top values và filter hoạt động |
| EVT-04 | Zoom histogram từ giờ xuống phút xuống giây | Các bucket khớp với số event ở mỗi độ phân giải |
| EVT-05 | Card latency upstream ở trang resource | Hiển thị latency upstream của EDG-01 |
| EVT-06 | Edge chỉ có `SZ_OTLP_EXTERNAL_URI` | Traffic log tới được OTLP collector |
| EVT-07 | Console `analytic/dashboards`: một dashboard có panel của từng loại, với khoảng thời gian từ 5 phút tới 30 ngày | Chart khớp với log cùng khoảng; không có metric P50, P95, P99 |
| EVT-08 | Đầu tháng (sau 02:00 UTC ngày 1), đã có event của tháng trước: chạy `szapiserver`, rồi khởi động lại | `analytic.recaps` có một dòng cho mỗi tenant có resource, và vẫn một dòng sau khi khởi động lại. Mỗi tenant có request nhận đúng một thông báo |
| EVT-09 | Console `analytic/recap`: mở trang, một tháng, rồi một năm đã kết thúc | 12 card tháng, rồi card năm. Số liệu tháng khớp với chart; tháng chưa có thì không mở được |

### CDT: centraldata

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| CDT-01 | Chạy centraldata qua mTLS và trỏ edge vào nó; tạo một SecRule cho domain trong control plane | Edge nạp setting từ các bảng được đồng bộ (xem các giới hạn ở 12.3) |
| CDT-02 | Một client không có certificate hợp lệ | Kết nối mTLS bị từ chối |

### UI: console

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| UI-01 | Mở mọi trang trong sidebar (`tests/e2e/screenshots.mjs` đi qua tất cả) | Không trang nào lỗi. Spinner của tab che mỗi lần chuyển tab |
| UI-02 | Chuyển qua lại giữa tiếng Việt và tiếng Anh | Mọi chuỗi hiển thị đều được dịch, không còn key thô |
| UI-03 | Dừng apiserver, rồi mở console | Đăng nhập bằng sample user vẫn được (proxy trả 502) |
| UI-04 | Màn hình mobile (375 px) | Sidebar thu gọn, không trang nào bị cuộn ngang |
| UI-05 | `ui/apps/web` (`pnpm build && pnpm start`) | Trang public hiển thị đúng, các trang docs hoạt động |
| UI-07 | Đăng nhập, chọn một tenant | Console mở `/d/console/home`. Ctrl+K / ⌘K mở ô tìm trang; các trang mở gần nhất nằm bên dưới |
| UI-06 | `/d/operations/edge` bằng `admin`, rồi bằng một member của tenant | Admin thấy "Thêm cluster" trên canvas (và ở màn hình trống) cùng nút route trên mỗi dòng domain; thêm cluster và đặt route thì canvas vẽ lại. Member không thấy cả hai |
| UI-08 | `/d/operations/shell` bằng `admin`: mở shell, đổi kích thước cửa sổ, Ctrl-C, dán, đổi theme, ngắt kết nối, mở lại; rồi đăng nhập bằng một member của tenant | Terminal theo kịp từng thao tác. Member không có nhóm Vận hành và bị trang từ chối |

### DPL: dataplane (Linux, quyền root)

| Id | Các bước | Kết quả mong đợi |
|---|---|---|
| DPL-01 | `sudo make -f hack/net/dev/Makefile setup && make sz.dataplane.run` | Các chương trình XDP và tcx được gắn vào bên trong netns `gateway` |
| DPL-02 | Gửi traffic từ netns `client` qua edge | Edge dùng socket cookie làm TCP conn id |
| DPL-03 | `make test.vm`, hoặc chạy các test kernel bằng `sudo` ([5.7](05-dataplane-ebpf.md#57-test)) | Đều pass, không test nào bị bỏ qua |
| DPL-04 | Chạy edge và dataplane trong netns `gateway`, đặt `SZ_DATAPLANE_URI` và cho `SZ_DATAPLANE_EDGE_PORT` bằng cổng của edge. Từ `client` tải file 100 MB qua HTTP/2, rồi qua HTTP/3 | Trong vòng một phút, trang metrics Ingress hiện số đó với nhãn "Lưu lượng mạng", mỗi lần hơn 100 MB một chút |
| DPL-05 | Tắt dataplane, tiếp tục duyệt web | Edge phục vụ như cũ và log rằng nó đang gọi lại |
| DPL-06 | Đặt `SZ_DATAPLANE_BLOCKLIST` là địa chỉ của `client`, rồi bỏ đi | Edge không trả lời, log của dataplane có event `blocked`; bỏ đi thì edge trả lời lại |
| DPL-07 | `SZ_DATAPLANE_FLOOD_CONNECTIONS=50`, rồi mở kết nối liên tục từ `client` | Trong vòng một giây kết nối bị timeout, có event `blocked` với cause `connections`; sau `SZ_DATAPLANE_FLOOD_BLOCK` có event `unblocked` |

## 14.4 Tiêu chí hoàn thành

- Mọi cổng A đều pass.
- Mọi test thủ công đều pass, trừ các mục được đánh dấu *đã biết* bên dưới.
  Một lỗi trùng với vấn đề đã biết ([12-known-issues.md](12-known-issues.md))
  chỉ được chấp nhận nếu changelog có ghi lại.
- Không bỏ sót mục mới nào của 12.2 (bảo mật) khỏi release notes.

Các kết quả *đã biết* của 0.0.1:

- Edge chạy đơn lẻ không nhận thay đổi từ control plane cho tới khi restart
  (12.3, #393).

## 14.5 Kết quả

Chép bảng này vào PR release. Đánh dấu mỗi dòng là pass, fail (kèm link
issue) hoặc n/a.

| Nhóm | Người test | Ngày | Commit | Kết quả | Ghi chú |
|---|---|---|---|---|---|
| A (cổng tự động) | | | | | |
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
