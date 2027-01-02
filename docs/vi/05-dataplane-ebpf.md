# 5. Dataplane eBPF (`szdataplane`)

Dataplane gắn các chương trình eBPF vào interface mạng nằm trước edge. Chúng
chặn gói tin của các mạng bị cấm và của flood trước khi kernel xử lý, và đếm byte của từng kết
nối tới edge; từ đó dataplane cộng ra băng thông của từng resource (domain).

| Đường dẫn | Vai trò |
|---|---|
| [bpf/sentinez/sz.c](../../staging/src/github.com/sentinez/bpf/sentinez/sz.c) | Các chương trình: `sz_main` (XDP), `sz_ingress` và `sz_egress` (tcx) |
| [bpf/sentinez/sz_monitor.h](../../staging/src/github.com/sentinez/bpf/sentinez/sz_monitor.h) | Đếm byte của các kết nối |
| [bpf/sentinez/sz_security.h](../../staging/src/github.com/sentinez/bpf/sentinez/sz_security.h) | Chặn các mạng, và các nguồn flood vào edge |
| `bpf/sentinez/sz_bpfe{l,b}.{go,o}` | Code Go + object sinh bởi `bpf2go` |
| [internal/dmz/dmztransport/](../../internal/dmz/dmztransport/) | `Context`: nạp object, gắn chúng, đọc ghi map |
| [pkg/apps/dataplane/](../../pkg/apps/dataplane/) | `Server`, meter (byte theo resource), firewall (các lần chặn và log), reporter (event) và handler của `DataPlaneService` |
| [pkg/apps/edge/flowtrack.go](../../pkg/apps/edge/flowtrack.go) | Phía edge: báo cho dataplane resource của từng kết nối |
| [hack/net/dev/Makefile](../../hack/net/dev/Makefile) | Dựng network namespace để thử nghiệm |

Cần Linux 6.6 trở lên (tcx) và quyền root.

Mũi tên đậm là gói tin của client, mũi tên mảnh là dữ liệu các chương trình và
service trao đổi với nhau:

```mermaid
flowchart TB
    client([Client])
    admin([Admin])
    subgraph node["Node edge"]
        subgraph kernel["Kernel, eBPF"]
            xdp["XDP sz_main<br/>bỏ gói bị chặn"]
            tin["tcx sz_ingress<br/>đếm byte vào"]
            tout["tcx sz_egress<br/>đếm byte ra"]
            blocks[("blocklist, allowlist<br/>bans, rates")]
            flows[("flows, pending")]
        end
        edge["szedge"]
        subgraph dp["szdataplane"]
            firewall["firewall"]
            meter["meter + reporter"]
        end
    end
    collector["szcollector"]
    db[("analytic.bandwidth.events")]
    charts["Biểu đồ băng thông"]
    logs["Log hệ thống"]

    client ==> xdp ==> tin ==> edge
    edge ==> tout ==> client
    xdp <--> blocks
    tin --> flows
    tout --> flows
    blocks <--> firewall
    flows <--> meter
    edge -- "TrackConnections" --> meter
    operator -- "BlockIP, UnblockIP<br/>ListBlockedIPs" --> firewall
    firewall -- "LOG_TYPE_IPBLOCK" --> logs
    meter -- "Kafka, mỗi 10 giây" --> collector --> db --> charts
```

## 5.1 Băng thông của một resource

```mermaid
sequenceDiagram
    participant C as Client
    participant K as Kernel (tcx, map)
    participant E as szedge
    participant D as szdataplane
    participant A as Kafka, szcollector

    C->>K: handshake
    K->>K: chưa biết kết nối: cộng vào pending
    K->>E: gói tin
    Note over E: handshake (TCP, QUIC)<br/>hoặc passthrough
    E-)D: TrackConnections: id, ip:port client, resource, tenant
    D->>K: Track: thêm kết nối vào flows
    K-->>D: số pending đang giữ của nó
    loop khi kết nối còn mở
        C->>K: gói tin
        K->>K: cộng byte vào flows
        K->>E: gói tin
        E->>K: gói tin trả lời
        K->>K: cộng byte vào flows
        K->>C: gói tin trả lời
    end
    loop mỗi 10 giây
        D->>K: đọc flows
        K-->>D: byte và gói của từng kết nối
        D->>D: cộng phần tăng theo resource và giao thức
        D-)A: sentinez.event.network.bandwidth
    end
    E-)D: TrackConnections: id của kết nối đã đóng
    D->>K: khi nó hết gói tin, xoá khỏi flows
    Note over A: analytic.bandwidth.events<br/>QueryChart<br/>EVENT_KIND_BANDWIDTH
```

