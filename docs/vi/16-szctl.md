# 16. Quản lý edge bằng `szctl`

`szctl` đọc và ghi setting của từng resource, từng tenant (nội dung của một
`proxy.yaml`) trên một edge hoặc các edge của một cụm, qua gRPC. Thay đổi có
hiệu lực mà không cần restart, và không mất khi restart.

| Phần | Vai trò |
|---|---|
| [integration/ctl](../../staging/src/github.com/sentinez/integration/ctl/) | Các lệnh |
| [cmd/szctl](../../cmd/szctl/main.go) | Binary |
| [common/szdef/proxyconfig](../../staging/src/github.com/sentinez/common/szdef/proxyconfig/) | Đọc và ghi YAML của một setting |
| [edge.proto](../../api/proto/sentinez/dmz/edge/v1/edge.proto) | Các RPC của `SentinezEdgeService` |
| [internal/dmz/dmzgrpc/api.go](../../internal/dmz/dmzgrpc/api.go) | Phần hiện thực của chúng |
| [pkg/settingstore](../../pkg/settingstore/) | Nơi lưu setting |
| [space/sources/managed.go](../../internal/dmz/dmzproxy/space/sources/managed.go) | Cách các edge nạp chúng |

## 16.1 Bắt đầu nhanh

Trên máy chạy một edge không có TLS (`make sz.edge.standalone`):

```sh
make sz.ctl.build
export PATH=$PWD/cmd/szctl/bin:$PATH
szctl status
szctl get settings
szctl apply -f cmd/szedge/v1/proxy.yaml --wait
szctl get secrules -r badcheese
```

Trên cụm của `deploy/docker/cluster`, nơi các edge dùng mTLS nội bộ:

```sh
make sz.ctl.cert                        # deploy/certs/internal/sentinez.szctl.pem
szctl --endpoints 127.0.0.1:8444,127.0.0.1:8445,127.0.0.1:8446 \
  --tls-ca deploy/certs/internal/ca.pem \
  --tls-cert deploy/certs/internal/sentinez.szctl.pem \
  --tls-key deploy/certs/internal/sentinez.szctl-key.pem status
```

Lưu endpoint, chứng chỉ và tenant thành một context, trong
`~/.config/szctl/config.yaml`; cờ thắng context:

```sh
szctl context set local --endpoints 127.0.0.1:8444 --tls-ca ... -t tnt_acme
szctl context use local
```

Context đặt với `--insecure` sẽ giữ cờ này, chỉ cho endpoint của chính nó: khi
đổi `--endpoints`, phải đặt lại cờ.

Lệnh đọc chuyển sang endpoint kế tiếp khi một edge không trả lời. Lệnh ghi thì
không: edge không trả lời có thể đã lưu xong.

## 16.2 Các lệnh

`<resource>` là id, namespace hoặc domain của resource.

| Lệnh | Tác dụng |
|---|---|
| `szctl status` | Từng endpoint: node, zone, đã sẵn sàng chưa |
| `szctl get settings [-t <tenant>]` | Các setting: nguồn, trạng thái, revision |
| `szctl get setting <resource> -o yaml` | Một setting, ở dạng `proxy.yaml` |
| `szctl apply -f <file> [--dry-run] [--wait]` | Lưu các setting của một file, cách nhau bằng `---`; `--wait` chờ mọi endpoint nạp xong |
| `szctl diff -f <file>` | Những gì `apply` sẽ thay đổi |
| `szctl edit setting <resource>` | Mở bằng `$EDITOR` rồi lưu |
| `szctl delete setting <resource>` | Xoá: bản của `proxy.yaml`, nếu có, được phục vụ trở lại. Xoá được cả bản đang bị database che |
| `szctl get <items> -r <resource>` | Các mục của một setting |
| `szctl set <item> -r <resource> -f <file>` | Thêm một mục, hoặc thay mục cùng id hay cùng tên |
| `szctl enable\|disable\|delete <item> <id\|name> -r <resource>` | Đổi một mục |

Các mục gồm `secrules`, `limiters`, `cdn`, `trafficrules`, `waitingrooms`,
`locations`, `scripts`, và mục đơn `ruleset`.

## 16.3 Setting đến từ đâu

Với mỗi namespace, nguồn cao nhất có setting sẽ được phục vụ:

| Nguồn | Ai ghi | `szctl` |
|---|---|---|
| `CENTRALDATA` | Console, trong database | Đọc được. Ghi thì lỗi: hãy sửa ở console |
| `CTL` | `szctl` | Đọc và ghi |
| `FILE` | `proxy.yaml` | Đọc được. Ghi sẽ lưu một bản sao thành `CTL` và bản này được phục vụ từ đó: sửa `proxy.yaml` cho namespace đó không còn tác dụng cho tới khi xoá bản sao |

Thứ tự này chỉ áp dụng trong cùng một tenant. Resource của console không bao
giờ chiếm namespace của setting `CTL` hoặc `FILE` thuộc `metadata.tenantId`
khác, cũng không lấy script và ruleset của nó: resource ở trạng thái `WAITING`
cho tới khi setting đó bị xoá, bất kể bên nào đến trước. Setting `FILE` không
có tenant, hoặc thuộc `tnt_default`, không của ai: console được chiếm.

Trạng thái là của edge được hỏi:

