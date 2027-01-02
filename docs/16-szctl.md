# 16. Managing the edges with `szctl`

`szctl` reads and writes the setting of each resource of each tenant, the
content of a `proxy.yaml`, on an edge or on the edges of a cluster, over
gRPC. A change applies without a restart and survives one.

| Part | Role |
|---|---|
| [integration/ctl](../staging/src/github.com/sentinez/integration/ctl/) | The commands |
| [cmd/szctl](../cmd/szctl/main.go) | The binary |
| [common/szdef/proxyconfig](../staging/src/github.com/sentinez/common/szdef/proxyconfig/) | Reads and writes the YAML of a setting |
| [edge.proto](../api/proto/sentinez/dmz/edge/v1/edge.proto) | The RPCs of `SentinezEdgeService` |
| [internal/dmz/dmzgrpc/api.go](../internal/dmz/dmzgrpc/api.go) | Their implementation |
| [pkg/settingstore](../pkg/settingstore/) | Where the settings are stored |
| [space/sources/managed.go](../internal/dmz/dmzproxy/space/sources/managed.go) | How the edges load them |

## 16.1 Quick start

On the host of an edge without TLS (`make sz.edge.standalone`):

```sh
make sz.ctl.build
export PATH=$PWD/cmd/szctl/bin:$PATH
szctl status
szctl get settings
szctl apply -f cmd/szedge/v1/proxy.yaml --wait
szctl get secrules -r badcheese
```

On the cluster of `deploy/docker/cluster`, whose edges have the internal
mTLS:

```sh
make sz.ctl.cert                        # deploy/certs/internal/sentinez.szctl.pem
szctl --endpoints 127.0.0.1:8444,127.0.0.1:8445,127.0.0.1:8446 \
  --tls-ca deploy/certs/internal/ca.pem \
  --tls-cert deploy/certs/internal/sentinez.szctl.pem \
  --tls-key deploy/certs/internal/sentinez.szctl-key.pem status
```

Save the endpoints, the certificate and the tenant as a context, in
`~/.config/szctl/config.yaml`; a flag wins over the context:

```sh
szctl context set local --endpoints 127.0.0.1:8444 --tls-ca ... -t tnt_acme
szctl context use local
```

A context set with `--insecure` keeps it, for its own endpoints only: with
other `--endpoints`, give it again.

Reads move to the next endpoint when one is down. A write does not: the edge
that did not answer may have stored it.

## 16.2 Commands

A `<resource>` is named by its id, its namespace or its domain.

| Command | What it does |
|---|---|
| `szctl status` | Each endpoint: node, zone, whether it is ready |
| `szctl get settings [-t <tenant>]` | The settings: source, state, revision |
| `szctl get setting <resource> -o yaml` | One setting, as a `proxy.yaml` |
| `szctl apply -f <file> [--dry-run] [--wait]` | Stores the settings of a file, separated by `---`; `--wait` until every endpoint loaded them |
| `szctl diff -f <file>` | What `apply` would change |
| `szctl edit setting <resource>` | Opens it in `$EDITOR`, then stores it |
| `szctl delete setting <resource>` | Deletes it: the one of `proxy.yaml` is served again, if any. Also deletes one the database shadows |
| `szctl get <items> -r <resource>` | The items of a setting |
| `szctl set <item> -r <resource> -f <file>` | Adds an item, or replaces the one of the same id or name |
| `szctl enable\|disable\|delete <item> <id\|name> -r <resource>` | Changes one item |

The items are `secrules`, `limiters`, `cdn`, `trafficrules`,
`waitingrooms`, `locations` and `scripts`, and the single `ruleset`.

## 16.3 Where a setting comes from

The highest source that has a setting for a namespace is served:

| Source | Written by | `szctl` |
|---|---|---|
| `CENTRALDATA` | The console, in the database | Reads it. A write fails: change it in the console |
| `CTL` | `szctl` | Reads and writes it |
| `FILE` | `proxy.yaml` | Reads it. A write stores a copy as `CTL`, which is served from then on: a later change of `proxy.yaml` for that namespace has no effect until it is deleted |

