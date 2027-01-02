# 7. Control plane

Module `github.com/sentinez/controlplane`
([staging/src/github.com/sentinez/controlplane](../../staging/src/github.com/sentinez/controlplane/))
chứa các domain service. Mỗi domain theo cùng cấu trúc:

```
<domain>/v1/
├── <domain>.go     # gRPC node: NewService(ctx, conf, opts) + Start(opts...) phục vụ TCP, đăng ký Consul
├── factory/        # NewDefaultHandler / NewDefaultService: dựng repo → service → handler
├── handler/        # cài <X>ServiceServer, kiểm tra quyền, log
├── service/        # nghiệp vụ
└── repos/          # các interface IXxx mà nghiệp vụ cần ở tầng lưu trữ
    └── <name>/     # truy cập PostgreSQL: cài các interface đó
```

Nghiệp vụ tách khỏi các bản cài đặt database: `service`, `handler`, `ingest`, các
interface của `repos` và những package dùng chung của chúng (`pkg/authz`,
`pkg/eventfilter`, ...) được dùng các helper của `dbx` (`dbx.Table`,
`dbx.Transactor`, `dbx/query`, `dbx/histogram`), nhưng không import bản cài đặt
nào (`dbx/sqlb`, `dbx/platform/*`, squirrel, pgx, `pkg/schema`),
dù trực tiếp hay gián tiếp. Chỉ `factory` biết cả hai phía.
[internal/arch](../../staging/src/github.com/sentinez/controlplane/internal/arch/arch_test.go)
kiểm tra điều này trên toàn bộ đồ thị import: mọi package là nghiệp vụ, trừ
phần nối dây nó liệt kê (`factory`, `repos/<name>`, gốc domain, `pkg/schema`).

Scaffold mẫu cho từng lớp nằm trong `hack/.agent/skills/` (`create-service`,
`create-handler`, `create-repo`, `create-factory`, `create-module`).

## 7.1 Lớp lưu trữ (`common/szstorage/dbx`)

Package `dbx` là port và không chạm tới database nào. Cách bố trí:

| Package | Vai trò |
|---|---|
| `dbx` | port: `Schema`, `Database[T]`, `Transactor`, `Platform`, `Conn`, `Dialect` |
| `dbx/sqlb` | `Database[T]` của mọi platform và builder câu lệnh: thứ repo dùng |
| `dbx/platform/postgres` | PostgreSQL: pool, transaction, DDL, dialect, LISTEN/NOTIFY |
| `dbx/platform/timescale` | hypertable và continuous aggregate, trên `postgres` |
| `dbx/platform/memdb` | bảng go-memdb dựng từ schema |
| `dbx/platform/clickhouse` | chỗ dành cho ClickHouse |
| `dbx/platform/engines` | chọn platform theo `SZ_DATABASE_ENGINE` (để trống: `postgres`) |

Đổi database: viết `dbx/platform/<db>` cài `dbx.Platform` và `dbx.Dialect`, rồi
thêm một case vào `engines.Open`; repo giữ nguyên. Hai phần vẫn gắn với
PostgreSQL: đồng bộ centraldata (LISTEN/NOTIFY) và event store analytic
(`eventstore/timescale`, chọn riêng bằng `SZ_ANALYTIC_ENGINE`). `Index.Where`
là SQL thô. `ColumnType` là giá trị trung lập, `Dialect.SQLType` đặt tên kiểu.

[common/szstorage/dbx](../../staging/src/github.com/sentinez/common/szstorage/dbx/):

- `dbx.Database[T]`: `Insert`, `Select`, `Delete`, `Total`, `Table`,
  `CreatedAt`, `UpdatedAt` (tên hai cột timestamp của bảng), cùng
  `Exec`, `Query`, `CollectRows`, `CollectOneRow` nhận `query.Query`
  (interface `ToSql()` của squirrel).
- `sqlb.Open[T](ctx, platform, schema)`, với `schema` là một `dbx.Schema`
  (bảng, cột có kiểu, index, tên cột timestamp) lấy từ
  [controlplane/pkg/schema](../../staging/src/github.com/sentinez/controlplane/pkg/schema/)
  (`schema.Tenants()`, ...; `schema.All()` liệt kê tất cả):
  - Tên bảng thật = `<mode>.sentinez.<name>` thay `.` bằng `_`, ví dụ
    `dev_sentinez_iam_users`; phải khớp regex
    `^(dev|sandbox|prod)_sentinez_[a-z]+(_[a-z]+)*$`.
  - Tự tạo bảng (`id TEXT PK`, rồi hai cột `TIMESTAMPTZ` đặt tên theo
    `Schema.CreatedAt`/`UpdatedAt`, mặc định `created_at` và `updated_at`),
    thêm cột còn thiếu theo thứ tự rồi tạo index, trong một round trip —
    **không xoá/đổi tên/đổi kiểu cột**.
  - Index là `CREATE INDEX IF NOT EXISTS <table>_<columns>_<method>_idx`.
    `Index.Unique` biến nó thành `CREATE UNIQUE INDEX ... _key`, đặt tên
    khác để một index thường sẵn có trên cùng các cột không che mất nó, và
    `Index.Where` biến nó thành index một phần (`WHERE <predicate>`, một
    hằng của code). Các unique index: `iam.users(email) WHERE email <> ''`,
    `iam.accounts(user_id, provider)`, `iam.accounts(username) WHERE
    provider = <LOCAL>`, `platform.resources(namespace) WHERE namespace <>
    ''`.
  - Model có metadata được flatten đặt tên cột timestamp theo hằng được
    sinh: `metadata_created_at` (iam users và accounts, tenants, members,
    resources), `owner_created_at` (secrules, rate limits, rulesets,
    activities).
  - Cùng schema đó dựng được bảng go-memdb (`memdb.Schema`): centraldata
    giữ mọi bảng controlplane trong bộ nhớ theo cách này.
  - Dùng một `pgxpool.Pool` toàn cục từ `SZ_POSTGRES_URI`.
- Helper: `SelectBuilder` (+ phân trang `LIMIT/OFFSET ORDER BY <created at> DESC`
  khi `page.index` và `page.size` > 0), `LimitOffset` (cùng `LIMIT/OFFSET`
  đó, thứ tự để caller tự đặt), `InsertBuilder` (`RETURNING id`),
  `InsertReturning(db, row, <Msg>Columns()...)` (trả về dòng đã lưu, gồm cả
  timestamp mặc định: `Create` của repo scan nó bằng
  `CollectOneRow(ctx, q, ScanOne<Msg>)` và trả về đúng như `Get`, thay vì đặt
  thời gian phía app),
  `InsertRowsBuilder(db, columns, rows, valuesOf)` (nhiều dòng trong một
  `INSERT`, ví dụ `<Msg>Columns()` với `<Msg>Values`), `UpsertBuilder` và
  `UpdateBuilder` (tự set cột updated-at). Các builder insert thay byte NUL
  và UTF-8 không hợp lệ trong giá trị chuỗi bằng U+FFFD, vì text của
  postgres không chứa được (SQLSTATE 22021). `SelectCoalesce` đã bị bỏ: cột
  nullable được khai báo trên field proto (`x_field.nullable`).
- `Schema.ColumnNames()` trả về tên các cột của schema theo thứ tự, để repo
  không phải chép lại.
- Transaction: service giữ một
  [dbx.Transactor](../../staging/src/github.com/sentinez/common/szstorage/dbx/tx.go) và
  gọi `Do(ctx, func(ctx) error)`; mọi `Database[T]` nhận context của hàm đó đều
  tham gia transaction, commit khi hàm trả về nil, ngược lại rollback. Factory
  dùng `chính platform (`dbx.Platform`)`, test dùng `dbxtest.Recorder`.
- Dòng không tồn tại là `szerror.ErrNotFound`: `pgx.ErrNoRows` không ra khỏi
  package postgres. Lệnh ghi vi phạm unique index (SQLSTATE 23505) là
  `szerror.ErrAlreadyExists`, kèm tên index trong message: service vẫn kiểm
  tra trước để có thông báo rõ ràng, và đổi lỗi của lệnh ghi thua race bằng
  `szerror.AlreadyExistsF(err, format, ...)`.
- ID bản ghi: `szrand.NewUUID(prefix.<Entity>.Key())` =
  `<prefix>_<uuid>` (`user_<uuid>`), mỗi bảng một prefix trong
  [common/szdef/prefix](../../staging/src/github.com/sentinez/common/szdef/prefix/prefix.go)
  (a-z, 2 đến 5 ký tự, không đổi sau khi công khai); rule prefix `id` trong
  proto phải khớp.

