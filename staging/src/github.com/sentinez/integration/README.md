# github.com/sentinez/integration

> ⚠️ **This is an automatically published [staged repository](https://github.com/sentinez/integration) for Sentinez**.   
> Contributions, including issues and pull requests, should be made to the main Sentinez repository: [https://github.com/sentinez/sentinez](https://github.com/sentinez/sentinez).  
> This repository is read-only for importing, and not used for direct contributions.

=======================================================================

Integrations of Sentinez with external systems and protocols, such as the
Model Context Protocol (MCP).

| Package | Purpose |
|---|---|
| `mcp` | The Sentinez MCP server |
| `ctl` | The commands of `szctl`, the CLI of the settings of an edge or a cluster, over gRPC |

Each integration is a self-contained package that depends on the other
Sentinez modules (`core`, `common`, `api`) and is never imported by them, so a
service links only the integrations it uses.

## Install

```sh
go get github.com/sentinez/integration
```

## License

Apache License 2.0, see [LICENSE](LICENSE).
