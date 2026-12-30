# github.com/sentinez/common

> ⚠️ **This is an automatically published [staged repository](https://github.com/sentinez/common) for Sentinez**.   
> Contributions, including issues and pull requests, should be made to the main Sentinez repository: [https://github.com/sentinez/sentinez](https://github.com/sentinez/sentinez).  
> This repository is read-only for importing, and not used for direct contributions.

=======================================================================

This package provides all common utility packages needed in the project

## Packages

Only the top-level folders take the `sz` prefix, nested ones do not.

| Package | Purpose |
|---|---|
| `szcodec/{json,protobuf}` | JSON and protobuf helpers |
| `szcolor` | Terminal colors |
| `szconfig` | Service configuration |
| `szdef/{code,prefix,normalize,presence,proxyconfig}` | Service codes, id prefixes, edge setting defaults, the YAML of a setting |
| `szerror` | Shared errors |
| `szlog`, `szlog/sdklog` | Logging, edge traffic log exporter |
| `szmsg/platform/kafka` | Kafka producer and batch consumer |
| `szmsg/topic` | Kafka topic names |
| `sznet/{consul,uri}` | Consul client, `SZ_*_URI` parser |
| `szrand` | Random strings and ids |
| `szruntime/{cron,queue}` | Periodic jobs, waiting room queue |
| `szsecurity/{perms,seal,sign,tls,token}` | Permissions, encryption, signing, TLS, tokens |
| `szstorage/{dbx,table}` | Storage port and its database platforms |
| `szsync`, `szsync/atomic` | Generic `Map` and `Pool`, atomic helpers |
| `sztracer` | Errors with their stage and duration |
