# 17. Shells on the edges

A super admin opens a terminal in the console (Operations > Shell) on one
running edge. It has bash, `szctl` set on that edge and `edge-curl`, in a
container made for it and removed after it. It reads the edge and changes
nothing on it; nothing runs on the host of the edge.

| Part | Role |
|---|---|
| [cmd/szshell/v1](../cmd/szshell/v1/main.go) | The binary |
| [pkg/apps/shell](../pkg/apps/shell/) | The service: the gRPC of the API server, the WebSocket of the browsers |
| ↳ `nodes` | The edges registered in Consul that answer |
| ↳ `session` | The tickets, the limits and the life of a shell |
| ↳ `sandbox` | The container of a shell, through the Docker API |
| ↳ `relay` | What a shell reaches: its edge, read-only |
| [deploy/shell](../deploy/shell/) | The image of the sandboxes |
| [deploy/docker/shell](../deploy/docker/shell/docker-compose.yaml) | szshell in a container |
| [shell.proto](../api/proto/sentinez/apps/shell/v1/shell.proto) | `ShellService`, called by the API server only |

## 17.1 Quick start

With [gVisor](https://gvisor.dev/docs/user_guide/install/) installed in
Docker as the runtime `runsc`, Docker 28 or later, and the three edges of
`deploy/docker/cluster`:

```sh
make sz.edge.cert sz.shell.cert sz.apiserver.cert   # deploy/certs/internal
make sz.shell.image.build               # sentinez/szshell, the service
make sz.shell.sandbox.image.build       # sentinez/shell, the sandboxes
make compose.edge.up
make compose.shell.up
```

Without gVisor, on a development machine only:
`make compose.shell.up SZ_SHELL_RUNTIME=runc`.

Then tell the API server where it is, in `cmd/szapiserver/.env`, and start
it again:

```sh
SZ_SHELL_URI=https://127.0.0.1:9006
SZ_TLS_CA=deploy/certs/internal/ca.pem
SZ_TLS_CERT=deploy/certs/internal/sentinez.apps.apiserver.pem
SZ_TLS_KEY=deploy/certs/internal/sentinez.apps.apiserver-key.pem
```

Log in to the console as a super admin and open Operations > Shell. An edge is
listed when it has `SZ_CONSUL_URI` and `SZ_EDGE_ADVERTISE_ADDRESS`, the
`host:port` of its gRPC service as szshell reaches it.

In the shell:

```sh
szctl status                            # the edge
szctl get settings                      # what it serves
szctl get setting <resource> -o yaml
szctl diff -f <file>                    # what a setting would change
edge-curl <domain> [/path] [curl options]   # a request to this edge
```

`edge-curl` sends the request to this edge whatever the DNS says. It checks
the certificate as curl does: `-k` for one of a private CA.

## 17.2 How a shell opens

```mermaid
sequenceDiagram
    participant B as Console
    participant A as szapiserver
    participant S as szshell
    participant D as Docker
    participant E as the edge
    B->>A: POST /platform/edge/shell {node}
    A->>A: super admin? audit log
    A->>S: OpenSession(node, user), mTLS
    S->>E: Status: does it answer?
    S-->>B: url and ticket, through szapiserver
    B->>S: WebSocket, the ticket in the first message
    S->>D: network and container of the shell
    S->>S: relay of the shell, to this edge only
    S-->>B: ready, then the terminal
    Note over B,D: the WebSocket closes: container and network are removed
```

The ticket works once, for 30 seconds. It is never in a URL, which an access
log would keep.

On the WebSocket (`/shell/ws`) the binary messages are the bytes of the
terminal; the text ones are JSON: `auth` and `resize` from the browser,
`ready` and `exit`, with its reason, from szshell.

## 17.3 Limits and guards

| Layer | Guard |
|---|---|
| Who | `ROLE_SUPER_ADMIN` or `SZ_ADMIN_USERNAME`, checked by the API server. szshell takes calls with the certificate `sentinez.apps.apiserver` only |
| Edge | The relay passes on `Status`, `ListSettings`, `GetSetting` and the dry runs of `PutSetting`, and the edge checks the same for the certificate `sentinez.apps.shell`. The values of the upstream headers are `REDACTED` ([16.5](16-szctl.md#165-access)) |
| Secrets | None in the container: the certificate stays in szshell |
| Network | One network per shell, without a route out: no Internet, no Consul, no other edge nor shell. The container only reaches the relay, named `edge`: 8443 (gRPC) and 7443 (HTTPS) |
| Container | `runsc`, user 1000, read-only root, no capability, `no-new-privileges`, nothing mounted from the host; `/home/shell` and `/tmp` in memory, 32 MB each |
| Resources | 0.5 CPU, 256 MB of memory, 128 processes |
| Time | 1 hour, or 15 minutes without typing |
| Number | 2 shells per user, 20 per szshell |
| WebSocket | The origins of `SZ_CLIENT_ORIGIN`, 5 seconds to give the ticket, 64 KiB per message |
| Traces | The audit log has each opening. The log of szshell has the user, the edge and each call, those refused too. The keystrokes are not recorded |

What a crash of szshell left behind is removed when it starts again, then
every 5 minutes.

## 17.4 Configuration

| Variable | Of | Value |
|---|---|---|
| `SZ_ADDRESS` | szshell | The WebSocket of the browsers |
| `SZ_SHELL_PUBLIC_URL` | szshell | Where the browsers reach it, `wss://host[:port]`; `ws://` on localhost only |
| `SZ_CLIENT_ORIGIN` | szshell | The origins of the console. Unset, every browser is refused |
| `SZ_SHELL_GRPC_ADDRESS` | szshell | The gRPC service, `127.0.0.1:9006` by default. Off loopback it requires `SZ_TLS_*` |
| `SZ_CONSUL_URI` | szshell | Where the edges register |
| `SZ_SHELL_IMAGE` | szshell | The image of the sandboxes. It is not pulled: have it on the host |
| `SZ_SHELL_RUNTIME` | szshell | `runsc` by default. szshell does not start when Docker lacks it |
| `SZ_SHELL_CONTAINER` | szshell | The name of its own container, which joins the network of each shell |
| `SZ_TLS_*` | szshell | The certificate `sentinez.apps.shell` |
| `SZ_SHELL_URI` | szapiserver | The gRPC service of szshell. Unset: no shells, the rest works |
| `SZ_EDGE_ADVERTISE_ADDRESS` | each edge | Registers the edge |

In production:

- Give szshell a host of its own, without an edge nor a database. It holds the
  socket of Docker, which is root on that host.
- Run it in a container, with `SZ_SHELL_CONTAINER`. On the host itself, the
  sandboxes reach the open ports of that host.
- Put a proxy with the certificate of the console in front of `SZ_ADDRESS`,
  which lets the WebSocket through.
- Keep `runsc`. `runc` shares the kernel of the host with what the user runs.

## 17.5 Known limits

- **A super admin of any tenant reads the settings of every tenant** on the
  edge. Do not give `ROLE_SUPER_ADMIN` to a customer.
- Taking the role away does not end a shell already open; it ends within the
  hour.
- There is no saved home and no way back to a shell: after a network cut, open
  another.
- A shell shows neither the logs nor the metrics of the edge.
- An edge without Consul is not listed.
- The sandboxes are tested with `runc`. The tests with `runsc` are the same
  (`SHELL_TEST_RUNTIME=runsc`, see [the README](../cmd/szshell/v1/README)):
  run them on the host of szshell before opening it to users. CI runs neither.

## 17.6 When it fails

| Symptom | Cause |
|---|---|
| `docker has no runtime "runsc"`, szshell stops | gVisor is not installed in Docker |
| `image "sentinez/shell:latest"`, szshell stops | `make sz.shell.sandbox.image.build` on that host |
| No edge in the list | `SZ_EDGE_ADVERTISE_ADDRESS` is unset, or not reachable from szshell, whose log names the edges that do not answer |
| The shell does not open, the list works | The browser cannot reach `SZ_SHELL_PUBLIC_URL`, or its origin is not in `SZ_CLIENT_ORIGIN` |
| `too many shells are open` | Two are open for this user, or 20 in all |
| `PermissionDenied: the shell only reads the edge` | `szctl apply`, `set` or `delete`: change the setting in the console |
