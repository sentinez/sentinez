# 7. Control plane

The `github.com/sentinez/controlplane` module
([staging/src/github.com/sentinez/controlplane](../staging/src/github.com/sentinez/controlplane/))
holds the domain services. Every domain follows the same layout:

```
<domain>/v1/
├── <domain>.go     # gRPC node: NewService(ctx, conf, opts) + Start(opts...) serving TCP, registered in Consul
├── factory/        # NewDefaultHandler / NewDefaultService: build repo → service → handler
├── handler/        # implements <X>ServiceServer, permission checks, logging
├── service/        # business logic
└── repos/          # the IXxx interfaces the business logic needs of the storage
    └── <name>/     # PostgreSQL access: implements them
```

The business logic is isolated from the database implementations: `service`, `handler`,
`ingest`, the interfaces of `repos` and the shared packages they use
(`pkg/authz`, `pkg/chart`, `pkg/eventfilter`, ...) may use the helpers of `dbx` (`dbx.Table`,
`dbx.Transactor`, `dbx/query`, `dbx/histogram`), but import no implementation
(`dbx/sqlb`, `dbx/platform/*`, squirrel, pgx, `pkg/schema`),
directly or not. Only `factory` knows both sides.
[internal/arch](../staging/src/github.com/sentinez/controlplane/internal/arch/arch_test.go)
checks it on the whole import graph: every package is business logic but the
wiring it lists (`factory`, `repos/<name>`, the domain roots, `pkg/schema`).

Scaffolding for each layer lives in `hack/.agent/skills/` (`create-service`,
`create-handler`, `create-repo`, `create-factory`, `create-module`).

## 7.1 Storage layer (`common/szstorage/dbx`)

`dbx` is the port and reaches no database:

| Package | Role |
|---|---|
| `dbx` | the port: `Schema`, `Database[T]`, `Transactor`, `Platform`, `Conn`, `Dialect` |
| `dbx/sqlb` | the `Database[T]` of any platform and the statement builders: what the repos use |
| `dbx/platform/postgres` | PostgreSQL: pool, transactions, DDL, dialect, LISTEN/NOTIFY |
| `dbx/platform/timescale` | hypertables and continuous aggregates, on `postgres` |
| `dbx/platform/memdb` | the go-memdb table of a schema |
| `dbx/platform/clickhouse` | the place of ClickHouse |
| `dbx/platform/engines` | picks the platform from `SZ_DATABASE_ENGINE` (unset: `postgres`) |

To move to another database, write `dbx/platform/<db>` implementing
`dbx.Platform` and `dbx.Dialect`, and add a case to `engines.Open`; the repos
stay as they are. Two parts remain tied to PostgreSQL: the centraldata sync
(LISTEN/NOTIFY) and the analytic event store (`eventstore/timescale`, picked
apart by `SZ_ANALYTIC_ENGINE`). `Index.Where` is raw SQL. A `ColumnType` is a
neutral value, named by `Dialect.SQLType`.

[common/szstorage/dbx](../staging/src/github.com/sentinez/common/szstorage/dbx/):

