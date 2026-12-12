# github.com/sentinez/core

> ⚠️ **This is an automatically published [staged repository](https://github.com/sentinez/core) for Sentinez**.
> Contributions, including issues and pull requests, should be made to the main Sentinez repository: [https://github.com/sentinez/sentinez](https://github.com/sentinez/sentinez).
> This repository is read-only for importing, and not used for direct contributions.

=======================================================================

The runtime framework of the Sentinez services: the process runner, the
HTTP and gRPC servers, the shared flags and the MCP server. Every binary
of Sentinez starts on it.

The framework knows no edge nor domain proto. From
`github.com/sentinez/sentinez/api` it uses only the shared `types/*`: the
config (`types/setting/v1`) and the service meta (`types/v1`). The
security engines that run on it (WAF, CRS rulesets, rate limiter, Lua
runtime) live in the nested module
[`github.com/sentinez/core/modules`](modules/README.md), which requires
`core`; `core` never imports it.

```sh
go get github.com/sentinez/core
```

## Packages

| Package | Contents |
|---|---|
| `szrunner` | Runs one or more apps in one process, one fx container each: `New(conf, code)`, then `Run(ctx, NewApp(setup)...)`. The setup of an app `Inject`s its constructors and hooks `OnStart` (non-blocking setup), `Serve` (the blocking server loop) and `OnStop`; SIGINT/SIGTERM or a failing app stops them all. `New` also sets up the logs and their OTLP export |
| `szhttp` | The HTTP framework: `Context` (the `Request`, the `ResponseWriter`, and `X()`, an untyped slot for the data of the host), `Server` and its options (listeners, TLS, trusted proxies), `ReverseProxy`, and the answers (`String`, `JSON`, `HTML`, the error pages `BadRequest`, `Forbidden`, `NotFound`, `TooManyRequests`, …) |
| `szhttp/chains` | The handler chain: a `Plugin` per stage, `Build` links them, each provisioning itself from the env of the host (`Provisioner`), with a `WrapFunc` around each handler |
| `szhttp/variable` | The variables of the proxy values (`ParseProxyVal`), header key checks |
| `szhttp/httpconst` | The HTTP constants and the system paths |
| `szgrpc` | The gRPC server: `New`, `Serve(conf, opts...)` on `SZ_ADDRESS` (`WithAddress`), Consul registration when built `WithDiscorvery(true)`, `Shutdown` |
| `szgrpc/grpcgateway` | The REST gateway (grpc-gateway) of the gRPC services, and `LocalConn`: an in-process conn, unary and streams, that runs the server interceptors |
| `szgrpc/client/connection` | Dials a service: `Conn`, `ConnWith`, the internal mTLS of `SZ_TLS_*` (`TLS`), `WithBearer` for the service token |
| `szgrpc/client/discovery` | Consul discovery: `Register`, `Heartbeat`, `Discover`, `Instances`, and `Builder`, the gRPC resolver of `consul:///<service key>` (`Target`) |
| `szgrpc/client/resolver` | Caches the instances of a service and picks one round robin, with a circuit breaker per key |
| `szgrpc/recovery`, `szgrpc/validate` | Interceptors: a handler panic becomes an error; every message is checked against its protovalidate rules |
| `szflag` | The command line flags: `--mode`, `--log_level`, `--env_file` for every service, and the ones a service adds (`ProxyConfig`, `TLS`, `Engine`) |
| `szmcp` | Model Context Protocol on mark3labs/mcp-go: a tool implements `Handler[In, Out]` (`Spec`: name, description, `Effect`; `Handle` on typed arguments and result, whose json / jsonschema tags give the schema), `NewTool` adapts it, `New` serves the tools over streamable HTTP. The business logic never imports mcp-go |
| `szcontext` | `WithHello` / `GetHello`: the `Hello` (JA4, namespace) the TLS handshake keeps on its connection |
| `szbytestr` | Header names and values as byte constants |
| `internal/brand` | The startup banner: the logo of `_logo/sz.png`, the service, its key |
| `internal/render` | The templ templates of the error pages |

The root package holds `Version`, shown in the banner and set at link
time with `-ldflags "-X github.com/sentinez/core.Version=$(SZ_VERSION)"`.

## Usage

A service is a `run() error` called by `main`, which alone exits:

```go
func main() {
	if err := run(); err != nil {
		szlog.Fatal(err)
	}
}

func run() error {
	r, err := szrunner.New(config.Config, szcode.Code)
	if err != nil {
		return err
	}

	return r.Run(context.Background(), szrunner.NewApp(app))
}

func app(c *szrunner.Context[service.Server]) {
	c.Inject(service.New)

	c.Serve(func(_ context.Context, s *service.Server) error {
		return s.Start(szgrpc.WithAddress(":9000"))
	})

	c.OnStop(func(ctx context.Context, s *service.Server) error {
		return s.Shutdown(ctx)
	})
}
```

## Development

Inside the Sentinez repository the module reaches `pkg`, `contrib/pkg`
and `api` through `replace` directives with relative paths.

```sh
cd staging/src/github.com/sentinez/core
go test ./...            # core only: core/modules is a module of its own
golangci-lint run        # or `make lint.core` from the root, both modules
```

## Releases

Tagged `vX.Y.Z` in `github.com/sentinez/core`, after `pkg`; the nested
`core/modules` follows under `modules/vX.Y.Z`.