Tên bảng ([common/szstorage/table](../../staging/src/github.com/sentinez/common/szstorage/table/tables.go)):
`iam.users`, `iam.accounts`, `platform.resources`, `analytic.activities`,
`security.secrules`, `comms.notifications`, cùng các bảng event của edge `analytic.secrules.events`,
`analytic.secratelimits.events`, `analytic.secrulesets.events`,
`analytic.trafficrules.events`, `analytic.cdnrules.events`,
`analytic.waitingrooms.events`,
`analytic.httpingress.events`, `analytic.httpegress.events` (xem
[Collector](#collector-thu-nạp-event-của-edge)).

Hằng tên cột (`User_Email`, `SecRule_Expr`, ...) được sinh bởi
`protoc-gen-go-sz` cho message có option `x_message.database_model = true`.
Model đặt thêm `x_message.scanner = true` (mọi model controlplane và event
của edge) có thêm row scanner được sinh: `<Msg>Columns()`, `<Msg>Values(m)`,
`ScanOne<Msg>(row)` và `Scan<Msg>(rows)` (xem
[8.2](08-api-protobuf.md#row-scanner-được-sinh)): repo select
`<Msg>Columns()...` rồi truyền `ScanOne<Msg>` cho `Select`/`CollectOneRow`
hoặc `Scan<Msg>` cho `CollectRows`, không còn `row.Scan` viết tay.
`schema_test.go` kiểm tra mọi cột mà scanner select đều có trong schema
bảng.

### TimescaleDB: hypertable và continuous aggregate

[common/szstorage/dbx/platform/timescale](../../staging/src/github.com/sentinez/common/szstorage/dbx/platform/timescale/)
xây trên `sqlb.OpenWith`: dùng chung pool và tham gia được transaction của
`the platform`. Cần TimescaleDB (`SZ_POSTGRES_URI` trỏ vào container
`sentinez.timescale` mà `hack/timescale-up.sh` bật).

- `timescale.New[T](ctx, platform, timescale.Hypertable{Schema, TimeColumn,
  ChunkInterval, Retention, Compression})` tạo extension `timescaledb`, bảng, các cột
  còn thiếu, hypertable, index và retention policy, trong một round trip.
  Bảng thường đã có được chuyển tại chỗ (`migrate_data`, bỏ primary key).
  - `TimeColumn` dùng để chia partition: cột `TIMESTAMPTZ` (mặc định là
    cột created-at của schema) hoặc `BIGINT` là unix mili giây; với loại sau, hàm
    `<table>_now()` mà các policy cần được tạo tự động. `ChunkInterval`
    mặc định 7 ngày; đổi giá trị chỉ áp dụng cho chunk tạo sau đó.
  - Unique index của hypertable bắt buộc chứa cột thời gian, nên `id` một
    mình không còn unique: khoá là `(id, <cột thời gian>)`, và insert bỏ
    qua bản ghi trùng bằng `Hypertable.OnConflictDoNothing()`
    (`ON CONFLICT (id, <cột thời gian>) DO NOTHING`).
  - `Retention` xoá các chunk cũ hơn mốc đó (không đặt khi bằng 0).
  - `Compression{After, SegmentBy}` nén các chunk cũ hơn `After` (không nén
    khi bằng 0), các dòng cùng giá trị `SegmentBy` nằm cạnh nhau, mới nhất
    trước. Dòng đến muộn vẫn ghi được vào chunk đã nén, chỉ chậm
    hơn, và dòng trùng vẫn bị bỏ qua; policy sẽ nén chúng sau. Lệnh ghi vào
    một chunk phải chờ chunk đó nén xong lần đầu.
- `timescale.NewView[T](ctx, conf, timescale.ViewSchema{...})` tạo
  continuous aggregate (materialized view) trên một hypertable đã tồn tại:
  `time_bucket(Bucket, cột thời gian)` đặt tên `bucket`, các cột `GroupBy`,
  rồi các `Aggregates` (`Fn`, `Expr`, `As`; `Fn` là `Count`, `Sum`, `Min` hoặc
  `Max`, các giá trị gộp lại được); view được làm mới theo policy
  `Refresh` (`StartOffset`, `EndOffset`, `Schedule`) và xoá bucket sau
  `Retention`. `RealTime` cho phép khi query vẫn tổng hợp thêm các bucket
  chưa được làm mới.
  - `Parent` dựng view từ một view khác của cùng nguồn (phân cấp); view cha
    phải tồn tại, chạy real time và có cùng `GroupBy`, `Aggregates`: các giá
    trị được gộp lại (`Aggregate.MergedSQL`: count thì cộng dồn).
  - `Indexes` là các cột `GroupBy` được index, mỗi cột kèm bucket, lúc tạo
    view. TimescaleDB không index cột nào khác
    (`create_group_indexes = false`): giá trị có thể quá dài so với btree.
  - View được tạo `WITH NO DATA`, và backfill một lần, từ `now - Retention`
    tới `now - Refresh.EndOffset`, khi nó chưa tồn tại, trước khi gắn policy
    (job refresh chạy ngay lúc đó sẽ gây lỗi). Chế độ real time, policy
    refresh và retention được áp dụng ở mỗi lần khởi động; đổi định nghĩa
    (nguồn, `Parent`, bucket, `GroupBy`, `Aggregates`, `Indexes`) thì phải
    dùng tên mới, hoặc xoá view.
  - Backfill bị ngắt giữa chừng (ví dụ hết thời gian setup của collector)
    không được làm tiếp: lần khởi động sau thấy view đã tồn tại. Hai process
    cùng tạo view trên database trống có thể lỗi: khởi động một process trước.
  - Không tạo hay refresh được trong transaction. `View.Refresh(ctx, from,
    to)` làm mới thủ công một khoảng; `View.CollectRows` để query.

## 7.2 Xác thực & phân quyền

[controlplane/pkg](../../staging/src/github.com/sentinez/controlplane/pkg/), và
[common/szsecurity/token](../../staging/src/github.com/sentinez/common/szsecurity/token/) cho token:

| Gói | Chức năng |
|---|---|
| `token` | `TokenGenerator(*typepb.Context)` ký JWT HS256 với secret = base64-decode(`SZ_SECRET_KEY`); claim `auth` = `Context.String()` (prototext), `exp`, `iat`, `iss` = `sentinez.iam`, `aud` = `sentinez.controlplane`. `BearerTokenVerifier` bỏ tiền tố `Bearer `, kiểm tra HMAC (chỉ HS256), hạn dùng (bắt buộc), issuer và audience, rồi parse lại `Context`. `ServiceTokenGenerator(name, ttl)` / `ServiceTokenVerifier` làm điều tương tự cho token service (có `Context.internal`), với `SZ_SERVICE_KEY` và `iss` = `aud` = `sentinez.service`, nên không loại nào dùng thay được loại kia. IAM băm mật khẩu bằng bcrypt (`iam/v1/service/password.go`) |
| `headers` | `GetAuth(ctx)` trả người gọi mà interceptor `authz` đã xác thực, nếu không thì đọc và verify metadata `Authorization` (token user, nếu không thì token service) → `Auth{*typepb.Context}`; `Auth.Check(method)` gọi `perms.Allow` (lỗi `PermissionDenied`); `WithAuth(ctx, auth)`; `WithService(ctx, name)` biến người gọi in-process thành service `name`, ví dụ các job cron |
| `authz` | `Unary()` / `Stream()`, cài cùng nhau bằng `ServerOptions()`: các interceptor từ chối mặc định (xem dưới); `Authorizer`: người gọi được làm gì trong các tenant; `Scoped`: giới hạn request list theo resource của người gọi |
| `loginlimit` | `Limiter`: chặn một key sau N lần đăng nhập thất bại trong một cửa sổ; IAM dùng |
| `passkey` | `NewWebAuthn(conf)` (RP = `core.Name`, RPID = `SZ_HOSTNAME`, origins = `ClientOrigins(conf)`, tức `SZ_CLIENT_ORIGIN` cách nhau bằng dấu phẩy); `Store` in-memory (session WebAuthn + `Registration` đang chờ, xem 7.3) |

`typepb.Context` = `{name, expire_at, user_id, service}`; JWT hết hạn sau 1 giờ.

Phân quyền có hai lớp.

**1. Theo từng call: user hay service.**
`authz.Unary()` và `authz.Stream()` (stream được kiểm tra một lần, lúc mở)
được cài trên mọi gRPC server của control plane bằng
`szgrpc.New(authz.ServerOptions()...)`, `authz.Unary()` trên local conn của
gateway, và từ chối mặc định:

- Mỗi RPC khai báo `option (sentinez.types.v1.x_method)`: `public: true`,
  `internal: true`, hoặc user nào được gọi (xem dưới); codegen sinh hàm
  `Get<Service><Method>()`.
- `public` không cần token (token hợp lệ vẫn được đọc). RPC khác, **kể cả
  RPC không có `x_method`**, cần token hợp lệ.
- Sau đó `perms.Allow(method, internal)` tách hai loại người gọi: service chỉ gọi
  được các RPC đánh dấu `internal`, user gọi các RPC còn lại.
- Các RPC public: `Login`, `CreateAccount`, các RPC passkey register/login
  và các RPC `Status`/`SayHello`.
- Các RPC đánh dấu `internal`: `Sync` của centraldata, `Notify` của comms,
  `GenerateRecaps` của analytic, các RPC của shell và dataplane, và setting của
  edge. Trên kết nối có client certificate đã verify, tên trong token service
  phải trùng CN của certificate.
- `szgrpc.New` và `grpcgateway.NewLocalConn` đặt `recovery.Unary()` và
  `recovery.Stream()` đầu chuỗi: panic của handler làm call
  lỗi `Internal` thay vì dừng process.

**2. Theo từng member: vai trò của người gọi.** Token không chứa tenant hay
vai trò. Mỗi RPC mà user gọi được phải khai báo trong proto member nào được
gọi, nếu không `protoc-gen-go-sz` báo lỗi:

```proto
option (sentinez.types.v1.x_method) = {
  permission: PERMISSION_WRITE
  roles: [ROLE_SUPER_ADMIN, ROLE_ADMIN, ROLE_LEADER, ROLE_MEMBER]
  feature: FEATURE_SEC_RULE // thứ partner cần được bật
};
```

hoặc `no_role: true` khi mọi user đã đăng nhập đều gọi được (`CreateTenant`,
các RPC của IAM về chính người gọi, các danh mục dùng chung: CRS, bot, edge
cluster, condition schema). Interceptor (`interceptor.Authorize`) đọc
membership (`platform.members`) của người gọi và trả `PermissionDenied`
(HTTP 403) khi không membership nào được cấp RPC. Nhiều request chỉ có id, nên
service kiểm tra lại, bằng cùng khai báo đó, trong tenant của dữ liệu được đọc
hoặc ghi (`authz.Authorizer`): người là leader ở một tenant và associate ở
tenant khác chỉ ghi được ở tenant đầu. Call unary đọc membership một lần;
stream đọc lại trong lúc còn mở. Không giữ gì giữa các call, nên thay đổi có
hiệu lực từ call kế tiếp.

| Method | Quyền | Role thấp nhất | Feature của partner |
|---|---|---|---|
| Get/List tenant | READ | `ASSOCIATE` | `PLAT_TENANT` |
| Get/List member | READ | `ASSOCIATE` | `PLAT_MEMBER` |
| Get/List resource, domain route | READ | `ASSOCIATE` | `PLAT_RESOURCE` |
| ghi resource | WRITE | `LEADER` | `PLAT_RESOURCE` |
| Get/List certificate | READ | `ASSOCIATE` | `PLAT_CERTIFICATE` |
| Create/Delete certificate | WRITE | `LEADER` | `PLAT_CERTIFICATE` |
| Get/List SecRule, SecRateLimit, SecRuleset | READ | `ASSOCIATE` | `SEC_RULE` |
| ghi các rule trên | WRITE | `MEMBER` | `SEC_RULE` |
| Get/List traffic, CDN, waiting room rule | READ | `ASSOCIATE` | `DLV_RULE` |
| ghi các rule trên | WRITE | `MEMBER` | `DLV_RULE` |
| Get/List dashboard | READ | `ASSOCIATE` | `ANA_DASHBOARD` |
| ghi dashboard | WRITE | `MEMBER` | `ANA_DASHBOARD` |
| event, histogram, chart, recap | READ | `ASSOCIATE` | `ANA_EVENT` |
| audit log | READ | `ASSOCIATE` | `ANA_AUDIT_LOG` |
| thông báo | READ | `ASSOCIATE` | `COMMS_NOTIFICATION` |
| sửa/xoá tenant, ghi member | WRITE | `ADMIN` | không bao giờ |
| ghi edge cluster, domain route, bot; mở shell trên edge | WRITE | `SUPER_ADMIN` | không bao giờ |
| liệt kê các edge đang chạy | READ | `SUPER_ADMIN` | không bao giờ |
| tạo/xoá user | WRITE | `SUPER_ADMIN` | không bao giờ |

- **Partner** (`ROLE_PARTNER`): member của một tích hợp. Nó chỉ làm được những
  gì admin của tenant bật cho nó: các cặp feature và `READ` / `WRITE`, trong
  `partner_access` của `CreateMember` / `UpdateMember` (update không gửi thì
  giữ nguyên). Đây phải là vai trò duy nhất của member, và RPC không có
  `feature` không bao giờ mở cho nó. Partner đăng nhập như mọi user: chưa có
  API key.
- `UpdateTenant` cần `ADMIN`, nhưng cần `SUPER_ADMIN` khi đổi `plan` (thứ
  tenant trả tiền). Service quyết định việc này vì nó phụ thuộc request, và dùng
  `Authorizer.IsSuperAdmin` cho những việc khác chỉ super admin được làm trong
  một RPC mở cho cả người khác: xem mọi user và account, đọc audit log không
  thuộc tenant nào, tạo tenant ở plan khác `FREE`.
- User không thuộc tenant nào vẫn gọi được RPC `READ`: nó không thấy gì.
  Chỉ với RPC mở cho `ASSOCIATE`: RPC cần vai trò cao hơn có thể trả dữ liệu
  không thuộc tenant nào.
- `TestMatrix` (`pkg/interceptor`) liệt kê ai được gọi từng RPC: sửa nó cùng
  với proto.

Tenant mới bắt đầu ở plan `FREE`; chỉ super admin tạo được tenant ở plan khác,
người khác xin plan đó nhận `PermissionDenied`.

- Thứ bậc `SUPER_ADMIN` > `ADMIN` > `LEADER` > `MEMBER` > `ASSOCIATE` >
  `PARTNER`.
- **Tenant `tnt_sentinez`** (`authz.SentinezTenantId`) vận hành nền tảng.
  szapiserver tạo nó khi khởi động, và không ai xóa được. Vai trò của một
  member ở đây có hiệu lực ở mọi tenant: `ASSOCIATE` đọc được mọi tenant,
  `ADMIN` quản lý được mọi tenant. Chỉ tenant này có super admin:
  `SUPER_ADMIN` không gán được ở tenant khác, và ở đó không có tác dụng. Chỉ
  super admin thêm, sửa hay xóa được member của nó, và super admin cuối cùng
  không thể mất vai trò, bị gỡ hay bị xóa.
- Người gọi ngoài tenant nhận `NotFound` nên không biết gì về tenant; người
  trong tenant nhưng thiếu vai trò nhận `PermissionDenied`.
- Chỉ gán được vai trò tối đa bằng vai trò của chính người gọi, và tenant
  không được mất admin cuối cùng.
- Các list bị giới hạn theo tenant/resource của người gọi (`TenantIds`,
  `ResourceIds`, `Scoped`). Người gọi không thấy gì nhận list rỗng mà không
  query: filter rỗng sẽ khớp mọi thứ. Member của `tnt_sentinez` không bị giới
  hạn, nhưng phải nêu tenant khi đọc audit log (log không thuộc tenant nào chỉ
  dành cho super admin) và thông báo (đã đọc hay chưa được lưu theo từng
  tenant): `ScopedNamedTenants`.
- Rule security lấy tenant từ resource của nó, không từ request.

## 7.3 IAM

Proto: [apps/iam/v1](../../api/proto/sentinez/apps/iam/v1/). Code:
[apps/iam/v1](../../staging/src/github.com/sentinez/controlplane/apps/iam/v1/) — logic
account và user nằm ở `service/service.go`, các luồng WebAuthn ở
`service/passkey.go`.

### Mô hình dữ liệu: một user, mỗi phương thức đăng nhập một account

```mermaid
erDiagram
    USER["User (iam.users)"] {
        string id PK
        string email "danh tính"
        string full_name
    }
    ACCOUNT["Account (iam.accounts)"] {
        string id PK
        string user_id FK
        int provider "LOCAL, PASSKEY"
        string username "LOCAL"
        string password_hash "LOCAL"
        string[] credentials "PASSKEY"
        string provider_user_id "PASSKEY"
    }
    USER ||--o{ ACCOUNT : "mỗi cách đăng nhập một account"
```

- **User** là danh tính: `iam.users` (`id, email, full_name`). Email xác định
  user — mỗi email một user.
- **Account** là một cách đăng nhập của user đó: `iam.accounts` (`id,
  user_id, email, username, password_hash, credentials TEXT[], provider
  INTEGER, provider_user_id`).
- `provider` là enum `iampb.Provider`:

| Provider | Giá trị | Trường sử dụng |
|---|---|---|
| `PROVIDER_LOCAL` | 1 | `username`, `password_hash` (bcrypt) |
| `PROVIDER_PASSKEY` | 2 | `credentials` (mỗi passkey một JSON `webauthn.Credential`), `provider_user_id` (WebAuthn user handle) |

Các quy tắc service đảm bảo:

- Mỗi user có tối đa một account cho mỗi provider. Nhiều passkey của một
  user là nhiều phần tử trong `credentials` của account passkey duy nhất.
- Mọi account mang email của user sở hữu nó.
- Đăng nhập tra account **trong phạm vi một provider**: mật khẩu không bao
  giờ khớp với account passkey và ngược lại.
- Access token được tạo từ `User`, bất kể đăng nhập bằng account nào
  (`newAccessToken`). Không có tài khoản dựng sẵn: super admin cũng là user.

### Super admin đầu tiên

Super admin do super admin khác tạo, nên người đầu tiên lấy từ cấu hình. Khi khởi
động, nếu `tnt_sentinez` chưa có super admin nào, `EnsureSuperAdmin`
(`service/superadmin.go`) tạo một user có account mật khẩu từ
`SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL` và `SZ_ADMIN_PASSWORD`, và cho user đó làm
member của `tnt_sentinez` với `ROLE_SUPER_ADMIN`:

- Khi đã có super admin thì không đọc các cấu hình này nữa: đổi mật khẩu ở đó
  không có tác dụng.
- Account đã tồn tại chỉ trở thành super admin nếu đúng mật khẩu đó; nếu không
  szapiserver không khởi động, vì ai cũng có thể đã đăng ký bằng tên này.
- Thiếu một trong ba giá trị: szapiserver vẫn khởi động kèm cảnh báo, và không có
  super admin.

Khi không ai đăng nhập được bằng super admin nữa:
`make sz.apiserver.admin.reset` (`szapiserver --reset_super_admin`), chạy ở nơi có
cấu hình và tới được database, trả lại cho user đó vai trò và mật khẩu trong cấu
hình, rồi thoát. Lệnh không chiếm account nào nằm ngoài `tnt_sentinez`.

### Thêm phương thức đăng nhập

Email chưa được xác minh, nên không bao giờ gắn account vào user chỉ vì
trùng email:

- **Đăng ký** (không có token) chỉ được chấp nhận với email chưa thuộc user
  nào. Nó tạo `User` và `Account` đầu tiên trong một transaction
  (`createUserAccount`).
- **User đã tồn tại** chỉ thêm phương thức khi đang đăng nhập; user lấy từ
  token, không lấy từ request. Hiện mới có cho passkey
  (`PasskeyLinkChallenge`).

### RPC

| RPC | REST | Hành vi |
|---|---|---|
| `Login` | `PUT /iam/login` | Tìm account `LOCAL` theo username/email, bcrypt, lấy user, cấp token. Số lần thất bại bị giới hạn: 10 mỗi account và 50 tổng mỗi client trong 15 phút, sau đó `ResourceExhausted` (HTTP 429) tới hết cửa sổ. Client là hop `X-Forwarded-For` cuối cùng |
| `CreateAccount` | `POST /iam/account` | Đăng ký bằng mật khẩu. Từ chối (`AlreadyExists`) username hoặc email đã có account `LOCAL`, và email đã thuộc một user; sau đó tạo `User` + account `LOCAL` |
| `CreateUser` | — (chỉ gRPC) | Chỉ super admin. Tạo `User` không kèm account nếu email chưa có |
| `GetUser` | `GET /iam/user` | Theo `id` (từ `iam.users`); người gọi chỉ lấy được chính mình hoặc user chung tenant (user bất kỳ nếu là member của `tnt_sentinez`), ngoài ra `NotFound` |
| `ListUsers` | `GET /iam/users` | Lọc `ids`, `emails`, phân trang. Super admin nhận đúng những gì mình hỏi, người gọi khác: với `ids` chỉ giữ chính mình và user chung tenant; với `emails` là khớp chính xác (tối đa 5, để mời); không truyền gì thì chỉ chính mình |
| `UpdateUser` | — | Cập nhật `full_name`, `email` |
| `DeleteUser` | `DELETE /iam/user/{id}` | Chỉ super admin. Xoá user, các membership tenant và toàn bộ account của nó trong một transaction; không xoá được super admin cuối cùng |
| `ListAccounts` | `GET /iam/accounts` | Yêu cầu token; lọc `ids/emails/user_ids/usernames`; mỗi phần tử có `provider`. Người gọi chỉ lấy account của chính mình, super admin lấy được của mọi người |
| `Status` | `GET /iam/status` | Yêu cầu token. Gọi Greeter.Status trong tiến trình, trả về `Context` của token |
| `PasskeyRegisterChallenge` | `GET /iam/passkey/register/challenge` | Đăng ký bằng passkey, bước 1. Cần email chưa thuộc user nào |
| `PasskeyLinkChallenge` | `GET /iam/passkey/link/challenge` | Thêm passkey cho user đang đăng nhập, bước 1. Yêu cầu token |
| `PasskeyRegisterVerify` | `POST /iam/passkey/register/verify` | Bước 2 của cả hai: xác minh phản hồi của authenticator rồi mới ghi |
| `PasskeyLoginChallenge` | `GET /iam/passkey/login/challenge` | `BeginLogin` cho account `PASSKEY` của username/email |
| `PasskeyLoginVerify` | `PUT /iam/passkey/login/verify` | `ValidateLogin`, cập nhật credential (sign count), cấp token |

### Các luồng passkey

Trạng thái giữa hai bước là một `iampb.PasskeyCeremony` theo `session_id`
trả về: `SessionData` của WebAuthn (`session`, JSON của thư viện:
`passkey.NewCeremony` / `passkey.Session`) và, với đăng ký, một
`iampb.PasskeyRegistration{user_id, email, handle}`. `iamrepos.ICeremony` của
apiserver là bảng `iam.passkey_ceremonies` (`ceremonyrepo`, mỗi dòng
một `iampb.PasskeyCeremonyRecord`: ceremony dạng protobuf, được `seal`
mã hoá bằng `SZ_DATA_KEY` với session id, vì nó chứa challenge và email;
`expires_at` sau một giờ), nên challenge do một bản sao cấp được trả lời ở
bất kỳ bản sao nào, và còn nguyên sau khi restart. `Take` xoá dòng
`RETURNING` nó nếu chưa hết hạn: một challenge chỉ được trả lời một lần, dù
xác minh được hay không, kể cả khi hai bản sao cùng nhận câu trả lời. Mỗi
`Save` xoá các dòng đã hết hạn. Bảng này không nằm trong `schema.All()`:
centraldata không sao chép nó.

**Đăng ký** (`PasskeyRegisterChallenge` → `PasskeyRegisterVerify`)

1. Challenge: đầu vào phải là email (ngược lại `InvalidArgument`) chưa
   thuộc user nào (`AlreadyExists`). Sinh một handle ngẫu nhiên; không ghi
   gì vào DB.
2. Verify: ceremony được lấy ra khỏi store — mỗi session chỉ hoàn tất
   được một lần; ceremony của challenge đăng nhập không đăng ký được gì
   (`NotFound`). `CreateCredential` kiểm tra phản hồi của authenticator.
   Chỉ sau đó, và sau khi kiểm tra lại email vẫn còn trống, `User`
   (`full_name` = email) và account `PASSKEY` mới được tạo trong một
   transaction. Phản hồi sai hoặc giả mạo không để lại dòng nào.

**Thêm passkey** (`PasskeyLinkChallenge` → `PasskeyRegisterVerify`)

1. Challenge: user đọc từ token. Nếu đã có account passkey thì dùng lại
   handle của nó, chưa có thì sinh mới. `Registration.UserId` được đặt.
2. Verify: vì có `UserId`, lời gọi phải mang token của đúng user đó (ngược
   lại `Unauthenticated` / `PermissionDenied`). Credential được thêm vào
   account passkey của user, hoặc tạo account nếu đây là passkey đầu tiên.
   Nếu handle của account khác với handle đã cấp cho authenticator, lời gọi
   lỗi `InvalidArgument` và client làm lại từ đầu.

**Đăng nhập** (`PasskeyLoginChallenge` → `PasskeyLoginVerify`)

1. Challenge: tìm account `PASSKEY` theo username/email (`NotFound` nếu
   user chưa có) và lưu session.
2. Verify: lấy ceremony ra (trả lời sai thì phải xin challenge mới), tìm
   account theo handle lưu trong session
   (`GetByProviderUserId`), kiểm tra assertion, lưu credential đã cập nhật,
   cấp token cho user của account.

`AccountX` bọc `iampb.Account` để cài `webauthn.User`. WebAuthn user handle
là `provider_user_id`, một giá trị không mang nghĩa, nên không đổi khi
email đổi. Mọi passkey của một user dùng chung handle này.

### Các hàm tra cứu của repo

| Hàm | Dùng cho |
|---|---|
| `accounts.GetByProvider(provider, usernameOrEmail)` | Đăng nhập và kiểm tra trùng của một phương thức |
| `accounts.GetByProviderUserId(provider, id)` | Đăng nhập passkey: account của một WebAuthn handle |
| `accounts.GetByUserId(provider, userId)` | Account của một user theo provider |
| `accounts.GetByUsernameOrEmail(input)` | Mọi provider — chỉ để kiểm tra tồn tại, không dùng để xác thực |
| `accounts.DeleteByUserId(userId)` | Dùng bởi `DeleteUser` |
| `users.GetByEmail(email)` | Email thuộc user nào |

"Không tìm thấy" là `szerror.ErrNotFound`; helper `found` của service đổi nó
thành kết quả nil.

### Nâng cấp DB đang có

`provider` trước đây là cột `TEXT` không bao giờ được ghi. Tầng storage
thêm cột còn thiếu nhưng không bao giờ đổi kiểu cột (7.1), nên DB tạo trước
mô hình này vẫn giữ cột cũ và mọi truy vấn theo provider sẽ lỗi. Hãy tạo
lại bảng accounts (`<mode>_sentinez_iam_accounts`) hoặc tự đổi kiểu cột.
Passkey đăng ký trước thay đổi này được cấp email làm user handle, nên
authenticator của chúng chỉ hoạt động khi `provider_user_id` = email.

Các unique index (7.1) được tạo lúc khởi động và sẽ lỗi trên bảng đã có dữ
liệu trùng (`could not create unique index ...`): apiserver không khởi động
cho tới khi xoá các dòng trùng. Tìm chúng bằng, ví dụ,
`SELECT email, count(*) FROM <mode>_sentinez_iam_users WHERE email <> ''
GROUP BY email HAVING count(*) > 1`.

## 7.4 Platform

Proto: [apps/platform/v1](../../api/proto/sentinez/apps/platform/v1/). Một
`Resource` gồm `id, tenant_id, name, domain, locations, status, tls_mode`, lưu
trong bảng `platform.resources` mỗi field một cột (`locations` dạng JSONB,
các `edgepb.Location` của domain). `CreateResource` mang một
`edgepb.Resource` (`resource`), được `normalize.TenantResource` tách
thành các field này; `UpdateResource` mang một `Resource` và một
`update_mask` (xem [Cập nhật](#cập-nhật-và-update_mask));
edge nhận lại setting qua `normalize.EdgeSetting` / `EdgeResource`, với
`id` luôn là `id` của resource. Service
đổi domain về chữ thường như edge so khớp, và từ chối resource không có
domain.

`CreateResource`, `UpdateResource` và `ImportResource` cũng từ chối những
gì edge sẽ không nạp, thay vì lưu một resource không bao giờ được phục vụ
(edge vẫn giữ kiểm tra của nó, `Registry.claim`): namespace hoặc tên miền
riêng mà resource khác đang giữ (`AlreadyExists`), và tên miền riêng nằm
dưới domain nội bộ của edge, `SZ_EDGE_DOMAIN` của apiserver, nơi các tên
thuộc về namespace (`InvalidArgument`, dù resource có namespace hay
không). Update chỉ kiểm tra khi đổi namespace hoặc domain: resource lưu từ
trước, không có namespace và nằm dưới domain nội bộ, chuyển sang mô hình
hiện tại bằng cách đặt `namespace` và xoá `domain` trong cùng một update.

| RPC | REST | Ghi chú |
|---|---|---|
| `ListResource` | `GET /platform/resources` | Lọc `status`, `resource_name` (`name`), `resource_domain` (`domain`), `tenant_ids` |
| `CreateResource` | `POST /platform/resource` | Bắt buộc `resource` có `domain` |
| `UpdateResource` | `PUT /platform/resource` | Ghi các trường của `resource` mà `update_mask` nêu, trong `name`, `domain`, `locations`, `status`, `tls_mode` |
| `DeleteResource` | `DELETE /platform/resource` | |
| `GetResource` | `GET /platform/resource` | `default=true` → resource bỏ các location |
| `GetResourceByDomain` | `GET /platform/resource/{resource_domain}` | Lấy bản ghi đầu tiên khớp domain |
| `Status` | `GET /platform/status` | |

Service kiểm tra vai trò của người gọi trong tenant của resource (xem 7.2).

### CA certificate

Proto: [apps/platform/v1](../../api/proto/sentinez/apps/platform/v1/). Một
`CaCertificate` là một chứng chỉ của resource, cùng các trường được parse từ
PEM (`subject`, `issuer`, `provider`, `serial_number`, `fingerprint_sha256`,
`not_before`, `not_after`, `self_signed`) và `usage`: `UPSTREAM` (kiểm tra các
máy chủ origin), `CLIENT` (kiểm tra chứng chỉ client, mTLS), `SERVER`
(chứng chỉ TLS mà edge trình ra) hoặc `UPSTREAM_CLIENT` (chứng chỉ client mà
edge trình cho máy chủ origin, mTLS). Hai usage sau là leaf: chứng chỉ không
cần là CA, và luôn có khoá riêng. Bản
ghi bất biến: chỉ tạo, đọc và xoá, không cập nhật. PEM và khoá riêng được mã
hoá bằng `SZ_DATA_KEY` trong database, API không bao giờ trả khoá về
(`has_private_key` cho biết có khoá hay không). Fingerprint là duy nhất trong
một resource.

| RPC | REST | Ghi chú |
|---|---|---|
| `CreateCaCertificate` | `POST /platform/cacertificate` | `pem` chứa một hoặc nhiều chứng chỉ, mỗi chứng chỉ lưu thành một bản ghi |
| `GetCaCertificate` | `GET /platform/cacertificate` | Theo `id` (`cacrt_...`) |
| `ListCaCertificate` | `GET /platform/cacertificates` | Phân trang, giới hạn theo các resource của người gọi |
| `DeleteCaCertificate` | `DELETE /platform/cacertificate` | |

`CreateCaCertificate` nhận:

- Một bundle gồm số chứng chỉ bất kỳ. Mỗi chứng chỉ phải chưa hết hạn, phải là
  CA (trừ khi usage là `SERVER` hoặc `UPSTREAM_CLIENT`), và không được lặp. Chữ nằm giữa các khối PEM
  bị từ chối.
- Một khoá riêng, trong `private_key` hoặc là một khối của `pem` (tối đa một
  khoá, tính cả hai nơi). Khoá được gắn vào chứng chỉ khớp với nó trong bundle,
  nên có thể tải cả chain (leaf + intermediate) kèm khoá của leaf; khoá không
  khớp chứng chỉ nào, hoặc được mã hoá bằng passphrase, bị từ chối. Usage
  `SERVER` và `UPSTREAM_CLIENT` bắt buộc có khoá.

### Edge cluster và route của domain

Một `EdgeCluster` (`ecl_...`, bảng `platform.edgeclusters`) là một cụm edge
node tại một nơi: `name`, `region` (`NA`, `EU`, `APAC`), `city`, `country`
(ISO 3166-1 alpha-2), `status` (`HEALTHY`, `DEGRADED`, `DOWN`; mặc định
healthy khi tạo), `nodes` và các địa chỉ `anycast` DNS trả về cho cụm. Cluster
không thuộc tenant nào: mọi người gọi đã đăng nhập đều đọc được, nhưng chỉ
super admin được ghi (`roles` của các RPC này).

Một `DomainRoute` (bảng `platform.domainroutes`, `targets` lưu JSONB) là cách
DNS điều hướng một resource tới các cluster: `policy` (`GEO`, `LATENCY`,
`WEIGHTED`, `FAILOVER`) và `targets`, mỗi target là một cluster kèm `weight`
(weighted, tổng bằng 100) hoặc `priority` (failover, 1 là chính, không trùng).
Mỗi resource có một route, id là phần ngẫu nhiên của id resource với prefix
`edrt_`.

| RPC | REST | Ghi chú |
|---|---|---|
| `ListEdgeCluster` | `GET /platform/edge/clusters` | Lọc `region`, phân trang |
| `GetEdgeCluster` | `GET /platform/edge/cluster` | Theo `id` |
| `CreateEdgeCluster` | `POST /platform/edge/cluster` | Super admin; bắt buộc `name` và `region` |
| `UpdateEdgeCluster` | `PUT /platform/edge/cluster` | Super admin; ghi các trường của `cluster` mà `update_mask` nêu |
| `DeleteEdgeCluster` | `DELETE /platform/edge/cluster` | Super admin; bị từ chối khi còn route trỏ tới cluster |
| `ListEdgeNode` | `GET /platform/edge/nodes` | Super admin; các edge đang chạy đã đăng ký trong Consul, qua `szshell` |
| `OpenEdgeShell` | `POST /platform/edge/shell` | Super admin; WebSocket và ticket dùng một lần của một shell chỉ đọc edge `node` |
| `ListDomainRoute` | `GET /platform/edge/routes` | Giới hạn theo các resource của người gọi, lọc `resource_ids` |
| `SetDomainRoute` | `PUT /platform/edge/route` | Super admin; thay route của `resource_id`, mỗi target là một cluster có thật, không lặp |
| `DeleteDomainRoute` | `DELETE /platform/edge/route` | Super admin |

Trang console `/d/operations/edge` vẽ chúng; với `NEXT_PUBLIC_USE_SAMPLE=true`
trang dùng dữ liệu mẫu khi một lời gọi lỗi.

## 7.5 Security

Proto: [apps/security/v1](../../api/proto/sentinez/apps/security/v1/). Bảng
`security.secrules` (`id, name, description, expr JSONB, status, priority,
action JSONB`).

| RPC | REST |
|---|---|
| `CreateSecRule` | `POST /security/secrule` |
| `GetSecRule` | `GET /security/secrule/{id}` |
| `UpdateSecRule` | `PUT /security/secrule/{id}` |
| `DeleteSecRule` | `DELETE /security/secrule/{id}` |
| `ListSecRules` | `GET /security/secrules` (lọc `ids`, phân trang) |
| `Status` | `GET /security/status` |

Service kiểm tra `secrule` bắt buộc khi tạo/sửa; `UpdateSecRule` đọc bản
ghi rồi ghi các trường mà `update_mask` nêu (xem
[Cập nhật](#cập-nhật-và-update_mask)). Rule lưu ở đây tới
edge qua centraldata (xem [CentralData](#centraldata-đồng-bộ-các-bảng-xuống-edge)).

#### Danh mục bot

`Bot` (`bot_...`, [types/observe/v1](../../api/proto/sentinez/types/observe/v1/bot.proto),
bảng `security.bots`) là một bot đã biết: `name`, `provider`, `description`,
`url`, `tags`, và thứ để nhận diện request của nó, `user_agents` và `ips`
(địa chỉ hoặc dải CIDR, bắt đầu từ địa chỉ mạng). Như các edge cluster, bot
không thuộc tenant nào: mọi người đã đăng nhập đều đọc được, chỉ super admin
được ghi. Bảng ban đầu trống và chưa đồng bộ xuống edge: chưa có gì dùng nó để
khớp request.

| RPC | REST | Ghi chú |
|---|---|---|
| `ListBots` | `GET /security/bots` | Lọc `query` (một phần tên hoặc nhà cung cấp), phân trang |
| `GetBot` | `GET /security/bot/{id}` | |
| `CreateBot` | `POST /security/bot` | Super admin; bắt buộc `name` |
| `UpdateBot` | `PUT /security/bot/{id}` | Super admin; các trường của `bot` mà `update_mask` nêu |
| `DeleteBot` | `DELETE /security/bot/{id}` | Super admin |

Trang console là `/d/analytic/bot/directory`.

### Delivery

Proto: [apps/delivery/v1](../../api/proto/sentinez/apps/delivery/v1/),
module `controlplane/apps/delivery/v1`, chạy in-process trong apiserver.
Bảng `delivery.trafficrules` (`id, name, description, expr JSONB, status,
priority, action, action_params JSONB`, các cột owner): các traffic rule
của resource (xem [04-rule-engine.md](04-rule-engine.md#traffic-rule)). Bảng
`delivery.cdnrules` (`id, name, description, expr JSONB, status, priority`,
các cột owner): các CDN rule, edge cache các request GET mà chúng khớp.
Bảng `delivery.waitingroomrules` (`id, name, description, expr JSONB,
status, priority, max_concurrent, session_duration, refresh_interval,
message`, các cột owner): các phòng chờ, mỗi phòng là hàng đợi của các
request mà expression của nó khớp (mọi request nếu không có expression).

| RPC | REST |
|---|---|
| `CreateTrafficRule` | `POST /delivery/trafficrule` |
| `GetTrafficRule` | `GET /delivery/trafficrule/{id}` |
| `UpdateTrafficRule` | `PUT /delivery/trafficrule/{id}` |
| `DeleteTrafficRule` | `DELETE /delivery/trafficrule/{id}` |
| `ListTrafficRules` | `GET /delivery/trafficrules` (lọc `ids`, `resource_ids`, phân trang) |
| `CreateCDNRule` | `POST /delivery/cdnrule` |
| `GetCDNRule` | `GET /delivery/cdnrule/{id}` |
| `UpdateCDNRule` | `PUT /delivery/cdnrule/{id}` |
| `DeleteCDNRule` | `DELETE /delivery/cdnrule/{id}` |
| `ListCDNRules` | `GET /delivery/cdnrules` (lọc `ids`, `resource_ids`, phân trang) |
| `CreateWaitingRoomRule` | `POST /delivery/waitingroomrule` |
| `GetWaitingRoomRule` | `GET /delivery/waitingroomrule/{id}` |
| `UpdateWaitingRoomRule` | `PUT /delivery/waitingroomrule/{id}` |
| `DeleteWaitingRoomRule` | `DELETE /delivery/waitingroomrule/{id}` |
| `ListWaitingRoomRules` | `GET /delivery/waitingroomrules` (lọc `ids`, `resource_ids`, phân trang) |
| `Status` | `GET /delivery/status` |

Quyền truy cập theo resource, như rule của security. `REDIRECT` và
`ROUTE_TO` cần `action_params.location` trên một dòng. Một phòng chờ active
cần `max_concurrent` tối thiểu 1, và các khoảng thời gian, nếu có, phải
dương. Khi khởi động, `delivery.trafficRules`, `delivery.cdn` và
`delivery.waitingRooms` của `proxy.yaml` được import vào đây theo tên.
Centraldata đồng bộ cả ba bảng, và edge đặt các row của một resource làm
`delivery.trafficRules`, `delivery.cdn` và `delivery.waitingRooms` của nó.

### Cập nhật và update_mask

`UpdateResource`, `UpdateTenant`, `UpdateSecRule`, `UpdateSecRateLimit`,
`UpdateSecRuleset` và `UpdateTrafficRule` nhận model (`resource`, `tenant`, `secrule`, ...) và
một `google.protobuf.FieldMask` `update_mask`, đọc theo AIP-134:

- không có path: các trường được set trong model (mask ngầm định)
- `*`: mọi trường được phép cập nhật
- còn lại: các path của nó; trường được nêu mà model để trống thì bị xoá,
  path không phải trường được phép cập nhật trả về `InvalidArgument`

Trong body JSON, mask là chuỗi tên lowerCamelCase:
`"updateMask": "name,timeWindow"`. Service đọc bản ghi đang lưu, chép các
trường trong mask lên nó bằng `protobuf.ApplyMask`, kiểm tra kết quả
(domain của resource và plan của tenant là bắt buộc, rate limit và core
ruleset được validate toàn bộ), rồi repo `Update(ctx, model, paths)` chỉ
ghi các cột của các path đó (`sqlb.M.Only`). Mỗi service tự liệt kê
các trường được phép cập nhật; id, owner và tenant không bao giờ đổi.
`UpdateMember` và `UpdateUser` chỉ đặt một trường (`roles`, `full_name`)
nên không nhận mask.

## 7.6 Analytic, Comms, Greeter, CentralData

| Domain | Trạng thái |
|---|---|
| Analytic | `ListActivities` (`GET /analytic/activities`, cần token) trên bảng `analytic.activities` (`id, resource_id, unique_visitor INTEGER[]`), cùng các API đọc event của edge và histogram của chúng (xem [Analytic: đọc event](#analytic-đọc-event)). Chạy trong tiến trình apiserver |
| Comms | Thông báo của các tenant: `ListNotifications` và stream `ServerStreamNotification` mà apiserver chuyển thành SSE (xem [Comms: thông báo](#comms-thông-báo)). Chạy trong tiến trình apiserver |
| Greeter | Service mẫu: `SayHello` (`GET /greeter/say?name=`) trả lời kèm thời gian; `Status`. Có binary riêng `szgreeter` và cũng chạy in-process trong apiserver |
| CentralData | `Status`, và `Sync`: stream nạp các bảng cho edge, xem dưới. Binary `szcentraldata` |
| Collector | `Status`, cùng phần thu nạp event của edge từ Kafka (bên dưới). Binary `szcollector` |

### CentralData: đồng bộ các bảng xuống edge

`szcentraldata` giữ các bảng trong `SZ_SYNC_TABLES` (mặc định:
`security.secrules`, `security.secratelimits`, `security.secrulesets`,
`delivery.trafficrules`, `delivery.cdnrules`, `platform.resources`,
`platform.cacertificates`) trong go-memdb, và edge leader
của mỗi zone đi theo nó thay cho các edge khác:

```mermaid
flowchart LR
    pg[("postgres")] -- "trigger: pg_notify(id)" --> cd["szcentraldata<br/>go-memdb"]
    cd -- "Olric pub/sub:<br/>từng thay đổi" --> leader["Edge leader<br/>của một zone"]
    cd -- "Sync, gRPC stream:<br/>mọi row, khi được bầu" --> leader
    leader -- "SyncMap<br/>sentinez.dmz.edge.central" --> edges["Mọi edge"]
```

- **Phát hiện thay đổi.** Khi khởi động, `postgres.NewNotifying` tạo từng
  bảng và một trigger `AFTER INSERT OR UPDATE OR DELETE` gọi `pg_notify` với
  id của row. `Syncer`
  ([service/syncer.go](../../staging/src/github.com/sentinez/controlplane/apps/centraldata/v1/service/syncer.go))
  `LISTEN` trước rồi mới nạp các bảng, nên không thay đổi nào lọt vào giữa.
  Với mỗi notification nó đọc lại row và áp dụng (hoặc xoá khi row không
  còn). Mỗi phút nó so các bảng với bộ nhớ để bắt notification postgres làm
  rơi. Mất kết nối thì nạp lại các bảng và bắt đầu epoch mới. Mỗi lần nạp
  log tiến độ từng bảng (`centraldata: load <table> i/n: rows, upserted,
  deleted in ...`); lần đối soát chỉ log các bảng có thay đổi.
- **Version.** Mỗi lần ghi vào bộ nhớ tăng version; một `Change` mang
  `(table, op, id, row, version, epoch)`. `epoch` đổi khi lịch sử không còn
  liền mạch.
- **Leader được bầu: `Sync`**, RPC stream duy nhất. Nó gửi mọi row dưới dạng
  `Change`, rồi một `Snapshot{version, epoch}`. Các row là của version đó:
  edge áp các thay đổi được publish sau nó.
- **Live: Olric.** Centraldata publish mỗi `Change` trong một `Envelope` ký
  HMAC-SHA256 bằng `SZ_SYNC_KEY`, trên channel
  `sentinez.centraldata.changes` của cluster edge (`SZ_OLRIC_URI`,
  `olric://` hoặc `olrics://` qua TLS proxy, bằng Olric cluster client xác
  thực bằng `SZ_OLRIC_PASSWORD`: nó không là member). Các host trong URI là
  seed: node nhận publish sẽ chuyển tiếp tới subscriber của mọi node, nên
  publisher ([publisher.go](../../pkg/cluster/publisher.go)) chỉ giữ
  pub/sub trên một seed, là seed đầu tiên trả lời lúc khởi động (seed chết
  thì bỏ qua, chỉ lỗi khi không seed nào trả lời). Khi publish lỗi, nó
  chuyển sang seed kế tiếp và thử lại một lần; thay đổi vẫn bị mất thì
  edge sẽ bù lại như bên dưới. Pub/sub là at-most-once, nên
  edge ([internal/dmz/dmzsync](../../internal/dmz/dmzsync/follower.go))
  subscribe trước khi gọi `Sync`, bỏ những gì không ký bằng key hoặc không
  nằm sau snapshot, và nạp lại khi version bị hụt, epoch đổi, hoặc mỗi 5
  phút.
- **Row mà edge không giải mã được không chặn phần còn lại.** centraldata gửi
  mọi bảng của nó: row của bảng edge không biết thì bị bỏ qua. Row của bảng
  edge biết nhưng khác kiểu hoặc hỏng thì giữ nguyên setting của resource đó
  cho tới khi có row hiểu được thay thế; các resource khác vẫn cập nhật. Khi
  không có gì cho biết resource của nó (chưa từng giữ, không đọc được owner),
  row bị bỏ qua và ghi một lỗi vào log.
- **Row quá lớn cũng không chặn phần còn lại.** Mỗi row là một message gRPC
  trong stream chở row của mọi tenant
  ([rowsize](../../staging/src/github.com/sentinez/controlplane/pkg/rowsize/rowsize.go)).
  Control plane từ chối, với `INVALID_ARGUMENT`, rule, ruleset hoặc resource
  trên 1 MiB sau khi mã hoá, và `action_params` trên 16 KiB. centraldata bỏ
  row trên 4 MiB (được ghi bằng cách khác) và ghi lỗi vào log ở mỗi lần đối
  soát: các edge coi như nó đã bị xoá, kể cả khi đang giữ bản cũ hơn. Client
  nhận message tới 8 MiB.
- **Chỉ leader theo centraldata.** Follower chạy trong một `leader.Task`
  của leader zone ([03-edge.md](03-edge.md), `Server.Lead`) và dừng khi hết
  term, nên centraldata chỉ phục vụ một `Sync` mỗi zone thay vì mỗi edge.
  `central.Sink` của nó giữ các row và dựng lại `edgepb.Setting` của
  mỗi resource có row thay đổi (server của resource, rule, limiter và core
  ruleset), trên nền setting của file cho namespace đó, nếu có: ruleset của
  file được dùng khi các bảng không có ruleset nào. Chỉ resource
  active, hoặc lưu không có status, mới có setting: resource disabled hoặc pending bị gỡ khỏi các edge như khi bị xoá, kể cả
  domain nội bộ, và namespace trở về file của edge nếu file giữ nó. Nó ghi
  setting vào `SyncMap` `sentinez.dmz.edge.central` theo
  resource id (setting không đổi thì không ghi lại), và mọi edge, kể cả
  leader, nạp những gì map giữ (`Registry.applyCentral`); setting từ các
  bảng chiếm domain của setting từ file. Map nằm trong DMap của Olric, nên
  edge khởi động lúc chưa có leader vẫn nạp được setting ghi gần nhất.
  Leader mới bắt đầu với sink rỗng: lần nạp đầu xoá khỏi map những gì
  snapshot không có, tức các resource bị xoá trong lúc zone không có leader.
  Leader đã bị hạ vẫn có thể ghi cho tới khi nhận ra mất lock (TTL session
  Consul), rồi dừng ngay, kể cả khi đang dựng lại dở. Map giữ lần ghi sau
  cùng, nên một setting cũ nó ghi sau lần nạp của leader kế tiếp sẽ đè lên
  setting mới, cho tới lần resync kế của leader đó (trong vòng 5 phút): nó
  thấy một setting không phải do mình ghi và dựng lại. Không có `SZ_SERVICE_TOKEN` thì leader không theo
  centraldata; nếu không tới được centraldata, các edge chạy bằng file và
  cluster, và leader thử lại nền. Lần resync chỉ dựng lại các resource có
  row thay đổi, những resource mà setting đã bị node khác ghi đè, những
  resource có setting bên dưới (của `szctl` hoặc file) đã thay đổi, và những
  resource map còn giữ mà snapshot không còn; các lần
  ghi của một lượt dựng lại dùng chung timeout 30s, quá hạn thì chỉ áp trên
  leader và lần đối soát của map sẽ chia sẻ sau.
- **Độ trễ.** Thay đổi tới leader qua Olric pub/sub, rồi tới các edge khác
  qua `SyncMap` (một lần `Put` vào DMap, rồi publish): vài mili-giây, cộng
  thời gian dựng lại store trên mỗi edge. Tin mất giữa leader và một edge
  được lần đối soát của map sửa, trong vòng 30s; tin mất giữa centraldata
  và leader được sửa ở thay đổi kế tiếp (hụt version) hoặc lần resync,
  trong vòng 5 phút.
- **Log debug** (`edge: centraldata: ...`): leader log những gì nó nạp
  (`loaded N rows`, `received <op> <table> <id>, version`) và những gì nó
  ghi (`rebuild resource` / `remove resource`); mọi edge log từng thay đổi
  của map, `written here as the leader` hoặc `synced from the leader <node>`
  (`SyncMap.Origin`).
- **Tin cậy.** `Sync` chỉ mở cho service (`internal: true`). Edge gọi qua mTLS
  (certificate của CA nội bộ, `hack/mkcert-internal.sh`) với token service
  (`szservicetoken -name <CN của certificate>`, ở
  `staging/src/github.com/sentinez/tools/cmd`) ký bằng
  `SZ_SERVICE_KEY`, chỉ centraldata giữ: edge giữ token, không giữ key.
  Tên trong token phải là CN của certificate của kết nối. Token service không
  mở method nào không đánh dấu `internal`, và token user không bao giờ mở được
  `Sync`.
- **CA certificate** đi đúng như bảng lưu: pem và private key vẫn được seal
  bằng `SZ_DATA_KEY`, thứ centraldata không bao giờ đọc. Edge đặt chúng vào
  `ingress.tls` của setting theo usage (`SERVER` → `certificates`,
  `UPSTREAM` → `upstream_cas`, `UPSTREAM_CLIENT` → `upstream_certificates`)
  và chỉ mở khi nạp setting (xem [03-edge.md](03-edge.md#upstream-tls-ca-riêng-mtls)). Ai
  subscribe được channel Olric của edge cũng chỉ thấy bản đã seal.

### Thiết lập mTLS nội bộ (edge → centraldata)

Edge gọi centraldata qua mTLS: mỗi bên trình certificate của cùng một CA nội
bộ và chỉ tin CA đó (TLS 1.3, server bắt buộc client certificate). Edge còn
trình token service có tên là CN của certificate của nó. Không có
`SZ_TLS_CA`, `SZ_TLS_CERT` và `SZ_TLS_KEY` thì kết nối là plaintext; đặt cả ba
hoặc không đặt cái nào.

1. **Cấp certificate** (`hack/mkcert-internal.sh <out-dir> <service> [<san> ...]`).
   Lần chạy đầu tạo CA (`ca.pem`, `ca-key.pem`); mỗi lần chạy cấp
   `<service>.pem` và `<service>-key.pem`, hiệu lực 365 ngày. Edge kiểm tra tên
   server `sentinez.apps.centraldata`, nên certificate của server phải có tên
   này làm SAN:

   ```sh
   hack/mkcert-internal.sh certs/internal centraldata sentinez.apps.centraldata
   hack/mkcert-internal.sh certs/internal edge-1
   ```

   CN của certificate edge (`edge-1`) là tên token của nó. Giữ `ca-key.pem`
   offline: các service chỉ nhận `ca.pem`, certificate và key của chính nó.

2. **Ký token service**, ở nơi giữ `SZ_SERVICE_KEY` (key base64,
   `openssl rand -base64 32`; centraldata giữ, edge không bao giờ giữ):

   ```sh
   cd staging/src/github.com/sentinez/tools
   SZ_SERVICE_KEY=... go run ./cmd/szservicetoken -name edge-1 -ttl 720h
   ```

   `-name` phải bằng CN của certificate edge; `-ttl` mặc định 30 ngày, nên
   cần cấp lại token trước khi hết hạn.

3. **Cấu hình các service** (env, các biến này không có flag):

   | Service | Cấu hình |
   |---|---|
   | centraldata | `SZ_TLS_CA=certs/internal/ca.pem`, `SZ_TLS_CERT=certs/internal/centraldata.pem`, `SZ_TLS_KEY=certs/internal/centraldata-key.pem`, `SZ_SERVICE_KEY`, `SZ_SYNC_KEY` |
   | edge | `SZ_TLS_CA=certs/internal/ca.pem`, `SZ_TLS_CERT=certs/internal/edge-1.pem`, `SZ_TLS_KEY=certs/internal/edge-1-key.pem`, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY` (cùng giá trị với centraldata), `SZ_DATA_KEY` |

   Edge tìm centraldata qua Consul (`SZ_CONSUL_URI`). Có `SZ_SERVICE_TOKEN` thì
   edge theo dõi centraldata.

4. **Kiểm tra**: client không có certificate của CA bị từ chối (CDT-02 của
   [14-test-plan.md](14-test-plan.md)), và edge leader log `loaded N rows` khi
   đã đồng bộ.

### Collector: thu nạp event của edge

Binary `szcollector` chạy hai app: gRPC server `CollectorService` và
`ingest` ([apps/collector/v1/ingest](../../staging/src/github.com/sentinez/controlplane/apps/collector/v1/ingest/)), app
này tiêu thụ event traffic của edge từ Kafka rồi insert theo batch vào các
bảng event analytic.

| Topic | Giá trị record | Bảng | Repository |
|---|---|---|---|
| `sentinez.event.http.secrule` | `secpb.SecRuleEvent` | `analytic.secrules.events` | `secruleeventsrepo.NewSecRules` |
| `sentinez.event.http.secratelimit` | `secpb.SecRuleEvent` | `analytic.secratelimits.events` | `secruleeventsrepo.NewSecRateLimits` |
| `sentinez.event.http.secruleset` | `secpb.SecRulesetEvent` | `analytic.secrulesets.events` | `secruleseteventsrepo.New` |
| `sentinez.event.http.trafficrule` | `deliveryrulepb.TrafficRuleEvent` (một event cho mỗi request khớp traffic rule, từ stage `trafficrule`) | `analytic.trafficrules.events` | `trafficruleeventsrepo.New` |
| `sentinez.event.http.cdnrule` | `deliveryrulepb.CDNRuleEvent` (một event cho mỗi request GET khớp CDN rule, kèm cache status `HIT`, `MISS` hoặc `BYPASS`, từ stage `caching`) | `analytic.cdnrules.events` | `cdnruleeventsrepo.New` |
| `sentinez.event.http.waitingroom` | `deliveryrulepb.WaitingRoomEvent` (một event cho mỗi khách được cho vào bằng vé mới, `ADMITTED`, và mỗi trang chờ đã trả, `QUEUED` kèm vị trí, từ stage `waitingroom`) | `analytic.waitingrooms.events` | `waitingroomeventsrepo.New` |
| `sentinez.event.http.ingress` | `httppb.IngressEvent` (mỗi request một event, từ handler `logging`) | `analytic.httpingress.events` | `httpingresseventrepo.New` |
| `sentinez.event.http.egress` | `httppb.EgressEvent` (mỗi request được proxy tới upstream origin một event, từ handler `logging`) | `analytic.httpegress.events` | `httpegresseventsrepo.New` |
| `sentinez.event.network.bandwidth` | `transportpb.BandwidthEvent` (mỗi resource, giao thức và 10 giây có traffic một event, từ [dataplane](05-dataplane-ebpf.md)) | `analytic.bandwidth.events` | `bandwidtheventsrepo.New` |

Luồng xử lý một batch:

1. `kafka.Consumer` poll tối đa 1000 record. Consumer group là service
   key (`sentinez.apps.collector.v1`), nên các replica collector chia nhau
   partition.
2. `Ingest.Handle` gom record theo topic và chạy sink của từng topic song
   song (mỗi topic một bảng).
3. Sink decode record (`UnmarshalVT`), bỏ record không decode được kèm
   cảnh báo, và insert tối đa 500 dòng mỗi câu lệnh. Edge gán ULID cho mọi
   event; event nào thiếu id sẽ nhận `<prefix>_<topic>-<partition>-<offset>`,
   giống nhau ở mọi lần đọc lại. Event được decode vào message lấy từ pool
   (xem [Pool event](#pool-event)) và trả lại pool khi batch đã insert
   xong, nên `Create` không được giữ lại event.
4. Khi cả batch đã insert xong, các record được đánh dấu; offset đã đánh
   dấu được commit định kỳ, và trước khi partition chuyển đi hoặc consumer
   đóng.

Mỗi event được ghi ít nhất một lần (at least once). Insert lỗi thì thử lại
cả batch, chờ tăng dần từ 0.5 s đến 30 s, và trong lúc đó không poll batch
khác. Repo insert với `ON CONFLICT (id, <cột thời gian>) DO NOTHING` (xem
[TimescaleDB](#timescaledb-hypertable-và-continuous-aggregate)), nên batch
bị đọc lại không tạo bản ghi trùng.

Các bảng ([pkg/schema/analytic.go](../../staging/src/github.com/sentinez/controlplane/pkg/schema/analytic.go):
`AnalyticSecRulesEvent`, `AnalyticSecRateLimitsEvent`,
`AnalyticSecRulesetsEvent`, `AnalyticHttpIngressEvent`,
`AnalyticHttpEgressEvent`) lấy theo các trường
của message Kafka: mảng là `TEXT[]`/`INTEGER[]`, `action` và `tags` là
`JSONB`, enum là `INTEGER`, `matched_time` (mili giây) là `BIGINT`, có index
`BTREE` trên cột thời gian, index phức hợp trên `(resource_id, <time>)`,
và `request_id` trên các bảng event quy tắc (`secruleEvents` và
`AnalyticSecRulesetsEvent`; bảng HTTP được bao phủ bởi index unique `(id, time)`). Bảng ingress có các trường
scalar của `httppb.IngressEvent` (`status` là `INTEGER`, `asn` và `timestamp` (mili
giây) là `BIGINT`, còn lại là `TEXT`, header không gồm các header chứa
credential); `resource_id`/
`tenant_id` của nó do stage `DomainBased` của edge đặt
(`SetResourceId`/`SetTenantId`). Chúng không nằm trong `schema.All()`:
centraldata không giữ event trong bộ nhớ. Hằng tên cột lấy từ
`event_sz.pb.go`, sinh bởi `generate.sh` của `types/security/v1`,
`types/security/v1` và `types/net/http/v1`.

Bảng egress có một dòng cho mỗi request mà edge proxy tới upstream origin
(`httppb.EgressEvent`): `id` chính là id của event ingress của request đó,
nên hai bảng nối với nhau qua `id`; tiếp theo là `upstream` (vd
`http://10.0.0.1:8080`), `method`, `scheme` (của upstream), `path`,
`queries`, `status` (của origin, 502 khi không kết nối được), `content_type`,
`content_length` (-1 khi stream), `latency_micros`, `timestamp` (lúc gửi
request, mili giây), `resource_id`, `tenant_id`, `protocol` (phiên bản
HTTP client dùng để tới edge), và `headers` (các request header edge đặt
cho upstream, sắp xếp theo tên, lược bỏ header nhạy cảm). Request do edge
tự trả lời (cache, static, bị chặn) không có dòng egress.

Mọi bảng event đều là time series
(`schema.EventTable(schema, timeColumn)`, một `dbx.TimeSeries`), chia theo cột
thời gian (`matched_time`, `timestamp`) thành partition một ngày, và giữ trong
`retention.Events`, 35 ngày. Trên TimescaleDB chúng là hypertable, các chunk
được nén theo resource sau 3 ngày (`_eventCompressAfter`). Các view của chúng
không được nén.

#### Engine lưu event

Các repo event được viết trên một port, không phải trên TimescaleDB, để một
database khác có thể giữ event:

```mermaid
flowchart TB
    subgraph logic["Logic, không gắn với database nào"]
        r["eventreader, eventsql<br/>chartquery, topvalues, eventhist"]
    end
    port{{"eventstore, port<br/>Engine, Source, Dialect<br/>Views, Part, ViewDef"}}
    ts["eventstore/timescale, adapter<br/>hypertable, continuous aggregate,<br/>SQL của PostgreSQL"]
    open["eventstore/engines<br/>Open(conf)"]
    db[("TimescaleDB")]
    r --> port
    ts -. "hiện thực" .-> port
    open -- "chọn theo SZ_ANALYTIC_ENGINE" --> ts
    ts --> db
```

- `eventstore.Engine` mở `Source` của một `dbx.TimeSeries` (bảng của nó, được
  tạo hoặc đồng bộ), và cho biết `Dialect`. `Source` chèn event, chạy query và
  tạo các view của một `ViewDef` (một rollup theo bucket thời gian: số dòng và
  các `Part`, tổng, đếm, min và max, cộng gộp được qua các bucket).
- `eventstore.Dialect` là phần SQL logic viết mà các engine khác nhau: bucket
  thời gian, phép cast, kiểm tra phần tử mảng và unnest mảng. Phần còn lại của
  query (squirrel) dùng chung.
- Một engine mỗi process: `SZ_ANALYTIC_ENGINE`, `timescale` khi để trống (giá
  trị lạ làm process lỗi lúc khởi động). Factory của collector và repo event
  của analytic mở nó một lần rồi đưa cho mọi loại event.
- Test `internal/arch` giữ logic không biết engine: dưới
  `apps/collector/v1/repos` chỉ `eventstore/<engine>` và `eventstore/engines`
  được import `dbx/sqlb`, `dbx/platform/*` hoặc driver.

Để thêm một engine (ví dụ ClickHouse), viết `eventstore/<engine>`:

- bảng: MergeTree `ORDER BY (resource_id, time)`, chia theo `Partition`, TTL
  bằng `Retention`, và khử trùng event theo id (ReplacingMergeTree) cho
  `Insert`;
- các view là materialized view vào AggregatingMergeTree: mỗi `Part` lưu dạng
  `sumState`, `countState`, `minState` hoặc `maxState`, và `Table.Read` của
  view gộp lại (`sumMerge`, …);
- một `Dialect`: `toStartOfInterval` hoặc `intDiv` của millis cho bucket thời
  gian, `CAST`, `has`, `arrayJoin` và `ARRAY JOIN`, cùng placeholder của nó;
- kiểu của từng `dbx.ColumnType` (`TEXT[]` là `Array(String)`);
- một case trong `eventstore/engines.Open`.

Percentile của chart không cần thêm gì: các bucket của chúng là tổng.

Repository ([apps/collector/v1/repos](../../staging/src/github.com/sentinez/controlplane/apps/collector/v1/repos/)) nhúng `*eventreader.Reader[T]` ([eventreader](../../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/eventreader/)):

- `Create(ctx, events...)` insert các event (bắt buộc đã có id) trong một
  câu lệnh; `Get`, `Delete`, `Select()`.
- `Histogram(ctx, *histogram.Filter, *eventfilter.Filter)`: số lượng theo
  bucket thời gian, xem [Histogram](#histogram); filter thứ hai chỉ thu hẹp
  theo request và field, có thể là nil.
- `List(ctx, *eventfilter.Filter)`: lọc theo `ResourceIds`, `RequestIds`, và theo
  `matched_time` (`From` tính cả mốc, `To` không tính; event ingress dùng
  `timestamp`), phân trang bằng `Page`, sắp theo `matched_time DESC`.
- `TopValues(ctx, *eventfilter.Filter, names, limit)`: đếm các giá trị phổ biến
  nhất của các trường trên tập event đã lọc.
- `eventfilter` giữ các filter, không có SQL; `eventsql` dựng SQL của chúng: so
  sánh trường theo đúng kiểu dữ liệu cột (`INTEGER`,
  `INTEGER[]`, `BOOLEAN`, `TEXT`; `eventsql.TypedColumn(name, type)`, kiểu
  mảng thì khớp bất kỳ phần tử nào, `Field.IsArray()`) thay vì so sánh chuỗi,
  và `eventsql.Cond`
  biên dịch các điều kiện thành `sq.Sqlizer`. `eventfilter.Selection` là
  interface được thoả mãn bởi cả các field phẳng của request và `EventSelection`.
- Một filter là `field:value` (bằng), hoặc `field|op:value` kèm toán tử
  (`eventfilter.Op`): `ne`; `contains` và `prefix` trên text, không phân biệt
  hoa thường; `gte` và `lte` trên số; `cidr` trên IP (một CIDR hoặc một IP,
  `Dialect.InNetwork`). Toán tử không hợp với kiểu của trường là
  `InvalidArgument`.
- Repo egress cung cấp thêm `LatencyReader` (xem [Analytic: đọc event](#analytic-đọc-event)).
- Cột và việc scan dòng dùng các hàm được sinh `<Event>Columns()`,
  `<Event>Values` (cho `Create`, qua `Source.Insert`) và
  `ScanOne<Event>`/`Scan<Event>`.

#### Histogram

[eventhist](../../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/eventhist/)
đọc, cho mỗi bảng event, các view của `Source` (trên TimescaleDB là các
continuous aggregate của
[dbx/platform/timescale/histogram](../../staging/src/github.com/sentinez/common/szstorage/dbx/platform/timescale/histogram/)),
mỗi
`HistogramInterval` (các bucket của một khoảng và điểm lấp đầy chúng nằm ở
[dbx/histogram](../../staging/src/github.com/sentinez/common/szstorage/dbx/histogram/), không chạm
database), đếm số dòng theo bucket, resource và key; mỗi
`HistogramResolution` (khoảng thời gian một chart phủ) đọc view của
interval của nó, các resolution cùng interval dùng chung view:

| Resolution | Interval (hậu tố view) | Số bucket |
|---|---|---|
| 5 phút | 10 giây (`_10s`) | 30 |
| 15 phút | 30 giây (`_30s`) | 30 |
| 30 phút | 1 phút (`_1m`) | 30 |
| 1 giờ | 1 phút (`_1m`) | 60 |
| 3 giờ | 5 phút (`_5m`) | 36 |
| 6 giờ | 10 phút (`_10m`) | 36 |
| 12 giờ | 15 phút (`_15m`) | 48 |
| 24 giờ | 30 phút (`_30m`) | 48 |
| 2 ngày | 1 giờ (`_1h`) | 48 |
| 7 ngày | 3 giờ (`_3h`) | 56 |
| 30 ngày | 12 giờ (`_12h`) | 60 |

Ví dụ `dev_sentinez_analytic_httpingress_events_1m`. View được làm mới
theo độ rộng bucket (10 giây tới 30 phút), tới một phút trước (hoặc một
bucket, nếu ngắn hơn), trên 2 giờ gần nhất (`_lateEvents`; 3 ngày từ
`_5m` trở lên): các event collector ghi muộn, dưới watermark (ví dụ backlog
Kafka sau khi khởi động lại), được đếm trong khoảng đó. Khoảng này không dài hơn vì
TimescaleDB invalidate cả khoảng thời gian của một transaction: một batch
lẫn một event cũ sẽ khiến mỗi lần refresh tính lại toàn bộ khoảng đó.

Các view rộng hơn `_5m` (`_baseBucket`) dựng từ nó (`ViewSchema.Parent`),
không từ event: bucket đang chạy, tới 12 giờ event, gộp các dòng của `_5m`.
Chúng chờ nó 15 phút (`_baseLag`). `NewViews` tạo các view của một `ViewDef`,
dùng chung cho histogram và [rollup của chart](#analytic-chart-và-dashboard);
`Views.Best` là view có bucket rộng nhất dựng được một cửa sổ. View
giây giữ 7 ngày (`_secondRetention`), các view khác giữ
`retention.Events`. View chạy real time, nên các bucket mới nhất gồm
cả những dòng chưa được làm mới. Các cột là `bucket` (unix mili giây),
`resource_id`, `tenant_id`, key và `total`.

Key chia nhỏ số đếm thêm: `status` http với event ingress và egress,
`behavior` với event ruleset, `action` với event secrule và rate limit.

`Histogram.Points(ctx, *Filter{Resolution, ResourceIds, TenantId, From, To})`
cộng `total` qua các tenant và trả về `[]*Point{Time, ResourceId, Key,
Total}`, cũ nhất trước: các bucket của resolution, kết thúc ở bucket hiện
tại hoặc ở bucket chứa `To` (không tính). `Resolution` là
`typepb.HistogramResolution` của proto; khi để trống, khoảng thời gian sẽ
quyết định: resolution ngắn nhất có span chứa `From`..`To` (`To` mặc định
là hiện tại) với dung sai một bucket, bỏ qua view giây khi `From` cũ hơn 7
ngày, ngược lại là 30 ngày; 1 giờ khi không có `From`. `Filter.Resolve(now)`
tôn trọng `From` khi được đặt (căn chỉnh cả hai đầu theo biên bucket) và giới
hạn cửa sổ tối đa `MaxBuckets = 1000`, đẩy `From` muộn hơn và bật `Truncated = true`
nếu vượt quá; nó trả về `Window{Interval, From, To, Truncated}`, được các RPC
histogram và visitor của analytic phản chiếu trong các trường `interval`, `from`, `to`,
và `truncated` của response. Các RPC này từ chối `from`
hoặc `to` cũ hơn `retention.Events` (`INVALID_ARGUMENT`).

Các view không thu hẹp được theo request hay field, nên
`Histogram.PointsWhere(ctx, *Filter, sq.Sqlizer)` đếm trực tiếp các dòng của bảng
nguồn (`SELECT time_bucket(<interval>, <time>), resource_id, key, count(*) ...
GROUP BY`), `sq.Sqlizer` thêm các điều kiện. Cửa sổ, độ phân giải và các bucket
rỗng giống `Points`. `eventreader.Reader[T].Histogram` chọn giữa hai cách:
dùng view khi filter `events` là nil hoặc không có điều kiện, ngược lại là
`PointsWhere` với `eventsql.Cond(events, spec.Columns)`.

### Analytic: đọc event

Analytic đọc các bảng của collector qua
[apps/analytic/v1/repos/events](../../staging/src/github.com/sentinez/controlplane/apps/analytic/v1/repos/events/):
`analyticrepos.Events` giữ một `Reader[T]` chỉ đọc (`List`, `Histogram`,
`TopValues`) cho mỗi bảng, dựng từ các repo của collector, kèm `IngressReader`
(bổ sung `VisitorReader`) và `EgressReader` (bổ sung `LatencyReader`).
Khi dựng, nó sync bảng và view như collector.

| RPC | REST | Đọc |
|---|---|---|
| `ListHttpIngressEvents` | `GET /analytic/events/http-ingress` | `analytic.httpingress.events` |
| `ListHttpEgressEvents` | `GET /analytic/events/http-egress` | `analytic.httpegress.events` |
| `ListSecRuleEvents` | `GET /analytic/events/secrule` | `analytic.secrules.events` |
| `ListSecRateLimitEvents` | `GET /analytic/events/secratelimit` | `analytic.secratelimits.events` |
| `ListSecRulesetEvents` | `GET /analytic/events/secruleset` | `analytic.secrulesets.events` |
| `ListTrafficRuleEvents` | `GET /analytic/events/trafficrule` | `analytic.trafficrules.events` |
| `ListCDNRuleEvents` | `GET /analytic/events/cdnrule` | `analytic.cdnrules.events` |
| `ListWaitingRoomEvents` | `GET /analytic/events/waitingroom` | `analytic.waitingrooms.events` |
| `GetEventHistogram` | `GET /analytic/events/histogram` | các view hoặc bảng của `kind` |
| `GetEventTopValues` | `GET /analytic/events/top-values` | bảng của `kind` |
| `GetEgressLatency` | `GET /analytic/events/http-egress/latency` | `analytic.httpegress.events` |

- Request list có `page`, `resource_ids`, `request_ids`, `filters`, `from` và `to`;
  event mới nhất trước. Một trang có 50 event khi không truyền, tối đa 500.
- `GetEventHistogram` nhận `kind` (`EventKind`), `resolution`
  (`HistogramResolution`), `resource_ids`, `request_ids`, `filters`, `from` và `to`,
  trả về `HistogramPoint{time, resource_id, key, total}`, cũ nhất trước, cùng
  với `from`, `to`, `interval`, và `truncated`.
- `GetEventTopValues` đếm số lần xuất hiện của các trường trong khoảng `from`..`to`,
  lọc theo `resource_ids`, `request_ids`, và `filters`. Nó quét event chứ không
  đọc rollup: một query tối đa 10 giây (quá thì `DeadlineExceeded`), tối đa 4
  query đồng thời mỗi process, tính cả `GetAuditLogTopValues`.
- `ListVisitors` trả các điểm của `limit` client IP nhiều request nhất (mặc
  định 10, tối đa 100); `total` là số client IP khác nhau trong khoảng thời
  gian.
- `GetEgressLatency` nhận `EventSelection` (mặc định 24h gần nhất), gom nhóm
  theo `upstream`, trả về `total`, `avg_micros` và `max_micros`.
- `GetEventHistogram` và `GetEgressLatency` tối đa 10 giây (quá thì
  `DeadlineExceeded`), và tối đa 4 query như vậy chạy cùng lúc mỗi process.
- `EventSelection` là message chuẩn đại diện cho các tiêu chí lọc resource, request,
  filter và khoảng thời gian, dùng chung giữa các RPC analytic.
- Mọi RPC cần token. Việc đọc bị giới hạn theo resource của các tenant mà
  người gọi là member: không truyền `resource_ids` thì chỉ trả event của
  chúng, và người gọi không có resource nào nhận kết quả rỗng. Member của
  `tnt_sentinez` đọc được tất cả.

#### Analytic: chart và dashboard

User tự vẽ chart từ các bảng event, gom trong dashboard của một resource.

| RPC | REST | Quyền |
|---|---|---|
| `ListChartSources` | `GET /analytic/chart/sources` | có token |
| `QueryChart` | `POST /analytic/chart/query` | resource của caller; bắt buộc `resource_ids`, kể cả member của `tnt_sentinez` |
| `GetDashboard`, `ListDashboards` | `GET /analytic/dashboard/{id}`, `GET /analytic/dashboards` | member |
| `CreateDashboard`, `UpdateDashboard`, `DeleteDashboard` | `POST /analytic/dashboard`, `PUT`, `DELETE /analytic/dashboard/{id}` | leader; có audit |

- `ChartQuery` gồm `kind`, `metric`, `field`, `group_by` và `filters`.
  [chart](../../staging/src/github.com/sentinez/controlplane/pkg/chart/)
  kiểm nó theo `Catalog` của bảng và dựng series từ các dòng, không có SQL;
  [chartquery](../../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery/)
  tính các dòng đó. Nó tra các tên trong `Columns.Fields` (dimension) và `Measures` của
  `eventreader.Spec`: không chuỗi nào của request được ghép vào SQL. Muốn vẽ
  thêm một số đo, thêm nó vào `Measures` của repo.
  `chartquery` không import engine nào: nó chỉ đặt tên các cột của view
  (`Part`, `ViewDef`) và đọc chúng qua port `eventstore` (xem
  [Engine lưu event](#engine-lưu-event)).
- Các metric là `COUNT`, `COUNT_DISTINCT` (của một dimension), `SUM`, `AVG`,
  `MIN` và `MAX` (của một số đo), và `P50`, `P90`, `P95`, `P99` của một số đo
  có `Buckets` (`ChartField.percentiles`; hiện là `duration_micros` của các
  event ingress và `latency_micros` của các event egress, từ 1ms đến 10s). Percentile không gộp trực tiếp được: các
  view giữ số giá trị tích luỹ dưới mỗi ngưỡng (`<field>_le_<bound>`, là tổng
  nên gộp được như các phần khác), và câu truy vấn nội suy giá trị của hạng
  trong bucket chứa nó
  ([percentile.go](../../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery/percentile.go)),
  từ min tới ngưỡng đầu và từ ngưỡng cuối tới max.
- Event ingress có `request_bytes` (Content-Length của request),
  `response_bytes` (số byte body đã gửi tới client, `szhttp.Context.ResponseSize`)
  và `duration_micros` (từ lúc request tới đến khi chain trả về), là các số đo
  của trang console `analytic/metrics/ingress`.
- Event ingress còn có `tls_group`, một dimension: nhóm trao đổi khoá của kết
  nối TLS, theo tên IANA (`X25519MLKEM768`, `x25519`), rỗng khi không có TLS và
  NULL ở các dòng lưu trước khi có cột này. Mọi nhóm hậu lượng tử đều có
  `MLKEM` trong tên, nên filter `tls_group|contains:MLKEM` giữ lại các request
  được nó bảo vệ (xem [03-edge.md](03-edge.md#32-fingerprint--context-kết-nối)).
- Event egress có `latency_micros` (thời gian proxy chuyển tiếp request và câu
  trả lời của origin) và `content_length` (Content-Length origin trả về, bỏ qua
  body được stream), là các số đo của trang console `analytic/metrics/egress`.
- Có `group_by`: `limit` giá trị lớn nhất là các series, các dòng còn lại (cả
  giá trị rỗng) là `other`. Field mảng không có `other`: một event được đếm
  một lần ở mỗi phần tử.
- Chart đọc continuous aggregate
  ([rollup.go](../../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery/rollup.go)):
  view histogram, rồi các `Rollups` của `eventreader.Spec`, lấy cái đầu tiên
  chứa đủ field mà query nhắc tới (nhóm, field distinct, filter), và view có
  bucket rộng nhất của nó.

| Bảng | Rollup (field) | Key |
|---|---|---|
| ingress | `traffic` (method, country, protocol), `host`, `path`, `agent` (user agent), `tls` (TLS group, protocol) | `status` |
| egress | `traffic` (upstream, method, protocol), `type` (content type), `path` | `status` |
| secrule, rate limit | `domain`, `rules`, `ip`, `path` | `action` |
| ruleset | `score`, `domain`, `severity`, `rules`, `ip`, `path` | `behavior` |

- Một rollup giữ số event, cùng sum, count, min, max của từng số đo, theo
  bucket, resource, tenant, giá trị các field và key của histogram (tự thêm
  vào mọi rollup). Nó có ba view: `<bảng>_by_<tên>_1m` (giữ 7 ngày), `_5m` và
  `_1h` (`retention.Events`); `_1h` dựng từ `_5m`. Field mảng được giữ nguyên,
  tách phần tử lúc query.
- Field của rollup phải là cột của bảng; field mới phải nằm trong một rollup
  (`TestRollupsHoldEveryField`), trừ client ip, JA4 fingerprint và content
  type của response trong event ingress: view theo chúng có gần một dòng cho
  mỗi event. Chart của hai field sau quét bảng event; chart đếm request
  theo client IP đọc view của visitor (`Spec.Counted`),
  `<bảng>_client_ip_<bucket>`, trừ khi cần status, số đo hoặc field khác.
  Định nghĩa view không đổi được: danh sách
  field khác thì cần tên khác, thêm số đo thì phải xoá view.
- Chỉ quét bảng event khi không view nào đủ: field không nằm trong rollup
  nào, field thuộc nhiều rollup khác nhau, hoặc bucket giây (và bucket phút
  cũ hơn 7 ngày), trừ các số đếm có trong view histogram.
- Chart luôn tính trên bucket trọn vẹn, theo thời gian hay không: khoảng thời
  gian được làm tròn ra biên bucket của resolution. `QueryChartRequest.interval`
  chia nhỏ các bucket đó (`histogram.Window.Refined`: độ rộng bucket của
  resolution phải là bội của nó, tối đa 1000 bucket), ví dụ trang metrics vẽ
  24 giờ bằng bucket 5 phút để thấy rõ các đỉnh ngắn.
- Một query tối đa 10 giây (quá thì `DeadlineExceeded`; chart theo thời gian có
  `group_by` dùng hai query: tìm series, rồi đọc dòng), tối đa 4 query đồng
  thời mỗi process, tính cả `GetUniqueVisitorHistogram` và `ListVisitors`.
- Nên tắt worker song song của PostgreSQL cho API server: khi bật, một query
  nặng chiếm tới 3 core, nên các chart của một dashboard tranh nhau rồi quá
  hạn. Thêm `max_parallel_workers_per_gather=0` vào `SZ_POSTGRES_URI` của nó;
  pgx đặt tham số này trên mọi kết nối, không phải sửa code hay cấu hình server:

  ```sh
  SZ_POSTGRES_URI="postgres://user:password@host:5432/db?sslmode=verify-full&max_parallel_workers_per_gather=0"
  ```

  Chỉ đặt cho apiserver (trong `.env`, hoặc key riêng của nó trên Consul),
  không đặt ở env dùng chung. Phải restart, và tham số áp dụng cho mọi query
  của service. Đo trên 4 core, 2 triệu event trong 7 ngày, gọi 8 chart cùng lúc:

  | Chart | 2 worker (mặc định) | Không worker |
  |---|---|---|
  | 8 chart theo client IP | 7,2 s | 3,0 s |
  | 8 chart quét event | 3/8 quá hạn | 5,8 s, không quá hạn |
  | Một chart chạy riêng, theo client IP / quét event | 0,6 / 1,5 s | 1,2 / 2,1 s |

  Giữ worker khi database còn nhiều core rảnh và ít người dùng.
- `analytic.dashboards` giữ các panel ở cột JSONB `layout`, tối đa 24; mỗi
  panel được kiểm như một query khi lưu. Phạm vi resource áp lúc chạy query,
  không nằm trong định nghĩa đã lưu.
- Middleware `Injection` quét các request này như mọi request khác: filter
  theo payload tấn công bị từ chối với 403.

#### Analytic: cache kết quả đọc

Apiserver giữ trong RAM những gì đã đọc từ các event
([partcache](../../staging/src/github.com/sentinez/controlplane/pkg/partcache/),
dùng bởi
[service/cache.go](../../staging/src/github.com/sentinez/controlplane/apps/analytic/v1/service/cache.go)):
`SZ_ANALYTIC_CACHE_SIZE` MiB, 128 khi để trống, `0` là tắt; vượt mức thì bỏ kết
quả lâu chưa dùng nhất.

| Query | Cách giữ |
|---|---|
| `GetEventHistogram`, `GetUniqueVisitorHistogram`, `QueryChart` theo thời gian | Theo partition |
| Danh sách series của `QueryChart` có `group_by`, theo thời gian | Nguyên kết quả; các dòng theo partition |
| `QueryChart` không theo thời gian, `ListVisitors`, `GetEventTopValues`, `GetEgressLatency` | Nguyên kết quả |
| Danh sách event, audit log, recap | Không giữ |

- Một partition là 12 bucket, căn theo mốc cố định dù dải nào: 12 phút với
  bucket 1 phút, 36 giờ với bucket 3 giờ. Dải trượt đi chỉ đọc lại partition mới
  nhất. Các partition thiếu được đọc bằng một query, từ cái đầu tới cái cuối;
  hai query khi chúng có hơn 1000 bucket.
- Số đếm distinct hay xếp hạng trên cả dải (visitor, top value) không ghép được
  từ các partition, nên giữ nguyên kết quả. Series của chart có `group_by`
  được tìm trên cả dải trước (`chart.Reader.ChartKeys`), rồi chỉ định cho từng
  partition (`chart.Request.Keys`): nếu mỗi partition tự tìm, chúng sẽ lệch
  nhau.
- Kết quả có dải chưa kết thúc được giữ một phần mười bucket, từ 5 giây tới 1
  phút; không có bucket thì 1/360 dải, cùng giới hạn. Khi đã kết thúc: một phần
  mười tuổi của nó, tối đa 1 giờ, nên event đến muộn sẽ hiện ra sau chừng đó.
  Nút refresh của console cũng đọc cache.
- Các caller hỏi cùng một kết quả cùng lúc dùng chung một query; query chạy tiếp
  khi một caller rời đi. Lỗi không được giữ.
- Cache được đọc sau khi request đã giới hạn theo quyền: key chứa các resource
  của caller. Cache được đọc trước khi chờ lượt query: kết quả có sẵn không
  phải chờ.
- Mỗi apiserver có cache riêng: hai apiserver có thể lệch nhau trong thời gian
  giữ kết quả, và restart làm cache trống.

#### Analytic: recap

Mỗi tenant có một recap cho từng tháng dương lịch (UTC): lưu lượng, bảo mật
và phân phối. Recap được lưu lại nên còn sau khi event bị xoá, và được so với
tháng liền trước.

| RPC | REST | Quyền |
|---|---|---|
| `ListRecaps` | `GET /analytic/recaps` | member; lọc theo `tenant_ids` và `year` |
| `GetRecap` | `GET /analytic/recap/{id}` | member; kèm recap tháng trước, `previous`, nếu có |
| `GetYearRecap` | `GET /analytic/recap/year/{year}` | member của `tenant_id`; trả not found khi năm chưa kết thúc |
| `GenerateRecaps` | không có, chỉ gRPC | chỉ service: job `recap` ([Cron](#cron-job-định-kỳ)) |

- `analytic.recaps` giữ số liệu ở cột JSONB `summary`. Index trên
  (`tenant_id`, `period_start`) là unique: khi nhiều `szapiserver` cùng tạo
  một recap, chỉ một bên lưu được và chỉ bên đó gửi thông báo.
- `GenerateRecaps` tạo recap của tháng vừa kết thúc, từ 02:00 UTC ngày 1 để
  kịp nhận event đến muộn, cho một trang tenant, và trả về các recap vừa tạo.
  Nó bỏ qua tenant đã có recap, không có resource hoặc được tạo sau tháng đó.
  Tenant bị lỗi được log và làm lại ở lần chạy sau.
- Cả tháng được đọc một lần, vì số khách duy nhất không cộng dồn theo ngày
  được. Do đó `retention.Events` là 35 ngày: tháng dài nhất cộng khoảng 4
  ngày để thử lại. Tháng có ngày đầu cũ hơn mức này bị bỏ qua, không lưu
  recap thiếu dữ liệu.
- Recap năm không được lưu: `GetYearRecap` cộng các tháng đã lưu. Request,
  lỗi, byte, event và cache là số chính xác; độ trễ origin trung bình tính
  theo trọng số là số request. Khách duy nhất là trung bình mỗi tháng, độ trễ
  p95 là của tháng chậm nhất, còn các mục top là gần đúng vì gộp từ 10 giá
  trị mỗi tháng giữ lại. Các tháng không có recap nằm trong `missing_months`.

#### Pool event

Sink decode vào các message được tái sử dụng
([controlplane/pkg/pools](../../staging/src/github.com/sentinez/controlplane/pkg/pools/)):

| Package | Message | Sink |
|---|---|---|
| `pools/secrule` | `secpb.SecRuleEvent` | secrule, ratelimit |
| `pools/secruleset` | `secpb.SecRulesetEvent` | rulesets |
| `pools/trafficrule` | `deliveryrulepb.TrafficRuleEvent` | traffic rule |
| `pools/cdnrule` | `deliveryrulepb.CDNRuleEvent` | CDN rule |
| `pools/waitingroom` | `deliveryrulepb.WaitingRoomEvent` | phòng chờ |
| `pools/httpingress` | `httppb.IngressEvent` | ingress |
| `pools/bandwidth` | `transportpb.BandwidthEvent` | băng thông |
| `pools/httpegress` | `httppb.EgressEvent` | egress |

Mỗi package có `Pool()`, `Acquire()`, `Release(obj)`, dựa trên pool mà
vtproto sinh cho message (`<Msg>FromVTPool`, `ReturnToVTPool`, xem
[8.3](08-api-protobuf.md#83-sinh-code)). `ReturnToVTPool` gọi `ResetVT`, hàm
này giữ dung lượng của các trường repeated cho lần `UnmarshalVT` sau. Sink
gom event của một batch vào `pools.Batch` và `defer` `Close` của nó để trả
tất cả về pool.

Cấu hình: `SZ_KAFKA_URI`, `kafka://` hoặc `kafkas://` kèm certificate
client của `SZ_TLS_*` (không đặt: ingest bị tắt kèm cảnh báo,
gRPC server vẫn chạy) và database của `SZ_POSTGRES_URI`. Các giới hạn
giữ bộ nhớ của consumer nằm ở
[09-core-shared.md](09-core-shared.md#kafka).

### Comms: thông báo

[apps/comms/v1](../../staging/src/github.com/sentinez/controlplane/apps/comms/v1/)
lưu thông báo của các tenant và đẩy chúng xuống console.

| Phần | Vai trò |
|---|---|
| `repos/notifications` (`notificationrepo.INotification`) | Bảng `comms.notifications`: `commspb.Notification` (`Metadata` flatten, `id` prefix `ntf_`, `event` = `notify.v1.Notification` flatten thành `event_title`, `event_noti_type`, `event_message`, `tenant_id`), index `(tenant_id, metadata_created_at)`. `List` luôn trả bản mới nhất trước, có phân trang hay không. `Create` gán id và hai mốc thời gian, nên thông báo trả về có sẵn chúng |
| `handler.Hub` | Phát tán trong bộ nhớ: mỗi subscriber có bộ lọc tenant và bộ đệm 16; subscriber đầy thì mất thông báo chứ không chặn `Publish` |
| `Notify` (chỉ gRPC, không có route REST, chỉ service) | `NotifyRequest{tenant_id, event}`, cả hai bắt buộc (`tenant_id` có tiền tố `tnt_`), protovalidate kiểm, sai thì `InvalidArgument`. Lưu một `Notification{tenant_id, event}`, rồi publish lên hub và trả nó về; lưu lỗi thì không đẩy gì. Token user nhận `PermissionDenied`, không token nhận `Unauthenticated`. Do các job cron trong tiến trình apiserver gọi ([Cron](#cron-job-định-kỳ)) |
| `ListNotifications` (`GET /comms/notifications`) | `authz.ScopedNamedTenants`: các tenant của người gọi, thu hẹp theo `tenant_ids` nếu có; người không thuộc tenant nào nhận danh sách rỗng mà không truy vấn, member của `tnt_sentinez` phải nêu tenant |
| `MarkNotificationsRead` (`POST /comms/notifications/read`) | Đánh dấu đã đọc, chỉ cho người gọi, các thông báo đã lưu tới lúc đó của các tenant của họ, trong `tenant_ids` nếu có. `ListNotifications` trả số chưa đọc trong `unread` |
| `ServerStreamNotification` (gRPC server stream) | Subscribe hub với các tenant của người gọi (`authz.TenantIds`, thu hẹp theo `tenant_ids`), đọc lại mỗi phút (`_scopeInterval`), không đọc được thì stream kết thúc; gửi header khi đã subscribe, rồi từng thông báo khớp. Người không thuộc tenant nào giữ một stream rảnh. Apiserver chuyển nó thành SSE ([6.1](06-gateway.md#stream-thông-báo-sse)) |

Handler và hub nằm trong tiến trình apiserver, được
`controlplane.NewHandlers` dựng một lần và dùng chung cho route REST, stream
SSE (`useNotifications` của `initialize.go`) và các job cron.

**Nhiều replica.** Bảng `comms.notifications` báo các dòng mới lên channel
postgres `sentinez_notifications` (`repos/postgres`, bằng trigger).
`Comms.Run`, được `szapiserver` chạy qua `Handlers.Run`, lắng nghe channel này
ở mọi tiến trình, đọc thông báo của các tiến trình khác rồi publish lên hub của
mình; hub nhớ 1024 id gần nhất để mỗi thông báo chỉ publish một lần. Khi mất
subscription, `Run` mở lại (sau 1s, gấp đôi dần tới 30s) và publish những cái
bị lỡ trong 50 thông báo mới nhất. Nhờ vậy service gọi `Notify` ở tiến trình
nào cũng tới được mọi stream.

**Trạng thái đã đọc.** `comms.notification_reads` giữ một dòng cho mỗi cặp user
và tenant, thời điểm cập nhật là lần `MarkNotificationsRead` gần nhất: thông
báo tạo sau đó là chưa đọc, user chưa có dòng nào thì tất cả là chưa đọc.

### Cron: job định kỳ

[pkg/apps/cron](../../pkg/apps/cron/) chạy các job định kỳ của
nền tảng, là app thứ hai của `szapiserver`, trên cùng
`controlplane.Handlers` với apiserver.

| Thành phần | Vai trò |
|---|---|
| `Job{Name, Interval, Schedule, Location, Run}` | `Run(ctx, cp *controlplane.Clients) error`, chạy mỗi `Interval` hoặc vào các giờ của `Schedule` ([bên dưới](#cron-lịch-chạy)). `New` từ chối job không có tên, không có `Run`, có cả hai hoặc không có cái nào trong `Interval` và `Schedule`, interval âm, hoặc schedule không parse được. Lần chạy lỗi được log (`cron: <name>: <err>`), lần sau vẫn chạy |
| `Jobs()` ([jobs.go](../../pkg/apps/cron/jobs.go)) | Các job `szapiserver` chạy: thêm job ở đây. Hiện có `recap` ([recap.go](../../pkg/apps/cron/recap.go)): mỗi giờ gọi `GenerateRecaps` theo từng trang và báo cho tenant có [recap](#analytic-recap) mới, trừ khi tháng đó không có request |
| `New(h, jobs...)` | Mở `h.Local(interceptor.LocalOptions(h.Roles)...)`: client RPC của sáu service trên một conn in-process, với các interceptor recovery, validation và phân quyền như trên mạng |
| `Server.Run(ctx)` | Đặt người gọi là service `cron` (`headers.WithService`), chạy các job song song đến khi ctx kết thúc: job theo interval chạy ngay rồi lặp mỗi interval (`cron.Start`), job theo schedule chỉ chạy đúng giờ của nó (`cron.StartSchedule`); chờ các lần chạy dở, rồi đóng conn |

Job chỉ gọi control plane qua `cp`, với tư cách service `cron`, nên chỉ gọi
được các method có `x_method` đánh dấu `internal` (hiện là `Comms.Notify` và
`Analytic.GenerateRecaps`); method khác trả `PermissionDenied`. Method đánh dấu
`internal` thì user không gọi được. Ví dụ, một job gửi thông báo cho một tenant mỗi
giờ:

```go
cron.Job{
    Name:     "hello",
    Interval: time.Hour,
    Run: func(ctx context.Context, cp *controlplane.Clients) error {
        _, err := cp.Comms.Notify(ctx,
            &commspb.NotifyRequest{
                TenantId: "tnt_acme",
                Event: &observepb.Notification{
                    Title: "Hello", Message: "from cron",
                },
            })
        return err
    },
}
```

#### Cron: lịch chạy

```go
cron.Job{
    Name:     "daily-report",
    Schedule: "0 2 * * *", // phút giờ ngày-trong-tháng tháng thứ
    Location: time.UTC,    // không bắt buộc, là mặc định
    Run:      runReport,
}
```

- `Schedule` là biểu thức cron 5 trường, hoặc một descriptor (`@hourly`,
  `@daily`, `@weekly`, `@monthly`), do `robfig/cron/v3` parse. `@every`, tiền
  tố `TZ=` và ngày không bao giờ tới (30 tháng 2) bị từ chối.
- Job theo schedule không chạy lúc khởi động, và giữ nguyên giờ qua các lần
  restart. Giờ bị lỡ khi tiến trình tắt không được chạy bù; giờ rơi vào lúc
  lần trước còn đang chạy thì bỏ qua.
- Với `Location` có đổi giờ, giờ bị nhảy qua thì hôm đó không chạy, giờ bị
  lặp lại thì chạy hai lần.
- Mỗi replica của `szapiserver` đều chạy mọi job: `Run` phải chịu được điều đó.

Các lần gọi của job không đi qua interceptor audit, vốn chỉ nằm trên các
registrar REST.

## 7.7 Mã lỗi

[common/szerror](../../staging/src/github.com/sentinez/common/szerror/errors.go)
cung cấp gRPC status có định dạng `SZ-<code>: <ERRORS_...>` và các hàm
`StatusXxxF(format, ...)` (`NotFound`, `Unauthorized`, `Forbidden`,
`InvalidData`/`InvalidArgument`, `AlreadyExists`, `Internal`,
`Unimplemented`). Sentinel `ErrNotFound`, `ErrInvalidData`, `ErrUnimplemented`
được gateway map sang HTTP. `IsNotFound(err)` nhận diện
`ErrNotFound`. `ErrAlreadyExists` là lỗi storage trả về khi lệnh ghi vi
phạm unique index (`IsAlreadyExists`), cũng được gateway map;
`AlreadyExistsF(err, format, ...)` đổi nó thành status `AlreadyExists` với
message của caller, giữ nguyên các lỗi khác.

## 7.8 Kiểm thử

- Mock repository sinh bằng mockery: `iam/v1/repos/{accounts,users}/mock`,
  `tenant/v1/repos/resources/mock`.
- `iam/v1/service/service_test.go`, `iam/v1/handler/iam_test.go`,
  `common/szsecurity/token/{token,service}_test.go`, `common/szsecurity/seal/seal_test.go` (module
  `common`).
