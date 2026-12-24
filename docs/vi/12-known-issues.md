# 12. Các vấn đề đã biết

Danh sách được tổng hợp khi đọc code tại commit `47e5f876`, rà lại tại
`d64307d3`, `83b43464` và, riêng edge, tại `0fe7512e`. Mỗi mục ghi rõ vị trí và hậu quả để dễ tạo issue. Mục đánh dấu
*(cần xác minh)* là suy luận từ code, chưa được chạy thử. Khi sửa xong, hãy
xoá mục tương ứng.

## 12.1 Lỗi logic (ảnh hưởng hành vi)

| # | Vị trí | Vấn đề |
|---|---|---|
| L1 ([#395](https://github.com/sentinez/sentinez/issues/395)) | [controlplane/pkg/schema](../../staging/src/github.com/sentinez/controlplane/pkg/schema/) từ `28dd2173` *(cần xác minh)* | Cột timestamp của các bảng iam, tenant, security và activities đã đổi tên (`created_at` → `metadata_created_at` / `owner_created_at`) và `security.secrules.action` đổi từ `JSONB` sang `TEXT`, nhưng sync schema không bao giờ đổi tên/đổi kiểu cột: với database tạo từ trước, scanner được sinh sẽ select cột không tồn tại. Xoá bảng (dev) hoặc migrate tay |
| L2 ([#432](https://github.com/sentinez/sentinez/issues/432)) | [comms handler](../../staging/src/github.com/sentinez/controlplane/apps/comms/v1/handler/comms.go) | Stream notification chỉ xác định tenant của caller một lần, lúc mở: user bị xoá khỏi tenant vẫn nhận notification của nó cho tới khi stream kết nối lại, user mới thêm vào thì chưa nhận cho tới lúc đó |
| L3 ([#462](https://github.com/sentinez/sentinez/issues/462)) | [recept package-search.tsx](../../ui/apps/recept/src/components/package-search.tsx) | `kind in KINDS` chấp nhận cả các key của `Object.prototype`: `/search?kind=constructor` làm hỏng trang tìm |
| L4 ([#463](https://github.com/sentinez/sentinez/issues/463)) | recept `pages/pkg/[...path].astro` | Section, nhóm kind và rule dùng chung một không gian id: rule trùng tên với section hay kind sinh ra anchor id trùng |
| L10 ([#582](https://github.com/sentinez/sentinez/issues/582)) | [internal/sentinezhttp/memory/certificates.go](../../internal/sentinezhttp/memory/certificates.go) `buildCertificate` | Cert được so với namespace thay vì domain: cả setting bị từ chối |
| L11 ([#583](https://github.com/sentinez/sentinez/issues/583)) | [internal/sentinezhttp/memory/central.go](../../internal/sentinezhttp/memory/central.go) `liveResource` | Trạng thái resource bị bỏ qua: resource đã tắt vẫn được phục vụ |
| L12 ([#586](https://github.com/sentinez/sentinez/issues/586)) | [internal/sentinezhttp/memory/load.go](../../internal/sentinezhttp/memory/load.go) `load` | Claim bị từ chối khi resource cũ còn giữ domain không bao giờ được thử lại |
| L13 ([#587](https://github.com/sentinez/sentinez/issues/587)) | [defense/szcrypto/certs/certs.go](../../staging/src/github.com/sentinez/defense/szcrypto/certs/certs.go) `pick` | Cert hợp lệ đầu tiên được giữ cả sau khi hết hạn, dù đã có cert gia hạn |
| L14 ([#588](https://github.com/sentinez/sentinez/issues/588)) | [internal/sentinezhttp/memory/load.go](../../internal/sentinezhttp/memory/load.go) `build` | Khi cert hết hạn, mọi thay đổi của resource (kể cả rule chặn) không được áp dụng |
| L15 ([#589](https://github.com/sentinez/sentinez/issues/589)) | [internal/sentinezhttp/memory/central.go](../../internal/sentinezhttp/memory/central.go) `setting` | Sink lấy kết quả cũ của chính nó làm nền: ruleset đã xoá không bao giờ mất |
| L16 ([#591](https://github.com/sentinez/sentinez/issues/591)) | [internal/sentinezhttp/memory/secrulesets/secrulesets.go](../../internal/sentinezhttp/memory/secrulesets/secrulesets.go) `crsMap` | Không đặt phiên bản CRS (mặc định của console) thành lỗi thay vì dùng bản mới nhất |
| L17 ([#592](https://github.com/sentinez/sentinez/issues/592)) | [defense/szcrs/waf_setting.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_setting.go) `thresholdVars` | Ngưỡng 0 thực tế là 10 cho inbound, proto và console ghi là 5 |
| L18 ([#593](https://github.com/sentinez/sentinez/issues/593)) | [defense/szcrs/waf_setting.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_setting.go) `setupDirectives` | Các nhóm rule response bật được nhưng không bao giờ thấy body |
| L19 ([#594](https://github.com/sentinez/sentinez/issues/594)) | [defense/szrule/rule_match.go](../../staging/src/github.com/sentinez/defense/szrule/rule_match.go) `matchSourceQuery` | Khoá `query` và `header` mang nghĩa kiểm tra tồn tại, nên rule trên tham số cùng tên không khớp |
| L20 ([#595](https://github.com/sentinez/sentinez/issues/595)) | [pkg/network/httpx/context.go](../../pkg/network/httpx/context.go) `HasHeader` | Rule kiểm tra tồn tại trên `x-debug` hay `X-API-Key` không bao giờ khớp |
| L21 ([#597](https://github.com/sentinez/sentinez/issues/597)) | [defense/szrule/rule_match.go](../../staging/src/github.com/sentinez/defense/szrule/rule_match.go) `matchIP` | IPv6 viết không chuẩn hoặc prefix IPv4-mapped không bao giờ khớp |
| L22 ([#600](https://github.com/sentinez/sentinez/issues/600)) | [pkg/network/httpx/quic/server.go](../../pkg/network/httpx/quic/server.go) `serve`, `Shutdown` | Mỗi lần khởi động lại, engine mặc định cắt request TCP đang chạy; bộ xuất log đóng trước server |
| L23 ([#601](https://github.com/sentinez/sentinez/issues/601)) | [core/szgrpc/grpc.go](../../staging/src/github.com/sentinez/core/szgrpc/grpc.go) `Shutdown` | `GracefulStop` không có giới hạn: một lời gọi treo ở :8443 làm edge không dừng được |
| L24 ([#604](https://github.com/sentinez/sentinez/issues/604)) | [internal/sentinezhttp/memory/central.go](../../internal/sentinezhttp/memory/central.go) `Replace`, `Apply` | Một row có kiểu lạ làm hỏng cả snapshot, lặp lại mãi |
| L25 ([#605](https://github.com/sentinez/sentinez/issues/605)) | [internal/sentinezhttp/handlers/contents/caching.go](../../internal/sentinezhttp/handlers/contents/caching.go) `logMatched` | Event MISS và BYPASS mang domain và path của upstream |
| L26 ([#607](https://github.com/sentinez/sentinez/issues/607)) | [internal/sentinezhttp/memory/limiters.go](../../internal/sentinezhttp/memory/limiters.go) `newLimiterEntry` | `timeWindow: 0s` trong `proxy.yaml` vẫn nạp được, rồi chia cho 0 ở mỗi request |
| L27 ([#608](https://github.com/sentinez/sentinez/issues/608)) | [pkg/network/altsvc.go](../../pkg/network/altsvc.go) `RoundTrip` | POST có thể chạy hai lần, và một request bị huỷ làm tắt HTTP/3 của upstream đó |
| L28 ([#610](https://github.com/sentinez/sentinez/issues/610)) | [pkg/apps/dmz/edge/centraldata.go](../../pkg/apps/dmz/edge/centraldata.go) `followCentralData` | Setting không được chặn theo term của leader *(cần xác minh)* |
| L29 ([#611](https://github.com/sentinez/sentinez/issues/611)) | [pkg/apps/dmz/edge/sentinez_edge.go](../../pkg/apps/dmz/edge/sentinez_edge.go) `Shutdown` | Engine nil gây panic và che lỗi cấu hình đã chặn khởi động |

## 12.2 Bảo mật

| # | Vị trí | Vấn đề |
|---|---|---|
| S6 ([#390](https://github.com/sentinez/sentinez/issues/390)) | [pkg/network/httpx/context.go](../../pkg/network/httpx/context.go), WebSocket realtime | `CheckOrigin` luôn `true` |
| S8 ([#464](https://github.com/sentinez/sentinez/issues/464)) | [recept lib/pkg.ts](../../ui/apps/recept/src/lib/pkg.ts) | Doc của package được `marked` render và chèn bằng `set:html`, HTML thô đi thẳng qua: comment trong một file của `pkg/` có thể đặt markup sống (script) lên trang package |
| S13 ([#572](https://github.com/sentinez/sentinez/issues/572)) | [contrib/httphz/request_context.go](../../staging/src/github.com/sentinez/contrib/httphz/request_context.go) `Path` | Chỉ Hertz: rule theo PATH so path thô, `/%61dmin` và `//admin` lọt qua rule chặn `/admin` |
| S14 ([#573](https://github.com/sentinez/sentinez/issues/573)) | [controlplane/apps/platform/v1/service/service.go](../../staging/src/github.com/sentinez/controlplane/apps/platform/v1/service/service.go) `claimDomain` | Resource không có namespace nhận được `<other>.<SZ_EDGE_DOMAIN>` và lấy traffic của tenant đó |
| S15 ([#574](https://github.com/sentinez/sentinez/issues/574)) | [pkg/network/httpx/context.go](../../pkg/network/httpx/context.go) `Path` | std/quic: `/x/%2e%2e/admin` và `/%2Fadmin` lọt qua rule và routing của `/admin` |
| S16 ([#575](https://github.com/sentinez/sentinez/issues/575)) | [defense/szruleset/handlers.go](../../staging/src/github.com/sentinez/defense/szruleset/handlers.go) `processRequestConnection` | Coraza v3.8.1 bỏ qua phần query sau `#` thô, còn upstream thì không |
| S17 ([#576](https://github.com/sentinez/sentinez/issues/576)) | [pkg/network/httpx/request.go](../../pkg/network/httpx/request.go) `queryValue` | Điều kiện query/header chỉ xem giá trị đầu và bỏ qua cặp có `;` hoặc escape hỏng |
| S18 ([#577](https://github.com/sentinez/sentinez/issues/577)) | [internal/sentinezhttp/handlers/contents/caching.go](../../internal/sentinezhttp/handlers/contents/caching.go) `makeKey` | Response thay đổi theo traffic rule được cache dưới cùng một khoá |
| S19 ([#578](https://github.com/sentinez/sentinez/issues/578)) | [defense/szcrs/waf_loader.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_loader.go) `setupDirectives` | Không có rule cho `REQBODY_ERROR`: multipart hỏng tới upstream mà không được kiểm tra |
| S20 ([#579](https://github.com/sentinez/sentinez/issues/579)) | [defense/szscript/internal/sandbox/sandbox.go](../../staging/src/github.com/sentinez/defense/szscript/internal/sandbox/sandbox.go) `NewState` | Lua pattern trên body vài MB làm tràn stack Go và dừng process; chậm hơn thì hết giờ và request được cho qua |
| S21 ([#580](https://github.com/sentinez/sentinez/issues/580)) | [contrib/httphz/request_context.go](../../staging/src/github.com/sentinez/contrib/httphz/request_context.go) `ServerName` | Hertz qua h2: không kiểm tra SNI/Host, tenant này ghi được vào cache CDN của tenant khác |
| S22 ([#581](https://github.com/sentinez/sentinez/issues/581)) | [contrib/httphz/request_context.go](../../staging/src/github.com/sentinez/contrib/httphz/request_context.go) `Body` | Chỉ Hertz: `Body()` bỏ qua `BodyLimit`, client quyết định lượng bộ nhớ đệm |
| S23 ([#584](https://github.com/sentinez/sentinez/issues/584)) | [pkg/network/passthrough.go](../../pkg/network/passthrough.go) `passthrough` | Upstream passthrough trỏ về chính edge tạo vòng lặp tới khi hết file descriptor |
| S24 ([#585](https://github.com/sentinez/sentinez/issues/585)) | [pkg/network/transporter.go](../../pkg/network/transporter.go) `StandardTransporter` | SSRF: upstream có thể trỏ vào máy chạy edge, mạng riêng hoặc metadata service |
| S25 ([#590](https://github.com/sentinez/sentinez/issues/590)) | [defense/szcrs/waf_expr.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_expr.go) `ipLink`, `valueLink` | Danh sách exclusion quá dài làm dừng parse SecLang mà không báo lỗi: không rule CRS nào được nạp |
| S26 ([#596](https://github.com/sentinez/sentinez/issues/596)) | [defense/szrule/rule_match.go](../../staging/src/github.com/sentinez/defense/szrule/rule_match.go) `matchSourceHost` | Hoa thường, cổng hoặc dấu chấm cuối của Host né được rule HOST |
| S27 ([#598](https://github.com/sentinez/sentinez/issues/598)) | [pkg/network/httpx/reverse_proxy.go](../../pkg/network/httpx/reverse_proxy.go) `NewReverseProxy` | `Connection: X-Real-Ip` xoá các header edge đặt cho upstream |
| S28 ([#599](https://github.com/sentinez/sentinez/issues/599)) | [contrib/httphz/proxy/ws_reverse_proxy.go](../../staging/src/github.com/sentinez/contrib/httphz/proxy/ws_reverse_proxy.go) | Chỉ Hertz: giả được địa chỉ client, kết nối upstream không được đóng |
| S29 ([#602](https://github.com/sentinez/sentinez/issues/602)) | [pkg/szmsg/platform/kafka/kafka.go](../../staging/src/github.com/sentinez/pkg/szmsg/platform/kafka/kafka.go) `NewProducer` | Khi Kafka ngừng, event được giữ theo số lượng chứ không theo byte; event quá 1 MB bị bỏ âm thầm |
| S30 ([#603](https://github.com/sentinez/sentinez/issues/603)) | [internal/sentinezhttp/memory/proxies.go](../../internal/sentinezhttp/memory/proxies.go) `upstreamServers` | Một server dùng cả HTTP và HTTPS: mọi location dùng giao thức đầu tiên |
| S31 ([#606](https://github.com/sentinez/sentinez/issues/606)) | [defense/szcrs/waf_expr.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_expr.go) `stringLink` | `%0A` trong path làm request khớp exclusion neo bằng `^` |
| S32 ([#609](https://github.com/sentinez/sentinez/issues/609)) | [internal/sentinezhttp/handlers/routing/standard.go](../../internal/sentinezhttp/handlers/routing/standard.go) | Path đã decode được ghi log không escape: `%0a` tạo dòng log giả |
| S33 ([#612](https://github.com/sentinez/sentinez/issues/612)) | [pkg/network/wsz/manager.go](../../pkg/network/wsz/manager.go) | Kết nối được định danh bằng id do client chọn, nên client này thay được client khác |

## 12.3 Chức năng chưa hoàn thiện

- [#393](https://github.com/sentinez/sentinez/issues/393) Edge chạy đơn lẻ không nhận được thay đổi từ control plane: thay
  đổi chỉ tới edge qua `szcentraldata`, do zone leader của edge chạy cluster
  theo dõi (cần Consul, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY`). Ngoài trường hợp
  đó, edge chỉ đọc `proxy.yaml` một lần lúc khởi động và không reload.
- [#395](https://github.com/sentinez/sentinez/issues/395) Database cũ vẫn giữ index đơn `resource_id` dư thừa: index phức hợp
  `(resource_id, <time>)` đã được thêm cho mọi bảng event, nhưng sync schema
  không bao giờ xoá index (cùng nguyên nhân với L1: không có migration).
- [#396](https://github.com/sentinez/sentinez/issues/396) [deploy/docker/docker-compose.yaml](../../deploy/docker/docker-compose.yaml)
  tạo các topic event với 3 partition và tắt tự tạo topic, nên
  `DefaultTopicPartitions` (6) của producer không bao giờ có tác dụng trong
  môi trường đó.
- [#398](https://github.com/sentinez/sentinez/issues/398) Zone leader ghi zone status
  (`sentinez/dmz/edge/zone/<zone>/status`) và theo dõi centraldata; chưa có
  gì đọc status.
- [#401](https://github.com/sentinez/sentinez/issues/401) `pkg/szstorage/dbx/platform/clickhouse` là package
  rỗng; `SZ_TIMESCALE_URI`, `SZ_CLICKHOUSE_URI` khai báo nhưng chưa dùng.
- [#402](https://github.com/sentinez/sentinez/issues/402) `DataPlaneService` chưa có handler.
- [#403](https://github.com/sentinez/sentinez/issues/403) `wsz.WebSocket.Shutdown` là no-op (`httpx/std.Shutdown` chỉ là
  placeholder).
- [#405](https://github.com/sentinez/sentinez/issues/405) IAM: user đăng ký bằng passkey chưa thể thêm mật khẩu (chưa có RPC
  "link" cho `LOCAL`). Console có `PasskeyLink()` trong
  `lib/api/iam/passkey.ts` nhưng chưa trang nào gọi.
- [#521](https://github.com/sentinez/sentinez/issues/521) IAM: user không đổi được email. `UpdateUser` chỉ đổi tên user; đổi email
  cần gửi link xác nhận tới địa chỉ mới, rồi cập nhật user và các account của
  nó trong cùng một transaction.

## 12.4 Phát hành và công cụ

Các mục này được phát hiện khi chuẩn bị 0.0.1 ([13-release.md](13-release.md)).
R1 chặn việc release.

| # | Vị trí | Vấn đề |
|---|---|---|
| R1 ([#383](https://github.com/sentinez/sentinez/issues/383)) | `go.mod` của `core`, `defense`, `pkg`, `controlplane`, `contrib/httphz`, `tools` | Các module require `sentinez/api v0.0.0`, pseudo-version rỗng `v0.0.0-00010101000000-…` của `contrib/pkg` và `pkg`, hoặc pseudo-version của commit trong monorepo. Go bỏ qua `replace` của dependency, nên `go get` các module này từ ngoài repo sẽ lỗi. Trước khi gắn tag, phải đổi các require sang version release (13.2) |
| R4 ([#386](https://github.com/sentinez/sentinez/issues/386)) | `cmd/sz*/Makefile`, `sz.<svc>.image.build` | Image chỉ được gắn tag `$(TAG):latest`; tag version phải tự thêm bằng `docker tag` |
| R5 ([#387](https://github.com/sentinez/sentinez/issues/387)) | [hack/gomodules.sh](../../hack/gomodules.sh) | `bpf` được publish nhưng không có trong danh sách, nên lint, `go mod tidy`, test, CI và `make release.check` đều bỏ qua nó (`integration` đã có trong danh sách) |
