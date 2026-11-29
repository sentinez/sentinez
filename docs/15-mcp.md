# 15. MCP server (`szmcp`)

`szmcp` serves the tools of Sentinez to MCP clients (Claude Code, VS Code,
the MCP Inspector...) over the
[streamable HTTP transport](https://modelcontextprotocol.io/specification/2025-06-18/basic/transports#streamable-http)
of the Model Context Protocol. Today it serves one tool, `hello`, the hello
world that the next tools copy.

## 15.1 Layout

| Path | Role |
|---|---|
| [core/szmcp](../staging/src/github.com/sentinez/core/szmcp/) | The bridge between the business logic and `mark3labs/mcp-go`: `Handler[In, Out]`, `Spec`, `Effect`, `NewTool`, `New(name, version, tools...)`, `Server.Handler()` (streamable HTTP). No other package imports mcp-go |
| [integration/mcp](../staging/src/github.com/sentinez/integration/mcp/mcp.go) | `New(version)`: the MCP server `sentinez` and the list of its tools |
| [integration/mcp/tools](../staging/src/github.com/sentinez/integration/mcp/tools/) | One file per tool, each a `szmcp.Handler` (`hello.go`) |
| [pkg/apps/integration/mcp](../pkg/apps/integration/mcp/mcp.go) | `Server`: `NewServer(conf)` serves the handler at `mcp.Path` (`/mcp`) on the net/http server of `pkg/network/httpx/std`; any other path answers 404. `config/` and `flags/` as for the other services |
| [cmd/szmcp](../cmd/szmcp/main.go) | The binary, on `szrunner` like the other services: `Serve` starts the server, `OnStop` shuts it down |
| [api/proto/sentinez/integration/mcp/v1](../api/proto/sentinez/integration/mcp/v1/mcp.proto) | `x_meta` of the service (`SENTINEZ // MCP`, key `sentinez.integration.mcp.v1`, `ZONE_PRIVATE_API`) |

The `integration` module is imported by no other module, only by the root
`cmd/szmcp`.

## 15.2 Running

```sh
cp cmd/szmcp/.env.example cmd/szmcp/.env
make sz.mcp.run
# MCP endpoint: http://127.0.0.1:9004/mcp
```

- **Address:** `SZ_ADDRESS`, default `defaults.MCPAddress`
  (`127.0.0.1:9004`). The server has **no authentication** yet: keep it on
  loopback.
- **Config:** the service reads only `SZ_ADDRESS` (and `SZ_CONSUL_URI`, like
  every service, see [2.3](02-getting-started.md#23-environment-variables)).
  Its only flag is `--env_file` (default `./cmd/szmcp/.env`).
- **HTTP only:** it has no `--cert_file`/`--cert_key_file` flags, so it
  serves plain HTTP.
- The server name sent to the clients is `sentinez`, its version
  `core.Version` (the commit, set at link time).

## 15.3 Connecting a client

Every client below speaks streamable HTTP to `http://127.0.0.1:9004/mcp`.
Start `make sz.mcp.run` first.

### Claude Code

```sh
claude mcp add --transport http sentinez http://127.0.0.1:9004/mcp
```

Then `/mcp` inside Claude Code lists `sentinez` and its tools; ask for
example "say hello to Sentinez with the sentinez tool". `--scope project`
writes the server to the `.mcp.json` of the repo instead of your user
config:

```json
{
  "mcpServers": {
    "sentinez": { "type": "http", "url": "http://127.0.0.1:9004/mcp" }
  }
}
```

`claude mcp remove sentinez` removes it.

### VS Code (Copilot agent mode)

`.vscode/mcp.json`:

```json
{
  "servers": {
    "sentinez": { "type": "http", "url": "http://127.0.0.1:9004/mcp" }
  }
}
```

### MCP Inspector

```sh
npx @modelcontextprotocol/inspector
```

In its page pick the transport **Streamable HTTP**, the URL
`http://127.0.0.1:9004/mcp`, then **Connect**: **Tools → List Tools** shows
`hello` with its input and output schemas, **Run Tool** calls it.

### By hand (curl)

A session starts with `initialize`; the server answers with an
`Mcp-Session-Id` header that every later request carries. The `Accept`
header must allow both JSON and SSE.

```sh
URL=http://127.0.0.1:9004/mcp
H=(-H 'Content-Type: application/json'
   -H 'Accept: application/json, text/event-stream')

SID=$(curl -s -D - -o /dev/null -X POST $URL "${H[@]}" -d '{
  "jsonrpc":"2.0","id":1,"method":"initialize",
  "params":{"protocolVersion":"2025-06-18","capabilities":{},
            "clientInfo":{"name":"curl","version":"0"}}}' |
  awk -F': ' 'tolower($1)=="mcp-session-id"{print $2}' | tr -d '\r')

curl -s -X POST $URL "${H[@]}" -H "Mcp-Session-Id: $SID" \
  -d '{"jsonrpc":"2.0","method":"notifications/initialized"}'

curl -s -X POST $URL "${H[@]}" -H "Mcp-Session-Id: $SID" \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'

curl -s -X POST $URL "${H[@]}" -H "Mcp-Session-Id: $SID" -d '{
  "jsonrpc":"2.0","id":3,"method":"tools/call",
  "params":{"name":"hello","arguments":{"name":"Sentinez"}}}'
# {"jsonrpc":"2.0","id":3,"result":{"content":[{"type":"text",
#   "text":"{\"message\":\"Hello, Sentinez!\"}"}],
#   "structuredContent":{"message":"Hello, Sentinez!"}}}
```

## 15.4 Adding a tool

1. In `integration/mcp/tools`, write the argument and result structs and a
   type implementing `szmcp.Handler[In, Out]`:

   ```go
   type HelloIn struct {
       Name string `json:"name" jsonschema:"name of the person to greet"`
   }

   type HelloOut struct {
       Message string `json:"message"`
   }

   type Hello struct{}

   func (Hello) Spec() szmcp.Spec {
       return szmcp.Spec{
           Name:        "hello",
           Title:       "Hello",
           Description: "Say hello to someone",
           Effect:      szmcp.EffectReadOnly,
       }
   }

   func (Hello) Handle(_ context.Context, in HelloIn) (HelloOut, error) {
       if in.Name == "" {
           return HelloOut{}, errNoName
       }
       return HelloOut{Message: "Hello, " + in.Name + "!"}, nil
   }
   ```

2. Add it to `integration/mcp.New`: `szmcp.NewTool(tools.Hello{})`.
3. Test `Handle` directly (`tools/hello_test.go`); `core/szmcp/tool_test.go`
   already covers the adaptation through an in-process client.

What the clients get:

- **Schemas:** the input schema comes from the `json` and `jsonschema` tags
  of `In`: a field without `omitempty` is required, `jsonschema:"..."` is
  its description. The output schema comes from `Out`, which is sent as
  structured content (and as its JSON text).
- **Errors:** an error of `Handle` is a failed call (`isError: true`) the
  model reads, not a protocol error.
- **Effect:** the hint clients use to ask the user before a call:

  | `Effect` | `readOnlyHint` | `destructiveHint` |
  |---|---|---|
  | `EffectDestructive` (zero value, as in MCP) | false | true |
  | `EffectAdditive` | false | false |
  | `EffectReadOnly` | true | false |

## 15.5 Limits

- No authentication or TLS: loopback only.
- The tools do not reach the control plane yet; `hello` is local.
- The sessions live in the memory of the process (mcp-go): several replicas
  would need sticky sessions.