| Trạng thái | Ý nghĩa |
|---|---|
| `LOADED` | Đang phục vụ |
| `PENDING` | Đã lưu hoặc đã xoá, edge này chưa áp dụng |
| `SHADOWED` | Một nguồn cao hơn đang được phục vụ |
| `WAITING` | Resource khác đang giữ namespace hoặc domain, hoặc tenant [vượt hạn mức](03-edge.md#hạn-mức-của-một-tenant) |
| `REJECTED` | Nạp lỗi, kèm lý do; bản đang phục vụ trước đó được giữ. Cũng là setting mà kho không đọc được: `apply` lại hoặc xoá nó |

## 16.4 Một lần ghi tới các edge thế nào

```mermaid
sequenceDiagram
    participant C as szctl
    participant E as edge bất kỳ
    participant K as Consul
    participant L as leader của zone
    participant A as mọi edge
    C->>E: PutSetting(setting, expected_revision)
    E->>E: điền id, chuẩn hoá, build store, không swap
    E->>K: compare-and-swap sentinez/dmz/edge/settings/<resource id>
    E-->>C: revision
    K-->>L: blocking query: toàn bộ setting
    L->>A: synced map sentinez.dmz.edge.managed
    A->>A: build và swap store của namespace
```

- RPC chỉ ghi Consul và chỉ leader ghi synced map, nên hai lần ghi đồng thời
  không bao giờ để lại bản cũ trên các edge. Leader đưa lại toàn bộ setting
  mỗi 30s, thay cả những gì một leader cũ ghi muộn.
- `revision` là `ModifyIndex` của key, hoặc thời điểm ghi tính bằng mili-giây
  với thư mục `settings.d`: nó không bao giờ lùi, kể cả khi setting bị xoá rồi
  tạo lại. Ghi ở revision khác bản đang lưu thì
  lỗi `ABORTED`; các lệnh sửa một mục sẽ đọc lại setting và thử lại.
- Setting không nạp được (script, biểu thức hay upstream sai) bị từ chối trước
  khi lưu. Id của rule được suy ra từ tên, lần nào cũng giống nhau, nên apply
  một file hai lần không thay đổi gì.
- Setting có field mà edge không biết, do `szctl` mới hơn gửi, cũng bị từ
  chối: nâng cấp các edge trước.
- Setting vượt [hạn mức của tenant](03-edge.md#hạn-mức-của-một-tenant) trên
  edge trả lời cũng bị từ chối, với `RESOURCE_EXHAUSTED`.
- Setting được validate như setting của console. `proxy.yaml` thì không: một
  `proxyPass.server` có kèm cổng vẫn nạp được từ file, nhưng `szctl` từ chối.
- Setting đã xoá vẫn được liệt kê, không kèm revision, cho tới khi edge gỡ nó;
  `delete --wait` đợi việc này. Trong lúc đó không sửa được các mục của nó.
- Setting mà kho không đọc được, ví dụ file bị sửa tay, không chặn các setting
  khác: nó được ghi log, và các edge giữ bản đã nạp.
- Edge khi khởi động đọc kho một lần trước khi phục vụ.
- Khi zone chưa có leader (khoảng 30s sau crash), lần ghi đã được lưu nhưng
  chưa tới edge nào: `apply --wait` sẽ cho biết.
- Khi Consul không trả lời, các edge giữ những gì đang phục vụ, còn `szctl`
  báo lỗi.
- Không có `SZ_CONSUL_URI`, edge lưu setting ở thư mục `settings.d` cạnh
  `proxy.yaml`, mỗi resource một file. Trong container cần mount thư mục này,
  nếu không chúng mất theo container.

Mọi edge dùng chung một Consul nạp cùng bộ setting, bất kể zone, giống như key
`sentinez/proxy.yaml`. Consul lưu tối đa 512 KiB cho mỗi setting.

## 16.5 Quyền truy cập

- Service nghe ở `127.0.0.1:8443`; đổi bằng `SZ_EDGE_GRPC_ADDRESS`. Edge không
  khởi động nếu địa chỉ ngoài loopback mà không có `SZ_TLS_*`.
- Có `SZ_TLS_*` thì client phải đưa chứng chỉ của CA nội bộ. Chỉ chứng chỉ tên
  `sentinez.szctl` được làm mọi việc. Chứng chỉ tên `sentinez.apps.shell` đọc
  được setting và chạy thử (dry run), nhưng giá trị header gửi lên upstream bị
  thay bằng `REDACTED`: của `proxySetHeaders` và của traffic rule
  `MODIFY_HEADER`, không gồm nội dung trong script hay điều kiện. Chứng chỉ
  khác chỉ gọi được `Status`.
- Không có `SZ_TLS_*` thì mọi process trên máy đều quản lý được edge: chỉ dùng
  khi phát triển.
- Chứng chỉ của `szctl` quản lý mọi tenant, và log chỉ ghi tên chứng chỉ, không
  ghi người dùng. Không có danh sách thu hồi: chứng chỉ bị lộ vẫn dùng được cho
  tới khi hết hạn (365 ngày với `make sz.ctl.cert`) hoặc đổi CA.
- Setting trả về không kèm chứng chỉ, nhưng có các header đặt cho upstream, có
  thể chứa bí mật.
