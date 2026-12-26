# 12. Các vấn đề đã biết

Danh sách được tổng hợp khi đọc code tại commit `47e5f876`, rà lại tại
`d64307d3`, `83b43464` và, riêng edge, tại `0fe7512e`. Mỗi mục ghi rõ vị trí và hậu quả để dễ tạo issue. Mục đánh dấu
*(cần xác minh)* là suy luận từ code, chưa được chạy thử. Khi sửa xong, hãy
xoá mục tương ứng.

## 12.1 Lỗi logic (ảnh hưởng hành vi)

Mọi mục từng liệt kê ở đây đều đã được sửa.

## 12.2 Bảo mật

| # | Vị trí | Vấn đề |
|---|---|---|
| S34 ([#672](https://github.com/sentinez/sentinez/issues/672)) | [pkg/apps/gateway/realtime/handlers/realtime.go](../../pkg/apps/gateway/realtime/handlers/realtime.go) `handle` | Gateway WebSocket không xác thực client: ngoài trình duyệt, ai tới được cổng này đều đọc được mọi tin nhắn và gửi tin dưới tên bất kỳ |

## 12.3 Chức năng chưa hoàn thiện

- [#393](https://github.com/sentinez/sentinez/issues/393) Edge chạy đơn lẻ không nhận được thay đổi từ control plane: thay
  đổi chỉ tới edge qua `szcentraldata`, do zone leader của edge chạy cluster
  theo dõi (cần Consul, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY`). Ngoài trường hợp
  đó, edge chỉ đọc `proxy.yaml` một lần lúc khởi động và không reload.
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