The order holds within a tenant. A resource of the console never takes the
namespace of a `CTL` or `FILE` setting of another `metadata.tenantId`, nor its
scripts and ruleset: it is `WAITING` until that setting is deleted, whichever
came first. A `FILE` setting without a tenant, or of `tnt_default`, belongs to
none: the console takes it.

The state of a setting is the one of the edge asked:

| State | Meaning |
|---|---|
| `LOADED` | Served |
| `PENDING` | Stored or deleted, not applied by this edge yet |
| `SHADOWED` | A higher source is served |
| `WAITING` | Another resource holds its namespace or domain, or its tenant is [over its quota](03-edge.md#quota-of-a-tenant) |
| `REJECTED` | It failed to load, with the reason; the one served before stays. Also one the store cannot read: `apply` it again or delete it |

## 16.4 How a write reaches the edges

```mermaid
sequenceDiagram
    participant C as szctl
    participant E as any edge
    participant K as Consul
    participant L as leader of the zone
    participant A as every edge
    C->>E: PutSetting(setting, expected_revision)
    E->>E: fill the ids, normalize, build the stores, swap nothing
    E->>K: compare-and-swap sentinez/dmz/edge/settings/<resource id>
    E-->>C: revision
    K-->>L: blocking query: all the settings
    L->>A: synced map sentinez.dmz.edge.managed
    A->>A: build and swap the stores of the namespace
```

- The RPC writes Consul only and the leader alone writes the synced map, so
  two writes at once never leave the older one on the edges. The leader gives
  every setting again every 30s, which replaces what a deposed leader wrote
  late.
- `revision` is the `ModifyIndex` of the key, or the time of the write in
  milliseconds in the directory `settings.d`: it never goes back, even for a
  setting deleted then created again. A write at another revision
  than the one stored fails with `ABORTED`; the commands that change one item
  read the setting again and retry.
- A setting that would not load (a bad script, an expression, an upstream)
  is refused before it is stored. The rules get ids derived from their name,
  the same each time, so applying a file twice changes nothing.
- So is one that holds a field this edge does not know, of a newer `szctl`:
  upgrade the edges first.
- So is one over the [quota of its tenant](03-edge.md#quota-of-a-tenant) on the
  edge that answers, with `RESOURCE_EXHAUSTED`.
- A setting is validated as the one of the console is. `proxy.yaml` is not:
  one whose `proxyPass.server` has a port loads from the file, but `szctl`
  refuses it.
- A deleted setting stays listed, without a revision, until the edge drops it,
  which `delete --wait` waits for. Its items cannot be changed meanwhile.
- A setting the store cannot read, such as a file changed by hand, holds back
  none of the others: it is logged, and the edges keep the one they loaded.
- An edge that starts reads the store once before it serves.
- While the zone has no leader (about 30s after a crash) a write is stored
  but reaches no edge: `apply --wait` tells.
- When Consul does not answer, the edges keep what they serve, and `szctl`
  fails.
- Without `SZ_CONSUL_URI` an edge keeps the settings in the directory
  `settings.d` beside its `proxy.yaml`, one file per resource. In a container
  mount it, or they go with the container.

Every edge of a Consul loads the same settings, whatever its zone, as for
the key `sentinez/proxy.yaml`. Consul stores 512 KiB per setting at most.

## 16.5 Access

- The service listens on `127.0.0.1:8443`; `SZ_EDGE_GRPC_ADDRESS` changes it.
  An edge does not start with an address off loopback and no `SZ_TLS_*`.
- With `SZ_TLS_*` the client must present a certificate of the internal CA.
  Only the one named `sentinez.szctl` may do everything. The one named
  `sentinez.apps.shell` reads the settings and makes dry runs, and gets the
  values of the upstream headers as `REDACTED`: those of `proxySetHeaders` and
  of the `MODIFY_HEADER` traffic rules, not what a script or a condition
  holds. Any other calls `Status` only.
- Without `SZ_TLS_*`, any process of the host manages the edge: for
  development.
- The certificate of `szctl` manages every tenant, and the logs only name it,
  not the person. There is no revocation list: a leaked one works until it
  expires (365 days with `make sz.ctl.cert`) or the CA changes.
- A setting is given without its certificates, but with the headers set for
  the upstreams, which may hold a secret.
