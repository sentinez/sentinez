# 4. Rule engine & WAF

Sentinéz có hai cơ chế lọc request độc lập:

1. **SecRule / CDN rule** — expression do người dùng định nghĩa, đánh giá bởi
   `defense/szrule` (nhanh, không phụ thuộc thư viện ngoài).
2. **Rulesets (WAF)** — OWASP Core Rule Set chạy trên Coraza, nạp từ code Go
   sinh sẵn trong `defense/szmodsec/gen`.

## 4.1 Mô hình expression

Định nghĩa trong
[types/security/v1/rule.proto](../../api/proto/sentinez/types/security/v1/rule.proto):

```mermaid
flowchart TB
    expr["Expression"]
    expr -- "or_condition[]:<br/>một nhóm khớp (OR)" --> group["AndCondition<br/>khớp khi cả ba phần dưới khớp"]
    group --> rules["rules[]<br/>mọi rule khớp (AND)"]
    group --> or["or_condition[]<br/>một nhóm khớp (OR)"]
    group --> and["and_condition[]<br/>mọi nhóm khớp (AND)"]
    rules --> cond["Rule.condition<br/>source, key, operator, value"]
    or -. "lồng nhau" .-> group
    and -. "lồng nhau" .-> group
```

Ngữ nghĩa ([defense/szrule/rule_expr.go](../../staging/src/github.com/sentinez/defense/szrule/rule_expr.go)):

- `execOrCond(nil) == true` — expression rỗng **luôn khớp**.
- Một `AndCondition` khớp khi mọi `rules` khớp **và** `or_condition` con (nếu
  có) khớp **và** mọi phần tử của `and_condition` khớp (mỗi phần tử là một
  `AndCondition` với rules và nhóm riêng). `(a or b) and (c or d)` là
  `{or_condition: [a, b], and_condition: [{or_condition: [c, d]}]}`: một
  `and` chứa bao nhiêu nhóm `or` cũng được, nhóm đầu trong `or_condition`,
  các nhóm sau trong `and_condition`.
- `ValidateExpression` cho tối đa 256 điều kiện và 8 tầng nhóm
  (`or_condition` và `and_condition` đều tính là một tầng).
- Edge cũ hơn `and_condition` bỏ qua field này, nên rule khớp rộng hơn ý
  định (rule `BLOCK` chặn nhiều hơn): hãy deploy edge trước khi rule dùng
  nó.
- ID/tên các rule khớp được ghi vào `secpb.MatchedRules` (nếu truyền vào).
  Tên là `szrule.ExprString` của biểu thức: điều kiện Lua của nó
  (`ctx:path() == "/login" and ctx:header("X-Debug") ~= ""`, từ
  `rulescript.ToCondition`), hoặc dạng chữ (`path matches "("`) với biểu
  thức script không viết được (regex sai). Các nhóm giữ nguyên ngoặc:
  `ctx:path() == "/a" and (ctx:method() == "GET" or ctx:method() == "PUT")`.

API:

```go
eval := szrule.NewEval(expr)            // compile một lần
ok := eval(ctx szhttp.RequestContext, matched *secpb.MatchedRules)
```

## 4.2 Nguồn dữ liệu (`FieldSource`) và toán tử

Bộ so khớp ở
[defense/szrule/rule_match.go](../../staging/src/github.com/sentinez/defense/szrule/rule_match.go).