Một kết nối chỉ chở một resource (edge trả `421` cho host khác với host lúc
handshake), nên không phải chia byte. Ngoại lệ duy nhất: một client có thể mở nhiều
kết nối QUIC từ cùng một UDP socket (trình duyệt không làm vậy), và địa chỉ của gói
tin không phân biệt được chúng. Khi đó lưu lượng của socket thuộc về kết nối mở
trước, và chuyển sang kết nối tiếp theo khi kết nối đó đóng. Cũng vậy khi một client
bỏ đi mà không đóng kết nối và client khác nhận được địa chỉ của nó: edge vẫn coi kết
nối đầu là đang mở cho tới khi nó hết idle timeout (30 s). Meter đếm theo connection id do edge cấp:
client QUIC đổi mạng thì được báo lại với cùng id và địa chỉ mới
([3.6](03-edge.md#băng-thông-của-các-kết-nối)).

Edge cũng báo khi kết nối đóng. Dataplane quên địa chỉ của nó sau khi không có gói
nào trong 5 s, vì kernel có thể còn đang gửi nốt những byte cuối, và muộn nhất là
sau 3 phút. Kết nối không được báo đóng (edge bản cũ, cuộc gọi bị đứt) được coi là
đã đóng sau 3 phút không có gói nào. Việc này được xét mỗi 10 s, nên `flows` đủ
chỗ cho khoảng 13000 kết nối mới mỗi giây. Khi map đầy, dataplane log "connections
not tracked", giữ lại các kết nối bị từ chối và thử lại mỗi 10 s: có chỗ là chúng
được đếm, kèm phần `pending` đang giữ.

Số đếm là kích thước gói IP ở cả hai chiều: gồm header IP, TCP/UDP, TLS và gói
gửi lại, không gồm header Ethernet. Gói được kernel gộp (GSO/GRO) tính đúng
bằng số gói thật trên đường truyền. Vì vậy số này cao hơn phần body HTTP trong
event ingress (`request_bytes`, `response_bytes`), và có cả domain
`PASSTHROUGH`, vốn không có event ingress.

Không tính vào resource nào (mỗi phút dataplane log tổng số, "bytes of no
known resource"):

- HTTP không TLS, và các handshake edge từ chối hoặc không hoàn tất;
- kết nối của setting không có resource id. Trong tối đa 3 phút, lưu lượng của
  chúng có thể bị tính vào một kết nối có cùng địa chỉ và cổng client, được báo
  ngay trước hoặc ngay sau đó;
- client đứng sau proxy hoặc SNAT nằm giữa dataplane và edge: hai bên phải
  thấy cùng địa chỉ và cổng của client (DNAT thì không sao);
- địa chỉ mà client QUIC đã rời đi trong vòng 5 giây, trước khi edge kịp báo;
- edge không đặt `SZ_DATAPLANE_URI`, hoặc không có dataplane trên đường đi.
  Mỗi node edge cần dataplane của mình: node nào thiếu thì domain bị đếm thiếu
  phần của node đó.

Edge không phụ thuộc vào dataplane: việc báo kết nối chạy ở goroutine riêng,
không kết nối nào phải chờ. Khi mất cuộc gọi, edge gọi lại (chờ tăng dần từ 1 s
đến 30 s) và báo lại mọi kết nối đang mở, nên dataplane khởi động lại vẫn đếm
tiếp được. Khi dừng, dataplane ghi phần `pending` đang giữ vào
`/run/sentinez/dataplane-<interface>.json`; lần chạy sau bắt đầu từ số đó nếu file
chưa quá 3 phút, rồi edge báo phần đó là của ai, kể cả khi client vừa đổi mạng.
Phần bị mất là những gì đi qua trong lúc dataplane tắt, và nếu nó bị giết
(`SIGKILL`, crash) thì cả phần chưa vào event nào. Khi chạy trong container, hãy
để `/run/sentinez` trên một volume.

## 5.2 Chặn IP

XDP bỏ gói tin trước khi kernel xử lý, nên chịu flood rất rẻ: khoảng 0,1 µs mỗi
gói. Nguồn bị chặn không tới được cổng nào của interface.

Cách `sz_main` quyết định với từng gói tin:

```mermaid
flowchart TD
    packet([Gói tin]) --> ip{{"IPv4 hoặc IPv6?"}}
    ip -- "không" --> pass(["XDP_PASS"])
    ip -- "có" --> allow{{"Nguồn trong allowlist?"}}
    allow -- "có" --> pass
    allow -- "không" --> block{{"Nguồn trong blocklist?"}}
    block -- "có" --> drop(["XDP_DROP, có đếm"])
    block -- "không" --> limits{{"Có đặt ngưỡng flood?"}}
    limits -- "không" --> pass
    limits -- "có" --> banned{{"Nguồn trong bans, còn hạn?"}}
    banned -- "có" --> drop
    banned -- "không" --> port{{"TCP hoặc UDP tới edge_port?"}}
    port -- "không" --> pass
    port -- "có" --> over{{"Vượt ngưỡng trong giây này?<br/>(rates)"}}
    over -- "không" --> pass
    over -- "có" --> ban["Thêm nguồn vào bans<br/>trong SZ_DATAPLANE_FLOOD_BLOCK"] --> drop
```

| Loại chặn | Do ai tạo | Kéo dài |
|---|---|---|
| Thủ công | `SZ_DATAPLANE_BLOCKLIST` | Suốt thời gian dataplane chạy với giá trị đó |
| Thủ công | `DataPlaneService.BlockIP`, chỉ operator | `duration_seconds`, hoặc tới khi `UnblockIP`; mất khi dataplane khởi động lại |
| Flood | Chương trình XDP, ngay ở gói vượt ngưỡng | `SZ_DATAPLANE_FLOOD_BLOCK` (60 s), rồi chặn tiếp nếu vẫn flood |

- Hỗ trợ IPv4 và IPv6, một địa chỉ hoặc một mạng: rộng nhất là `/8` với IPv4,
  `/16` với IPv6. Mạng IPv6 bao trùm `::ffff:0:0/96`, vd `::/64`, bị từ chối, cả
  trong `SZ_DATAPLANE_ALLOWLIST`: IPv4 được so khớp ở dạng đó, nên mạng này sẽ
  trùm lên toàn bộ IPv4.
- `BlockIP` với một mạng của `SZ_DATAPLANE_BLOCKLIST` chỉ đổi lý do, không đổi thời
  hạn. `UnblockIP` gỡ nó cho tới khi dataplane khởi động lại.
- `SZ_DATAPLANE_ALLOWLIST` thắng mọi loại chặn. Hãy đặt vào đó load balancer, hệ
  thống giám sát và các địa chỉ bạn dùng để quản trị máy.
- Ngưỡng flood tính theo từng nguồn, trong một giây:
  `SZ_DATAPLANE_FLOOD_PACKETS` gói tới cổng của edge,
  `SZ_DATAPLANE_FLOOD_CONNECTIONS` kết nối mới (TCP SYN, Initial của QUIC v1 hoặc
  v2). Một nguồn là một địa chỉ IPv4 hoặc một `/64` IPv6. Cả hai ngưỡng **mặc định
  tắt**. Một handshake QUIC tốn khoảng ba Initial (ClientHello có khoá hậu lượng tử
  không vừa một gói, sau đó là một ACK), nên ngưỡng 500 là khoảng 170 kết nối QUIC.
- `UnblockIP` gỡ được cả chặn do flood; `ListBlockedIPs` liệt kê tất cả kèm số
  gói đã chặn.

Chọn ngưỡng: một client upload 1 Gbit/s gửi khoảng 85.000 gói mỗi giây, và một
văn phòng hay nhà mạng di động có thể có rất nhiều người sau cùng một địa chỉ
IPv4. Hãy bắt đầu ở mức cao (`50000` gói, `500` kết nối), xem log rồi hạ dần.

Những gì cách này không chặn được:

- flood lớn hơn đường truyền: đường truyền đã đầy trước khi tới dataplane;
- rất nhiều nguồn mà mỗi nguồn đều ở dưới ngưỡng;
- địa chỉ nguồn giả mạo: gói SYN và UDP có thể mang địa chỉ của người khác, và
  người đó sẽ bị chặn oan. Nên để `SZ_DATAPLANE_FLOOD_BLOCK` ngắn, và bật SYN
  cookie của kernel (`net.ipv4.tcp_syncookies`);
- riêng các ngưỡng: IP fragment, IPv6 extension header và gói tới cổng khác
  không được đếm. Chặn thủ công thì vẫn bỏ các gói này;
- frame có hơn hai tag VLAN. Tối đa hai tag (802.1Q, 802.1ad) được bỏ qua để đọc địa
  chỉ, khi driver để nguyên chúng trong frame.

Rate limiter của một domain không chặn ở đây: client của nó vẫn có thể là khách
hợp lệ trên domain của tenant khác.

### Log

Mỗi lần chặn là một log hệ thống (stdout và `SZ_OTLP_INTERNAL_URI`) loại
`LOG_TYPE_IPBLOCK`:

```json
{"level":"INFO","message":"network: ip block","kind":"LOG_TYPE_IPBLOCK","event":{"action":"blocked","cause":"connections","cidr":"203.0.113.3/32","node":"gw-1","packets":69,"bytes":3748,"since":1798281075781,"until":1798281080781}}
```

| `action` | Khi nào | `packets`, `bytes` |
|---|---|---|
| `blocked` | Bắt đầu chặn (flood được đọc mỗi giây) | Số đã chặn tới lúc đó |
| `dropped` | Mỗi phút, nếu có chặn gói | Số đã chặn từ lần ghi trước |
| `unblocked` | Hết hạn hoặc được gỡ | Tổng số đã chặn |

`cause` là `manual` (kèm `by` và `reason`), `packets` hoặc `connections`. Không
log từng gói, và mỗi phút chỉ log riêng tối đa 100 nguồn flood, phần còn lại ghi
tổng số: không để chính log làm nốt việc của cuộc tấn công.

## 5.3 Chương trình eBPF

| Chương trình | Điểm gắn | Việc làm |
|---|---|---|
| `sz_main` | XDP | `XDP_DROP` nếu nguồn nằm trong `blocklist`, `bans` hoặc vượt ngưỡng flood, trừ khi có trong `allowlist` |
| `sz_ingress` | `tcx/ingress` | Đếm gói TCP/UDP tới `edge_port`, IPv4 và IPv6 |
| `sz_egress` | `tcx/egress` | Đếm gói đi từ `edge_port` |

| Map | Kiểu | Key → Value | Công dụng |
|---|---|---|---|
| `flows` | `HASH`, 262144 | `flow_key` (địa chỉ, cổng client, giao thức) → `flow_stats` (byte và gói, vào và ra) | Các kết nối đã biết resource. Chỉ Go thêm vào, nên flood không đẩy kết nối nào ra |
| `pending` | `LRU_HASH`, 65536 | như trên → `pending_flow` (`flow_stats`, lúc có gói cuối) | Các kết nối khác: phần đã chạy trước khi edge báo. Bị bỏ sau 3 phút không có gói nào: lúc đó địa chỉ có thể đã thuộc kết nối khác |
| `counters` | `PERCPU_ARRAY`, 2 | chỉ số → gói, byte | `0`: bị firewall chặn, `1`: đã đếm vào `pending` |
| `blocklist` | `LPM_TRIE`, 65536 | `{prefixlen, địa chỉ}` → gói, byte | Các mạng Go chặn, và số đã chặn của từng mạng |
| `allowlist` | `LPM_TRIE`, 1024 | như trên → `__u8` | Các mạng không bao giờ bị chặn |
| `bans` | `LRU_HASH`, 65536 | nguồn → từ lúc, tới lúc, lý do, gói, byte | Các nguồn flood, do XDP thêm |
| `rates` | `LRU_HASH`, 262144 | nguồn → số gói và kết nối trong giây | Số để so với ngưỡng flood |

Mọi map đều giữ địa chỉ 16 byte, IPv4 ở dạng `::ffff:a.b.c.d`. Map LRU bỏ mục cũ
nhất khi đầy: flood bằng địa chỉ giả mạo không làm đầy map nào. `flows` cũng vậy:
edge chỉ báo kết nối QUIC khi handshake đã xong.

`edge_port`, các ngưỡng flood và thời hạn của `pending` là hằng số được đặt trước khi nạp chương trình:
đổi giá trị thì phải khởi động lại.

Biên dịch lại, và bản có trace của macro `debug()` (`bpf_printk`, đọc bằng
target `tracing` bên dưới; mặc định tắt vì tốn chi phí trên mọi gói tin):

```sh
cd staging/src/github.com/sentinez/bpf/sentinez
go generate .                             # bpf2go Sz ./sz.c
BPF2GO_CFLAGS=-DSZ_DEBUG go generate .    # không commit bản này
```

Header libbpf/xdp-tools lấy từ submodule trong `bpf/_submodules`.

## 5.4 Phía Go

`dmztransport.NewContext(opts)` nạp object, `Attach(ifIndex)` gắn cả ba
chương trình (đủ hoặc không gắn gì), `Close` gỡ và dỡ chúng. Package không giữ
trạng thái global: `Context` thuộc về nơi tạo ra nó. Map không được pin, nên
các method chỉ dùng được trong tiến trình dataplane:

| Method | Mô tả |
|---|---|
| `Pending(visit)`, `Resume(flow, stats)` | Đọc `pending`, và nạp lại cho lần chạy sau của dataplane |
| `Track(flow) (Stats, error)` | Thêm kết nối vào `flows` và trả về số `pending` đang giữ của nó |
| `Lookup(flow)`, `Flows(visit)` | `Stats` của một kết nối, của tất cả |
| `Untrack(flow) error` | Bỏ kết nối |
| `Dropped()`, `Untracked()` | Hai ô của `counters` |
| `Block`, `Unblock`, `Blocks(visit)` | Các mạng trong `blocklist` |
| `Allow(network) error` | Thêm một mạng vào `allowlist` |
| `Bans(visit)`, `Unban(source)` | Các nguồn flood trong `bans` |

`dataplane.Server.Start` gắn chương trình vào `SZ_DATAPLANE_INTERFACE`, chạy
reporter, rồi phục vụ gRPC. `Stop` kết thúc các cuộc gọi, báo cáo chu kỳ cuối,
đẩy hết event sang Kafka, rồi gỡ chương trình.

Trừ `Status`, mọi lệnh gọi chỉ mở cho service (`internal: true`), với token
service mà dataplane kiểm tra bằng `SZ_SERVICE_KEY`. Edge gửi token của nó trong
`TrackConnections`. `BlockIP`, `UnblockIP` và `ListBlockedIPs` chỉ nhận token tên
`operator` (`szservicetoken -name operator`) và từ chối token của edge, vì edge
tiếp xúc với internet.

Edge và dataplane khác phiên bản vẫn chạy được với nhau: dataplane không biết
`closed_connection_ids` thì bỏ qua nó, và chờ 3 phút không có gói nào.

## 5.5 Cấu hình

| Service | Biến | Mặc định | Ý nghĩa |
|---|---|---|---|
| dataplane | `SZ_DATAPLANE_INTERFACE` | `veth0` | Interface để gắn chương trình |
| dataplane | `SZ_DATAPLANE_EDGE_PORT` | `443` | Cổng edge đang nghe. Phải trùng với cổng trong `SZ_ADDRESS` của edge, nếu không sẽ không đếm được gì |
| dataplane | `SZ_DATAPLANE_BLOCKLIST` | không có | Các mạng luôn bị chặn, CIDR hoặc IP cách nhau bằng dấu phẩy |
| dataplane | `SZ_DATAPLANE_ALLOWLIST` | không có | Các mạng không bao giờ bị chặn |
| dataplane | `SZ_DATAPLANE_FLOOD_PACKETS` | `0` | Số gói tối đa mỗi giây của một nguồn; 0: không giới hạn |
| dataplane | `SZ_DATAPLANE_FLOOD_CONNECTIONS` | `0` | Số kết nối mới tối đa mỗi giây của một nguồn; 0: không giới hạn |
| dataplane | `SZ_DATAPLANE_FLOOD_BLOCK` | `60` | Số giây chặn một nguồn flood, tối đa một ngày |
| dataplane | `SZ_KAFKA_URI` | không có | Nơi nhận event; để trống thì chỉ ghi ra log |
| dataplane | `SZ_SERVICE_KEY` | không có | Kiểm tra token của edge |
| edge | `SZ_DATAPLANE_URI` | không có | `http://host:port` hoặc `https://host:port` của dataplane; để trống là tắt |
| edge | `SZ_SERVICE_TOKEN` | không có | Tạo bằng `szservicetoken`, cũng là token dùng cho centraldata |
| cả hai | `SZ_TLS_CA`, `SZ_TLS_CERT`, `SZ_TLS_KEY` | không có | mTLS, bắt buộc với `https://`. Nên dùng, trừ khi cả hai chạy trên cùng một máy |

`SZ_SERVICE_TOKEN` cũng bật việc theo dõi centraldata: edge không có
centraldata sẽ log một lỗi về việc này, và vẫn chạy.

## 5.6 Môi trường netns để phát triển

`hack/net/dev/Makefile` (được `include` từ Makefile gốc):

```mermaid
flowchart LR
    subgraph client["netns client"]
        vc["veth-client<br/>203.0.113.2/24"]
    end
    subgraph gateway["netns gateway"]
        v0["veth0<br/>203.0.113.1/24<br/>XDP, tcx"]
        app["szedge, szdataplane"]
        up["dmz-uplink<br/>192.168.100.2/24"]
        v0 <--> app <--> up
    end
    subgraph host["máy host"]
        hu["host-uplink<br/>192.168.100.1/24"]
    end
    vc <-- "veth" --> v0
    up <-- "veth" --> hu
    hu -- "NAT" --> net(["Internet"])
```

| Target | Tác dụng |
|---|---|
| `setup` | `clean` + `create`: tạo netns, veth, IP, route mặc định, bật `ip_forward`, MASQUERADE |
| `shell-client` / `shell-gateway` | Mở shell trong netns |
| `test-public` | Từ client `curl http://203.0.113.1:7443` |
| `test-internet` | Từ gateway `curl -I https://google.com` |
| `status`, `clean`, `curl`, `tracing`, `tracing.debug` | Xem trạng thái, dọn dẹp, test, đọc trace eBPF |

Chạy dataplane trong netns gateway: `make sz.dataplane.run` (dùng `sudo ip
netns exec gateway`).

Edge phải chạy trong cùng netns đó, sau `veth0`. Mỗi bên đọc `.env` của mình:
đặt `SZ_DATAPLANE_EDGE_PORT` bằng cổng của edge (`7443` trong `.env.example`
của edge).

## 5.7 Test

Các test nạp chương trình vào kernel sẽ tự bỏ qua khi không có quyền root:

```sh
go test -c -o /tmp/transp.test ./internal/dmz/dmztransport
sudo /tmp/transp.test -test.v
```

Chúng chạy chương trình trên các gói tin dựng sẵn (`BPF_PROG_TEST_RUN`), và so
một lượt truyền TCP qua loopback với số liệu của chính kernel (`TCP_INFO`).

### Trong VM, không cần root

```sh
make test.vm    # hack/vm/run.sh, ba đến bốn phút
```

Lệnh này khởi động một VM bằng kernel của máy, chạy các test kernel trong đó, rồi
chạy edge và dataplane thật, có một router đứng giữa chúng và client, mỗi bên một
network namespace. Client tải dữ liệu qua edge và tự đếm gói tin của mình; nếu
dataplane đếm ra số byte khác thì lần chạy bị tính là lỗi:

| Kiểm tra | Kết quả mong đợi |
|---|---|
| HTTP/3 từ một mạng | Khớp từng byte |
| HTTP/3 qua IPv4 và IPv6, client đổi sang địa chỉ khác giữa chừng, vẫn mở hoặc đóng ngay | Khớp từng byte |
| HTTP/3 qua IPv4 và IPv6, dataplane khởi động lại sau khi client đổi mạng | Khớp, trừ vài gói ping trong lúc dataplane tắt |
| HTTP/2 qua IPv4 và IPv6 | Khớp từng byte với các gói thấy được ngay cạnh dataplane |
| HTTP/3 có client đổi mạng, và HTTP/2, trên mạng mất 2% số gói mỗi chiều và trễ 5 ms | Khớp từng byte với các gói thấy được ngay cạnh dataplane |
| Biểu đồ của console, sau khi mọi thứ chạy xong | Khớp từng byte với toàn bộ event của dataplane |

Trên mạng mất gói, client nhận ít hơn lượng edge đã gửi, và với TCP client không
thấy các gói gửi lại, nên dataplane được so với một bộ đếm gói trên router, ở đoạn
nối với dataplane. Các gói gửi lại cũng được tính, vì chúng có dùng băng thông.

Biểu đồ đi qua đúng đường thật: Kafka, `szcollector`, Timescale, rồi
`POST /analytic/chart/query` của `szapiserver`, đăng nhập bằng tài khoản admin.
Kafka và Timescale chạy trong VM từ các image của
`deploy/docker/docker-compose.yaml`.

Cần có `/dev/kvm`, `qemu-system-x86_64`, `busybox-static`, `iproute2`, `cpio`,
`zstd`, `openssl`, `squashfs-tools` và `docker` (chỉ để đọc image), 4 GB RAM, và Linux 6.6 trở lên trên amd64. Nếu chỉ root đọc
được kernel trong `/boot`, như trên Ubuntu, gói kernel được tải về một lần vào
`~/.cache/sentinez-vm`. Mạng mất gói cần module `sch_netem` của kernel đó. Đĩa của
hai image cũng được giữ ở đó, khoảng 550 MB. Chưa kiểm tra trình duyệt thật.
CI không chạy lệnh này.
