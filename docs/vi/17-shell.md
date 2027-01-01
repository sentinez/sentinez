# 17. Shell trên edge

Super admin mở một terminal ngay trong console (Vận hành > Shell), gắn với một
edge đang chạy. Terminal có bash, `szctl` trỏ sẵn vào edge đó và `edge-curl`,
nằm trong một container tạo riêng cho nó và bị xoá khi đóng. Nó chỉ đọc, không
thay đổi gì trên edge; không có gì chạy trên máy của edge.

| Phần | Vai trò |
|---|---|
| [cmd/szshell/v1](../../cmd/szshell/v1/main.go) | Binary |
| [pkg/apps/shell](../../pkg/apps/shell/) | Service: gRPC cho API server, WebSocket cho trình duyệt |
| ↳ `nodes` | Các edge đã đăng ký trong Consul và có trả lời |
| ↳ `session` | Ticket, giới hạn và vòng đời của một shell |
| ↳ `sandbox` | Container của một shell, qua Docker API |
| ↳ `relay` | Thứ duy nhất shell tới được: edge của nó, chỉ đọc |
| [deploy/shell](../../deploy/shell/) | Image của sandbox |
| [deploy/docker/shell](../../deploy/docker/shell/docker-compose.yaml) | szshell chạy trong container |
| [shell.proto](../../api/proto/sentinez/apps/shell/v1/shell.proto) | `ShellService`, chỉ API server gọi |

## 17.1 Bắt đầu nhanh

