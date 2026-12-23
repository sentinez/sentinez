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
every stage of the edge chain (`internal/sentinezhttp/handlers.New`), its context made
and released, to an in-process upstream answering 200, so the network is
left out; records are not logged (see `NewEvent`), but in `logged`:

- `proxied`: a namespace without security, routed to its upstream;
- `logged`: `proxied` with its traffic records logged as in production
  (level Info), their JSON lines dropped and exported
  nowhere;
- `secured`: a rate limiter and a SecRule that let it through;
- `blocked`: a SecRule blocking it, the 403 page served;
- `unknown_host`: a host no setting serves, answered 403.

`ChainParallel` serves the same requests from `GOMAXPROCS` goroutines at
once, each a client of its own IP (but in `secured_same_ip`, where they
all count on one limiter key): its ns/op is the wall time per request of
them all, so `1e9 / ns/op` is the requests per second of the process.

**Per phase** are the stages alone: the chain plugins
(`internal/sentinezhttp/handlers`) and the `net/http` context they run on
(`pkg/network/httpx`). A stage answering the request
(`SecLimiterExceeded`, `SecRuleBlock`, `SecRuleChallenge`,
`SecRuleset*`) runs on a context of its own each time, made and closed as
the server does, so its row counts `ContextLifecycle` too. Responses are
written to a writer that drops them. Refresh the tables with:

```sh
make bench                # or BENCH_COUNT=10 make bench
```

<!-- bench:start -->

_go1.27.1, linux/amd64, 13th Gen Intel(R) Core(TM) i7-1355U; median of 6 runs, 2026-12-23._

#### Full chain

| Package | Benchmark | ns/op | B/op | allocs/op |
|---|---|--:|--:|--:|
| `internal/sentinezhttp/handlers` | Chain/proxied | 1340 | 32 | 1 |
| `internal/sentinezhttp/handlers` | Chain/logged | 5900 | 513 | 12 |
| `internal/sentinezhttp/handlers` | Chain/secured | 1704 | 32 | 1 |
| `internal/sentinezhttp/handlers` | Chain/blocked | 1486 | 144 | 4 |
| `internal/sentinezhttp/handlers` | Chain/unknown_host | 660 | 48 | 2 |
| `internal/sentinezhttp/handlers` | ChainParallel/proxied | 245 | 32 | 1 |
| `internal/sentinezhttp/handlers` | ChainParallel/secured | 318 | 32 | 1 |
| `internal/sentinezhttp/handlers` | ChainParallel/secured_same_ip | 329 | 32 | 1 |
| `internal/sentinezhttp/handlers` | ChainParallel/blocked | 421 | 144 | 4 |

#### Per phase

| Package | Benchmark | ns/op | B/op | allocs/op |
|---|---|--:|--:|--:|
| `internal/sentinezhttp/handlers` | StageDenied | 468 | 0 | 0 |
| `internal/sentinezhttp/handlers` | HooksOneStage | 1419 | 544 | 8 |
| `internal/sentinezhttp/handlers/contents` | CacheHit | 1523 | 320 | 20 |
| `internal/sentinezhttp/handlers/contents` | CacheMissUncacheable | 1491 | 448 | 30 |
| `internal/sentinezhttp/handlers/contents` | StaticAsset | 398 | 542 | 6 |
| `internal/sentinezhttp/handlers/logging` | NewEvent | 416 | 40 | 2 |
| `internal/sentinezhttp/handlers/logging` | NewEgressEvent | 312 | 48 | 2 |
| `internal/sentinezhttp/handlers/secure` | SecLimiterAllowed | 142 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | SecLimiterExceeded | 899 | 112 | 4 |
| `internal/sentinezhttp/handlers/secure` | SecLimiterNoRules | 14.2 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | SecRuleNoRules | 16.3 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | SecRuleNoMatch | 62.0 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | SecRuleBlock | 819 | 112 | 4 |
| `internal/sentinezhttp/handlers/secure` | SecRuleActions | 380 | 64 | 2 |
| `internal/sentinezhttp/handlers/secure` | SecRuleChallenge | 2338 | 1031 | 14 |
| `internal/sentinezhttp/handlers/secure` | DomainBased | 70.3 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | Misdirected | 20.1 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | SecRuleset/clean | 370711 | 143418 | 3125 |
| `internal/sentinezhttp/handlers/secure` | SecRuleset/attack | 553302 | 152493 | 3174 |
| `internal/sentinezhttp/handlers/secure` | SecRulesetNoWAF | 216 | 32 | 1 |
| `internal/sentinezhttp/handlers/secure` | Evaluate | 24.2 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | ApplyActions | 105 | 0 | 0 |
| `internal/sentinezhttp/handlers/secure` | NewSecRuleEvent | 265 | 80 | 2 |
| `pkg/network/httpx` | ContextLifecycle | 209 | 32 | 1 |
| `pkg/network/httpx` | ContextGetters | 121 | 48 | 1 |
| `pkg/network/httpx` | ContextVisitRequestHeaders | 119 | 0 | 0 |
| `pkg/network/httpx` | ContextSetResponseHeader | 64.2 | 16 | 1 |
| `pkg/network/httpx` | ContextRequestIP/untrusted | 8.4 | 0 | 0 |
| `pkg/network/httpx` | ContextRequestIP/trusted | 182 | 0 | 0 |
| `pkg/network/httpx` | ContextRequestIP/trusted_spoofed_chain | 186 | 0 | 0 |
| `pkg/network/httpx` | ContextHeader/canonical | 9.2 | 0 | 0 |
| `pkg/network/httpx` | ContextHeader/lower_case | 61.7 | 0 | 0 |
| `pkg/network/httpx` | ContextHeader/missing | 26.8 | 0 | 0 |
| `pkg/network/httpx` | ContextHeaders | 1465 | 1032 | 5 |
| `pkg/network/httpx` | ContextQueries/all | 1706 | 1064 | 12 |
| `pkg/network/httpx` | ContextQueries/one | 170 | 8 | 1 |
| `pkg/network/httpx` | ContextBody/512B | 1143 | 1141 | 3 |
| `pkg/network/httpx` | ContextBody/16KiB | 8106 | 18630 | 3 |
| `pkg/network/httpx` | ContextBody/256KiB | 204880 | 517792 | 5 |
| `pkg/network/httpx` | Response/pass/1KiB | 344 | 64 | 3 |
| `pkg/network/httpx` | Response/pass/64KiB | 339 | 64 | 3 |
| `pkg/network/httpx` | Response/capture/1KiB | 351 | 64 | 3 |
| `pkg/network/httpx` | Response/capture/64KiB | 1658 | 64 | 3 |
| `pkg/network/httpx` | Response/hold_head/1KiB | 1021 | 464 | 5 |
| `pkg/network/httpx` | Response/hold_head/64KiB | 1010 | 464 | 5 |
| `pkg/network/httpx` | Response/hold_body_release/1KiB | 1010 | 464 | 5 |
| `pkg/network/httpx` | Response/hold_body_release/64KiB | 2394 | 465 | 5 |
| `pkg/network/httpx` | Response/hold_drop/1KiB | 1156 | 488 | 7 |
| `pkg/network/httpx` | Response/hold_drop/64KiB | 1058 | 488 | 7 |
| `pkg/network/httpx` | ContextString | 320 | 48 | 2 |
| `pkg/network/httpx` | ContextJSON | 305 | 48 | 2 |
| `pkg/network/httpx` | ReverseProxy | 3287 | 1749 | 16 |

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
