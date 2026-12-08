<img src="./_logo/sentinez/3/3.png" width="600"/>

**Sentinez** *stylized as* **Sentinéz** /sen-ti-nɛz/

[![License](https://img.shields.io/badge/License-Apache%202.0-blue?logo=apache)](http://www.apache.org/licenses/LICENSE-2.0)
[![License-img](https://img.shields.io/badge/License-Creative%20Commons-blue)](https://creativecommons.org/licenses/by/4.0/)
![Mwgo](https://img.shields.io/badge/Made%20with-Go-blue?logo=go)

### 🛡️ Sentinéz - Intelligent security platform with many antioxidants

> [!WARNING]
> Please keep in mind that ***Sentinéz*** is still under active development
> and therefore full backward compatibility is not guaranteed before reaching v1.0.0.

----

**Main features** of *Sentinéz*
- Rule-based request filtering (based on OWASP CRS basics)
- Rate limiter configuration
- Provides a console interface for data visualization

How to build and run:  
**Requirements** before build and run:
- NodeJS 20.9.0
- Go 1.27+
- Protocol Buffer
- Make (for running commands efficiently)

Clone source code with command:
```sh
git clone https://github.com/sentinez/sentinez.git $GOPATH/src/github.com/sentinez/sentinez
``` 

If you have already cloned the repo, you can initialize the submodule with:

```sh
git submodule update --init --recursive
```

> [!NOTE]
> You can view mirror project from:
> https://gitlab.com/sentinez/sentinez.git

**Run** the project with `apiserver`
```sh
make sz.apiserver.run
```

**Run** edge proxy
```sh
make sz.edge.run
```

**Run** the MCP server, then connect a client to it
([docs/15-mcp.md](docs/15-mcp.md))
```sh
make sz.mcp.run
claude mcp add --transport http sentinez http://127.0.0.1:9004/mcp
```

### Benchmarks

The cost of the edge request path. **Full chain** is a request through
every stage of the edge chain (`internal/handlers.New`), its context made
and released, to an in-process upstream answering 200, so the network is
left out; records are not logged (see `NewEvent`):

- `proxied`: a namespace without security, routed to its upstream;
- `secured`: a rate limiter and a SecRule that let it through;
- `blocked`: a SecRule blocking it, the 403 page served;
- `unknown_host`: a host no setting serves, answered 403.

`ChainParallel` serves the same requests from `GOMAXPROCS` goroutines at
once, each a client of its own IP (but in `secured_same_ip`, where they
all count on one limiter key): its ns/op is the wall time per request of
them all, so `1e9 / ns/op` is the requests per second of the process.

**Per phase** are the stages alone: the chain plugins
(`internal/handlers`) and the `net/http` context they run on
(`pkg/network/httpx`). A stage answering the request
(`SecLimiterExceeded`, `SecRuleBlock`, `SecRuleChallenge`, `SecRuleset*`,
`Redirect`) runs on a context of its own each time, made and closed as
the server does, so its row counts `ContextLifecycle` too. Responses are
written to a writer that drops them. Refresh the tables with:

```sh
make bench                # or BENCH_COUNT=10 make bench
```

<!-- bench:start -->

_go1.27.1, linux/amd64, 13th Gen Intel(R) Core(TM) i7-1355U; median of 6 runs, 2026-12-08._

#### Full chain

| Package | Benchmark | ns/op | B/op | allocs/op |
|---|---|--:|--:|--:|
| `internal/handlers` | Chain/proxied | 1720 | 136 | 7 |
| `internal/handlers` | Chain/secured | 2019 | 136 | 7 |
| `internal/handlers` | Chain/blocked | 2226 | 209 | 8 |
| `internal/handlers` | Chain/unknown_host | 1026 | 96 | 5 |
| `internal/handlers` | ChainParallel/proxied | 365 | 136 | 7 |
| `internal/handlers` | ChainParallel/secured | 460 | 136 | 7 |
| `internal/handlers` | ChainParallel/secured_same_ip | 746 | 136 | 7 |
| `internal/handlers` | ChainParallel/blocked | 654 | 209 | 8 |

#### Per phase

| Package | Benchmark | ns/op | B/op | allocs/op |
|---|---|--:|--:|--:|
| `internal/handlers` | StageDenied | 405 | 0 | 0 |
| `internal/handlers` | HooksOneStage | 1385 | 544 | 8 |
| `internal/handlers/contents` | CacheHit | 1034 | 240 | 18 |
| `internal/handlers/contents` | CacheMissUncacheable | 948 | 384 | 28 |
| `internal/handlers/contents` | StaticAsset | 387 | 498 | 5 |
| `internal/handlers/logging` | NewEvent | 1303 | 1072 | 3 |
| `internal/handlers/logging` | NewEgressEvent | 320 | 48 | 2 |
| `internal/handlers/secure` | SecLimiterAllowed | 174 | 0 | 0 |
| `internal/handlers/secure` | SecLimiterExceeded | 1652 | 177 | 8 |
| `internal/handlers/secure` | SecLimiterNoRules | 17.6 | 0 | 0 |
| `internal/handlers/secure` | SecRuleNoRules | 16.3 | 0 | 0 |
| `internal/handlers/secure` | SecRuleNoMatch | 56.5 | 0 | 0 |
| `internal/handlers/secure` | SecRuleBlock | 1556 | 177 | 8 |
| `internal/handlers/secure` | SecRuleActions | 721 | 80 | 3 |
| `internal/handlers/secure` | SecRuleChallenge | 3321 | 1095 | 18 |
| `internal/handlers/secure` | DomainBased | 70.2 | 0 | 0 |
| `internal/handlers/secure` | Misdirected | 20.9 | 0 | 0 |
| `internal/handlers/secure` | SecRuleset/clean | 395666 | 143429 | 3128 |
| `internal/handlers/secure` | SecRuleset/attack | 561218 | 152856 | 3178 |
| `internal/handlers/secure` | SecRulesetNoWAF | 612 | 80 | 4 |
| `internal/handlers/secure` | Evaluate | 35.4 | 0 | 0 |
| `internal/handlers/secure` | ApplyActions | 192 | 24 | 2 |
| `internal/handlers/secure` | Redirect | 955 | 163 | 9 |
| `internal/handlers/secure` | NewSecRuleEvent | 608 | 96 | 3 |
| `pkg/network/httpx` | ContextLifecycle | 626 | 80 | 4 |
| `pkg/network/httpx` | ContextGetters | 116 | 48 | 1 |
| `pkg/network/httpx` | ContextVisitRequestHeaders | 115 | 0 | 0 |
| `pkg/network/httpx` | ContextSetResponseHeader | 61.0 | 16 | 1 |
| `pkg/network/httpx` | ContextRequestIP/untrusted | 8.5 | 0 | 0 |
| `pkg/network/httpx` | ContextRequestIP/trusted | 173 | 0 | 0 |
| `pkg/network/httpx` | ContextRequestIP/trusted_spoofed_chain | 176 | 0 | 0 |
| `pkg/network/httpx` | ContextHeader/canonical | 9.8 | 0 | 0 |
| `pkg/network/httpx` | ContextHeader/lower_case | 61.9 | 0 | 0 |
| `pkg/network/httpx` | ContextHeader/missing | 26.2 | 0 | 0 |
| `pkg/network/httpx` | ContextHeaders | 1320 | 1032 | 5 |
| `pkg/network/httpx` | ContextQueries/all | 1628 | 1064 | 12 |
| `pkg/network/httpx` | ContextQueries/one | 166 | 8 | 1 |
| `pkg/network/httpx` | ContextBody/512B | 1904 | 1188 | 6 |
| `pkg/network/httpx` | ContextBody/16KiB | 8627 | 18666 | 6 |
| `pkg/network/httpx` | ContextBody/256KiB | 191105 | 517743 | 8 |
| `pkg/network/httpx` | Response/pass/1KiB | 724 | 112 | 6 |
| `pkg/network/httpx` | Response/pass/64KiB | 740 | 112 | 6 |
| `pkg/network/httpx` | Response/capture/1KiB | 744 | 112 | 6 |
| `pkg/network/httpx` | Response/capture/64KiB | 2067 | 112 | 6 |
| `pkg/network/httpx` | Response/hold_head/1KiB | 1480 | 512 | 8 |
| `pkg/network/httpx` | Response/hold_head/64KiB | 1440 | 512 | 8 |
| `pkg/network/httpx` | Response/hold_body_release/1KiB | 1449 | 512 | 8 |
| `pkg/network/httpx` | Response/hold_body_release/64KiB | 2602 | 514 | 8 |
| `pkg/network/httpx` | Response/hold_drop/1KiB | 1492 | 536 | 10 |
| `pkg/network/httpx` | Response/hold_drop/64KiB | 1476 | 536 | 10 |
| `pkg/network/httpx` | ContextString | 718 | 96 | 5 |
| `pkg/network/httpx` | ContextJSON | 715 | 96 | 5 |

<!-- bench:end -->

### License

Copyright (c) Sentinéz Labs. All rights reserved.

Licensed under the [Apache 2.0](LICENSE) license.

### Logo

<p align="left">
  <img src="./_logo/sz.png" width="40"/>
  <img src="./_logo/sz-black.png" width="40"/>
  <img src="./_logo/sz-light.png" width="40"/>
  <img src="./_logo/sz-light2.png" width="40"/>
</p>

![Creative Commons License](https://i.creativecommons.org/l/by/4.0/88x31.png)  
**Sentinéz** – photo by **Duc-Hung Ho**  
[![HCMUT](./_logo/hcmut-badge.svg)](https://hcmut.edu.vn)

Licensed under [CC-BY-4.0](https://creativecommons.org/licenses/by/4.0/)

---
> **[© 2025-2026 SENTINEZ](COO.md)** VN/CN/RU/IN/KR/US/JP/AU/FR/MY/NZ/ID/SG/TH/UK/EU/DK
