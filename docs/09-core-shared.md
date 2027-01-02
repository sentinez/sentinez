# 9. Framework & shared libraries

## 9.1 `core/szrunner`

[core/szrunner](../staging/src/github.com/sentinez/core/szrunner/) wraps
`uber/fx` to standardize service lifecycles and run several apps in one
binary.

| API | Description |
|---|---|
| `New(conf, scope)` | Creates the console logger for gRPC, sets the log level from `--log_level`, installs the OTLP exporter; returns a `*Runner` and an error |
| `Runner.Run(ctx, apps...)` | Starts the apps in order, serves until `ctx` is done, `SIGINT/SIGTERM`, or a `Serve` fails, then stops them in reverse order; returns the joined errors |
| `NewApp[T](setup...)` | Builds an `*App`; `T` is inferred from `setup func(*Context[T])` |
| `Context.Inject(fns...)` | `fx.Provide` |
| `Context.Invoke(fn)` | `fx.Invoke` |
| `Context.OnStart(func(ctx, *T) error)` | Start hook; runs synchronously in registration order and must not block |
| `Context.Serve(func(ctx, *T) error)` | Blocking main loop, started after every app has started; `http.ErrServerClosed` counts as a clean exit, any other error stops the whole runner |
| `Context.OnStop(func(ctx, *T) error)` | Stop hook; runs in reverse registration order |

Each app has its own fx container, so apps in the same process can provide
the same types (for example `config.Config`). The stop hooks of
all apps share 15 s: each app gets an equal share of the time left, so one
that hangs leaves some to the next. `Run` then waits 5 s at most for the
`Serve` loops to return.
In any mode other than `dev`, fx logging is disabled (`fx.NopLogger`).

OTLP: system logs go to `SZ_OTLP_INTERNAL_URI` and are not exported
when it is unset; service name = `meta.service_key`. The exporter is shut
down after every app has stopped. The edge traffic logs (func chain `logging`
node) go straight to Kafka when `SZ_KAFKA_URI` is set (raw proto
events, one topic per log type, see `common/szmsg/platform/kafka`), otherwise through their
own OTLP provider on `SZ_OTLP_EXTERNAL_URI`; the exporter is owned by
the edge server and flushed in its `Shutdown`. With neither set they are not
exported. An OTLP URI is `http://host:port`, or `https://` for TLS
(`szlog.OTLPConfigOf`); any other value fails the start.

## 9.2 `core/szhttp` and `core/szhttp/chains`

- `szhttp.Server`: `ListenAndServe`, `Shutdown`, `Use(middleware)`,
  `Handle(RequestHandler)`, `AcceptReverse(target, tlsConf)` (`tlsConf` dials an https target, nil for the default). The Hertz server
  (`contrib/httphz`) wraps the handler with the `Use` middleware once, when
  it starts, so `Use` may come before or after `Handle`.
- `ServerOption`: `WithCertificate`, `WithTLSConfig`, `WithServerName`,
  `WithOnStdConnect`, `WithStdListener` (TCP), `WithOnQuicConnect`,
  `WithQuicListener` (`http3.QUICListener`).
- `DecoreServer(conf, s)`: a decorator that prints the ASCII banner
  (`brand.INFO`) before listening.
- Error helpers: `Forbidden`, `BadRequest`, `NotFound`, `TooManyRequests`,
  `InternalServerError` (rendered with templ).
- `chains.Plugin{ID, Handle(ctx, next)}`: a chain plugin (Caddy-style). It
  is a zero value that pulls its dependencies in `Provision`
  (`Provisioner[E]`, implemented only when needed) and receives `next` on
  every call; `Cleaner.Cleanup` releases resources.
  `chains.Build(env, wrap, plugins...)` provisions the plugins with `env`,
  links them in order (each wrapped by `wrap` when set) and returns a
  `*Chain` (`Handle`, `Close` cleaning up in reverse). The legacy
  `ChainNode`/`Node` API is unused.
- `core/szhttp/variable`: nginx-style variables for proxy headers.
- `core/szhttp/httpconst`, `core/szbytestr`: header/value constants (as
  `string` and `[]byte`).