| Source | Lấy từ | Toán tử hỗ trợ |
|---|---|---|
| `PATH` | `ctx.Path()`: path chuẩn đã decode, xem [03-edge.md](03-edge.md#canonical-path) | EQ, NE, CONTAINS, PREFIX, SUFFIX, MATCHES |
| `BODY` | `ctx.Body()`: `bodyLimitBytes` byte đầu của setting WAF (mặc định 12.5 MiB), xem [03-edge.md](03-edge.md#33-szhttpcontext) | như trên |
| `HOST` | `ctx.Host()` đúng như edge phân giải: chữ thường, không cổng, không dấu chấm cuối (`szhttp.NormalizeHost`). Giá trị được chuẩn hoá cùng cách (`szrule.HostValue`): regex có chữ hoa thì bỏ qua hoa thường, cổng trong giá trị bị bỏ với EQ, NE, SUFFIX và không bao giờ khớp với toán tử khác | như trên |
| `METHOD` | `ctx.Method()` | IN, NOT_IN (list) + nhóm chuỗi |
| `HEADER` | `key` rỗng: kiểm tra **tồn tại** header (`ctx.HasHeader`, tên không phân biệt hoa thường, không dựng map header); có `key`: so giá trị header | Tồn tại: IN/NOT_IN (list) hoặc EQ/NE (một tên); list với IN/EQ cần mọi tên đều có, với NOT_IN/NE thì không tên nào có, nên request không có header nào vẫn khớp NOT_IN (giống script `not ctx:has_header(...)` của điều kiện). Giá trị: list → membership (IN/EQ = có, NOT_IN/NE = không); string → nhóm chuỗi |
| `QUERY` | tương tự HEADER với query param (`ctx.HasQuery`) | như HEADER |
| `IP` | `ctx.RequestIP()` | EQ, NE (IP hoặc CIDR), IN, NOT_IN (list IP/CIDR), viết dạng nào cũng được: parse bằng `szhttp.ParsePrefix`, địa chỉ IPv4-mapped đọc như IPv4 |
| `TLS` | `"true"`/`"false"` | EQ, NE |
| `JA4` | fingerprint TLS | nhóm chuỗi; không có JA4 → không khớp |
| `TLS_GROUP` | `szhttp.TLSGroupName(ctx.TLSGroup())`: tên IANA của nhóm trao đổi khoá, vd. `X25519MLKEM768` hay `x25519`, xem [03-edge.md](03-edge.md#32-fingerprint--context-kết-nối) | EQ, NE, IN, NOT_IN (list), phân biệt hoa thường; không có TLS → không khớp, kể cả NE và NOT_IN |
| `TLS_PQC` | nhóm đó có phải hậu lượng tử không, `"true"`/`"false"`; `"false"` khi không có TLS | EQ, NE |

Ghi chú:

- `MATCHES` dùng `regexp` của Go, regex được cache toàn cục theo pattern
  (`sync.Map`). Pattern lỗi → không khớp.
- `GT/GTE/LT/LTE` so sánh hai vế như số (`strconv.ParseFloat`) trên các
  nguồn dạng chuỗi (`PATH`, `BODY`, `HOST`, `METHOD`, `JA4`, giá trị một
  `HEADER` hoặc `QUERY`). Vế nào không phải số thì không khớp.
- Source không xác định → không khớp (`bypass = false`).
- Bảng trên là những gì matcher so được. `szrule.Schema` hẹp hơn, và API,
  `szctl` cùng rule script chỉ nhận điều kiện có trong đó: `METHOD` với EQ, NE,
  IN hoặc NOT_IN và một trong các method nó liệt kê, toán tử số chỉ trên giá
  trị của `HEADER` hoặc `QUERY`. Giá trị không được rỗng, trừ EQ, NE, IN và
  NOT_IN trên `BODY` hoặc giá trị của `HEADER`, `QUERY`: nguồn không có được so
  như chuỗi rỗng.
- Nên dùng `TLS_PQC` thay cho một list tên `TLS_GROUP`: nó vẫn đúng khi Go thêm
  nhóm mới. Cả hai là trao đổi khoá của kết nối, nên sau một proxy terminate
  TLS thì chúng là của proxy. Stage `caching` trả lời cache hit trước khi
  `secratelimit` và `secrule` chạy: như mọi rule khác, rule dùng chúng chỉ thấy
  các cache miss.
- Nâng cấp các edge trước khi setting dùng source mới: edge từ chối setting có
  source nó không biết và giữ setting đang chạy.
- Key `header` của điều kiện `HEADER`, hay `query` của `QUERY`, từng có
  nghĩa là không có key. Điều kiện đã lưu dùng nó với EQ, NE, IN hoặc NOT_IN
  được chuyển sang key rỗng khi edge nạp setting
  (`presence.IsLegacy`), còn API từ chối điều kiện mới vì không rõ
  nghĩa. Muốn so sánh param tên `query`, dùng `MATCHES` (`^value$`) hay toán
  tử khác, hoặc script `ctx:query("query") == "value"`.
- Điều kiện `HEADER` hoặc `QUERY` đọc mọi giá trị của key (header gửi nhiều
  dòng, `?a=1&a=2`), vì upstream có thể đọc bất kỳ giá trị nào: toán tử khớp
  khi một giá trị khớp, `NE`/`NOT_IN` khớp khi không giá trị nào bằng. Cặp
  query không phải encoding hợp lệ (`a=1%zz`, `a=1;b`) được đọc nguyên văn,
  không bị bỏ qua.
- Trong YAML, `value` dạng scalar được so khớp như chuỗi (số và bool được
  `NormalizeEdgeSetting` đổi sang chuỗi); các toán tử list (`IN`/`NOT_IN`)
  nhận một list YAML, vd. `value: [GET, HEAD]`.

## 4.3 SecRule

Runtime type: `types.security.v1.SecRule{id, name, description, expr, action,
status, priority, script}`. Ở edge
([internal/dmz/dmzproxy/space/secrules/secrule.go](../../internal/dmz/dmzproxy/space/secrules/secrule.go)):

- Chỉ giữ rule `STATUS_ACTIVE`.
- Sắp xếp **priority giảm dần**, ổn định (cùng priority giữ thứ tự khai báo).
- Node `secrule`
  ([internal/dmz/dmzproxy/handlers/secure](../../internal/dmz/dmzproxy/handlers/secure/action.go))
  duyệt chuỗi theo thứ tự trên và giữ mọi rule khớp:
  - Action **kết thúc** dừng request; action mạnh nhất trong các rule khớp
    thắng, `BLOCK` > `CHALLENGE`, bằng nhau thì rule priority cao hơn thắng.
    `BLOCK` dừng việc duyệt; `CHALLENGE` thì không, nên một `BLOCK` phía sau
    vẫn áp dụng cho client đã có pass.
  - Action **không kết thúc** của mọi rule khớp đều được áp dụng, trước
    action kết thúc. Khi nhiều rule đặt cùng tag, rule priority cao hơn
    thắng.
  - **Tag của condition**: mỗi `Rule` của biểu thức có thể mang `tags`
    (console: ô Tags dưới mỗi condition, chỉ hiện với `SET_TAG`). Với rule
    `SET_TAG`, tag của các condition mà lần khớp đi qua (các nhóm and đã
    khớp, không tính nhóm thất bại) được thêm vào `ContextExtra.tags` với
    giá trị rỗng, trước các action; tag đã có giữ nguyên giá trị, và param
    `SET_TAG` cùng key sẽ đặt giá trị cho nó. Các action khác bỏ qua chúng,
    và console xoá chúng khi lưu.
  - Mỗi request log một event `secrule: matched`, mang action kết thúc
    (nếu không có thì action của rule priority cao nhất) và các tag.

Action được tách thành hai enum của `types/security/v1`: SecRule nhận
`SecurityAction` (`SecurityActionType`), traffic rule (bên dưới) nhận
`TrafficAction` (`TrafficActionType`). Mỗi bên validate enum của mình bằng
protovalidate (`defined_only`, không nhận `UNSPECIFIED`);
`SECURITY_ACTION_TYPE_RATE_LIMIT` chỉ là action của event rate limit, rule
không được dùng, và rate limit chỉ nhận `BLOCK` hoặc `LOG`. Model API lưu
enum (`apps.security.v1.SecRule.action`) cùng `action_params`.

Các action bảo mật và `params` (`SecurityAction.params`, kiểu `Struct`; số và
boolean được đổi thành chuỗi):

| Action | `params` | Tác dụng |
|---|---|---|
| `BLOCK` | — | Trang `403` |
| `CHALLENGE` | — | Trang proof-of-work cho tới khi client có cookie `pow-pass` |
| `LOG` | — | Chỉ ghi event |
| `SET_TAG` | key → giá trị | Thêm vào `ContextExtra.tags` và event, ghi đè tag của condition |

```yaml
secrules:
  - name: "Chặn trang admin từ bên ngoài"
    status: STATUS_ACTIVE
    expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_PATH, operator: OPERATOR_PREFIX, value: "/admin"}}]}]}
    action:
      type: SECURITY_ACTION_TYPE_BLOCK
  - name: "Gắn tag trang phân trang sâu"
    status: STATUS_ACTIVE
    expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_QUERY, key: "page", operator: OPERATOR_GT, value: "100"}}]}]}
    action:
      type: SECURITY_ACTION_TYPE_SET_TAG
      params: {deep_paging: true}
```

### Rule chặn được áp dụng ngay ở handshake

Hai loại rule `BLOCK` được áp dụng cả ở TLS handshake, trước khi client gửi
request, nên có tác dụng cả với CDN cache hit:

| Rule khớp theo | Dạng | Client bị từ chối | Alert |
|---|---|---|---|
| Chỉ IP của client | mọi nhánh của `or` đều là một điều kiện `IP`, EQ hoặc IN | peer nằm trong các dải IP đó, trừ các proxy của `SZ_TRUSTED_PROXIES` | `internal_error` |
| Không có trao đổi khoá hậu lượng tử | một nhánh của `or` là một điều kiện `TLS_PQC`, EQ `"false"` hoặc NE `"true"` (`not ctx:tls_pqc()`) | client không hỗ trợ nhóm hybrid nào mà edge dùng, kể cả proxy tin cậy | `handshake_failure` |

Nếu nhánh có thêm một điều kiện (path, method...), action khác, hoặc rule không
active, thì rule chỉ áp dụng cho request. Cả hai loại vẫn nằm trong chain: kết
nối mở trước khi rule được nạp sẽ nhận `403`. Session ticket có từ trước rule
không giúp client đi vòng qua nó.

Với loại thứ hai, `403` là quá muộn: client đã gửi request, gồm cả cookie và
token, qua một trao đổi khoá mà người ghi lại kết nối có thể phá sau này. Để
bắt buộc trao đổi khoá hậu lượng tử trên một domain:

```lua
function match(ctx)
  if not ctx:tls_pqc() then return SZ_BLOCK end
end
```

Triển khai theo ba bước, giữ nguyên điều kiện:

1. `SZ_LOG`: các event khớp, cùng biểu đồ trao đổi khoá trên console, cho biết
   domain sẽ mất những client nào.
2. `SZ_CHALLENGE`: trình duyệt vẫn vào được qua trang proof-of-work; bot và API
   client không giải được sẽ lộ ra.
3. `SZ_BLOCK`: handshake thất bại.

Trước bước cuối, cần biết:

- Chrome và Edge 131+, Firefox 132+ (145+ trên Android), Safari 26+, Go 1.24+
  và OpenSSL 3.5+ hỗ trợ hybrid. Bản cũ hơn bị từ chối, cũng như bot, health
  probe và API client dùng thư viện TLS cũ.
- Edge đứng sau một proxy không đề nghị hybrid sẽ từ chối toàn bộ traffic: kết
  nối là của proxy.
- Request HTTP thường không có trao đổi khoá: rule cũng chặn nó, bằng `403`, vì
  không có handshake nào để từ chối.
- Client bị từ chối thấy lỗi TLS chứ không thấy trang nào, và không để lại
  event ingress hay secrule: chỉ có số đếm theo namespace trong log của edge,
  nhiều nhất 10 giây một lần (`edge: refused 12 handshakes of classical clients
  (no post-quantum key exchange) of "shop" in 10s`).

### Rule viết bằng Lua

Một secrule (hoặc rate limiter, xem 4.5) có thể đặt `script`, một đoạn Lua,
thay cho `expr` và `action`; rule có cả hai, hoặc không có cái nào, bị từ chối
khi nạp setting. Script của secrule định nghĩa hàm global `match(ctx)`:

```yaml
secrules:
  - name: "Script: block X-Debug"
    status: STATUS_ACTIVE
    script: |
      ---@param ctx sz.Context
      function match(ctx)
        if ctx:header("X-Debug") == "1" then
          return SZ_BLOCK
        end
        if ctx:path() == "/old" then
          return {type = SZ_SET_TAG, params = {legacy = "yes"}}
        end
      end
```

- `nil` hoặc `false`: rule không khớp.
- Một hằng action bảo mật, như chương trình eBPF trả `XDP_DROP`:
  `SZ_BLOCK`, `SZ_CHALLENGE`, `SZ_LOG`, `SZ_SET_TAG` (không có `RATE_LIMIT`,
  cũng không có các action traffic). Mỗi hằng chứa tên action
  (`SZ_BLOCK == "block"`), script trả thẳng tên cũng được.
- Một table `{type = SZ_SET_TAG, params = {...}}`: action kèm `params` như
  bảng trên.

Edge không chạy Lua cho rule. Lúc nạp setting,
[szrule/rulescript](../../staging/src/github.com/sentinez/defense/szrule/rulescript/rulescript.go)
chuyển script thành `expr` + `action` nó khai báo
([scripts.Rule](../../internal/dmz/dmzproxy/space/scripts/scripts.go)), rồi `szrule` đánh
giá như mọi rule `expr` (priority, xếp hạng action terminal, event
`secrule: matched`, liệt kê các điều kiện). Script phải ở dạng khai báo của
`szscript.ParseMatch`: các nhánh `if <điều kiện> then return <action> end`
trên `ctx:path()`, `ctx:header(k)`, `ctx:body()`, `ctx:ja4()`... Mọi điều
kiện của `expr` đều có dạng Lua: `MATCHES` là `re.match(ctx:path(), "^/a")`,
CIDR của IP là `ctx:ip_in("10.0.0.0/8")`, TLS là `ctx:tls()`, trao đổi khoá là
`ctx:tls_group() == "x25519"` và `ctx:tls_pqc()`, kiểm tra có
header hoặc query là `ctx:has_header("X-A")` (`not` cho NE, NOT_IN), list IN
thành một `or` của các giá trị. `not`, `and`, `or` và ngoặc lồng bao sâu
tùy biểu thức, tối đa 256 điều kiện (`szscript.MaxConditions`): không nhóm
nào bị nhân ra thành nhiều nhánh. Script ngoài dạng đó (biến local, vòng
lặp...) làm việc nạp thất bại với lỗi bọc `szscript.ErrNotDeclarative`,
chain cũ được giữ. Script có điều kiện mà `szrule.ValidateScripted` từ chối
cũng vậy, theo schema của API (`szrule.ErrInvalidCondition`):
`ctx:ip():find("10.", 1, true)` hay `ctx:ip() == "ten"` không bao giờ khớp.

Ví dụ, để challenge các client không có trao đổi khoá hậu lượng tử trên một
route nhạy cảm:

```lua
function match(ctx)
  if ctx:path():sub(1, 6) == "/login" and not ctx:tls_pqc() then
    return SZ_CHALLENGE
  end
end
```

`ToScript`/`FromScript` (`ToKeyScript`/`FromKeyScript` cho limiter) chuyển
hai chiều. Hook `---@stage` vẫn chạy bằng Lua.

### Các dạng SecRule

Có ba dạng SecRule trong proto:

| Type | Dùng ở |
|---|---|
| `apps.security.v1.SecRule` | Model API/DB (control plane), có `owner`, `action` (`SecurityActionType`) + `action_params` |
| `types.security.v1.SecRule` | Runtime ở edge và dạng nhập YAML |
| `types.security.v1.RateLimit` | Rate limiter trong `Setting` (SecRule cộng `time_window`, `max_requests`, `timeout`) |

### Traffic rule

Traffic rule, `types.delivery.v1.TrafficRule{id, name, description, expr,
action, status, priority, expr_preview}`, là một SecRule của traffic: cùng
các field, action có kiểu `TrafficAction`. Delivery service lưu chúng
(model API `apps.delivery.v1.TrafficRule`, bảng `delivery.trafficrules`,
REST `/delivery/trafficrule(s)`, tab console Delivery → Traffic rule); centraldata đồng bộ
bảng này, và edge đặt các row của một resource vào
`setting.delivery.trafficRules`, cạnh các phòng chờ. `proxy.yaml` khai báo
chúng dưới `delivery.trafficRules`, được import vào delivery service theo
tên. Id có prefix `trule_` (`NormalizeEdgeSetting` cấp id cho rule của
`proxy.yaml` chưa có). `REDIRECT` và `ROUTE_TO` cần một `location` trên một
dòng. Traffic rule không chạy script.

Node `trafficrule`
([internal/dmz/dmzproxy/handlers/delivery](../../internal/dmz/dmzproxy/handlers/delivery/rule.go)),
sau `secruleset` và trước `router`, giữ các rule active
([space/trafficrules](../../internal/dmz/dmzproxy/space/trafficrules/trafficrules.go))
theo priority giảm dần như SecRule. `REDIRECT` khớp đầu tiên trả lời request;
header và route của các rule khớp khác đều được áp dụng, rule priority cao
hơn có lời cuối. Request khớp log một `TrafficRuleEvent`
(`LOG_TYPE_TRAFFICRULE`).

| Action | `params` | Tác dụng |
|---|---|---|
| `REDIRECT` | `location` (bắt buộc), `status` (301, 302, 303, 307, 308; mặc định 302) | Chuyển hướng client. Không có `location` dùng được thì rule bị bỏ qua |
| `MODIFY_HEADER` | header → giá trị | Đặt header của request gửi lên upstream. `proxySetHeaders` của location chạy sau và thắng nếu trùng header |
| `ROUTE_TO` | `location` | Proxy tới mục `server.locations` có `location` đó thay vì prefix dài nhất; location không tồn tại thì quay về khớp prefix |

```yaml
delivery:
  trafficRules:
    - name: "Chuyển link cũ sang shop mới"
      status: STATUS_ACTIVE
      expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_PATH, operator: OPERATOR_PREFIX, value: "/old-shop"}}]}]}
      action:
        type: TRAFFIC_ACTION_TYPE_REDIRECT
        params: {location: "/shop", status: 301}
```

## 4.4 CDN rule

`types.delivery.v1.CDN{rule: CDNRule}` nằm trong
`setting.delivery.cdn`. Như SecRule, mỗi namespace giữ một **chuỗi** CDN
rule
([internal/dmz/dmzproxy/space/cdnrules](../../internal/dmz/dmzproxy/space/cdnrules/cdnrules.go)):
chỉ rule `STATUS_ACTIVE`, sắp xếp **priority giảm dần**, ổn định (cùng
priority giữ thứ tự khai báo). Node `caching` cache request khi có ít nhất một
rule khớp, thử theo thứ tự đó. Đường dẫn hệ thống (`/.sentinez/`) không bao
giờ được cache. Entry nằm trong store của `SZ_CDN_CACHE_URI`
([internal/dmz/dmzproxy/space/cdncache](../../internal/dmz/dmzproxy/space/cdncache/cdncache.go)),
store nào cũng có giới hạn, để client không thể lấp đầy bộ nhớ của edge
bằng mỗi query string một entry:

| `SZ_CDN_CACHE_URI` | Store | Giới hạn | Kết nối |
|---|---|---|---|
| không đặt, `memory://` | Bộ nhớ của edge này, một LRU chia 16 shard | `SZ_CDN_CACHE_SIZE` MiB (mặc định 256), và mỗi tenant `SZ_CDN_CACHE_SHARE` phần trăm của nó (mặc định 25); entry lớn hơn 1/16 phần của tenant không được giữ (khoảng 4 MiB ở mặc định) | không có |
| `olric://` | DMap `sz.cdn` của cụm Olric các edge, dùng chung giữa các edge | `SZ_CDN_CACHE_SIZE` MiB mỗi node, LRU (`MaxInuse` của Olric); entry trên 1 MiB (một table của Olric) không được giữ | không có: đi qua node Olric mà edge đang chạy, node này tới các node khác bằng kết nối sẵn có của cụm |
| `redis://h:p[,h:p]`, `rediss://` | Một Redis Cluster, các host là seed; key `sz:cdn:<key>` | `maxmemory` của Redis, đặt kèm một policy LRU | tối đa `pool_size` (mặc định 4) mỗi node, chỉ mở khi dùng, đóng sau 1 phút idle; không đọc replica, không retry |

Với `memory://`, một tenant không chiếm quá phần của mình, dù nó có bao nhiêu
namespace: vượt mức thì nó đẩy entry ít dùng gần đây nhất của chính nó. Khi
các phần đang dùng cộng lại lấp đầy cache (hơn bốn tenant ở mặc định), entry
ít dùng gần đây nhất của tất cả bị đẩy. Entry của một tenant bị xoá khi edge
không còn phục vụ namespace nào của nó. Setting không có tenant riêng (không
có, hoặc `tnt_default`) được tính như một tenant riêng lẻ. Edge chỉ có một
tenant thì chỉ dùng một phần tư cache: hãy đặt `SZ_CDN_CACHE_SHARE=100`. Store
từ xa không chia phần theo tenant, chỉ có giới hạn của nó.

Store từ xa (Olric, Redis) lỗi thì bỏ qua: lookup lỗi hoặc quá 200 ms là
miss, request đi tới upstream. Entry được ghi ở background bởi một writer
duy nhất mỗi edge, nên miss không phải chờ store và việc ghi chỉ dùng một
kết nối; khi hàng đợi vượt 64 MiB, entry mới bị bỏ. Trước khi node Olric
sẵn sàng, mọi lookup đều là miss.

- Key bắt đầu bằng tenant, resource và namespace: một domain hay namespace
  chuyển sang tenant khác không bao giờ nhận lại những gì tenant trước đã
  cache.
- Key: `method + scheme + host + path + query + Accept-Encoding`, mỗi phần
  kết thúc bằng một byte NUL, nên `/a?b=1` và `/ab=1` là hai key (body được
  lưu nguyên dạng upstream đã nén, ví dụ gzip hoặc br).
- Mọi dòng `Accept-Encoding` đều nằm trong key, nối bằng dấu phẩy.
- Các header mà origin có thể dùng làm URL công khai của nó cũng nằm trong key
  khi request có, bất kể ai gửi (client hay proxy trước edge):
  `X-Forwarded-Host`, `-Proto`, `-Port`, `-Scheme`, `-Ssl`, `Forwarded`,
  `X-Host`, `X-Original-URL` và `X-Rewrite-URL`. Upstream nhận chúng nguyên
  vẹn, nên response tạo cho một giá trị chỉ trả cho request có cùng giá trị.
  Load balancer gửi cùng giá trị ở mọi request thì không đổi gì; nếu nó ghi
  client vào `Forwarded` (`for=`) thì mỗi client có entry riêng: hãy dùng
  `X-Forwarded-For`, header này không nằm trong key.
- Key còn chứa những gì edge thay đổi ở request trước upstream: action của các
  traffic rule mà nó khớp (`MODIFY_HEADER`, `ROUTE_TO`, `REDIRECT`, được đánh
  giá trước khi lookup) và các header mà hook `http.request/caching` đặt. Hai
  request bị edge thay đổi khác nhau không bao giờ dùng chung entry; request
  không bị thay đổi giữ key ở trên. Response của request bị script thay đổi
  (`ctx:set_header`) hoặc trả lời ở stage sau đó không được lưu (`BYPASS`):
  hãy đặt header đó trong hook `http.request/caching` để vẫn được cache.
- Header response do script đặt (`ctx:set_response_header`) là của riêng
  request đó, vd. `Access-Control-Allow-Origin` theo `Origin`: không bao giờ
  được lưu. Đặt ở stage sau thì cả response không được lưu (`BYPASS`). Đặt
  trong hook `http.request/caching`, vốn chạy cả khi hit, thì response được
  lưu mà không có header đó; `Cache-Control`, `Vary` hay `Set-Cookie` đặt ở
  đây vẫn quyết định response có được lưu hay không. Nếu origin cũng gửi
  header đó, `Standard` và `Quic` gửi cả hai giá trị, Hertz chỉ gửi giá trị
  của origin khi miss.
- `GET` mà origin có thể xử lý như một request khác cũng luôn lên upstream
  (`BYPASS`): có body, hoặc có `X-HTTP-Method-Override`,
  `X-Method-Override` hay `X-HTTP-Method`.
- Chỉ cache request `GET`; `HEAD` và các method không an toàn (`POST`,
  `PUT`, ...) luôn đi tới upstream.
- Chỉ lưu response mà một shared cache được phép trả lại cho client khác
  (RFC 9111): status đúng `200`, body đã được giữ lại và khác rỗng (body
  trên 4 MiB không được giữ), không có `Set-Cookie`, `Cache-Control` không
  có directive `no-store`, `private` hay `no-cache`, và `Vary` không nêu gì
  ngoài `Accept-Encoding` (đã nằm trong key). Response của request có
  `Authorization` hoặc `Cookie` chỉ được lưu khi nó có `public`,
  `s-maxage` hoặc `must-revalidate`.
- Entry sống chừng nào response còn fresh: `s-maxage`, nếu không có thì
  `max-age`, nếu không có thì `Expires` trừ `Date`, tối đa 1h; 1h khi
  response không nói gì. Response đã stale (`max-age=0`, `Expires` trong
  quá khứ) không được lưu.
- Không lưu `Alt-Svc`, vì server tự thêm header này vào mọi response.
- Khi hit, status code được ghi trước body.

```yaml
delivery:
  cdn:
    - rule:
        name: "Ảnh tĩnh"
        status: STATUS_ACTIVE
        priority: 10
        expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_PATH, operator: OPERATOR_PREFIX, value: "/static/"}}]}]}
    - rule:
        name: "Trang GET còn lại"
        status: STATUS_ACTIVE
        expr: {orCondition: [{rules: [{condition: {source: FIELD_SOURCE_METHOD, operator: OPERATOR_EQ, value: "GET"}}]}]}
```

## 4.5 Rate limiter

[defense/szlimiter](../../staging/src/github.com/sentinez/defense/szlimiter/) cài đặt
thuật toán **sliding window counter**:

```
count = curr.count + prev.count × (size − elapsed_in_curr) / size
allow  ⇔ count + n ≤ limit
```

- `SlidingWindow` giữ 2 `LocalWindow` (prev/curr); `advance` dịch cửa sổ theo
  `now.Truncate(size)`.
- `RateLimiter` giữ một `SlidingWindow` cho mỗi key và cơ chế
  `timeout`: sau khi một key vượt ngưỡng, mọi request của key đó bị từ chối
  trong `timeout` ms.
- `Window.Sync` là hook để đồng bộ với kho tập trung trong tương lai (hiện
  no-op).

Cấu hình ở `security.limiters[]`: `timeWindow`, `maxRequests`, `timeout` (chuỗi
`time.ParseDuration`). Mỗi limiter cần `ingress.expr` hoặc `ingress.script`
(không cả hai): nó chỉ đếm các request nó chọn. Limiter `expr` đếm theo IP
client. Script định nghĩa hàm global `key(ctx)` trả `true` cho các request
cần đếm, được chuyển thành `expr` lúc nạp như script secrule; request cũng
được đếm theo IP client:

```yaml
limiters:
  - name: "Script: rate limit the login"
    status: STATUS_ACTIVE
    script: |
      ---@param ctx sz.Context
      function key(ctx)
        if ctx:path() == "/login" then
          return true
        end
      end
    timeWindow: 5s
    maxRequests: 20
    timeout: 5s
```

Setting có `timeWindow` không lớn hơn 0 hoặc `timeout` âm bị từ chối. `timeout`
bằng `0s` chỉ từ chối phần vượt giới hạn, không chặn key.

## 4.6 WAF — OWASP CRS trên Coraza

### Sinh rule

CRS gốc (`.conf`) nằm ở [deploy/ruleroot](../../deploy/ruleroot/). Công cụ
`szruleparser`
([tools/cmd/szruleparser](../../staging/src/github.com/sentinez/tools/cmd/szruleparser/main.go)):

1. Parse SecLang bằng parser ANTLR
   ([defense/szmodsec/ruleparser](../../staging/src/github.com/sentinez/defense/szmodsec/ruleparser/)):
   mỗi statement là một rule; rule kết thúc bằng `chain"` được nối với
   statement sau; trích `ver`, `paranoia-level`, các action field.
2. Đổ vào `types.security.v1.Rulesets` rồi render template Go: mỗi rule thành
   một hàm trả về `*Rule` với `Configuration` mã hoá base64, cùng slice
   `XxxOrder` giữ thứ tự.
3. Ghi ra `defense/szmodsec/gen[/v4-16-0|/v4-17-0]/*.sentinez_rules.gen.go`.

Chạy lại toàn bộ: `bash hack/ruleparser.sh`.

### Ghép directive

`szcrs.GenerateRulesets(crs)`
([waf_loader.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_loader.go))
chuyển setting CRS (`types.security.v1.Crs`) thành directive SecLang: engine tắt →
`SecRuleEngine Off`; version lạ → `ErrUnsupportedVersion`; setting được
validate, rồi `szruleset.Loader` nối theo thứ tự:

1. rule `setup` + directive của setting (`setupDirectives`) →
2. `REQUEST-901-INITIALIZATION` → 3. các nhóm request của version, mỗi nhóm
chỉ nạp khi flag bật → 4. `audit` → 5. `default` →
6. `REQUEST-949-BLOCKING-EVALUATION` → 7. các nhóm response →
8. exclusion toàn cục và rule override (`globalDirectives`, ghi cuối vì chúng
sửa các rule phải được định nghĩa trước).

Thứ tự là quan trọng. Hook `Rewrite` của loader (`ruleOverrides`) áp trạng
thái rule: `DETECTION_ONLY` chuyển điểm anomaly của rule sang counter
`tx.detection_only_*` mà blocking evaluation không đọc; rule ép `ENABLED` trên
mức paranoia chặn được tính điểm ở level 1 và đưa lên trước trong file của nó.

Danh sách trong biểu thức quá dài cho một dòng SecLang (64 KiB) được tách
thành nhiều rule. Dòng khác dài như vậy, ví dụ hàng nghìn
`allowedContentTypes`, là `ErrInvalidSetting`: Coraza v3.8.1 dừng parse tại đó
mà không báo lỗi và không nạp rule nào phía sau.

`Flag` là bitmask (`waf_flag.go`) cho từng file CRS (905…944, 950…980). Mọi
nhóm đều có rule sinh sẵn ở cả hai phiên bản (`_versionGroups`), trừ
`RespDataLeakagesRuby` (956) không có trong CRS 4.16.0. 959 và 980 luôn được
nạp. Setting chỉ bật `SecResponseBodyAccess` khi categories ghi tên một nhóm
response (`writeResponsePolicy`).

`szcrs.NewWAF(rootFs, crs)` sinh directive rồi giao cho `szruleset.NewWAF`,
hàm này tạo `coraza.WAF` với `RootFS` là các file `*.data` nhúng trong
[sentinez.go](../../sentinez.go) (`WAF4160()`, `WAF4170()`).

### Xử lý trong request

[defense/szruleset](../../staging/src/github.com/sentinez/defense/szruleset/) —
runtime Coraza không phụ thuộc provider (`Loader`, `NewWAF`, `Rulesets`),
phỏng theo middleware HTTP của Coraza. `szcrs` giữ phần riêng của OWASP CRS
(flag, paranoia level, setting, `AnomalyScore`, `IsFrameworkRule`):

| Bước | Hàm | Chi tiết |
|---|---|---|
| Tạo transaction | `NewRulesets(ctx, waf)` | Lấy từ `sync.Pool`; dùng `NewTransactionWithOptions` nếu WAF hỗ trợ context |
| Ingress | `ExecIngress` | `ProcessConnection` (IP:port), `ProcessURI`, thêm toàn bộ header + `Host` + `Transfer-Encoding`, `ProcessRequestHeaders`, ghi `ctx.Body()` khi body được phép đọc (`bodyLimitBytes` byte đầu, stream giữ nguyên cho upstream; body dài hơn vẫn chịu `SecRequestBodyLimitAction`, `Reject` = 413), `ProcessRequestBody`. Interrupt là một `InterruptedError` kèm status (mặc định 403 nếu action `deny`). Sau đó giữ response (`HoldResponse`) |
| Response header | `decideResponse` | Gọi khi upstream đã ghi status và header: phase 3 (`ProcessResponseHeaders`); interrupt thì bỏ response, body xử lý được thì giữ lại, ngược lại stream |
| Egress | `ExecEgress` | Phase 3 nếu chưa chạy, rồi phase 4 trên body đang giữ (`ResponseBody()`, `ProcessResponseBody`). Không interrupt: `ReleaseResponse`. Có interrupt: `DropResponse` và một `InterruptedError`, `secure.SecRuleset` trả trang lỗi theo status của nó; body vượt 4 MiB đã được stream nên interrupt của nó chỉ được log |
| Kết thúc | `Final(cb)` | `ProcessLogging`, callback ghi event, `tx.Close()` |

Khi bật đọc body, `setupDirectives` thêm các rule của `coraza.conf-recommended`
để chọn body processor JSON và XML, và từ chối body không parse được, cùng các
rule riêng từ chối body có hơn 128 KiB phải kiểm tra, trước mọi rule CRS của
phase 2
([waf_body.go](../../staging/src/github.com/sentinez/defense/szcrs/waf_body.go)).
Các rule kiểm tra text của body XML được nạp thêm target là attribute, trừ nhóm
RFI. Dù có bật đọc body hay không, rule 200004 từ chối ở phase 1 query có nhiều
tham số hơn số Coraza thu thập (`SecArgumentsLimit`, 1000): phần còn lại sẽ tới
upstream mà không được kiểm tra.

Event WAF (`secpb.SecRulesetEvent`): danh sách rule ID/severity/message (trừ rule
framework, như rule interrupt theo anomaly score), `score` = data của rule interrupt (anomaly score), IP, domain,
transaction ID, request ID, thời gian.

### Bật WAF cho namespace

Mỗi lần nạp dựng một WAF cho mỗi namespace (`secrulesets.Build`) từ
`security.ruleset` (version, mode, paranoia level, threshold, categories,
exclusions, overrides — xem [03-edge.md](03-edge.md#35-cấu-hình-proxyyaml)).
`version` chọn bộ CRS nhúng trong binary: `CRS_VERSION_V4_16_0` hoặc
`CRS_VERSION_V4_17_0`. Không đặt thì là bản mới nhất
(`catalog.Resolve`).
