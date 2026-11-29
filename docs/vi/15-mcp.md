# 15. MCP server (`szmcp`)

`szmcp` phục vụ các tool của Sentinez cho các MCP client (Claude Code, VS
Code, MCP Inspector...) qua
[transport streamable HTTP](https://modelcontextprotocol.io/specification/2025-06-18/basic/transports#streamable-http)
của Model Context Protocol. Hiện có một tool, `hello`: bản hello world để
các tool sau làm theo.

## 15.1 Cấu trúc

| Đường dẫn | Vai trò |
|---|---|
| [core/szmcp](../../staging/src/github.com/sentinez/core/szmcp/) | Cầu nối giữa business logic và `mark3labs/mcp-go`: `Handler[In, Out]`, `Spec`, `Effect`, `NewTool`, `New(name, version, tools...)`, `Server.Handler()` (streamable HTTP). Không package nào khác import mcp-go |
| [integration/mcp](../../staging/src/github.com/sentinez/integration/mcp/mcp.go) | `New(version)`: MCP server `sentinez` và danh sách tool của nó |
| [integration/mcp/tools](../../staging/src/github.com/sentinez/integration/mcp/tools/) | Mỗi tool một file, mỗi tool là một `szmcp.Handler` (`hello.go`) |
| [pkg/apps/integration/mcp](../../pkg/apps/integration/mcp/mcp.go) | `Server`: `NewServer(conf)` phục vụ handler tại `mcp.Path` (`/mcp`) trên net/http server của `pkg/network/httpx/std`; path khác trả 404. `config/` và `flags/` như các service khác |
| [cmd/szmcp](../../cmd/szmcp/main.go) | Binary, chạy trên `szrunner` như các service khác: `Serve` khởi động server, `OnStop` tắt nó |
| [api/proto/sentinez/integration/mcp/v1](../../api/proto/sentinez/integration/mcp/v1/mcp.proto) | `x_meta` của service (`SENTINEZ // MCP`, key `sentinez.integration.mcp.v1`, `ZONE_PRIVATE_API`) |

Module `integration` không được module nào khác import, chỉ có
`cmd/szmcp` của root dùng.

## 15.2 Chạy

```sh
cp cmd/szmcp/.env.example cmd/szmcp/.env
make sz.mcp.run
# MCP endpoint: http://127.0.0.1:9004/mcp
```

- **Địa chỉ:** `SZ_ADDRESS`, mặc định `defaults.MCPAddress`
  (`127.0.0.1:9004`). Server **chưa có xác thực**: chỉ để trên loopback.
- **Cấu hình:** service chỉ đọc `SZ_ADDRESS` (và `SZ_CONSUL_URI`, như mọi
  service, xem [2.3](02-getting-started.md#23-biến-môi-trường)). Flag duy
  nhất là `--env_file` (mặc định `./cmd/szmcp/.env`).
- **Chỉ HTTP:** không có flag `--cert_file`/`--cert_key_file`, nên chỉ phục
  vụ HTTP thường.
- Tên server gửi cho client là `sentinez`, version là `core.Version` (commit,
  gắn lúc link).

## 15.3 Kết nối client

Mọi client dưới đây nói streamable HTTP tới `http://127.0.0.1:9004/mcp`.
Chạy `make sz.mcp.run` trước.

### Claude Code

```sh
claude mcp add --transport http sentinez http://127.0.0.1:9004/mcp
```

Sau đó gõ `/mcp` trong Claude Code sẽ thấy `sentinez` và các tool của nó;
thử hỏi "say hello to Sentinez with the sentinez tool". Thêm `--scope
project` để ghi server vào `.mcp.json` của repo thay vì config của user:

```json
{
  "mcpServers": {
    "sentinez": { "type": "http", "url": "http://127.0.0.1:9004/mcp" }
  }
}
```

Gỡ bằng `claude mcp remove sentinez`.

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

Trên trang của nó chọn transport **Streamable HTTP**, URL
`http://127.0.0.1:9004/mcp`, rồi **Connect**: **Tools → List Tools** hiện
`hello` cùng schema đầu vào và đầu ra, **Run Tool** gọi nó.

### Gọi tay (curl)

Một session bắt đầu bằng `initialize`; server trả header `Mcp-Session-Id`,
mọi request sau phải gửi kèm. Header `Accept` phải nhận cả JSON lẫn SSE.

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

## 15.4 Thêm một tool

1. Trong `integration/mcp/tools`, viết struct tham số, struct kết quả và
   một type implement `szmcp.Handler[In, Out]`:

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

2. Thêm nó vào `integration/mcp.New`: `szmcp.NewTool(tools.Hello{})`.
3. Test `Handle` trực tiếp (`tools/hello_test.go`); `core/szmcp/tool_test.go`
   đã kiểm phần chuyển đổi qua một client in-process.

Client nhận được:

- **Schema:** schema đầu vào lấy từ tag `json` và `jsonschema` của `In`:
  field không có `omitempty` là bắt buộc, `jsonschema:"..."` là mô tả của
  nó. Schema đầu ra lấy từ `Out`, được gửi dưới dạng structured content (và
  cả text JSON của nó).
- **Lỗi:** lỗi của `Handle` là một lần gọi thất bại (`isError: true`) mà
  model đọc được, không phải lỗi giao thức.
- **Effect:** gợi ý để client hỏi người dùng trước khi gọi:

  | `Effect` | `readOnlyHint` | `destructiveHint` |
  |---|---|---|
  | `EffectDestructive` (zero value, như MCP) | false | true |
  | `EffectAdditive` | false | false |
  | `EffectReadOnly` | true | false |

## 15.5 Giới hạn

- Chưa có xác thực hay TLS: chỉ dùng trên loopback.
- Các tool chưa gọi tới control plane; `hello` chạy cục bộ.
- Session nằm trong bộ nhớ của tiến trình (mcp-go): chạy nhiều replica thì
  cần sticky session.