## 9.3 `core/szgrpc`

- `szgrpc.New(opts...)`: `WithXMeta`, `WithDiscorvery(bool)`,
  `WithGRPCServerOption(...)`. `Serve(conf, opts...)` listens on TCP
  `SZ_ADDRESS` (`WithAddress(addr)` overrides it), prints the banner,
  optionally registers the listen address with Consul. `Shutdown`
  lets the calls in progress finish until its context ends, then cuts them
  and returns an error.
- `core/szgrpc/grpcgateway`: see [06-gateway.md](06-gateway.md).

## 9.4 Other `core` packages

The security engines and the helpers of the edge live in `defense`,
a module of their own (`github.com/sentinez/defense`) that requires
`core`; `core` itself, the framework, never imports them.

| Package | Contents |
|---|---|
| `core` | Constants `Name` (`sentinez/1.0`, used as the `Server` header), `Code` (`SZ`), `Version`, request ID prefix, `EnvPattern` |
| `core/szcontext` | `WithHello` / `GetHello` for the `Hello` (JA4, namespace) the TLS handshake keeps on its connection |
| `defense/szcrypto/certs` | `Parse` (first PEM certificate), `Pick(host, pairs, pool)` / `PickClient(pairs, pool)` (the key pair valid now that expires last, for host or as a client certificate, with the chain of its issuers; `ErrNoValidCertificate`), `ChainOf`, `IsSelfSigned` |
| `defense/szcrypto/pow` | Proof-of-work challenges |
| `core/szflag` | `Parse(meta, envFile, flags...)`: the common flags `--mode`, `--log_level`, `--env_file` and the `Flag`s a service adds (`ProxyConfig`, `TLS`, `Engine`), validated with protovalidate; usage prints the banner |
| `core/szmcp` | Model Context Protocol on `mark3labs/mcp-go`: a tool implements `Handler[In, Out]` (`Spec`: name, title, description, `Effect` hint; `Handle` on typed argument / result structs, whose `json` / `jsonschema` tags give the schemas), `NewTool` adapts it, `New(name, version, tools...)` serves the tools, `Server.Handler()` over streamable HTTP. The business logic never imports mcp-go; see [15-mcp.md](15-mcp.md) |
| `common/szdef/normalize` | `NormalizeEdgeSetting` (defaults of the edge setting), `EdgeSetting`/`EdgeResource`/`TenantResource` (tenant resource ↔ edge setting) |
| `core/internal/brand` | The logo of `_logo/sz.png` in block characters, the service, its key and the startup lines beside it |
| `core/internal/render` | `templ` templates for the 400/403/404/429/500 pages, the proof-of-work challenge and the waiting room (position, a gopher run mini-game, a script polling the page with `HEAD` and reading `X-Queue-Position`); compiled once with markers, `Append*` only fills their holes |
| `common/szstorage/dbx` | See [07-controlplane.md](07-controlplane.md#71-storage-layer-commonszstoragedbx) |
| `common/szstorage/dbx/platform/timescale` | Hypertables and continuous aggregates, see [07-controlplane.md](07-controlplane.md#timescaledb-hypertables-and-continuous-aggregates) |
| `common/szstorage/dbx/platform/clickhouse` | Empty package (planned) |
| `defense/szlimiter`, `defense/szrule`, `defense/szcrs`, `defense/szruleset`, `defense/szmodsec` | See [04-rule-engine.md](04-rule-engine.md) |
| `common/sztracer` | `StageError{Stage, Elapsed, Err}`, `Origin(err)` |
| `common/szruntime/queue` | `Queue`: the FIFO admission of one waiting room (`Limits{Max, Idle, Claim}`, `Enter` for a newcomer, `Visit` for a ticket, `SetLimits` on a reload); only the admitted sessions take memory, swept lazily on the request path |
| `common/szlog/sdklog` | `New(conf, opts...)`: `Exporter` of the edge traffic logs: Kafka on `SZ_KAFKA_URI`, else OTLP on `SZ_OTLP_EXTERNAL_URI`, nil when neither is set; `opts` (`kafka.ConfigOption`) configure the producer |
| `common/szmsg/platform/kafka` | Kafka producer of the edge events and batch consumer, see [`kafka`](#kafka) |

## 9.5 `common`

| Package | Contents |
|---|---|
| `szlog` | Logging (details below) |
| `szconfig` | `LoadEnv(file, keys...)` loads `.env` with godotenv and snapshots `SZ_*` values into a global map; `GetEnv`/`SetEnv` are mutex-protected |
| `szerror` | Standardized gRPC statuses — see [07-controlplane.md](07-controlplane.md#77-error-codes) |
| `szsecurity/perms` | `Allow(XMethod, internal)` |
| `szsync` | `Map[K,V]` (generic `sync.Map`), `Pool[T]` (`NewPool`, `NewPoolCtr`) |
| `szrand` | `RandomString` (crypto/rand), `NewUUID` (record keys, never zoned), `NewNanoId`, `NewULID` (request/event ids) — each takes a `prefix.Prefix` and joins it with `prefix.Separator` |
| `szcodec/json` | `Marshal`/`Unmarshal` via `bytedance/sonic` |
| `szcodec/protobuf` | Timestamp/Duration conversion, `Compare` for go-cmp, `Validate` |
| `szcodec/protobuf/protox` | Binary `Marshal`/`Unmarshal`, `Struct(any)` → `structpb.Struct` |
| `szruntime/cron` | `Start(ctx, interval, job)`: runs the job immediately, then on a ticker until ctx is cancelled. `StartSchedule(ctx, schedule, job)`: runs it at the times of a `Schedule` only, that of a cron expression from `Parse(spec, loc)`. The scheduler of `pkg/apps/cron` ([7.6](07-controlplane.md#cron-periodic-jobs)) |
| `szcolor` | ANSI colors for console logs |
| `szmsg/topic` | `Topic` type and the topic names of the edge traffic events (`EventHTTPIngress`, `EventHTTPEgress`, `EventHTTPSecRule`, ...) |
| `sznet/uri` | `Parse(s)` of the `SZ_*_URI` values, `scheme://[user[:password]@]host[:port][,host[:port]...][/path][?query]`: lowercased `Scheme`, `User`, `Hosts`, unescaped `Path`, `Query`. No scheme: `ErrNoScheme`. On a `URI`: `Want(schemes...)` (`*SchemeError` for any other scheme), `Secure(plain, secure)` tells TLS from the scheme, `Host()` the one host, `Require()` fails without a host (`ErrNoHost`). `ParsePort(s)` checks 1 to 65535. It exists because `net/url` takes one host only |
| `szsecurity/tls` | `Files{CAFile, CertFile, KeyFile}` of `SZ_TLS_*` (`FilesOf(conf)`): `Config()` the TLS 1.3 config of the internal mTLS (all three files required), `ClientConfig()` that config when any file is set, else TLS 1.2+ on the system roots. `ParseURI(uri, plain, secure, files)` the `Endpoint{Hosts, TLS}` of a URI whose scheme picks TLS (`kafka`/`kafkas`, `olric`/`olrics`). `core/szgrpc/client/connection` builds its gRPC credentials on it; `tlstest` issues the certificates of a test |
| `sznet/consul` | Consul client (KV, session lock, fenced writes, service registry); `New(uri)` takes `http(s)://host:port` or `unix:///path` (empty: `CONSUL_HTTP_ADDR`, else `127.0.0.1:8500`) and refuses a bare `host:port` |
| `szsecurity/token` | The bearer tokens of the control plane: the user JWTs (HS256, `SZ_SECRET_KEY`) and the service tokens of the edges (`SZ_SERVICE_KEY`, signed by `tools/cmd/szservicetoken`), see [07-controlplane.md](07-controlplane.md) |
| `szsecurity/seal` | AES-256-GCM sealer of the secrets stored in the database (`SZ_DATA_KEY`), e.g. the CA certificates and their keys |

### `szlog`

Two kinds of logger:

1. **Console (sugar)** — used through the global functions
   `szlog.Info/Debugf/Errorf/Fatal...`. Colored console encoder; the level is
   set by `SetScopeLogLevel`.
2. **Structured events** — `NewLog(name, kind, level)` /
   `NewLogCloser(...)` write JSON to stdout with a `kind` field (`LogType`)
   and an `event` field (the proto marshaled via `protoreflect`). `LogCloser`
   calls `Close()` on the object after logging (returning it to its pool).

Both are teed into the `otelzap` bridge, so once `SetupOTLP` has run, logs
are exported over OTLP/gRPC (`NewOTLPProvider` + batch processor). A single
logger can use its own provider via `WithOTLPProvider(p)`.

Log levels: `debug=0, info=1, warn=2, error=3, fatal=4`; a record is written
when `level >= verbosity`.

### `kafka`

[common/szmsg/platform/kafka](../staging/src/github.com/sentinez/common/szmsg/platform/kafka/) talks to Kafka with franz-go.

**Producer** (`NewProducer(Config)`):

- A `szlog.EventExporter` producing each event (vtproto bytes) to the
  topic of its `LogType` (`DefaultTopics()`), with the metadata in the
  `sz-kind`/`sz-level`/`sz-msg`/`sz-service` headers. It never blocks: at
  most 64 MiB of events (or 50,000) wait for Kafka, 2 minutes each, and what
  does not fit or is refused is dropped, counted (`Dropped`) and logged as a
  warning, at most once a minute and at `Shutdown`.
- On creation it creates the missing topics it produces to (kadm, 10 s
  timeout), with `Partitions` partitions (zero takes
  `DefaultTopicPartitions` = 6, also the most collector replicas sharing a
  topic) and `ReplicationFactor` replicas (zero takes the broker default).
  An existing topic is left as is. A failed creation is only logged: the
  producer still starts and drops its events until the topics exist.
- `NewProducer` therefore reaches the brokers at once: with Kafka
  unreachable, the edge start waits up to 10 s.
- `ParseURI(uri, files)` returns the `Endpoint{Brokers, TLS}` of
  `SZ_KAFKA_URI`: `kafka://host:port[,host:port...]` is plaintext,
  `kafkas://` dials with TLS (`kgo.DialTLSConfig`), the mTLS of
  `tls.Files` when they are set, else the system roots.
  `ConfigOf(endpoint, service, opts...)` builds the `Config`, with
  `WithTopics(map)` (copied), `WithTopicPartitions(n)`,
  `WithReplicationFactor(n)`. The consumer takes the same `Brokers` and
  `TLS` in its `ConsumerConfig`.

**Consumer** (`NewConsumer(ConsumerConfig)`, `Run(ctx, BatchHandler)`,
`Close()`):

- Consumes the `Topics` in the consumer group `Group`, from the earliest
  offset when the group has no commit yet.
- At least once: a batch is committed only after its handler returns nil
  (`AutoCommitMarks` + `MarkCommitRecords`; the marks are committed
  periodically, on partition revoke and on `Close`). A handler error
  retries the same batch, with a backoff from 0.5 s to 30 s, until `ctx`
  is done; no other batch is polled meanwhile.
- `Close` commits the marks, leaves the group and closes the client; it can
  be called more than once.

The limits bound the memory of the fetched records not handled yet,
however many records wait on the topics; a zero field takes its default:

| `ConsumerConfig` field | Default | franz-go default |
|---|---|---|
| `MaxPollRecords` | 1000 | unbounded |
| `FetchMaxBytes` | 16 MiB | 50 MiB |
| `FetchMaxPartitionBytes` | 1 MiB | 1 MiB |
| `MaxConcurrentFetches` | 3 | unbounded (one per broker) |
| `FetchMaxWait` | 500 ms | 5 s |
| (broker read limit) | 2 × `FetchMaxBytes` | 100 MiB |

The bound is about `MaxConcurrentFetches × FetchMaxBytes` = 48 MiB of
compressed data; decompressed (the producer uses zstd) it is larger.

## 9.6 `pkg/` (root module)

| Package | Contents |
|---|---|
| `pkg/apps/**/config` | Singleton `Config()`: parses flags + loads env + attaches `XMeta`; its `appconfig.Spec` declares the flags of the service and the default of `--env_file` |
| `pkg/apps/mcp` | `Server` of `szmcp`: the MCP handler of `integration/mcp` at `Path` (`/mcp`) on `pkg/network/httpx/std`, see [15-mcp.md](15-mcp.md) |
| `pkg/mmdb` | `New(fsys)`: the client location (country, city, ASN) of the logs that ask for it, from the MaxMind GeoLite2 `.mmdb` files of `fsys` (those the enterprise build compiles in, `scale.GeoIP`); without them the lookups are no-ops |
| `pkg/network` | `StdListen` (TCP, `StdConn`s with IDs; `WithPassthrough` routes TLS by SNI, see [03-edge.md](03-edge.md#tls-modes)), `QuicListen` (UDP, needs `WithTLSConfig`, adds the `h3` ALPN, own `quic.Transport` that puts the `szcontext.Hello` of each connection on its context; `ConnHello(chi)` finds the one of a handshake), `StandardTransporter(opts)` (30s dial timeout, `opts.TLS` for https, `opts.MaxConns` connections at most, as many kept idle), `NewAltSvcTransport(opts)` (TCP, then HTTP/3 once the upstream advertises it), `GetInterface` |
| `pkg/network/httpx` | `szhttp.Context` and `ReverseProxy` implemented with `net/http`, shared by both servers below |
| `pkg/network/httpx/std` | `szhttp.Server` on `net/http` (TCP) |
| `pkg/network/httpx/quic` | `szhttp.Server` serving HTTP/3 (UDP) and HTTP/1.1/2 (TCP) on one address, with `Alt-Svc` |
| `pkg/network/wsz` | WebSocket server + client manager |
| `pkg/pools/{ingress,egress,secrule,secruleset,trafficrule,matchedrule}` | Pools of the edge events (`httppb.IngressEvent`, `httppb.EgressEvent`, `secpb.SecRuleEvent`, `secpb.SecRulesetEvent`, `deliveryrulepb.TrafficRuleEvent`, `secpb.MatchedRules`), reset with `ResetVT` |
| `pkg/cluster` | Embedded Olric; `SyncMap[T]` syncs a local map between edges; the Olric and memberlist binds (`SZ_OLRIC_ADDRESS`, `SZ_DISCOVERY_ADDRESS`: loopback alone, a private IP in a cluster, never a public one picked by Olric), the Olric password and gossip key (`SZ_OLRIC_PASSWORD`, `SZ_GOSSIP_KEY`), and the `Publisher` of centraldata (seeds, failover to the next seed); see [03-edge.md](03-edge.md#38-cluster-olric) |
| `pkg/cluster/leader` | Zone leader election through a Consul session lock; the leader keeps the zone status in Consul KV with fenced writes (`common/sznet/consul` `PutFenced`), see [03-edge.md](03-edge.md#zone-leader-election) |

## 9.7 `contrib/httphz`

Hertz adapter for `szhttp`:

- `NewServer(conf)`: `XServer` implements `szhttp.Server` with Hertz (TLS,
  ALPN, H2C, HTTP/2, body streaming, custom transport).
- `Context`: implements `szhttp.Context` on top of `*app.RequestContext`.
- `proxy`: HTTP(S) and WebSocket reverse proxies built on
  `hertz-contrib/reverseproxy`, with functional options (`WithTLS`,
  `WithTimeout`, `WithStreamResponseBody`, ...).
- `net/std`: transport/connection forked from Hertz (CloudWeGo license) to
  expose `TLSConn` so the original `network.StdConn` can be recovered.

## 9.8 `tools`

| Tool | Description |
|---|---|
| `protoc-gen-go-sz` | protoc plugin handling `x_meta`, `x_message`, `x_field`, `x_method` (column constants, row scanners, method getters) |
| `szruleparser` | `-file <crs.conf> -out <dir>` → Go file containing base64-encoded CRS rules |
| [tools.go](../staging/src/github.com/sentinez/tools/tools.go) | Pins tool versions: templ, buf, bpf2go, bombardier, protoc-go-inject-tag, grpc-gateway, openapiv2, vtproto, sqlc, mockery, protoc-gen-go(-grpc) |