Cần [gVisor](https://gvisor.dev/docs/user_guide/install/) đã cài vào Docker với
tên runtime `runsc`, Docker 28 trở lên, và ba edge của `deploy/docker/cluster`:

```sh
make sz.edge.cert sz.shell.cert sz.apiserver.cert   # deploy/certs/internal
make sz.shell.image.build               # sentinez/szshell, service
make sz.shell.sandbox.image.build       # sentinez/shell, sandbox
make compose.edge.up
make compose.shell.up
```

Không có gVisor, chỉ dành cho máy phát triển:
`make compose.shell.up SZ_SHELL_RUNTIME=runc`.

Sau đó khai báo cho API server trong `cmd/szapiserver/.env` rồi khởi động lại
nó:

```sh
SZ_SHELL_URI=https://127.0.0.1:9006
SZ_TLS_CA=deploy/certs/internal/ca.pem
SZ_TLS_CERT=deploy/certs/internal/sentinez.apps.apiserver.pem
SZ_TLS_KEY=deploy/certs/internal/sentinez.apps.apiserver-key.pem
```

Đăng nhập console bằng tài khoản super admin và mở Vận hành > Shell. Một edge
có trong danh sách khi nó có `SZ_CONSUL_URI` và `SZ_EDGE_ADVERTISE_ADDRESS`, là
`host:port` mà szshell dùng để tới gRPC service của edge.

Trong shell:

```sh
szctl status                            # edge này
szctl get settings                      # nó đang phục vụ gì
szctl get setting <resource> -o yaml
szctl diff -f <file>                    # một setting sẽ thay đổi gì
edge-curl <domain> [/path] [tuỳ chọn curl]  # một request tới edge này
```

`edge-curl` gửi request tới đúng edge này, bất kể DNS trỏ đi đâu. Nó kiểm tra
chứng chỉ như curl: thêm `-k` với chứng chỉ của CA riêng.

## 17.2 Một shell được mở thế nào

```mermaid
sequenceDiagram
    participant B as Console
    participant A as szapiserver
    participant S as szshell
    participant D as Docker
    participant E as edge được chọn
    B->>A: POST /platform/edge/shell {node}
    A->>A: có phải super admin? ghi audit log
    A->>S: OpenSession(node, user), mTLS
    S->>E: Status: có trả lời không?
    S-->>B: url và ticket, qua szapiserver
    B->>S: WebSocket, ticket trong message đầu tiên
    S->>D: tạo mạng và container của shell
    S->>S: relay của shell, chỉ tới edge này
    S-->>B: ready, rồi tới terminal
    Note over B,D: WebSocket đóng: container và mạng bị xoá
```

Ticket dùng được một lần, trong 30 giây. Nó không bao giờ nằm trên URL, vì
access log sẽ giữ lại.

Trên WebSocket (`/shell/ws`), message nhị phân là dữ liệu của terminal; message
văn bản là JSON: `auth` và `resize` từ trình duyệt, `ready` và `exit` (kèm lý
do) từ szshell.

## 17.3 Giới hạn và rào chắn

| Lớp | Rào chắn |
|---|---|
| Người dùng | `ROLE_SUPER_ADMIN` hoặc `SZ_ADMIN_USERNAME`, do API server kiểm tra. szshell chỉ nhận lời gọi mang chứng chỉ `sentinez.apps.apiserver` |
| Edge | Relay chỉ chuyển tiếp `Status`, `ListSettings`, `GetSetting` và dry run của `PutSetting`; edge kiểm tra lại đúng như vậy với chứng chỉ `sentinez.apps.shell`. Giá trị các header gửi upstream bị che thành `REDACTED` ([16.5](16-szctl.md#165-quyền-truy-cập)) |
| Bí mật | Không có gì trong container: chứng chỉ nằm lại ở szshell |
| Mạng | Mỗi shell một mạng riêng, không có đường ra: không Internet, không Consul, không edge hay shell khác. Container chỉ tới được relay, tên là `edge`: 8443 (gRPC) và 7443 (HTTPS) |
| Container | `runsc`, user 1000, root chỉ đọc, không capability, `no-new-privileges`, không mount gì từ máy chủ; `/home/shell` và `/tmp` nằm trong bộ nhớ, mỗi nơi 32 MB |
| Tài nguyên | 0,5 CPU, 256 MB bộ nhớ, 128 process |
| Thời gian | 1 giờ, hoặc 15 phút không gõ gì |
| Số lượng | 2 shell mỗi user, 20 mỗi szshell |
| WebSocket | Chỉ các origin của `SZ_CLIENT_ORIGIN`, 5 giây để gửi ticket, mỗi message tối đa 64 KiB |
| Dấu vết | Audit log ghi mỗi lần mở. Log của szshell ghi user, edge và từng lời gọi, kể cả lời gọi bị từ chối. Không ghi lại phím gõ |

Những gì còn sót khi szshell chết đột ngột được xoá khi nó khởi động lại, sau
đó cứ 5 phút một lần.

## 17.4 Cấu hình

| Biến | Của | Giá trị |
|---|---|---|
| `SZ_ADDRESS` | szshell | WebSocket cho trình duyệt |
| `SZ_SHELL_PUBLIC_URL` | szshell | Địa chỉ trình duyệt dùng để tới nó, `wss://host[:port]`; `ws://` chỉ với localhost |
| `SZ_CLIENT_ORIGIN` | szshell | Các origin của console. Không đặt: mọi trình duyệt bị từ chối |
| `SZ_SHELL_GRPC_ADDRESS` | szshell | gRPC service, mặc định `127.0.0.1:9006`. Ngoài loopback thì bắt buộc có `SZ_TLS_*` |
| `SZ_CONSUL_URI` | szshell | Nơi các edge đăng ký |
| `SZ_SHELL_IMAGE` | szshell | Image của sandbox. Không tự pull: phải có sẵn trên máy |
| `SZ_SHELL_RUNTIME` | szshell | Mặc định `runsc`. szshell không khởi động nếu Docker không có runtime này |
| `SZ_SHELL_CONTAINER` | szshell | Tên container của chính nó, để nối vào mạng của từng shell |
| `SZ_TLS_*` | szshell | Chứng chỉ `sentinez.apps.shell` |
| `SZ_SHELL_URI` | szapiserver | gRPC service của szshell. Không đặt: không có shell, phần còn lại vẫn chạy |
| `SZ_EDGE_ADVERTISE_ADDRESS` | từng edge | Đăng ký edge |

Khi chạy production:

- Cho szshell một máy riêng, không chung với edge hay database. Nó giữ socket
  của Docker, tức là có quyền root trên máy đó.
- Chạy nó trong container, có `SZ_SHELL_CONTAINER`. Chạy thẳng trên máy thì
  sandbox tới được các cổng đang mở của máy đó.
- Đặt trước `SZ_ADDRESS` một proxy có chứng chỉ của console và cho WebSocket đi
  qua.
- Giữ nguyên `runsc`. `runc` dùng chung kernel của máy với những gì người dùng
  chạy.

## 17.5 Giới hạn đã biết

- **Super admin của bất kỳ tenant nào cũng đọc được setting của mọi tenant**
  trên edge. Đừng cấp `ROLE_SUPER_ADMIN` cho khách hàng.
- Thu hồi role không cắt shell đang mở; shell đó tự hết trong vòng một giờ.
- Không có home được lưu lại và không quay lại được shell cũ: mất mạng thì mở
  shell mới.
- Shell không cho xem log hay metrics của edge.
- Edge không có Consul thì không có trong danh sách.
- Sandbox mới được kiểm thử với `runc`. Bài kiểm thử với `runsc` là cùng một bộ
  (`SHELL_TEST_RUNTIME=runsc`, xem [README](../../cmd/szshell/v1/README)): hãy
  chạy trên máy của szshell trước khi mở cho người dùng. CI không chạy bộ nào.

## 17.6 Khi gặp lỗi

| Hiện tượng | Nguyên nhân |
|---|---|
| `docker has no runtime "runsc"`, szshell dừng | Docker chưa có gVisor |
| `image "sentinez/shell:latest"`, szshell dừng | Chạy `make sz.shell.sandbox.image.build` trên máy đó |
| Danh sách không có edge nào | Chưa đặt `SZ_EDGE_ADVERTISE_ADDRESS`, hoặc szshell không tới được địa chỉ đó; log của szshell nêu tên các edge không trả lời |
| Có danh sách nhưng shell không mở | Trình duyệt không tới được `SZ_SHELL_PUBLIC_URL`, hoặc origin không có trong `SZ_CLIENT_ORIGIN` |
| `too many shells are open` | User này đã mở hai shell, hoặc tổng cộng đã 20 |
| `PermissionDenied: the shell only reads the edge` | `szctl apply`, `set` hoặc `delete`: hãy đổi setting trong console |