- `dbx.Database[T]`: `Insert`, `Select`, `Delete`, `Total`, `Table`,
  `CreatedAt`, `UpdatedAt` (the names of its timestamp columns), plus
  `Exec`, `Query`, `CollectRows`, `CollectOneRow` taking a `query.Query`
  (squirrel's `ToSql()` interface).
- `sqlb.Open[T](ctx, platform, schema)`, where `schema` is a `dbx.Schema`
  (table, typed columns, indexes, timestamp column names) from
  [controlplane/pkg/schema](../staging/src/github.com/sentinez/controlplane/pkg/schema/)
  (`schema.Tenants()`, ...; `schema.All()` lists them all):
  - The real table name is `<mode>.sentinez.<name>` with `.` replaced by `_`,
    e.g. `dev_sentinez_iam_users`; it must match
    `^(dev|sandbox|prod)_sentinez_[a-z]+(_[a-z]+)*$`.
  - Creates the table (`id TEXT PK`, then the two `TIMESTAMPTZ` columns
    named by `Schema.CreatedAt`/`UpdatedAt`, default `created_at` and
    `updated_at`), adds missing columns in order, then the indexes, in one
    round trip — it **never drops, renames or retypes columns**.
  - An index is `CREATE INDEX IF NOT EXISTS <table>_<columns>_<method>_idx`.
    `Index.Unique` makes it `CREATE UNIQUE INDEX ... _key`, named apart so
    that an existing plain index on the same columns does not hide it, and
    `Index.Where` makes it partial (`WHERE <predicate>`, a constant of the
    code). The unique indexes: `iam.users(email) WHERE email <> ''`,
    `iam.accounts(user_id, provider)`, `iam.accounts(username) WHERE
    provider = <LOCAL>`, `platform.resources(namespace) WHERE namespace <>
    ''`.
  - A model whose metadata is flattened names its timestamp columns after
    the generated constants: `metadata_created_at` (iam users and accounts,
    tenants, members, resources), `owner_created_at` (secrules, rate
    limits, rulesets, activities).
  - The same schema builds a go-memdb table (`memdb.Schema`): centraldata
    keeps every controlplane table in memory this way.
  - Uses one global `pgxpool.Pool` from `SZ_POSTGRES_URI`.
- Helpers: `SelectBuilder` (+ paging `LIMIT/OFFSET ORDER BY <created at> DESC`
  when `page.index` and `page.size` are > 0), `LimitOffset` (the same
  `LIMIT/OFFSET`, the order left to the caller), `InsertBuilder`
  (`RETURNING id`), `InsertReturning(db, row, <Msg>Columns()...)` (returns
  the stored row, its default timestamps included: a repo's `Create` scans
  it with `CollectOneRow(ctx, q, ScanOne<Msg>)` and returns what `Get`
  would, rather than setting times on the app side), `InsertRowsBuilder(db, columns, rows, valuesOf)` (many
  rows in one `INSERT`, e.g. `<Msg>Columns()` with `<Msg>Values`),
  `UpsertBuilder` and `UpdateBuilder` (set the updated-at column
  automatically). The insert builders replace the NUL bytes and invalid
  UTF-8 of string values with U+FFFD, which postgres text cannot hold
  (SQLSTATE 22021). `SelectCoalesce` is gone: a nullable column is declared
  on the proto field (`x_field.nullable`).
- `Schema.ColumnNames()` lists the column names of a schema in order, so a
  repository does not repeat them.
- Transactions: the services hold a
  [dbx.Transactor](../staging/src/github.com/sentinez/common/szstorage/dbx/tx.go) and
  call `Do(ctx, func(ctx) error)`; every `Database[T]` given the context of
  the function joins its transaction, committed when it returns nil, else
  rolled back. `the platform (`dbx.Platform`)` is the one of the factories,
  `dbxtest.Recorder` that of the tests.
- A missing row is `szerror.ErrNotFound`: `pgx.ErrNoRows` does not leave the
  postgres package. A write breaking a unique index (SQLSTATE 23505) is
  `szerror.ErrAlreadyExists`, the index named in the message: the service
  checks uniqueness first for a clear message, and turns the error of a
  write that lost a race with `szerror.AlreadyExistsF(err, format, ...)`.
- Record IDs: `szrand.NewUUID(prefix.<Entity>.Key())` =
  `<prefix>_<uuid>` (`user_<uuid>`), one prefix per table from
  [common/szdef/prefix](../staging/src/github.com/sentinez/common/szdef/prefix/prefix.go)
  (a-z, 2 to 5 chars, never changed once public); proto `id` prefix rules
  must match.

Table names ([common/szstorage/table](../staging/src/github.com/sentinez/common/szstorage/table/tables.go)):
`iam.users`, `iam.accounts`, `platform.resources`, `analytic.activities`,
`security.secrules`, `comms.notifications`, and the edge event tables `analytic.secrules.events`,
`analytic.secratelimits.events`, `analytic.secrulesets.events`,
`analytic.trafficrules.events`, `analytic.cdnrules.events`,
`analytic.waitingrooms.events`,
`analytic.httpingress.events`, `analytic.httpegress.events` (see
[Collector](#collector-edge-event-ingest)).

Column-name constants (`User_Email`, `SecRule_Expr`, ...) are generated by
`protoc-gen-go-sz` for messages with the
`x_message.database_model = true` option. Models that also set
`x_message.scanner = true` (every controlplane model and edge event) get
generated row scanners, `<Msg>Columns()`, `<Msg>Values(m)`,
`ScanOne<Msg>(row)` and `Scan<Msg>(rows)` (see
[8.2](08-api-protobuf.md#generated-row-scanners)): a repository selects
`<Msg>Columns()...` and passes `ScanOne<Msg>` to `Select`/`CollectOneRow`
or `Scan<Msg>` to `CollectRows`, with no hand-written `row.Scan`.
`schema_test.go` checks that every column a scanner selects is in its
table schema.

### TimescaleDB: hypertables and continuous aggregates

[common/szstorage/dbx/platform/timescale](../staging/src/github.com/sentinez/common/szstorage/dbx/platform/timescale/)
is built on `sqlb.OpenWith`: it shares the pool and joins the transactions
of `the platform`. It needs TimescaleDB (`SZ_POSTGRES_URI` on the
`sentinez.timescale` container that `hack/timescale-up.sh` starts).

- `timescale.New[T](ctx, platform, timescale.Hypertable{Schema, TimeColumn,
  ChunkInterval, Retention, Compression})` creates the `timescaledb` extension, the
  table, its missing columns, the hypertable, its indexes and its
  retention policy, in one round trip. An existing plain table is migrated
  in place (`migrate_data`, its primary key dropped).
  - `TimeColumn` partitions the rows: a `TIMESTAMPTZ` column (default
    the created-at column of the schema) or a `BIGINT` of unix milliseconds, for which the
    `<table>_now()` function the policies need is created.
    `ChunkInterval` defaults to 7 days; a change applies to the new chunks.
  - A unique index of a hypertable must hold its time column, so `id` alone
    is not unique: the key is `(id, <time column>)`, and an insert skips
    its duplicates with `Hypertable.OnConflictDoNothing()`
    (`ON CONFLICT (id, <time column>) DO NOTHING`).
  - `Retention` drops the chunks older than it (none when zero).
  - `Compression{After, SegmentBy}` compresses the chunks older than `After`
    (none when zero), the rows of a `SegmentBy` value together, the latest
    first. A late row is still written to a compressed chunk, only
    slower, and its duplicates still skipped; the policy compresses it later.
    An insert into a chunk waits for the end of its first compression.
- `timescale.NewView[T](ctx, conf, timescale.ViewSchema{...})` creates a
  continuous aggregate (materialized view) over a hypertable, which must
  exist: `time_bucket(Bucket, time)` named `bucket`, the `GroupBy` columns,
  then the `Aggregates` (`Fn`, `Expr`, `As`; `Fn` is `Count`, `Sum`, `Min` or
  `Max`, whose values merge), refreshed by the `Refresh` policy
  (`StartOffset`, `EndOffset`, `Schedule`) and dropped after `Retention`.
  `RealTime` also aggregates, on query, the buckets not refreshed yet.
  - `Parent` makes the view of another one of the source (hierarchical), which
    must exist, be real time and have the same `GroupBy` and `Aggregates`:
    they are merged (`Aggregate.MergedSQL`: a count is summed).
  - `Indexes` are the `GroupBy` columns indexed, each with the bucket, when
    the view is created. TimescaleDB indexes no other one
    (`create_group_indexes = false`): a value may be too long for a btree.
  - The view is created `WITH NO DATA`, and backfilled once, from
    `now - Retention` to `now - Refresh.EndOffset`, when it did not exist,
    before its policies (a job refreshing it at once would fail). The real
    time mode, refresh and retention policies apply on every start; a change
    of the definition (source, `Parent`, bucket, `GroupBy`, `Aggregates`,
    `Indexes`) needs a new name, or the view dropped.
  - A backfill cut short (e.g. the setup timeout of the collector) is not
    resumed: the next start sees the view exists. Two processes creating the
    views of an empty database at once may fail: start one first.
  - It cannot be created or refreshed inside a transaction. `View.Refresh(ctx,
    from, to)` refreshes a range by hand; `View.CollectRows` queries it.

## 7.2 Authentication & authorization

[controlplane/pkg](../staging/src/github.com/sentinez/controlplane/pkg/), and
[common/szsecurity/token](../staging/src/github.com/sentinez/common/szsecurity/token/) for the tokens:

| Package | Purpose |
|---|---|
| `token` | `TokenGenerator(*typepb.Context)` signs an HS256 JWT with secret = base64-decode(`SZ_SECRET_KEY`); claim `auth` = `Context.String()` (prototext), `exp`, `iat`, `iss` = `sentinez.iam`, `aud` = `sentinez.controlplane`. `BearerTokenVerifier` strips the `Bearer ` prefix and verifies the HMAC (HS256 only), the expiry (required), the issuer and the audience, then parses the `Context` back. `ServiceTokenGenerator(name, ttl)` / `ServiceTokenVerifier` do the same for the service tokens (`Context.internal` set), with `SZ_SERVICE_KEY` and `iss` = `aud` = `sentinez.service`, so neither kind passes for the other. IAM hashes the passwords with bcrypt (`iam/v1/service/password.go`) |
| `headers` | `GetAuth(ctx)` returns the caller the `authz` interceptor verified, else reads and verifies the `Authorization` metadata (a user token, else a service token) → `Auth{*typepb.Context}`; `Auth.Check(method)` calls `perms.Allow` (fails with `PermissionDenied`); `WithAuth(ctx, auth)`; `WithService(ctx, name)` makes an in-process caller the service `name`, e.g. the cron jobs |
| `authz` | `Unary()` / `Stream()`, installed together by `ServerOptions()`: the deny-by-default interceptors (see below); `Authorizer`: what a caller may do in the tenants; `Scoped`: limits a list request to the resources of the caller |
| `loginlimit` | `Limiter`: blocks a key after N failed sign-ins in a window; used by IAM |
| `passkey` | `NewWebAuthn(conf)` (RP = `core.Name`, RPID = `SZ_HOSTNAME`, origins = `ClientOrigins(conf)`, the comma-separated `SZ_CLIENT_ORIGIN`); in-memory `Store` (WebAuthn sessions + pending `Registration`s, see 7.3) |

`typepb.Context` = `{name, expire_at, user_id, service}`; JWTs expire after 1
hour.

Authorization has two layers.

**1. Per call: a user or a service.**
`authz.Unary()` and `authz.Stream()` (a stream is checked once, when it
opens) are installed on every control-plane gRPC server by
`szgrpc.New(authz.ServerOptions()...)`, `authz.Unary()` on the gateway's local
conns, and deny by default:

- Each RPC declares `option (sentinez.types.v1.x_method)`: `public: true`,
  `internal: true`, or which users may call it (below); codegen produces
  `Get<Service><Method>()`.
- `public` needs no token (a valid one is still read). Any other RPC,
  **including one with no `x_method`**, needs a valid token.
- `perms.Allow(method, internal)` then keeps the two kinds of callers apart: a
  service calls only the RPCs marked `internal`, a user all the others.
- The public RPCs are `Login`, `CreateAccount`, the passkey register/login
  RPCs and the `Status`/`SayHello` ones.
- The RPCs marked `internal` are centraldata's `Sync`, comms's `Notify`,
  analytic's `GenerateRecaps`, those of the shell and the dataplane, and the
  settings of an edge. On a connection with a verified client certificate, the
  name in a service token must be the CN of the certificate.
- `szgrpc.New` and `grpcgateway.NewLocalConn` put `recovery.Unary()` and
  `recovery.Stream()` first: a panic of a handler fails the call
  with `Internal` instead of stopping the process.

**2. Per member: the roles of the caller.** The token holds no tenant and no
role. Each RPC the users call declares in its proto which members may call
it, `protoc-gen-go-sz` fails otherwise:

```proto
option (sentinez.types.v1.x_method) = {
  permission: PERMISSION_WRITE
  roles: [ROLE_SUPER_ADMIN, ROLE_ADMIN, ROLE_LEADER, ROLE_MEMBER]
  feature: FEATURE_SEC_RULE // what a partner needs switched on
};
```

or `no_role: true` when any signed-in user may call it (`CreateTenant`, the
RPCs of IAM on the caller itself, the shared catalogs: CRS, bots, edge
clusters, condition schema). The interceptor (`interceptor.Authorize`) reads
the memberships (`platform.members`) of the caller and answers
`PermissionDenied` (HTTP 403) when none of them is granted the RPC. Many
requests hold only an id, so the service checks again, with the same
declaration, in the tenant of what is read or written (`authz.Authorizer`): a
leader of a tenant who is an associate of another writes in the first only.
A unary call reads the memberships once; a stream reads them again while it
lasts. Nothing is kept between calls, so a change applies at the next one.

| Methods | Permission | Lowest role | Partner feature |
|---|---|---|---|
| Get/List tenant | READ | `ASSOCIATE` | `PLAT_TENANT` |
| Get/List member | READ | `ASSOCIATE` | `PLAT_MEMBER` |
| Get/List resource, domain route | READ | `ASSOCIATE` | `PLAT_RESOURCE` |
| write a resource | WRITE | `LEADER` | `PLAT_RESOURCE` |
| Get/List certificate | READ | `ASSOCIATE` | `PLAT_CERTIFICATE` |
| Create/Delete certificate | WRITE | `LEADER` | `PLAT_CERTIFICATE` |
| Get/List SecRule, SecRateLimit, SecRuleset | READ | `ASSOCIATE` | `SEC_RULE` |
| write them | WRITE | `MEMBER` | `SEC_RULE` |
| Get/List traffic, CDN and waiting room rule | READ | `ASSOCIATE` | `DLV_RULE` |
| write them | WRITE | `MEMBER` | `DLV_RULE` |
| Get/List dashboard | READ | `ASSOCIATE` | `ANA_DASHBOARD` |
| write a dashboard | WRITE | `MEMBER` | `ANA_DASHBOARD` |
| events, histograms, charts, recaps | READ | `ASSOCIATE` | `ANA_EVENT` |
| audit logs | READ | `ASSOCIATE` | `ANA_AUDIT_LOG` |
| notifications | READ | `ASSOCIATE` | `COMMS_NOTIFICATION` |
| update/delete a tenant, write a member | WRITE | `ADMIN` | never |
| write an edge cluster, a domain route, a bot; open a shell on an edge | WRITE | `SUPER_ADMIN` | never |
| list the running edges | READ | `SUPER_ADMIN` | never |
| create/delete a user | WRITE | `SUPER_ADMIN` | never |

- **Partner** (`ROLE_PARTNER`): the member of an integration. It may do nothing
  but what an admin of the tenant switches on for it: pairs of a feature and
  `READ` / `WRITE`, in `partner_access` of `CreateMember` / `UpdateMember`
  (left out of an update, it stays as it is). It is the only role of its
  member, and an RPC without a `feature` is never open to it. It signs in as
  any user: there is no API key yet.
- `UpdateTenant` needs `ADMIN`, but `SUPER_ADMIN` when it changes the `plan`,
  what the tenant pays for. The service decides it, as it depends on the
  request, and with `Authorizer.IsSuperAdmin` what else only a super admin may
  do in an RPC open to others: see every user and account, read the audit logs
  of no tenant, create a tenant on another plan than `FREE`.
- A user of no tenant may still call a `READ` RPC: it finds nothing. Only
  one open to `ASSOCIATE`: what needs a higher role may belong to no tenant.
- `TestMatrix` (`pkg/interceptor`) lists who may call each RPC: change it with
  the protos.

A new tenant starts on the `FREE` plan; only a super admin creates one on
another plan, anyone else asking for it gets `PermissionDenied`.

- Roles rank `SUPER_ADMIN` > `ADMIN` > `LEADER` > `MEMBER` > `ASSOCIATE` >
  `PARTNER`.
- **The tenant `tnt_sentinez`** (`authz.SentinezTenantId`) runs the platform.
  szapiserver creates it at startup, and it cannot be deleted. The role of a
  member there holds in every tenant: an `ASSOCIATE` reads them all, an
  `ADMIN` manages them all. It alone has super admins: `SUPER_ADMIN` cannot be
  given in another tenant, and does nothing there. Only the super admins add,
  change or remove its members, and the last one of them can neither lose the
  role nor be removed or deleted.
- A caller outside a tenant gets `NotFound`, so it learns nothing of the
  tenant; one inside it without the role gets `PermissionDenied`.
- A member can only be given a role up to the caller's own, and a tenant
  cannot lose its last admin.
- Lists are limited to the tenants/resources of the caller (`TenantIds`,
  `ResourceIds`, `Scoped`). A caller with nothing to see gets an empty list
  without a query: an empty filter would match everything. A member of
  `tnt_sentinez` is not limited, but names the tenants of the audit logs
  (those of no tenant are for the super admins) and of the notifications
  (read or not tenant by tenant) it asks for: `ScopedNamedTenants`.
- Security rules take the tenant of their resource, not the one of the
  request.

## 7.3 IAM

Protos: [apps/iam/v1](../api/proto/sentinez/apps/iam/v1/). Code:
[apps/iam/v1](../staging/src/github.com/sentinez/controlplane/apps/iam/v1/) — account
and user logic in `service/service.go`, the WebAuthn flows in
`service/passkey.go`.

### Data model: one user, one account per login method

```mermaid
erDiagram
    USER["User (iam.users)"] {
        string id PK
        string email "the identity"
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
    USER ||--o{ ACCOUNT : "one per login method"
```

- A **User** is the identity: `iam.users` (`id, email, full_name`). The email
  identifies the user — one user per email.
- An **Account** is one way that user signs in: `iam.accounts` (`id,
  user_id, email, username, password_hash, credentials TEXT[], provider
  INTEGER, provider_user_id`).
- `provider` is the enum `iampb.Provider`:

| Provider | Value | Fields it uses |
|---|---|---|
| `PROVIDER_LOCAL` | 1 | `username`, `password_hash` (bcrypt) |
| `PROVIDER_PASSKEY` | 2 | `credentials` (one JSON `webauthn.Credential` per passkey), `provider_user_id` (the WebAuthn user handle) |

Rules the service keeps:

- A user has at most one account per provider. Several passkeys of one user
  are several entries in `credentials` of its single passkey account.
- Every account carries the email of its user.
- Sign-in looks the account up **within one provider**: a password never
  matches a passkey account and the other way round.
- The access token is built from the `User`, whatever account signed in
  (`newAccessToken`). There is no built-in account: the super admins are users
  too.

### The first super admin

The super admins are made by one another, so the first one comes from the
settings. At startup, while `tnt_sentinez` has no super admin,
`EnsureSuperAdmin` (`service/superadmin.go`) makes a user with a password account
of `SZ_ADMIN_USERNAME`, `SZ_ADMIN_EMAIL` and `SZ_ADMIN_PASSWORD`, and a member of
`tnt_sentinez` with `ROLE_SUPER_ADMIN`:

- Once there is one, the settings are not read any more: changing the password
  there changes nothing.
- An account that exists already becomes the super admin only if it has that
  password; else szapiserver does not start, as anyone may have signed up with
  the name.
- One of the three left out: szapiserver starts with a warning, without a super
  admin.

Nobody can sign in as a super admin any more:
`make sz.apiserver.admin.reset` (`szapiserver --reset_super_admin`), run where the
settings and the database are reached, gives that user the role and the password
of the settings back, then exits. It takes over no account outside
`tnt_sentinez`.

### Adding a login method

Emails are not verified, so an account is never attached to a user just
because the email matches:

- **Sign-up** (no token) is only accepted for an email no user owns. It
  creates the `User` and its first `Account` in one transaction
  (`createUserAccount`).
- **An existing user** adds a method only while signed in; the user comes
  from the token, not from the request. Today this exists for passkeys
  (`PasskeyLinkChallenge`).

### RPCs

| RPC | REST | Behavior |
|---|---|---|
| `Login` | `PUT /iam/login` | Finds the `LOCAL` account by username/email, bcrypt check, loads the user, issues a token. Failed attempts are limited: 10 per account and 50 in all per client in 15 minutes, then `ResourceExhausted` (HTTP 429) until the window ends. The client is the last `X-Forwarded-For` hop |
| `CreateAccount` | `POST /iam/account` | Password sign-up. Rejects (`AlreadyExists`) a username or email used by a `LOCAL` account, and an email owned by any user; then creates `User` + `LOCAL` account |
| `CreateUser` | — (gRPC only) | Super admins only. Creates a `User` without an account if the email is not taken |
| `GetUser` | `GET /iam/user` | By `id` (from `iam.users`); the caller gets itself or a user of one of its tenants (of any for a member of `tnt_sentinez`), else `NotFound` |
| `ListUsers` | `GET /iam/users` | Filters `ids`, `emails`, paging. A super admin gets what it asks for, any other caller: with `ids`, those that are itself or share a tenant with it; with `emails`, the exact matches (at most 5, to invite them); with neither, itself |
| `UpdateUser` | — | Updates `full_name`, `email` |
| `DeleteUser` | `DELETE /iam/user/{id}` | Super admins only. Deletes the user, its tenant memberships and all its accounts in one transaction; the last super admin stays |
| `ListAccounts` | `GET /iam/accounts` | Requires a token; filters `ids/emails/user_ids/usernames`; each item carries its `provider`. A caller gets its own accounts only, a super admin any |
| `Status` | `GET /iam/status` | Requires a token. Calls Greeter.Status in process, returns the `Context` of the token |
| `PasskeyRegisterChallenge` | `GET /iam/passkey/register/challenge` | Passkey sign-up, step 1. Needs an email no user owns |
| `PasskeyLinkChallenge` | `GET /iam/passkey/link/challenge` | Add a passkey to the signed-in user, step 1. Requires a token |
| `PasskeyRegisterVerify` | `POST /iam/passkey/register/verify` | Step 2 of both: verifies the authenticator response, then writes |
| `PasskeyLoginChallenge` | `GET /iam/passkey/login/challenge` | `BeginLogin` for the `PASSKEY` account of the username/email |
| `PasskeyLoginVerify` | `PUT /iam/passkey/login/verify` | `ValidateLogin`, updates the credential (sign count), issues a token |

### Passkey flows

State between the two steps is an `iampb.PasskeyCeremony` under the
returned `session_id`: the WebAuthn `SessionData` (`session`, the JSON of
the library: `passkey.NewCeremony` / `passkey.Session`) and, for
registrations, an `iampb.PasskeyRegistration{user_id, email, handle}`.
The `iamrepos.ICeremony` of the api server is the table
`iam.passkey_ceremonies` (`ceremonyrepo`, a row an
`iampb.PasskeyCeremonyRecord`: the ceremony as protobuf, sealed by
`seal` under `SZ_DATA_KEY` with the session id, as it holds the
challenge and the email; `expires_at` one hour on), so a challenge issued by
one replica is answered on any other, and survives a restart. `Take`
deletes the row `RETURNING` it, unexpired: a challenge is answered at most
once, verified or not, even when two replicas get the answer at once.
Every `Save` deletes the expired rows. The table is not in
`schema.All()`: centraldata does not copy it.

**Sign-up** (`PasskeyRegisterChallenge` → `PasskeyRegisterVerify`)

1. Challenge: the input must be an email (`InvalidArgument` otherwise) that
   no user owns (`AlreadyExists`). A random handle is generated; nothing is
   written to the database.
2. Verify: the ceremony is taken from the store — a session can be
   finished once; that of a login challenge registers nothing
   (`NotFound`). `CreateCredential` checks the authenticator response.
   Only then, after re-checking that the email is still free, `User`
   (`full_name` = email) and the `PASSKEY` account are created in one
   transaction. A failed or forged response leaves no rows behind.

**Add a passkey** (`PasskeyLinkChallenge` → `PasskeyRegisterVerify`)

1. Challenge: the user is read from the token. If it already has a passkey
   account, its handle is reused, otherwise a new one is generated.
   `Registration.UserId` is set.
2. Verify: because `UserId` is set, the call must carry the token of that
   same user (`Unauthenticated` / `PermissionDenied` otherwise). The
   credential is appended to the user's passkey account, or the account is
   created if this is the first passkey. If the account's handle differs
   from the one the authenticator was given, the call fails with
   `InvalidArgument` and the client starts again.

**Sign-in** (`PasskeyLoginChallenge` → `PasskeyLoginVerify`)

1. Challenge: finds the `PASSKEY` account by username/email (`NotFound` if
   the user has none) and saves the session.
2. Verify: takes the ceremony (a failed answer needs a new challenge),
   finds the account by the handle stored in the session
   (`GetByProviderUserId`), validates the assertion, stores the updated
   credential, issues the token for the account's user.

`AccountX` wraps `iampb.Account` to implement `webauthn.User`. The WebAuthn
user handle is `provider_user_id`, an opaque value, so it does not change
when the email does. All passkeys of one user share it.

### Repository lookups

| Method | Use |
|---|---|
| `accounts.GetByProvider(provider, usernameOrEmail)` | Sign-in and uniqueness checks of one login method |
| `accounts.GetByProviderUserId(provider, id)` | Passkey sign-in: account of a WebAuthn handle |
| `accounts.GetByUserId(provider, userId)` | The account of a user for one provider |
| `accounts.GetByUsernameOrEmail(input)` | Any provider — existence checks only, never to authenticate |
| `accounts.DeleteByUserId(userId)` | Used by `DeleteUser` |
| `users.GetByEmail(email)` | Who owns an email |

"Not found" is `szerror.ErrNotFound`; the service helper `found` turns it
into a nil result.

### Upgrading an existing database

`provider` used to be a `TEXT` column that was never filled. The storage
layer adds missing columns but never retypes one (7.1), so a database
created before this model keeps the old column and every lookup by provider
fails. Recreate the accounts table (`<mode>_sentinez_iam_accounts`) or
convert the column by hand. Passkeys registered before the change were
given the email as user handle, so their authenticators only work with
`provider_user_id` = email.

The unique indexes (7.1) are created at startup and fail on a table that
already holds duplicates (`could not create unique index ...`): the
apiserver does not start until they are removed. Find them with, e.g.,
`SELECT email, count(*) FROM <mode>_sentinez_iam_users WHERE email <> ''
GROUP BY email HAVING count(*) > 1`.

## 7.4 Platform

Protos: [apps/platform/v1](../api/proto/sentinez/apps/platform/v1/). A
`Resource` is `id, tenant_id, name, domain, locations, status, tls_mode`, stored in
table `platform.resources` with one column each (`locations` as JSONB, the
`edgepb.Location`s of the domain). `CreateResource` carries an
`edgepb.Resource` (`resource`), turned into these fields by
`normalize.TenantResource`; `UpdateResource` carries a `Resource` and an
`update_mask` (see [Updates](#updates-and-their-update_mask));
the edge gets its setting back with `normalize.EdgeSetting` /
`EdgeResource`, whose `id` is always the resource `id`. The
service lower-cases the domain as the edge matches it, and refuses a
resource without one.

`CreateResource`, `UpdateResource` and `ImportResource` also refuse what
the edge would not load, rather than store a resource it never serves
(the edge keeps its own checks, `Registry.claim`): a namespace or a custom
domain another resource holds (`AlreadyExists`), and a custom domain
under the internal domain of the edges, `SZ_EDGE_DOMAIN` of the apiserver,
whose names are the namespaces (`InvalidArgument`, with or without a
namespace). An update checks them only when it changes the namespace or the
domain: a resource stored before, without a namespace and under the internal
domain, moves to the current model by setting its `namespace` and clearing
its `domain` in one update.

| RPC | REST | Notes |
|---|---|---|
| `ListResource` | `GET /platform/resources` | Filters `status`, `resource_name` (`name`), `resource_domain` (`domain`), `tenant_ids` |
| `CreateResource` | `POST /platform/resource` | `resource` with `domain` required |
| `UpdateResource` | `PUT /platform/resource` | Writes the fields of `resource` its `update_mask` names, among `name`, `domain`, `locations`, `status`, `tls_mode` |
| `DeleteResource` | `DELETE /platform/resource` | |
| `GetResource` | `GET /platform/resource` | `default=true` → the resource without its locations |
| `GetResourceByDomain` | `GET /platform/resource/{resource_domain}` | Returns the first record matching the domain |
| `Status` | `GET /platform/status` | |

The service checks the role of the caller in the tenant of the resource (see
7.2).

### CA certificates

Protos: [apps/platform/v1](../api/proto/sentinez/apps/platform/v1/). A
`CaCertificate` is one certificate of a resource, with what is parsed from its
PEM (`subject`, `issuer`, `provider`, `serial_number`, `fingerprint_sha256`,
`not_before`, `not_after`, `self_signed`) and its `usage`: `UPSTREAM` (verifies
the origin servers), `CLIENT` (verifies the client certificates, mTLS),
`SERVER` (the TLS certificate the edge serves) or `UPSTREAM_CLIENT` (the
client certificate the edge presents to the origin servers, mTLS). The last
two are leaf usages: the certificate need not be a CA, and always has its
private key. A record is immutable: created, read and deleted, never
updated. The PEM and the private key are sealed with `SZ_DATA_KEY` in the
database, and the API never returns the key (`has_private_key` tells whether
there is one). The fingerprint is unique per resource.

| RPC | REST | Notes |
|---|---|---|
| `CreateCaCertificate` | `POST /platform/cacertificate` | `pem` holds one or more certificates, each stored as its own record |
| `GetCaCertificate` | `GET /platform/cacertificate` | By `id` (`cacrt_...`) |
| `ListCaCertificate` | `GET /platform/cacertificates` | Paging, scoped to the resources of the caller |
| `DeleteCaCertificate` | `DELETE /platform/cacertificate` | |

What `CreateCaCertificate` accepts:

- A bundle of any number of certificates. Each must not have expired, must be a
  CA (unless the usage is `SERVER` or `UPSTREAM_CLIENT`), and may not appear twice. Text between the
  PEM blocks is refused.
- A private key, in `private_key` or as a block of `pem` (one key at most, in
  both together). It is attached to the certificate of the bundle that matches
  it, so a full chain (leaf + intermediates) can be uploaded with the key of
  its leaf; a key that matches none, or is encrypted with a passphrase, is
  refused. The usages `SERVER` and `UPSTREAM_CLIENT` require a key.

### Edge clusters and domain routes

An `EdgeCluster` (`ecl_...`, table `platform.edgeclusters`) is a cluster of
edge nodes at one location: `name`, `region` (`NA`, `EU`, `APAC`), `city`,
`country` (ISO 3166-1 alpha-2), `status` (`HEALTHY`, `DEGRADED`, `DOWN`;
healthy when created without one), `nodes` and the `anycast` addresses DNS
answers for it. The clusters belong to no tenant: every signed-in caller
reads them, but only a super admin writes them (the `roles` of these RPCs).

A `DomainRoute` (table `platform.domainroutes`, `targets` as JSONB) is how DNS
steers one resource to the clusters: its `policy` (`GEO`, `LATENCY`,
`WEIGHTED`, `FAILOVER`) and its `targets`, each a cluster with a `weight`
(weighted, summing to 100) or a `priority` (failover, 1 the primary, all
different). There is one route per resource, whose id is the random part of
the resource id under the `edrt_` prefix.

| RPC | REST | Notes |
|---|---|---|
| `ListEdgeCluster` | `GET /platform/edge/clusters` | Filter `region`, paging |
| `GetEdgeCluster` | `GET /platform/edge/cluster` | By `id` |
| `CreateEdgeCluster` | `POST /platform/edge/cluster` | Super admin; `name` and `region` required |
| `UpdateEdgeCluster` | `PUT /platform/edge/cluster` | Super admin; the fields of `cluster` its `update_mask` names |
| `DeleteEdgeCluster` | `DELETE /platform/edge/cluster` | Super admin; refused while a route targets the cluster |
| `ListEdgeNode` | `GET /platform/edge/nodes` | Super admin; the running edges registered in Consul, through `szshell` |
| `OpenEdgeShell` | `POST /platform/edge/shell` | Super admin; the WebSocket and the single-use ticket of a shell that only reads the edge `node` |
| `ListDomainRoute` | `GET /platform/edge/routes` | Scoped to the resources of the caller, filter `resource_ids` |
| `SetDomainRoute` | `PUT /platform/edge/route` | Super admin; replaces the route of `resource_id`, each target an existing cluster, once |
| `DeleteDomainRoute` | `DELETE /platform/edge/route` | Super admin |

The console page `/d/operations/edge` draws them; with
`NEXT_PUBLIC_USE_SAMPLE=true` it falls back to sample data when a call fails.

## 7.5 Security

Protos: [apps/security/v1](../api/proto/sentinez/apps/security/v1/). Table
`security.secrules` (`id, name, description, expr JSONB, status, priority,
action JSONB`).

| RPC | REST |
|---|---|
| `CreateSecRule` | `POST /security/secrule` |
| `GetSecRule` | `GET /security/secrule/{id}` |
| `UpdateSecRule` | `PUT /security/secrule/{id}` |
| `DeleteSecRule` | `DELETE /security/secrule/{id}` |
| `ListSecRules` | `GET /security/secrules` (filter `ids`, paging) |
| `Status` | `GET /security/status` |

The service requires `secrule` on create/update; `UpdateSecRule` loads the
record and writes the fields its `update_mask` names (see
[Updates](#updates-and-their-update_mask)). Rules stored here reach the edges through [centraldata](#centraldata-sync-of-the-tables-to-the-edges).

#### Bot directory

A `Bot` (`bot_...`, [types/observe/v1](../api/proto/sentinez/types/observe/v1/bot.proto),
table `security.bots`) is a known bot: `name`, `provider`, `description`,
`url`, `tags`, and what its requests are recognised by, `user_agents` and
`ips` (addresses or CIDR ranges, starting at their network address). As the
edge clusters, the bots belong to no tenant: every signed-in caller reads
them, only a super admin writes them. The table starts empty and is not
synced to the edges: nothing matches the requests with it yet.

| RPC | REST | Notes |
|---|---|---|
| `ListBots` | `GET /security/bots` | Filter `query` (part of the name or provider), paging |
| `GetBot` | `GET /security/bot/{id}` | |
| `CreateBot` | `POST /security/bot` | Super admin; `name` required |
| `UpdateBot` | `PUT /security/bot/{id}` | Super admin; the fields of `bot` its `update_mask` names |
| `DeleteBot` | `DELETE /security/bot/{id}` | Super admin |

The console page is `/d/analytic/bot/directory`.

### Delivery

Protos: [apps/delivery/v1](../api/proto/sentinez/apps/delivery/v1/),
module `controlplane/apps/delivery/v1`, served in-process by the apiserver.
Table `delivery.trafficrules` (`id, name, description, expr JSONB, status,
priority, action, action_params JSONB`, owner columns): the traffic rules
of the resources (see
[04-rule-engine.md](04-rule-engine.md#traffic-rules)). Table
`delivery.cdnrules` (`id, name, description, expr JSONB, status, priority`,
owner columns): the CDN rules, whose matched GET requests the edge caches.
Table `delivery.waitingroomrules` (`id, name, description, expr JSONB,
status, priority, max_concurrent, session_duration, refresh_interval,
message`, owner columns): the waiting rooms, each the queue of the requests
its expression matches (all of them without one).

| RPC | REST |
|---|---|
| `CreateTrafficRule` | `POST /delivery/trafficrule` |
| `GetTrafficRule` | `GET /delivery/trafficrule/{id}` |
| `UpdateTrafficRule` | `PUT /delivery/trafficrule/{id}` |
| `DeleteTrafficRule` | `DELETE /delivery/trafficrule/{id}` |
| `ListTrafficRules` | `GET /delivery/trafficrules` (filter `ids`, `resource_ids`, paging) |
| `CreateCDNRule` | `POST /delivery/cdnrule` |
| `GetCDNRule` | `GET /delivery/cdnrule/{id}` |
| `UpdateCDNRule` | `PUT /delivery/cdnrule/{id}` |
| `DeleteCDNRule` | `DELETE /delivery/cdnrule/{id}` |
| `ListCDNRules` | `GET /delivery/cdnrules` (filter `ids`, `resource_ids`, paging) |
| `CreateWaitingRoomRule` | `POST /delivery/waitingroomrule` |
| `GetWaitingRoomRule` | `GET /delivery/waitingroomrule/{id}` |
| `UpdateWaitingRoomRule` | `PUT /delivery/waitingroomrule/{id}` |
| `DeleteWaitingRoomRule` | `DELETE /delivery/waitingroomrule/{id}` |
| `ListWaitingRoomRules` | `GET /delivery/waitingroomrules` (filter `ids`, `resource_ids`, paging) |
| `Status` | `GET /delivery/status` |

Access follows the resource, as for the security rules. A `REDIRECT` or
`ROUTE_TO` needs an `action_params.location` on one line. An active
waiting room needs a `max_concurrent` of at least 1, and its durations, when
set, must be positive. The `delivery.trafficRules`, `delivery.cdn` and
`delivery.waitingRooms` of the `proxy.yaml` are imported here by name at
startup. Centraldata syncs the three tables, and the edge sets the rows of a
resource as its `delivery.trafficRules`, `delivery.cdn` and
`delivery.waitingRooms`.

### Updates and their update_mask

`UpdateResource`, `UpdateTenant`, `UpdateSecRule`, `UpdateSecRateLimit`,
`UpdateSecRuleset` and `UpdateTrafficRule` take the model (`resource`, `tenant`, `secrule`, ...)
and a `google.protobuf.FieldMask` `update_mask`, read as AIP-134 reads it:

- no path: the fields set in the model (an implied mask)
- `*`: every updatable field
- otherwise its paths; a field it names but the model leaves unset is
  cleared, and a path that is not an updatable field is `InvalidArgument`

In the JSON body the mask is a string of lowerCamelCase names:
`"updateMask": "name,timeWindow"`. The service reads the stored row,
copies the masked fields onto it with `protobuf.ApplyMask`, checks the
result (the domain of a resource and the plan of a tenant are required,
a rate limit and a ruleset are validated whole), and the repo's
`Update(ctx, model, paths)` writes only the columns of those paths
(`sqlb.M.Only`). Each service lists its updatable fields; ids, owners
and tenants never change. `UpdateMember` and `UpdateUser` set their one
field (`roles`, `full_name`) and take no mask.

## 7.6 Analytic, Comms, Greeter, CentralData

| Domain | Status |
|---|---|
| Analytic | `ListActivities` (`GET /analytic/activities`, requires a token) over table `analytic.activities` (`id, resource_id, unique_visitor INTEGER[]`), and the reads of the edge events and their histograms (see [Analytic: event reads](#analytic-event-reads)). Runs in-process in the apiserver |
| Comms | Notifications of the tenants: `ListNotifications` and the `ServerStreamNotification` stream the apiserver relays as SSE (see [Comms: notifications](#comms-notifications)). Runs in-process in the apiserver |
| Greeter | Sample service: `SayHello` (`GET /greeter/say?name=`) replies with the current time; `Status`. Has its own `szgreeter` binary and also runs in-process in the apiserver |
| CentralData | `Status`, and `Sync`: the stream that loads the edges with the tables, below. Binary `szcentraldata` |
| Collector | `Status`, plus the ingest of the edge events from Kafka (below). Binary `szcollector` |

### CentralData: sync of the tables to the edges

`szcentraldata` keeps the tables of `SZ_SYNC_TABLES` (default:
`security.secrules`, `security.secratelimits`, `security.secrulesets`,
`delivery.trafficrules`, `delivery.cdnrules`, `platform.resources`,
`platform.cacertificates`) in go-memdb, and the leader
edge of each zone follows it for the others:

```mermaid
flowchart LR
    pg[("postgres")] -- "trigger: pg_notify(id)" --> cd["szcentraldata<br/>go-memdb"]
    cd -- "Olric pub/sub:<br/>each change" --> leader["Leader edge<br/>of a zone"]
    cd -- "Sync, gRPC stream:<br/>all the rows, when elected" --> leader
    leader -- "SyncMap<br/>sentinez.dmz.edge.central" --> edges["Every edge"]
```

- **Detecting the changes.** On start, `postgres.NewNotifying` creates each
  table and an `AFTER INSERT OR UPDATE OR DELETE` trigger calling `pg_notify`
  with the id of the row. The `Syncer`
  ([service/syncer.go](../staging/src/github.com/sentinez/controlplane/apps/centraldata/v1/service/syncer.go))
  `LISTEN`s first, then loads the tables, so no change falls in between. For
  each notification it reads the row again and applies it (or removes it when
  it is gone). Every minute it compares the tables with the memory, to catch
  a notification postgres dropped. After a lost connection it reloads the
  tables and starts a new epoch. Each load logs its progress table by
  table (`centraldata: load <table> i/n: rows, upserted, deleted in ...`);
  a reconcile logs only the tables it changed.
- **Versions.** Every write to the memory bumps a version; a `Change` carries
  `(table, op, id, row, version, epoch)`. The `epoch` changes when the
  history is no longer continuous.
- **Elected leader: `Sync`**, the one RPC of the stream. It sends every row
  as a `Change`, then a `Snapshot{version, epoch}`. The rows are those of that
  version: the edge applies the published changes after it.
- **Live: Olric.** Centraldata publishes each `Change`, in an `Envelope`
  signed (HMAC-SHA256) with `SZ_SYNC_KEY`, on the channel
  `sentinez.centraldata.changes` of the edge cluster
  (`SZ_OLRIC_URI`, `olric://` or `olrics://` through a TLS proxy, with
  an Olric cluster client authenticated by `SZ_OLRIC_PASSWORD`: it is not
  a member). The hosts of the URI are seeds: a node relays what it is
  published to the subscribers of every node, so the publisher
  ([publisher.go](../pkg/cluster/publisher.go)) holds the pub/sub of one
  seed, the first that answers at startup (a dead seed is skipped, it
  fails only when none answers). When a publication fails, it moves to the
  next seed and tries once more; a change lost all the same is caught up
  by the edge, as below. Pub/sub is at-most-once, so the edge
  ([internal/dmz/dmzsync](../internal/dmz/dmzsync/follower.go)) subscribes
  before it calls `Sync`, drops what is not signed with the key or is not
  after the snapshot, and loads again on a gap in the versions, a new epoch,
  or every 5 minutes.
- **A row the edge cannot decode stops nothing else.** centraldata sends all
  its tables: the rows of a table the edge does not know are skipped. A row
  of a table it knows, but of another type or invalid, leaves the setting
  of its resource as it is until a row it understands replaces it; the
  other resources keep changing. When nothing tells its resource (never
  held, and no owner to read), the row is skipped with an error in the log.
- **A large row stops nothing else either.** A row is one gRPC message of a
  stream that carries the rows of every tenant
  ([rowsize](../staging/src/github.com/sentinez/controlplane/pkg/rowsize/rowsize.go)).
  The control plane refuses, with `INVALID_ARGUMENT`, a rule, a ruleset or a
  resource over 1 MiB encoded, and `action_params` over 16 KiB. centraldata
  leaves out a row over 4 MiB, written otherwise, with an error in its log at
  each reconcile: the edges go on as if it was deleted, even if they had an
  older version of it. The client takes messages of 8 MiB.
- **Only the leader follows.** The follower runs in a `leader.Task` of the
  zone leader ([03-edge.md](03-edge.md), `Server.Lead`) and stops with the
  term, so centraldata serves one `Sync` per zone, not one per edge. Its
  `central.Sink` keeps the rows and rebuilds the `edgepb.Setting` of
  each resource whose rows change (the server of the resource, its rules,
  limiters and ruleset), on top of the setting of the file for its
  namespace, if any, whose ruleset is served while the tables hold none. Only
  an active resource, or one stored without a status, has a setting: a
  disabled or pending one is removed from the edges as a deleted one is, its
  internal domain included, and its namespace goes back to the file of the
  edge, if that holds it. It writes
  the setting to the
  `SyncMap` `sentinez.dmz.edge.central`, by resource id (unchanged settings
  are not written again), and every edge, the leader too, loads what the map
  holds (`Registry.applyCentral`); the setting of the tables takes the domain
  from the one of the file. The map lives in the Olric DMap, so an edge that
  boots while no edge leads loads the last settings written. A new leader
  starts with an empty sink: its first load removes from the map what the
  snapshot lacks, the resources deleted while the zone had no leader. A
  deposed leader may write until it notices the lost lock (the Consul
  session TTL), then stops, even in the middle of a rebuild. The map keeps
  the last write, so an older setting it wrote after the load of the next
  leader replaces the newer one, until the next resync of that leader
  (within 5 minutes) finds a setting it did not write and rebuilds it.
  Without `SZ_SERVICE_TOKEN` the leader does not follow
  centraldata, and if it cannot reach it, the edges serve with the file and
  the cluster, and it keeps trying. A resync rebuilds only the resources
  whose rows changed, those whose setting another node wrote since,
  those whose lower setting (of `szctl` or the file) changed since, and
  those the map holds but the snapshot no longer has; the writes of one rebuild share a 30s timeout, past which they apply
  on the leader only and the reconcile of the map shares them.
- **Latency.** A change reaches the leader through Olric pub/sub, then the
  other edges through the `SyncMap` (a DMap `Put`, then a publish): a few
  milliseconds, plus the rebuild of the stores on each edge. A message
  lost between the leader and an edge is repaired by the reconcile of the
  map, within 30s; one lost between centraldata and the leader by the
  next change (a gap of versions) or the resync, within 5 minutes.
- **Debug logs** (`edge: centraldata: ...`): the leader logs what it loads
  (`loaded N rows`, `received <op> <table> <id>, version`) and what it
  writes (`rebuild resource` / `remove resource`); every edge logs each
  change of the map, `written here as the leader` or `synced from the
  leader <node>` (`SyncMap.Origin`).
- **Trust.** `Sync` is open to services only (`internal: true`). The edge calls it
  over mTLS (certificates of an internal CA, `hack/mkcert-internal.sh`) with a
  service token (`szservicetoken -name <CN of its certificate>`, in
  `staging/src/github.com/sentinez/tools/cmd`) signed with `SZ_SERVICE_KEY`,
  which only centraldata holds: the edge holds the token, not the key. The
  token's name must be the CN of the certificate of the connection. A service
  token opens no method that is not marked `internal`, and a user token never
  opens `Sync`.
- **CA certificates** travel as the table holds them: the pem and the private
  key stay sealed with `SZ_DATA_KEY`, which centraldata never reads. The
  edge puts them in `ingress.tls` of the resource's setting by usage
  (`SERVER` → `certificates`, `UPSTREAM` → `upstream_cas`,
  `UPSTREAM_CLIENT` → `upstream_certificates`) and opens them only when it
  loads the setting (see [03-edge.md](03-edge.md#upstream-tls-custom-ca-mtls)). Anyone who can subscribe to the edge's Olric channel sees them sealed.

### Setting up the internal mTLS (edge → centraldata)

The edge reaches centraldata over mTLS: each side presents a certificate of
one internal CA and trusts only that CA (TLS 1.3, the server requires a client
certificate). The edge also presents a service token whose name is the CN of
its certificate. Without `SZ_TLS_CA`, `SZ_TLS_CERT` and `SZ_TLS_KEY` the
connection is plaintext; set all three or none.

1. **Issue the certificates** (`hack/mkcert-internal.sh <out-dir> <service> [<san> ...]`).
   The first run creates the CA (`ca.pem`, `ca-key.pem`); each run issues
   `<service>.pem` and `<service>-key.pem`, valid 365 days. The edge verifies
   the server name `sentinez.apps.centraldata`, so the server certificate must
   carry it as a SAN:

   ```sh
   hack/mkcert-internal.sh certs/internal centraldata sentinez.apps.centraldata
   hack/mkcert-internal.sh certs/internal edge-1
   ```

   The CN of the edge certificate (`edge-1`) is the name of its token. Keep
   `ca-key.pem` offline: the services get `ca.pem`, their certificate and
   their key.

2. **Sign the service token**, where `SZ_SERVICE_KEY` lives (a base64 key,
   `openssl rand -base64 32`; centraldata holds it, the edge never does):

   ```sh
   cd staging/src/github.com/sentinez/tools
   SZ_SERVICE_KEY=... go run ./cmd/szservicetoken -name edge-1 -ttl 720h
   ```

   `-name` must equal the CN of the edge certificate; the default `-ttl` is
   30 days, so renew the token before it ends.

3. **Configure the services** (env, these variables have no flags):

   | Service | Setting |
   |---|---|
   | centraldata | `SZ_TLS_CA=certs/internal/ca.pem`, `SZ_TLS_CERT=certs/internal/centraldata.pem`, `SZ_TLS_KEY=certs/internal/centraldata-key.pem`, `SZ_SERVICE_KEY`, `SZ_SYNC_KEY` |
   | edge | `SZ_TLS_CA=certs/internal/ca.pem`, `SZ_TLS_CERT=certs/internal/edge-1.pem`, `SZ_TLS_KEY=certs/internal/edge-1-key.pem`, `SZ_SERVICE_TOKEN`, `SZ_SYNC_KEY` (the same as centraldata's), `SZ_DATA_KEY` |

   The edge finds centraldata through Consul (`SZ_CONSUL_URI`). With
   `SZ_SERVICE_TOKEN` set, the edge follows centraldata.

4. **Check it**: a client without a certificate of the CA is refused (test
   CDT-02 of [14-test-plan.md](14-test-plan.md)), and the leader edge logs
   `loaded N rows` once it syncs.

### Collector: edge event ingest

The `szcollector` binary runs two apps: the `CollectorService` gRPC server
and `ingest` ([apps/collector/v1/ingest](../staging/src/github.com/sentinez/controlplane/apps/collector/v1/ingest/)),
which consumes the edge traffic events from Kafka and inserts them, in
batches, in the analytic event tables.

| Topic | Record value | Table | Repository |
|---|---|---|---|
| `sentinez.event.http.secrule` | `secpb.SecRuleEvent` | `analytic.secrules.events` | `secruleeventsrepo.NewSecRules` |
| `sentinez.event.http.secratelimit` | `secpb.SecRuleEvent` | `analytic.secratelimits.events` | `secruleeventsrepo.NewSecRateLimits` |
| `sentinez.event.http.secruleset` | `secpb.SecRulesetEvent` | `analytic.secrulesets.events` | `secruleseteventsrepo.New` |
| `sentinez.event.http.trafficrule` | `deliveryrulepb.TrafficRuleEvent` (one per request matched by traffic rules, from the `trafficrule` stage) | `analytic.trafficrules.events` | `trafficruleeventsrepo.New` |
| `sentinez.event.http.cdnrule` | `deliveryrulepb.CDNRuleEvent` (one per GET request matched by a CDN rule, with its cache status `HIT`, `MISS` or `BYPASS`, from the `caching` stage) | `analytic.cdnrules.events` | `cdnruleeventsrepo.New` |
| `sentinez.event.http.waitingroom` | `deliveryrulepb.WaitingRoomEvent` (one per visitor admitted with a new ticket, `ADMITTED`, and per waiting page served, `QUEUED` with its position, from the `waitingroom` stage) | `analytic.waitingrooms.events` | `waitingroomeventsrepo.New` |
| `sentinez.event.http.ingress` | `httppb.IngressEvent` (one per request, from the `logging` handler) | `analytic.httpingress.events` | `httpingresseventrepo.New` |
| `sentinez.event.http.egress` | `httppb.EgressEvent` (one per request proxied to its upstream origin, from the `logging` handler) | `analytic.httpegress.events` | `httpegresseventsrepo.New` |
| `sentinez.event.network.bandwidth` | `transportpb.BandwidthEvent` (one per resource, protocol and 10 s with traffic, from the [dataplane](05-dataplane-ebpf.md)) | `analytic.bandwidth.events` | `bandwidtheventsrepo.New` |

Flow of a batch:

1. `kafka.Consumer` polls up to 1000 records. The consumer group is the
   service key (`sentinez.apps.collector.v1`), so the collector replicas
   share the partitions.
2. `Ingest.Handle` groups the records by topic and runs the sink of each
   topic concurrently (one table each).
3. A sink decodes the records (`UnmarshalVT`), drops the undecodable ones
   with a warning, and inserts at most 500 rows per statement. The edge
   gives every event a ULID id; an event without one gets
   `<prefix>_<topic>-<partition>-<offset>`, the same on every replay.
   The events are decoded into messages of their pool (see
   [Event pools](#event-pools)) and go back to it once the batch is
   inserted, so `Create` must not keep them.
4. Once the whole batch is inserted its records are marked; the marked
   offsets are committed periodically, and before partitions move or the
   consumer closes.

Delivery is at least once. An insert error retries the whole batch, with a
backoff from 0.5 s to 30 s, and no other batch is polled meanwhile. The
repositories insert with `ON CONFLICT (id, <time column>) DO NOTHING` (see
[TimescaleDB](#timescaledb-hypertables-and-continuous-aggregates)), so a
replayed batch stores no duplicate.

Tables ([pkg/schema/analytic.go](../staging/src/github.com/sentinez/controlplane/pkg/schema/analytic.go):
`AnalyticSecRulesEvent`, `AnalyticSecRateLimitsEvent`,
`AnalyticSecRulesetsEvent`, `AnalyticHttpIngressEvent`,
`AnalyticHttpEgressEvent`) take the fields of
the Kafka messages: arrays as `TEXT[]`/`INTEGER[]`, `action` and `tags` as
`JSONB`, enums as `INTEGER`, `matched_time` (milliseconds) as `BIGINT`,
with `BTREE` indexes on the time column, a composite index on
`(resource_id, <time>)`, and `request_id` on the rule event tables
(`secruleEvents` and `AnalyticSecRulesetsEvent`; HTTP tables are covered
by their unique `(id, time)` index). The ingress table
has the scalar fields of `httppb.IngressEvent` (`status` `INTEGER`, `asn` and
`timestamp`, in milliseconds, `BIGINT`, the others `TEXT`, headers without
the credential ones); its
`resource_id`/`tenant_id` are set by the edge `DomainBased` stage
(`SetResourceId`/`SetTenantId`). They are not in `schema.All()`: centraldata
does not keep events in memory. The column constants come from
`event_sz.pb.go`, generated by the `generate.sh` of `types/security/v1`,
`types/security/v1` and `types/net/http/v1`.

The egress table has one row per request the edge proxied to its upstream
origin (`httppb.EgressEvent`): `id` is the one of the request's ingress
event, so the two tables join on it; then `upstream` (e.g.
`http://10.0.0.1:8080`), `method`, `scheme` (of the upstream), `path`,
`queries`, `status` (the origin's, 502 when unreachable), `content_type`,
`content_length` (-1 when streamed), `latency_micros`, `timestamp` (when
the request was sent, in milliseconds), `resource_id`, `tenant_id`,
`protocol` (the HTTP version the client used to reach the edge), and
`headers` (the request headers the edge set for the upstream, sorted by
name, credential headers omitted). A request
the edge answered itself (cache, static, blocked) has no egress row.

All the event tables are time series
(`schema.EventTable(schema, timeColumn)`, a `dbx.TimeSeries`), partitioned by
their time column (`matched_time`, `timestamp`) in partitions of one day, and
kept for `retention.Events`, 35 days. On TimescaleDB they are hypertables,
whose chunks are compressed by resource after 3 days (`_eventCompressAfter`).
Their views are not compressed.

#### Event store engines

The repos of the events are written on a port, not on TimescaleDB, so that
another database can hold the events:

```mermaid
flowchart TB
    subgraph logic["Logic, without a database"]
        r["eventreader, eventsql<br/>chartquery, topvalues, eventhist"]
    end
    port{{"eventstore, the port<br/>Engine, Source, Dialect<br/>Views, Part, ViewDef"}}
    ts["eventstore/timescale, the adapter<br/>hypertables, continuous aggregates,<br/>SQL of PostgreSQL"]
    open["eventstore/engines<br/>Open(conf)"]
    db[("TimescaleDB")]
    r --> port
    ts -. "implements" .-> port
    open -- "picks by SZ_ANALYTIC_ENGINE" --> ts
    ts --> db
```

- `eventstore.Engine` opens the `Source` of a `dbx.TimeSeries` (its table,
  created or synced), and names its `Dialect`. A `Source` inserts events,
  runs queries and creates the views of a `ViewDef` (a rollup per time
  bucket: the count and the `Part`s, sums, counts, mins and maxes, which
  merge across buckets).
- `eventstore.Dialect` is what differs between engines in the SQL the logic
  writes: the time bucket, a cast, array membership and the unnest of an
  array. The rest of the queries (squirrel) is shared.
- One engine per process: `SZ_ANALYTIC_ENGINE`, `timescale` when unset (an
  unknown value fails at startup). The collector factory and the analytic
  events repo open it once and give it to every kind of event.
- The `internal/arch` test keeps the logic free of engines: nothing under
  `apps/collector/v1/repos` but `eventstore/<engine>` and `eventstore/engines`
  imports `dbx/sqlb`, `dbx/platform/*` or a driver.

To add an engine (ClickHouse, say), implement `eventstore/<engine>`:

- the table: a MergeTree `ORDER BY (resource_id, time)`, partitioned by
  `Partition`, with a TTL of `Retention`, and the dedup of an event by id
  (ReplacingMergeTree) for `Insert`;
- the views as materialized views into an AggregatingMergeTree: each `Part`
  is stored as a `sumState`, `countState`, `minState` or `maxState`, and
  `Table.Read` of a view merges it (`sumMerge`, …);
- a `Dialect`: `toStartOfInterval` or an `intDiv` of the millis for the time
  bucket, `CAST`, `has`, `arrayJoin` and `ARRAY JOIN`, and its placeholders;
- the type of each `dbx.ColumnType` (`TEXT[]` is an `Array(String)`);
- a case in `eventstore/engines.Open`.

The percentiles of the charts need nothing more: their buckets are sums.

Repositories ([apps/collector/v1/repos](../staging/src/github.com/sentinez/controlplane/apps/collector/v1/repos/)) embed `*eventreader.Reader[T]` ([eventreader](../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/eventreader/)):

- `Create(ctx, events...)` inserts the events, which must have ids, in one
  statement; `Get`, `Delete`, `Select()`.
- `Histogram(ctx, *histogram.Filter, *eventfilter.Filter)`: the counts per
  time bucket, see [Histograms](#histograms); the second filter only
  narrows them to some requests and fields, and may be nil.
- `List(ctx, *eventfilter.Filter)`: filters on `ResourceIds`, `RequestIds`,
  and on `matched_time` (`From` inclusive, `To` exclusive; `timestamp` for
  the ingress events), pages with `Page`, and orders by `matched_time DESC`.
- `TopValues(ctx, *eventfilter.Filter, names, limit)`: counts the top
  values of fields over the filtered events.
- `eventfilter` holds the filters, without SQL; `eventsql` makes the SQL of
  them: it compares fields in their native column types (`INTEGER`,
  `INTEGER[]`, `BOOLEAN`, `TEXT`; `eventsql.TypedColumn(name, type)`,
  an array type matching any element, `Field.IsArray()`) rather than string
  equality, and
  `eventsql.Cond` compiles conditions into an `sq.Sqlizer`. `eventfilter.Selection`
  is an interface satisfied by flat request fields and `EventSelection`.
- A filter is `field:value` (equal), or `field|op:value` with an operator
  (`eventfilter.Op`): `ne`; `contains` and `prefix`, on a text, whatever the
  case; `gte` and `lte`, on a number; `cidr`, on an IP (a CIDR or one IP,
  `Dialect.InNetwork`). An operator that does not apply to the type of its
  field is an `InvalidArgument`.
- The egress repository also provides `LatencyReader` (see
  [LatencyReader](#analytic-event-reads)).
- Their columns and row scans are the generated `<Event>Columns()`,
  `<Event>Values` (for `Create`, through `Source.Insert`) and
  `ScanOne<Event>`/`Scan<Event>`.

#### Histograms

[eventhist](../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/eventhist/)
reads, for each event table, the views of the `Source` (on TimescaleDB, the
continuous aggregates of
[dbx/platform/timescale/histogram](../staging/src/github.com/sentinez/common/szstorage/dbx/platform/timescale/histogram/)),
one per
`HistogramInterval` (the buckets of a range, and the points that fill them,
are [dbx/histogram](../staging/src/github.com/sentinez/common/szstorage/dbx/histogram/), which
reaches no database), counting its rows per bucket, resource and key; each
`HistogramResolution` (the range a chart covers) reads the view of its
interval, the resolutions of one interval sharing it:

| Resolution | Interval (view suffix) | Buckets |
|---|---|---|
| 5 minutes | 10 seconds (`_10s`) | 30 |
| 15 minutes | 30 seconds (`_30s`) | 30 |
| 30 minutes | 1 minute (`_1m`) | 30 |
| 1 hour | 1 minute (`_1m`) | 60 |
| 3 hours | 5 minutes (`_5m`) | 36 |
| 6 hours | 10 minutes (`_10m`) | 36 |
| 12 hours | 15 minutes (`_15m`) | 48 |
| 24 hours | 30 minutes (`_30m`) | 48 |
| 2 days | 1 hour (`_1h`) | 48 |
| 7 days | 3 hours (`_3h`) | 56 |
| 30 days | 12 hours (`_12h`) | 60 |

For example `dev_sentinez_analytic_httpingress_events_1m`. A view is
refreshed as often as its buckets fill (10 seconds to 30 minutes), up to a
minute ago (or one bucket, when shorter), over the last 2 hours
(`_lateEvents`; 3 days from `_5m` on): the events the collector
inserts late, below the watermark (e.g. a Kafka backlog after a restart),
are counted within that window. It is not longer because TimescaleDB
invalidates the whole time range of a transaction: a batch holding one old
event would make every refresh recompute all of it.

The views wider than `_5m` (`_baseBucket`) are made of it
(`ViewSchema.Parent`), not of the events: their current bucket, up to 12
hours of events, aggregates the rows of `_5m` instead. They wait 15 minutes
(`_baseLag`) for it. `NewViews` creates the views of a `ViewDef`, those of
the histograms and of the [rollups of the charts](#analytic-charts-and-dashboards)
alike; `Views.Best` is the one of the widest buckets a window is made of. The views of seconds
keep 7 days (`_secondRetention`), the others `retention.Events`. The
views are real time, so the latest buckets include the rows not refreshed
yet. Their columns are `bucket` (unix milliseconds), `resource_id`,
`tenant_id`, the key and `total`.

The key splits the counts further: the http `status` for the ingress and
egress events, `behavior` for the ruleset events, `action` for the secrule
and rate limit events.

`Histogram.Points(ctx, *Filter{Resolution, ResourceIds, TenantId, From, To})`
sums the totals over the tenants and returns `[]*Point{Time, ResourceId,
Key, Total}`, oldest first: the buckets of the resolution ending with the
current one, or with the one of `To` (exclusive). `Resolution` is the
proto `typepb.HistogramResolution`; when it is unspecified the range picks
it: the shortest one whose span holds `From`..`To` (`To` defaulting to
now) but one bucket, skipping the views of seconds once `From` is older
than 7 days, else 30 days; 1 hour without `From`. `Filter.Resolve(now)`
honours `From` when set (aligning both ends to bucket boundaries) and caps
the window at `MaxBuckets = 1000`, moving `From` later and setting `Truncated = true`
if exceeded; it returns `Window{Interval, From, To, Truncated}`, which the
analytic histogram and visitor RPCs mirror in their `interval`, `from`, `to`,
and `truncated` response fields. They refuse a `from` or `to`
older than `retention.Events` (`INVALID_ARGUMENT`).

The views cannot be narrowed to a request or a field, so
`Histogram.PointsWhere(ctx, *Filter, sq.Sqlizer)` counts the rows of the source
table instead (`SELECT time_bucket(<interval>, <time>), resource_id, key,
count(*) ... GROUP BY`), the `sq.Sqlizer` adding the conditions. The window,
the resolution and the empty buckets are those of `Points`.
`eventreader.Reader[T].Histogram` picks between the two: the views when
`events` filter is nil or has no conditions, else `PointsWhere` with
`eventsql.Cond(events, spec.Columns)`.

### Analytic: event reads

The analytic reads the collector tables through
[apps/analytic/v1/repos/events](../staging/src/github.com/sentinez/controlplane/apps/analytic/v1/repos/events/):
`analyticrepos.Events` holds one read-only `Reader[T]` (`List`, `Histogram`,
`TopValues`) per table, built from the collector repos, plus `IngressReader`
(adding `VisitorReader`) and `EgressReader` (adding `LatencyReader`).
Building it syncs the tables and views, as the collector does.

| RPC | REST | Reads |
|---|---|---|
| `ListHttpIngressEvents` | `GET /analytic/events/http-ingress` | `analytic.httpingress.events` |
| `ListHttpEgressEvents` | `GET /analytic/events/http-egress` | `analytic.httpegress.events` |
| `ListSecRuleEvents` | `GET /analytic/events/secrule` | `analytic.secrules.events` |
| `ListSecRateLimitEvents` | `GET /analytic/events/secratelimit` | `analytic.secratelimits.events` |
| `ListSecRulesetEvents` | `GET /analytic/events/secruleset` | `analytic.secrulesets.events` |
| `ListTrafficRuleEvents` | `GET /analytic/events/trafficrule` | `analytic.trafficrules.events` |
| `ListCDNRuleEvents` | `GET /analytic/events/cdnrule` | `analytic.cdnrules.events` |
| `ListWaitingRoomEvents` | `GET /analytic/events/waitingroom` | `analytic.waitingrooms.events` |
| `GetEventHistogram` | `GET /analytic/events/histogram` | the views or table of `kind` |
| `GetEventTopValues` | `GET /analytic/events/top-values` | the table of `kind` |
| `GetEgressLatency` | `GET /analytic/events/http-egress/latency` | `analytic.httpegress.events` |

- A list request has `page`, `resource_ids`, `request_ids`, `filters`, `from` and `to`;
  the latest events come first. A page holds 50 events when unset, at most 500.
- `GetEventHistogram` takes `kind` (`EventKind`), `resolution`
  (`HistogramResolution`), `resource_ids`, `request_ids`, `filters`, `from` and `to`,
  and returns `HistogramPoint{time, resource_id, key, total}`, oldest first,
  plus `from`, `to`, `interval`, and `truncated`.
- `GetEventTopValues` counts field occurrences over `from`..`to`, filtered by
  `resource_ids`, `request_ids`, and `filters`. It scans the events, not the
  rollups: a query lasts at most 10 seconds (`DeadlineExceeded` after), and
  at most 4 run at once per process, those of `GetAuditLogTopValues`
  included.
- `ListVisitors` lists the points of the `limit` client IPs of the most
  requests (10 by default, at most 100); `total` is the number of distinct
  client IPs of the range.
- `GetEgressLatency` takes `EventSelection` (defaulting to the last 24h),
  groups by `upstream`, and returns `total`, `avg_micros` and
  `max_micros`.
- `GetEventHistogram` and `GetEgressLatency` last at most 10 seconds
  (`DeadlineExceeded` after), and at most 4 of them run at once per process.
- `EventSelection` is the canonical message representing resource, request,
  filter and time range criteria, shared across analytic RPCs.
- Every RPC requires a token. The reads are limited to the resources of the
  tenants the caller is a member of: without `resource_ids` they return
  those only, and a caller with no resource gets an empty answer. A member of
  `tnt_sentinez` reads all.

#### Analytic: charts and dashboards

The users draw their own charts of the event tables, in dashboards of a
resource.

| RPC | REST | Access |
|---|---|---|
| `ListChartSources` | `GET /analytic/chart/sources` | any token |
| `QueryChart` | `POST /analytic/chart/query` | the resources of the caller; `resource_ids` is required, for the members of `tnt_sentinez` too |
| `GetDashboard`, `ListDashboards` | `GET /analytic/dashboard/{id}`, `GET /analytic/dashboards` | member |
| `CreateDashboard`, `UpdateDashboard`, `DeleteDashboard` | `POST /analytic/dashboard`, `PUT`, `DELETE /analytic/dashboard/{id}` | leader; audited |

- A `ChartQuery` names a `kind`, a `metric`, a `field`, a `group_by` and
  `filters`.
  [chart](../staging/src/github.com/sentinez/controlplane/pkg/chart/)
  checks it against the `Catalog` of the table and makes the series of its
  rows, without SQL;
  [chartquery](../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery/)
  computes the rows. It resolves the names in the `Columns.Fields` (the
  dimensions) and `Measures` of the `eventreader.Spec` of the table: no text of a request is written in
  the SQL. To chart another number, add it to the `Measures` of its repo.
  `chartquery` imports no engine: it names the columns of the views (`Part`,
  `ViewDef`) and reads them through the `eventstore` port (see
  [Event store engines](#event-store-engines)).
- The metrics are `COUNT`, `COUNT_DISTINCT` (of a dimension), `SUM`, `AVG`,
  `MIN` and `MAX` (of a measure), and `P50`, `P90`, `P95`, `P99` of a measure
  with `Buckets` (`ChartField.percentiles`; for now the `duration_micros` of
  the ingress events and the `latency_micros` of the egress ones, 1ms to 10s). A percentile is not merged as such: the
  views keep the cumulative counts of the values under each bound
  (`<field>_le_<bound>`, sums that merge as the others), and the query
  interpolates the value of the rank in its bucket
  ([percentile.go](../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery/percentile.go)),
  from the min to the first bound and from the last bound to the max.
- The ingress events carry `request_bytes` (the Content-Length of the request),
  `response_bytes` (the body bytes sent to the client, `szhttp.Context.ResponseSize`)
  and `duration_micros` (from the arrival of the request until the chain
  returned), the measures of the console page `analytic/metrics/ingress`.
- The ingress events also carry `tls_group`, a dimension: the key exchange
  group of the TLS connection, by its IANA name (`X25519MLKEM768`, `x25519`),
  empty without TLS and NULL in the rows stored before the column. Every
  post-quantum group has `MLKEM` in its name, so the filter
  `tls_group|contains:MLKEM` keeps the requests it protects (see
  [03-edge.md](03-edge.md#32-fingerprints--connection-context)).
- The egress events carry `latency_micros` (the time the proxy took to relay
  the request and the answer of the origin) and `content_length` (the
  Content-Length the origin answered, a streamed body left out), the measures
  of the console page `analytic/metrics/egress`.
- With `group_by`, the `limit` greatest values are a series each and the
  rows left, the empty values included, the `other` one. A repeated field
  has no `other`: an event counts once in each of its elements.
- The charts read continuous aggregates
  ([rollup.go](../staging/src/github.com/sentinez/controlplane/apps/collector/v1/storage/chartquery/rollup.go)):
  the histogram views, then the `Rollups` of the `eventreader.Spec` of the
  table, the first one holding every field the query names (group, distinct
  field, filters), and its view of the widest buckets.

| Table | Rollups (fields) | Key |
|---|---|---|
| ingress | `traffic` (method, country, protocol), `host`, `path`, `agent` (user agent), `tls` (TLS group, protocol) | `status` |
| egress | `traffic` (upstream, method, protocol), `type` (content type), `path` | `status` |
| secrule, rate limit | `domain`, `rules`, `ip`, `path` | `action` |
| ruleset | `score`, `domain`, `severity`, `rules`, `ip`, `path` | `behavior` |

- A rollup keeps the number of events, and the sum, count, min and max of
  each measure, per bucket, resource, tenant, value of its fields and of the
  key of the histogram, added to each rollup. It has three views,
  `<table>_by_<name>_1m` (kept 7 days), `_5m` and `_1h` (`retention.Events`);
  `_1h` is made of `_5m`. An array is kept whole, its elements are split on
  query.
- The fields of a rollup are columns of the table; a new field must be in one
  (`TestRollupsHoldEveryField`), but for the client ip, JA4 fingerprint and
  response content type of the ingress events: a view of them has nearly a
  row per event. The charts of the last two scan the events; those counting
  the requests by client IP read the views of the visitors (`Spec.Counted`),
  `<table>_client_ip_<bucket>`, unless they need the status, a measure or
  another field. The definition of a view never changes:
  another list of fields needs another name, and a new measure the views
  dropped.
- The events are scanned only when no view holds the chart: a field in no
  rollup, fields of several rollups together, or buckets of seconds (and
  minutes older than 7 days) but for the counts of the histogram views.
- A chart is of whole buckets, over time or not: the range is rounded out to
  those of its resolution. `QueryChartRequest.interval` splits them into
  narrower ones (`histogram.Window.Refined`: the width of the resolution must
  be a multiple of it, at most 1000 buckets), e.g. the metrics page charts
  24 hours in buckets of 5 minutes so a short peak stands out.
- A query lasts at most 10 seconds (`DeadlineExceeded` after; a chart over
  time with `group_by` makes two, its series then their rows), at most 4 run
  at once per process, those of `GetUniqueVisitorHistogram` and `ListVisitors`
  included.
- Turn off the parallel workers of PostgreSQL for the API server: a heavy query
  takes up to 3 cores with them, so the charts of a dashboard compete and time
  out. Add `max_parallel_workers_per_gather=0` to its `SZ_POSTGRES_URI`; pgx
  sets it on every connection, no code nor server change:

  ```sh
  SZ_POSTGRES_URI="postgres://user:password@host:5432/db?sslmode=verify-full&max_parallel_workers_per_gather=0"
  ```

  Set it on the apiserver alone (its `.env`, or its own key in Consul), not in
  the shared env. It takes a restart, and applies to all its queries. Measured
  on 4 cores, 2M events over 7 days, 8 charts asked together:

  | Charts | 2 workers (default) | No worker |
  |---|---|---|
  | 8 by client IP | 7.2 s | 3.0 s |
  | 8 scanning the events | 3 of 8 time out | 5.8 s, none |
  | One alone, by client IP / scanning | 0.6 / 1.5 s | 1.2 / 2.1 s |

  Keep the workers when the database has many idle cores and few users.
- `analytic.dashboards` keeps the panels as JSONB (`layout`), at most 24;
  each is checked as a query of it would be when saved. A query is scoped
  when it runs, never by what is stored.
- The `Injection` middleware scans these requests as any other: a filter on
  an attack payload is refused with a 403.

#### Analytic: cache of the reads

The apiserver keeps in memory what it reads of the events
([partcache](../staging/src/github.com/sentinez/controlplane/pkg/partcache/),
used by
[service/cache.go](../staging/src/github.com/sentinez/controlplane/apps/analytic/v1/service/cache.go)):
`SZ_ANALYTIC_CACHE_SIZE` MiB, 128 when unset, none with `0`; the least recently
used results are dropped past it.

| Read | Kept |
|---|---|
| `GetEventHistogram`, `GetUniqueVisitorHistogram`, `QueryChart` over time | By partition |
| The series of a `QueryChart` with `group_by`, over time | Whole; their rows by partition |
| `QueryChart` not over time, `ListVisitors`, `GetEventTopValues`, `GetEgressLatency` | Whole |
| The lists of events, the audit logs, the recaps | Not kept |

- A partition is 12 buckets, aligned whatever the range: 12 minutes of buckets
  of a minute, 36 hours of buckets of 3 hours. A range that moved on reads its
  latest partition again, not the others. Those missing are read by one query,
  from the first to the last; two when they hold more than 1000 buckets.
- What is distinct or ranked over a whole range (visitors, top values) cannot
  be made of partitions, hence the whole results. The series of a grouped
  chart are found over the range first (`chart.Reader.ChartKeys`), then named
  to each partition (`chart.Request.Keys`): found per partition, they would
  differ from one to the next.
- A result whose range is not over is kept a tenth of a bucket, from 5 seconds
  to a minute; without buckets, 1/360 of its range, within the same bounds.
  Once over, a tenth of its age, at most an hour: an event that comes late is
  seen by then. The refresh button of the console reads the cache too.
- Callers asking at once for the same result share one query, which goes on
  when one of them leaves. An error is not kept.
- The cache is read after the request is scoped: its keys hold the resources
  of the caller. It is read before the turns of the queries: a result in
  memory does not wait for them.
- Each apiserver has its own: two of them may differ for as long as a result
  is kept, and a restart empties it.

#### Analytic: recaps

Each tenant gets a recap of every calendar month (UTC): its traffic, its
security and its delivery. It is stored, so it outlives the events, and is
compared with the month before.

| RPC | REST | Access |
|---|---|---|
| `ListRecaps` | `GET /analytic/recaps` | member; filtered by `tenant_ids` and `year` |
| `GetRecap` | `GET /analytic/recap/{id}` | member; with the recap of the month before, `previous`, if any |
| `GetYearRecap` | `GET /analytic/recap/year/{year}` | member of `tenant_id`; not found until the year is over |
| `GenerateRecaps` | none, gRPC only | services only: the `recap` job ([Cron](#cron-periodic-jobs)) |

- `analytic.recaps` keeps the numbers as JSONB (`summary`). Its index on
  (`tenant_id`, `period_start`) is unique: of several `szapiserver` making
  the same recap, one stores it, and only that one notifies.
- `GenerateRecaps` makes the recaps of the month that just ended, from 02:00
  UTC on the 1st so that late events are in, for one page of tenants, and
  returns those it created. It skips the tenants that have theirs, have no
  resource or were created after the month. A tenant that fails is logged
  and made again by the next run.
- A month is read in one go, as distinct visitors cannot be added up day by
  day. Hence the 35 days of `retention.Events`: the longest month and about
  4 days to retry. A month whose start is older is skipped, never stored
  incomplete.
- The recap of a year is not stored: `GetYearRecap` adds up the stored
  months. Requests, errors, bytes, events and cache are exact, and the mean
  origin latency is weighted by the requests. The visitors are given as a
  monthly mean, the p95 latency is that of the slowest month, and the tops,
  merged from the 10 values each month keeps, are approximate. The months
  without a recap are listed in `missing_months`.

#### Event pools

The sinks decode into recycled messages
([controlplane/pkg/pools](../staging/src/github.com/sentinez/controlplane/pkg/pools/)):

| Package | Message | Sinks |
|---|---|---|
| `pools/secrule` | `secpb.SecRuleEvent` | secrule, ratelimit |
| `pools/secruleset` | `secpb.SecRulesetEvent` | rulesets |
| `pools/trafficrule` | `deliveryrulepb.TrafficRuleEvent` | traffic rules |
| `pools/cdnrule` | `deliveryrulepb.CDNRuleEvent` | CDN rules |
| `pools/waitingroom` | `deliveryrulepb.WaitingRoomEvent` | waiting rooms |
| `pools/httpingress` | `httppb.IngressEvent` | ingress |
| `pools/bandwidth` | `transportpb.BandwidthEvent` | bandwidth |
| `pools/httpegress` | `httppb.EgressEvent` | egress |

Each package exposes `Pool()`, `Acquire()`, `Release(obj)`, backed by the
pool vtproto generates for the message (`<Msg>FromVTPool`,
`ReturnToVTPool`, see [8.3](08-api-protobuf.md#83-code-generation)).
`ReturnToVTPool` calls `ResetVT`, which keeps the capacity of the repeated
fields for the next `UnmarshalVT`. A sink collects the events of a batch in
a `pools.Batch` and defers its `Close`, which releases them all.

Configuration: `SZ_KAFKA_URI`, `kafka://` or `kafkas://` with the client
certificate of `SZ_TLS_*` (unset: ingest disabled with a warning,
the gRPC server still runs) and the database of `SZ_POSTGRES_URI`. The
consumer limits that bound its memory are in
[09-core-shared.md](09-core-shared.md#kafka).

### Comms: notifications

[apps/comms/v1](../staging/src/github.com/sentinez/controlplane/apps/comms/v1/)
stores the notifications of the tenants and pushes them to the console.

| Part | Role |
|---|---|
| `repos/notifications` (`notificationrepo.INotification`) | Table `comms.notifications`: `commspb.Notification` (`Metadata` flattened, `id` prefix `ntf_`, `event` = `notify.v1.Notification` flattened to `event_title`, `event_noti_type`, `event_message`, `tenant_id`), index `(tenant_id, metadata_created_at)`. `List` always returns the newest first, paged or not. `Create` sets the id and both times, so the returned notification carries them |
| `handler.Hub` | In-memory fan-out: each subscriber has a tenant filter and a buffer of 16; a full subscriber loses notifications rather than block `Publish` |
| `Notify` (gRPC only, no REST route, services only) | `NotifyRequest{tenant_id, event}`, both required (`tenant_id` prefixed `tnt_`), checked by protovalidate, else `InvalidArgument`. Stores a `Notification{tenant_id, event}`, then publishes it to the hub and returns it; nothing is pushed when the store fails. A user token gets `PermissionDenied`, no token `Unauthenticated`. Called by the cron jobs of the apiserver process ([Cron](#cron-periodic-jobs)) |
| `ListNotifications` (`GET /comms/notifications`) | `authz.ScopedNamedTenants`: the tenants of the caller, `tenant_ids` among them when set; a caller of no tenant gets an empty list without a query, a member of `tnt_sentinez` must name them. `unread` counts those the caller has not read |
| `MarkNotificationsRead` (`POST /comms/notifications/read`) | Marks read, for the caller alone, the notifications stored so far of its tenants, of `tenant_ids` among them when set |
| `ServerStreamNotification` (gRPC server stream) | Subscribes to the hub with the tenants of the caller (`authz.TenantIds`, narrowed to `tenant_ids`), read again every minute (`_scopeInterval`), the stream ending when they cannot be; sends its headers once subscribed, then each matching notification. A caller of no tenant keeps an idle stream. The apiserver relays it as SSE ([6.1](06-gateway.md#notification-stream-sse)) |

The handler and its hub live in the apiserver process, built once by
`controlplane.NewHandlers` and shared by the REST routes, the SSE stream
(`useNotifications` of `initialize.go`) and the cron jobs.

**Several replicas.** The table `comms.notifications` notifies the postgres
channel `sentinez_notifications` of its new rows (`repos/postgres`, a trigger).
`Comms.Run`, which `szapiserver` serves through `Handlers.Run`, listens to it
in every process, reads the notifications of the others and publishes them to
its own hub; the hub remembers the last 1024 ids to publish each once. When
the subscription is lost, `Run` opens another one (after 1s, doubling up to
30s) and publishes those missed among the 50 latest. So a service that calls
`Notify` on any process reaches every stream.

**Read state.** `comms.notification_reads` holds one row per user and tenant,
its update time being that of the last `MarkNotificationsRead`: the
notifications created since are unread, all of them for a user without a row.

### Cron: periodic jobs

[pkg/apps/cron](../pkg/apps/cron/) runs the periodic jobs of the
platform, as a second app of `szapiserver` on the same
`controlplane.Handlers` as the apiserver.

| Part | Role |
|---|---|
| `Job{Name, Interval, Schedule, Location, Run}` | `Run(ctx, cp *controlplane.Clients) error`, every `Interval` or at the times of `Schedule` ([below](#cron-schedules)). `New` refuses a job without name, without `Run`, with both or neither of `Interval` and `Schedule`, with a negative interval or with a schedule that does not parse. A failed run is logged (`cron: <name>: <err>`), the next one still happens |
| `Jobs()` ([jobs.go](../pkg/apps/cron/jobs.go)) | The jobs `szapiserver` runs: add a job here. Today `recap` ([recap.go](../pkg/apps/cron/recap.go)): every hour, it calls `GenerateRecaps` page by page and notifies the tenants of their new [recap](#analytic-recaps), unless the month had no request |
| `New(h, jobs...)` | Opens `h.Local(interceptor.LocalOptions(h.Roles)...)`: the RPC clients of the six services over one in-process conn, with the recovery, validation and authorization interceptors of the network |
| `Server.Run(ctx)` | Sets the caller to the service `cron` (`headers.WithService`), runs the jobs, concurrently, until ctx is done: one on an interval at once, then every interval (`cron.Start`), one on a schedule at its times only (`cron.StartSchedule`); waits for the runs in flight, then closes the conn |

A job calls the control plane only through `cp`, as the service `cron`, so
only the methods whose `x_method` is marked `internal` (today `Comms.Notify` and
`Analytic.GenerateRecaps`); the others answer `PermissionDenied`. A method marked
`internal` is closed to the users. Example, a job that notifies a tenant every
hour:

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

#### Cron: schedules

```go
cron.Job{
    Name:     "daily-report",
    Schedule: "0 2 * * *", // minute hour day-of-month month day-of-week
    Location: time.UTC,    // optional, the default
    Run:      runReport,
}
```

- `Schedule` is a cron expression of 5 fields, or a descriptor (`@hourly`,
  `@daily`, `@weekly`, `@monthly`), parsed by `robfig/cron/v3`. `@every`, a
  `TZ=` prefix and a date that never comes (February 30) are refused.
- A scheduled job does not run at startup, and keeps its times across
  restarts. Those missed while the process was down are not caught up; those
  that come while a run is in flight are skipped.
- In a `Location` whose clocks change, a time they skip does not run that day
  and one they repeat runs twice.
- Every replica of `szapiserver` runs every job: `Run` must bear it.

The calls of the jobs do not go through the audit interceptor, which sits on
the REST registrars only.

## 7.7 Error codes

[common/szerror](../staging/src/github.com/sentinez/common/szerror/errors.go)
provides gRPC statuses formatted as `SZ-<code>: <ERRORS_...>` and
`StatusXxxF(format, ...)` helpers (`NotFound`, `Unauthorized`, `Forbidden`,
`InvalidData`/`InvalidArgument`, `AlreadyExists`, `Internal`,
`Unimplemented`). The sentinels `ErrNotFound`, `ErrInvalidData`,
`ErrUnimplemented` are mapped to HTTP by the gateway. `IsNotFound(err)`
detects `ErrNotFound`. `ErrAlreadyExists` is what a storage returns for a
write breaking a unique index (`IsAlreadyExists`), mapped by the gateway
too; `AlreadyExistsF(err, format, ...)` turns it into an `AlreadyExists`
status with a message of the caller, other errors kept.

## 7.8 Testing

- Repository mocks generated with mockery:
  `iam/v1/repos/{accounts,users}/mock`, `tenant/v1/repos/resources/mock`.
- `iam/v1/service/service_test.go`, `iam/v1/handler/iam_test.go`,
  `common/szsecurity/token/{token,service}_test.go`, `common/szsecurity/seal/seal_test.go` (module
  `common`).
