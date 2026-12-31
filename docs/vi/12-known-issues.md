# 12. Các vấn đề đã biết

Danh sách được tổng hợp khi đọc code tại commit `47e5f876`, rà lại tại
`d64307d3`, `83b43464` và, riêng edge, tại `0fe7512e` và `3f07f9f6`. Mỗi mục ghi rõ vị trí và hậu quả để dễ tạo issue. Mục đánh dấu
*(cần xác minh)* là suy luận từ code, chưa được chạy thử. Khi sửa xong, hãy
xoá mục tương ứng.

## 12.1 Lỗi logic (ảnh hưởng hành vi)

| # | Vị trí | Vấn đề |
|---|---|---|
| L30 ([#709](https://github.com/sentinez/sentinez/issues/709)) | [contrib/httphz/proxy/reverse_proxy.go](../../staging/src/github.com/sentinez/contrib/httphz/proxy/reverse_proxy.go) `NewReverseProxy` | Hertz: response không có điểm kết thúc vẫn giữ kết nối upstream sau khi client rời đi; loại không phải SSE còn bị đọc hết vào bộ nhớ |
| L31 ([#716](https://github.com/sentinez/sentinez/issues/716)) | [internal/dmz/dmzhttp/handlers/contents/caching.go](../../internal/dmz/dmzhttp/handlers/contents/caching.go) `makeKey` | Khoá CDN chỉ có dòng `Accept-Encoding` đầu tiên: client có thể nhận kiểu nén mà nó không đọc được |
| L32 ([#718](https://github.com/sentinez/sentinez/issues/718)) | [pkg/cluster/syncmap.go](../../pkg/cluster/syncmap.go) `write` | Setting trên 1 MiB chỉ có hiệu lực ở leader của zone: Olric từ chối, các edge khác giữ rule cũ |
| L33 ([#719](https://github.com/sentinez/sentinez/issues/719)) | [pkg/settingstore/dir.go](../../pkg/settingstore/dir.go) `list` | Một file không đọc được trong thư mục của `szctl` chặn mọi setting của `szctl`; chuỗi bắt đầu bằng `"? "` là đủ gây ra |
| L34 ([#720](https://github.com/sentinez/sentinez/issues/720)) | [pkg/apps/dataplane/meter.go](../../pkg/apps/dataplane/meter.go) `follow` | Quá khoảng 1450 kết nối mới mỗi giây thì `flows` đầy: các kết nối sau đó, của mọi tenant, không bao giờ được tính |
| L35 ([#721](https://github.com/sentinez/sentinez/issues/721)) | [pkg/apps/dataplane/meter.go](../../pkg/apps/dataplane/meter.go) `handOver` | Hai kết nối QUIC từ cùng một socket của client bị tính cho resource được báo sau cùng |
| L36 ([#722](https://github.com/sentinez/sentinez/issues/722)) | [pkg/apps/dataplane/meter.go](../../pkg/apps/dataplane/meter.go) `track` | Lưu lượng của kết nối mà edge không báo bị tính cho bên dùng cùng ip:port trước hoặc sau đó |
| L37 ([#723](https://github.com/sentinez/sentinez/issues/723)) | [pkg/apps/dataplane/firewall.go](../../pkg/apps/dataplane/firewall.go) `block` | Chặn `::/64` (từ `::/16` đến `::/80`) sẽ chặn toàn bộ IPv4 |
| L38 ([#725](https://github.com/sentinez/sentinez/issues/725)) | [defense/szscript/rule_cond.go](../../staging/src/github.com/sentinez/defense/szscript/rule_cond.go) `contains` | `ctx:ip():find(...)` và các điều kiện khác mà schema từ chối vẫn load được từ script hoặc `szctl`, rồi không bao giờ khớp |
| L39 ([#726](https://github.com/sentinez/sentinez/issues/726)) | [pkg/network/httpx/context.go](../../pkg/network/httpx/context.go) `Header` | std, quic: rule không thấy `Host`, `Transfer-Encoding` và `Trailer`; CRS 920180 báo trên mọi POST chunked qua HTTP/1.1 |
| L40 ([#729](https://github.com/sentinez/sentinez/issues/729)) | [internal/dmz/dmzhttp/memory/routes/routes.go](../../internal/dmz/dmzhttp/memory/routes/routes.go) `forward` | `$request_uri` là path đã rewrite trên std và quic, là URL đầy đủ trên Hertz |
| L41 ([#732](https://github.com/sentinez/sentinez/issues/732)) | [pkg/network/httpx/response.go](../../pkg/network/httpx/response.go) `WriteHeader` | std, quic: 1xx của origin làm mất các header response do edge đặt |
| L42 ([#733](https://github.com/sentinez/sentinez/issues/733)) | [core/szhttp/helper.go](../../staging/src/github.com/sentinez/core/szhttp/helper.go) `Cookie` | Một cookie sai định dạng che mất mọi cookie khác: không tìm thấy pass của challenge và vé của waiting room |
| L43 ([#734](https://github.com/sentinez/sentinez/issues/734)) | [internal/dmz/dmzhttp/memory/central.go](../../internal/dmz/dmzhttp/memory/central.go) `setting` | Script và ruleset mà resource trên console lấy từ `szctl` hoặc `proxy.yaml` không được cập nhật |
| L44 ([#735](https://github.com/sentinez/sentinez/issues/735)) | [internal/dmz/dmzhttp/memory/catalog.go](../../internal/dmz/dmzhttp/memory/catalog.go) `Catalog` | `szctl delete setting --wait` kết thúc khi các edge vẫn còn phục vụ setting đó |
| L45 ([#736](https://github.com/sentinez/sentinez/issues/736)) | [internal/dmz/dmzgrpc/api_put.go](../../internal/dmz/dmzgrpc/api_put.go) `prepare` | `PutSetting` nhận cả field mà edge không biết (lệch phiên bản) |
| L46 ([#738](https://github.com/sentinez/sentinez/issues/738)) | [pkg/apps/dataplane/firewall.go](../../pkg/apps/dataplane/firewall.go) `block` | `BlockIP` có thời hạn làm hết hiệu lực một mục của `SZ_DATAPLANE_BLOCKLIST` |
| L47 ([#739](https://github.com/sentinez/sentinez/issues/739)) | [defense/szscript/internal/sandbox/pattern.go](../../staging/src/github.com/sentinez/defense/szscript/internal/sandbox/pattern.go) | `%f` trong Lua pattern bị đọc là chữ f và không bao giờ khớp |
| L48 ([#740](https://github.com/sentinez/sentinez/issues/740)) | [docs/04-rule-engine.md](../../docs/vi/04-rule-engine.md) | Ví dụ ở mục "Lua rule scripts" bị từ chối khi load |

## 12.2 Bảo mật

| # | Vị trí | Vấn đề |
|---|---|---|
| S34 ([#672](https://github.com/sentinez/sentinez/issues/672)) | [pkg/apps/realtime/handlers/realtime.go](../../pkg/apps/realtime/handlers/realtime.go) `handle` | Gateway WebSocket không xác thực client: ngoài trình duyệt, ai tới được cổng này đều đọc được mọi tin nhắn và gửi tin dưới tên bất kỳ |
| S35 ([#701](https://github.com/sentinez/sentinez/issues/701)) | [pkg/network/httpx/std/deadline.go](../../pkg/network/httpx/std/deadline.go) `Read` | Qua HTTP/3, body dừng 30 giây sẽ lọt qua WAF, rule BODY và `ctx:body()`: chúng chỉ xét phần đã tới, còn upstream nhận đủ |
| S36 ([#702](https://github.com/sentinez/sentinez/issues/702)) | [internal/dmz/dmzhttp/handlers/contents/caching.go](../../internal/dmz/dmzhttp/handlers/contents/caching.go) `makeKey` | Khoá CDN thiếu body của `GET`, `X-Forwarded-Host` và `X-HTTP-Method-Override`: client đầu độc được cache nếu origin có đọc một trong số đó |
| S37 ([#703](https://github.com/sentinez/sentinez/issues/703)) | [common/szruntime/queue/queue.go](../../staging/src/github.com/sentinez/common/szruntime/queue/queue.go) `New` | Waiting room cấp phát `maxConcurrent` chỗ ngay khi load, không có giới hạn trên: một giá trị quá lớn của một tenant làm mọi edge hết bộ nhớ |
| S38 ([#704](https://github.com/sentinez/sentinez/issues/704)) | [controlplane/pkg/clients/clients.go](../../staging/src/github.com/sentinez/controlplane/pkg/clients/clients.go) `DialCentralData` | Một dòng trên 4 MiB, mà thành viên của tenant nào cũng lưu được, làm ngừng đồng bộ centraldata của mọi tenant |
| S39 ([#705](https://github.com/sentinez/sentinez/issues/705)) | [pkg/network/httpx/response.go](../../pkg/network/httpx/response.go) `send` | Không có thời hạn ghi (std, quic): client ngừng đọc sẽ giữ mọi kết nối tới upstream, các client khác bị treo |
| S40 ([#706](https://github.com/sentinez/sentinez/issues/706)) | [defense/szruleset/handlers.go](../../staging/src/github.com/sentinez/defense/szruleset/handlers.go) `processRequestBody` | Khi bật đọc body, CRS tốn khoảng 9 ms CPU cho mỗi KB body, và không gì dừng được: không có giới hạn thời gian, client rời đi cũng không dừng |
| S41 ([#707](https://github.com/sentinez/sentinez/issues/707)) | [defense/szcrs/waf_body.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_body.go) `_requestBodyRules` | Khi không bật `PROTOCOL_ENFORCEMENT`, phần sau 1000 tham số của body không có Content-Type không được kiểm tra; Hertz còn gửi nó đi như một form |
| S42 ([#708](https://github.com/sentinez/sentinez/issues/708)) | [contrib/httphz/proxy/reverse_proxy.go](../../staging/src/github.com/sentinez/contrib/httphz/proxy/reverse_proxy.go) `Serve` | Hertz: sau một `103` của origin hoặc `CONNECT` của client, khách này nhận response của khách khác |
| S43 ([#710](https://github.com/sentinez/sentinez/issues/710)) | [defense/szruleset/handlers.go](../../staging/src/github.com/sentinez/defense/szruleset/handlers.go) `writeRequestBody` | Coraza tạo một file tạm cho mỗi phần file của body multipart, không giới hạn |
| S44 ([#711](https://github.com/sentinez/sentinez/issues/711)) | [defense/szscript/program.go](../../staging/src/github.com/sentinez/defense/szscript/program.go) `Call` | 50 ms của hook script tính cả thời gian chờ body: client gửi chậm sẽ bỏ qua được hook, hoặc bị 503 |
| S45 ([#712](https://github.com/sentinez/sentinez/issues/712)) | [pkg/network/httpx/reverse_proxy.go](../../pkg/network/httpx/reverse_proxy.go) `Serve` | Upstream HTTP là chính edge gây vòng lặp không giới hạn |
| S46 ([#713](https://github.com/sentinez/sentinez/issues/713)) | [contrib/httphz/request_body.go](../../staging/src/github.com/sentinez/contrib/httphz/request_body.go) `cut` | Hertz: phần body chưa gửi đi bị đọc thành request tiếp theo |
| S47 ([#714](https://github.com/sentinez/sentinez/issues/714)) | [core/szhttp/path.go](../../staging/src/github.com/sentinez/core/szhttp/path.go) `dotSegment` | `/x/..;/admin` và `/x/..%5cadmin` lọt qua rule PATH; origin như Tomcat hay IIS có thể phục vụ `/admin` *(cần xác minh)* |
| S48 ([#715](https://github.com/sentinez/sentinez/issues/715)) | [pkg/network/httpx/quic/server.go](../../pkg/network/httpx/quic/server.go) `NewServer` | HTTP/3 không giới hạn thời gian chờ header của request: client giữ stream bao lâu cũng được |
| S49 ([#717](https://github.com/sentinez/sentinez/issues/717)) | [internal/dmz/dmzhttp/memory/sync.go](../../internal/dmz/dmzhttp/memory/sync.go) `applyCentral` | Tenant trên console chiếm được namespace mà `szctl` quản lý cho tenant khác, cùng script và ruleset của nó |
| S50 ([#724](https://github.com/sentinez/sentinez/issues/724)) | [bpf/sentinez/sz_security.h](../../staging/src/github.com/sentinez/bpf/sentinez/sz_security.h) `parse_transport` | Kết nối QUIC v2 không được tính vào `SZ_DATAPLANE_FLOOD_CONNECTIONS` |
| S51 ([#727](https://github.com/sentinez/sentinez/issues/727)) | [pkg/pools/exchange/exchange.go](../../pkg/pools/exchange/exchange.go) `SetResponseHeader` | Header response do script đặt theo request (origin của CORS) bị cache rồi trả cho client khác |
| S52 ([#728](https://github.com/sentinez/sentinez/issues/728)) | [internal/dmz/dmzhttp/handlers/contents/caching.go](../../internal/dmz/dmzhttp/handlers/contents/caching.go) `makeKey` | Khoá CDN không có namespace: domain chuyển sang tenant khác vẫn trả trang cũ trong cache tới 1 giờ |
| S53 ([#730](https://github.com/sentinez/sentinez/issues/730)) | [pkg/network/httpx/reverse_proxy.go](../../pkg/network/httpx/reverse_proxy.go) `Serve` | std, quic: mọi `Upgrade` đều được chuyển thẳng, không riêng websocket: request bên trong bỏ qua chain |
| S54 ([#731](https://github.com/sentinez/sentinez/issues/731)) | [contrib/httphz/server.go](../../staging/src/github.com/sentinez/contrib/httphz/server.go) `buildHandler` | Hertz: khoảng trắng trong `:method` hoặc `:path` của HTTP/2 được ghi nguyên vào dòng request gửi upstream |
| S55 ([#737](https://github.com/sentinez/sentinez/issues/737)) | [bpf/sentinez/sz_security.h](../../staging/src/github.com/sentinez/bpf/sentinez/sz_security.h) `parse_source` | Frame còn tag VLAN bỏ qua các mục chặn và giới hạn flood *(cần xác minh)* |

## 12.3 Chức năng chưa hoàn thiện

- [#393](https://github.com/sentinez/sentinez/issues/393) Edge chạy đơn lẻ không nhận được thay đổi từ control plane: thay
  đổi chỉ tới edge qua `szcentraldata`, do zone leader của edge chạy cluster
  theo dõi (cần Consul, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY`). Ngoài trường hợp
  đó, edge chỉ đọc `proxy.yaml` một lần lúc khởi động và không reload.
- [#398](https://github.com/sentinez/sentinez/issues/398) Zone leader ghi zone status
  (`sentinez/dmz/edge/zone/<zone>/status`) và theo dõi centraldata; chưa có
  gì đọc status.
- [#401](https://github.com/sentinez/sentinez/issues/401) `common/szstorage/dbx/platform/clickhouse` là package
  rỗng; `SZ_TIMESCALE_URI`, `SZ_CLICKHOUSE_URI` khai báo nhưng chưa dùng.
- [#405](https://github.com/sentinez/sentinez/issues/405) IAM: user đăng ký bằng passkey chưa thể thêm mật khẩu (chưa có RPC
  "link" cho `LOCAL`). Chiều ngược lại đã có: trang cài đặt tài khoản của
  console thêm được passkey (`PasskeyLink()`).
- [#521](https://github.com/sentinez/sentinez/issues/521) IAM: user không đổi được email. `UpdateUser` chỉ đổi tên user; đổi email
  cần gửi link xác nhận tới địa chỉ mới, rồi cập nhật user và các account của
  nó trong cùng một transaction.

## 12.4 Phát hành và công cụ

Các mục này được phát hiện khi chuẩn bị 0.0.1 ([13-release.md](13-release.md)).
R1 chặn việc release.

| # | Vị trí | Vấn đề |
|---|---|---|
| R1 ([#383](https://github.com/sentinez/sentinez/issues/383)) | `go.mod` của các module trong `staging/` | Các module require nhau ở `v0.0.1`, chưa được gắn tag. Go bỏ qua `replace` của dependency, nên `go get` các module này từ ngoài repo sẽ lỗi cho tới khi push các tag ở 13.2 |
| R4 ([#386](https://github.com/sentinez/sentinez/issues/386)) | `cmd/sz*/Makefile`, `sz.<svc>.image.build` | Image chỉ được gắn tag `$(TAG):latest`; tag version phải tự thêm bằng `docker tag` |
