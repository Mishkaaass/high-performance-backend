<div align="center">

# PerfLab — High-Performance Backend

### Same request. Different execution path.

**A hands-on backend engineering laboratory for measuring, explaining and improving performance without sacrificing correctness.**

![Go](https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-DC382D?style=flat-square&logo=redis&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-4169E1?style=flat-square&logo=postgresql&logoColor=white)
![gRPC](https://img.shields.io/badge/gRPC-007A78?style=flat-square)
![k6](https://img.shields.io/badge/k6-7D64FF?style=flat-square&logo=k6&logoColor=white)
![Profiling](https://img.shields.io/badge/Profiling-pprof-2756A3?style=flat-square)
![Docker](https://img.shields.io/badge/Docker-2496ED?style=flat-square&logo=docker&logoColor=white)
![GitHub Actions](https://img.shields.io/badge/GitHub%20Actions-2088FF?style=flat-square&logo=githubactions&logoColor=white)
[![License: MIT](https://img.shields.io/badge/License-MIT-14775F?style=flat-square)](LICENSE)
[![Performance verification](https://github.com/Mishkaaass/high-performance-backend/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/Mishkaaass/high-performance-backend/actions/workflows/ci.yml)

[Quick start](#quick-start) · [Workshop](#the-operator-workshop) · [Measured evidence](#measured-evidence) · [Architecture](#architecture) · [Releases](https://github.com/Mishkaaass/high-performance-backend/releases) · [Release gates](docs/RELEASE.md)

*Developed by Moshe Bogo*

</div>

---

## See the workshop in action

<div align="center">
  <img src="docs/media/workshop-preview.gif" width="880" alt="Actual completed PerfLab browser experiments: fair comparison, repeated hot key and capacity exploration" />
</div>

<p align="center"><sub>Three actual Chromium captures from the accepted Linux reference run. Cropped screenshot montage, not a live recording. No measured figures were altered.</sub></p>

| Local fixed-rate reference | Result |
|---|---:|
| Correct responses | 5,400 / 5,400 |
| P95 scan-to-cached latency ratio | 27.2x |
| Store reads avoided vs indexed | 94.22% |

At 100 offered requests/s with eight clients. The latency ratio is not a peak-throughput multiplier; the cache-hit rate depends on the workload.

[Full desktop capture](docs/media/captures/overview.png) · [One quote, four responses](docs/media/quote-trace-detail.png) · [Mobile capture](docs/media/captures/mobile.png) · [Hosted evidence and provenance](evidence/hosted-51551373183/README.md)

---

## What problem does it solve?

Imagine an inventory and pricing service for a growing marketplace. Thousands of requests repeatedly read popular products. A full scan wastes work, database connections become scarce, cache misses arrive together and indiscriminately accepting more concurrent requests increases tail latency.

PerfLab implements one **read-only catalog quote contract** over 100,000 deterministic products. It makes the underlying execution paths visible: same SKU, quantity, price and stock decision; different resource consumption. It is a real software engineering exercise, not a mock dashboard and not a claim that a cache always wins.

| Path | Real PostgreSQL / Redis stack | Offline Go teaching mode |
|---|---|---|
| Baseline | Non-indexed `lower(sku)` predicate | Linear scan |
| Indexed | Exact normalized SKU and primary-key index | Direct map lookup |
| Cached | Redis cache-aside, TTL, coalesced misses, indexed fallback | Bounded in-memory cache |

**Scope:** synthetic immutable catalog, no purchases, payments, customer records, cloud deployment or public exposure. The offline path runs without Docker and does **not** emulate PostgreSQL/Redis. The full-stack candidate uses actual PostgreSQL, Redis and protobuf gRPC. The full stack has passed local Linux amd64 verification and hosted acceptance on the reviewed code revision listed below. See [release status](docs/RELEASE.md).

## Quick start

Choose one path. Both bind the browser service to **127.0.0.1:18085**. Stop the first before starting the other. Use an approved disposable development machine. No cloud account, API key or paid infrastructure is needed. Initial full-stack build needs outbound access to official image registries, module proxy and package repositories. Do not change corporate networking or system configuration to force a download.

| Operating system | Go-only teaching mode | Full stack |
|---|---|---|
| Linux | Go 1.23+ (prefer supported Go 1.27.5) | Python 3.11+, authorized Docker Engine with Compose v2 |
| macOS | Native Go on Intel / Apple silicon | Docker Desktop with Linux containers |
| Windows | Native Go / PowerShell | Docker Desktop with Linux containers or Ubuntu WSL 2 |

<details open>
<summary><strong>Start in under a minute — native Go-only path</strong></summary>

From the extracted project or a reviewed checkout:

```bash
go test -race ./...
go run ./cmd/demo
```

The command uses only Go's standard library and the repository's embedded UI. It needs no third-party Go modules. If the installed Go version is unsupported by the race detector on your architecture, run `go test ./...` and use the Linux reference workflow for race acceptance. Browse to **http://127.0.0.1:18085/**. Stop the server with Ctrl+C.

</details>

<details>
<summary><strong>Linux — full PostgreSQL / Redis / gRPC lab</strong></summary>

Use a trusted local Docker installation already authorized for your account. No automatic `sudo`, global package install, firewall change, group change or Docker daemon reconfiguration is performed.

```bash
python3 scripts/lab.py up
python3 scripts/lab.py verify
```

Open **http://127.0.0.1:18085/**. The launcher creates a project-specific `.lab/` directory, independent local credentials, three locally built images and a named database volume. `verify` requires real SQL plans, exactly 100,000 rows, restricted database permissions, Redis hits, quote parity and real gRPC calls.

</details>

<details>
<summary><strong>macOS — Docker Desktop</strong></summary>

Install Docker Desktop and Python 3.11+ through approved sources; start Docker Desktop. In Terminal, from the project:

```bash
python3 scripts/lab.py up
python3 scripts/lab.py verify
```

The native memory path runs on macOS with Go installed. The full stack uses Linux containers. Apple silicon and Intel integration acceptance are still pending; the hosted reference is Linux x86-64. Do not force an unreviewed architecture or change an existing Docker context.

</details>

<details>
<summary><strong>Windows — PowerShell / Docker Desktop</strong></summary>

Start Docker Desktop in Linux-container mode and install Python 3.11+ through approved sources. In PowerShell, from the project:

```powershell
py -3 scripts/lab.py up
py -3 scripts/lab.py verify
```

The same launcher can be used with `python3` in Ubuntu WSL 2 when Docker Desktop integration is already configured. The Go-only path uses the same `go run` command in PowerShell. Native Windows full-stack acceptance has not been performed; do not claim it from Linux CI.

</details>

### Docker address pool exhausted (Linux)

If Docker reports that all predefined address pools have been subnetted, choose two small, approved, unused private IPv4 networks. Example only (do not reuse these addresses blindly):

```bash
python3 scripts/lab.py network --edge-subnet 192.168.112.0/28 --storage-subnet 192.168.112.16/28
python3 scripts/lab.py start
```

The launcher checks existing Docker allocations and local IPv4 route tables before saving a restricted IPAM-only override under the ignored `.lab/` directory. It refuses existing lab containers/networks and overlapping ranges. The storage network remains internal; published ports remain loopback-only. Default startup still uses Docker's automatic pools. This is not a corporate network discovery tool: obtain approval for addresses reachable through VPNs or upstream routers, and recheck when moving the lab. No existing network, daemon configuration, VPN, Wi-Fi or volume is removed or reconfigured. Use `up` instead of `start` if candidate images have not already been built.

### Explore, stop and resume

```bash
python3 scripts/lab.py status
python3 scripts/lab.py explain
python3 scripts/lab.py stop
python3 scripts/lab.py start
```

`stop` targets only the checkout-owned Compose project and preserves the PostgreSQL volume. `start` checks the last recorded image identities and does not rebuild or pull. `up` explicitly builds new candidates before starting. No command deletes named volumes or prunes Docker. Credentials and profiles stay in ignored `.lab/`. The UI never starts, stops or executes arbitrary system commands.

For the stricter **scan-before-start** path with a trusted local Trivy CLI:

```bash
python3 scripts/lab.py build --scan
python3 scripts/lab.py start --require-scan
python3 scripts/lab.py verify
```

A failed scan blocks this path. The default `up` is a development candidate run, **not security-cleared publication**. CI scans every exact runtime image and fails on all critical and fixable high vulnerabilities before acceptance.

## The operator workshop

The browser's **Run comparison** button runs a real, bounded HTTP workload. Choose a request count and concurrent client count, inspect p50/p95/p99, successful throughput, rejected requests, store reads and cache activity. It does not contact any external target. The displayed backend label identifies whether you're operating the real stack or the offline mode. Select **Fair comparison**, **Repeated hot key** or **Capacity exploration**. Per-measurement server counters exclude this run's warm-up and are withheld when request/outcome counts do not reconcile. **Inspect one quote** displays actual server response sources for the same SKU. Browser operations are read-only and closed-loop; cache outage and fixed-rate tests remain explicit terminal exercises.

| Experiment | What to predict | What proves it |
|---|---|---|
| 01. Query shape | A function on the key prevents use of the ordinary index | Actual `EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON)` plan and matching quote |
| 02. Warm cache | Repeated reads avoid PostgreSQL | Cache hits and fewer store reads, not just elapsed time |
| 03. Stampede | Concurrent cold requests should share the fill | Coalesced counter and one store lookup in the controlled concurrency test |
| 04. Capacity | High offered load can increase errors, not goodput | Actual 429/503 and dropped-iteration counts |
| 05. Cache outage | Cache errors should not create unbounded backend work | Correct quote through bounded indexed fallback |
| 06. Profiles | A bottleneck should be visible in measured CPU/heap work | Actual pprof samples and before/after distributions |
| 07. Protocol | HTTP and gRPC must return the same business result | Typed protobuf contract and transport parity test |

Read the [full engineering workshop](docs/WORKSHOP.md), [performance methodology](docs/PERFORMANCE.md) and [Hebrew learning guide](docs/LEARN-HE.md).

## Architecture

```mermaid
flowchart LR
    U[Browser workshop / Go benchmark / k6] --> H[HTTP API]
    U --> G[gRPC protobuf API]
    H --> A[Shared admission and deadline]
    G --> A
    A --> S[Quote service]
    S --> B[Baseline predicate]
    S --> I[Indexed predicate]
    S --> C[Cache-aside / coalescing]
    C --> R[(Redis TTL cache)]
    C --> I
    B --> P[(PostgreSQL catalog)]
    I --> P
    S --> M[Bounded counters / latency histogram]
    M --> H
    S -. opt-in .-> X[Private loopback pprof]
```

- **Go:** request contexts, bounded admission, goroutine coordination and shared domain contract.
- **PostgreSQL:** one immutable dataset, parameterized SQL, a restricted read-only application role, real index and query plan.
- **Redis:** cache-aside, finite memory, TTL and bounded failure fallback. Cache values are never the authority for writes.
- **gRPC:** generated protobuf client/server from the checked-in contract; exactly the same service as HTTP.
- **k6:** fixed local targets, deterministic work, constant-arrival-rate scenarios, checks and explicit dropped-iteration thresholds.
- **pprof:** opt-in, container-loopback-only profiling listener. Never mounted on the application port.

[Architecture and source map](docs/ARCHITECTURE.md) · [Security boundaries](docs/SECURITY.md)

## Measured evidence

### PostgreSQL + Redis — fixed offered rate

**Local Linux amd64 reference, 24 December 2026.** 100,000 products; 600 requests per path per round, 3 rounds with rotated mode order, 8 clients, 100 offered requests/s, Go 1.26.8 load generator, 8 visible logical CPUs. Latency and goodput values are medians of per-round values (not pooled quantiles). Counts sum across rounds.

| Path | p50 | p95 | p99 | Successful req/s | Successful / offered | Store reads | Cache hits |
|---|---:|---:|---:|---:|---:|---:|---:|
| Baseline | 19.052 ms | 30.481 ms | 35.088 ms | 99.892 | 1,800 / 1,800 | 1,800 | 0 |
| Indexed | 0.880 ms | 1.204 ms | 1.324 ms | 100.133 | 1,800 / 1,800 | 1,800 | 0 |
| Cached | 0.808 ms | 1.121 ms | 1.308 ms | 100.134 | 1,800 / 1,800 | 104 | 1,696 |

**27.2x lower p95 than the scan baseline · 94.22% fewer store reads than indexed · 5,400 / 5,400 correct responses, zero drops.** The indexed path alone reduced p95 by a factor of 25.3. The cache had 104 misses in round one and zero in rounds two and three: repeated deterministic hot keys were already warm, so the hit rate is workload-specific. In round one, cached p95 (1.759 ms) was higher than indexed p95 (1.204 ms). A cache does not always win.

This is a short controlled, same-host latency comparison, not a peak throughput result, capacity rating, SLA or cloud benchmark. Raw numeric values reproduced from the operator's pasted JSON: [full-stack report](evidence/full-stack-http-fixed-rate-2026-12-24.json). [CPU profile comparison and limitations](evidence/full-stack-cpu-profile-2026-12-24.md).

### Hosted acceptance

[GitHub Actions run 51544543113](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51544543113) passed all four gates at `c47e29c00570ad7fb0a704ebe40825e43b786a0a`, including actual PostgreSQL/Redis/gRPC, image and dependency security scans, desktop/mobile Chromium acceptance, k6 fixed-rate contracts, Redis outage recovery and CPU profile capture. [Measured evidence artifact](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51544543113/artifacts/17751523846) (limited retention; repository access required). This is evidence for that exact code revision, not a substitute for reviewing and testing later revisions.


### Guided workshop acceptance (PR #2)

[Run 51551373183](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51551373183) passed all four gates at `73b4e63bd75a511430ac60009753529f340fd0cd`. Its actual downloaded reports and screenshots were inspected. The retained evidence includes 3,600 successful Go benchmark requests with zero drops, 6,003 k6 iterations with zero dropped iterations and failed checks, the real SQL plans and the Chromium workshop captures. See the [retained hosted reports](evidence/hosted-51551373183/README.md). The hosted closed-loop and laptop fixed-rate results measure different conditions; do not combine them.

### Earlier offline reference (memory only)

**Actual authoring-environment results, explicitly memory mode only.** This is not PostgreSQL, Redis, a production capacity rating or proof of cloud performance. Three short closed-loop rounds, 600 offered requests per mode per round, 8 clients, 5 visible CPUs, Go 1.23.2. Server configured with an intentionally high rate budget for the benchmark; order rotated between rounds. These are medians of per-round metrics, not percentiles pooled across all samples.

| Path | Median of round p95 | Median successful req/s | Successful / offered | Store reads |
|---|---:|---:|---:|---:|
| Baseline (scan) | 2.88 ms | 5,671 | 1,800 / 1,800 | 1,800 |
| Indexed (map) | 0.54 ms | 25,617 | 1,800 / 1,800 | 1,800 |
| Cached (memory) | 0.56 ms | 25,254 | 1,800 / 1,800 | 104 |

The map path was slightly faster than the memory cache at this small workload; **a cache is not automatically faster**. The cached path nevertheless avoided 1,696 store reads over the measured rounds. The separate fixed-rate test recorded scheduler/worker drops instead of silently discarding them. Raw evidence: [closed-loop JSON](evidence/memory-http-closed-loop.json), [fixed-rate JSON](evidence/memory-http-fixed-rate.json), [microbenchmarks](evidence/memory-microbench.txt), [CPU profile summary](evidence/memory-profile-top.txt).

### Reproduce a controlled comparison

With one local backend running, open a second terminal. Use an independent load-generator machine only after designing a separately authorized environment; this kit deliberately accepts loopback targets only.

```bash
go run ./cmd/bench -n 600 -workers 8 -rps 200 -repeats 3
```

The CLI rotates mode order, verifies every business response, records p50/p95/p99 of successful calls, successful throughput, dropped offers and server-counter deltas. Scheduler and capacity drops are reported separately; a bounded dispatch reservation includes waiting for worker scheduling in successful latency and never admits more jobs than the selected client count. Default exits nonzero if any offered request fails or is dropped. Use `-allow-errors` only for an explicitly designed overload experiment; reports still retain all failures. Use `-out NEW_FILE.json` to retain evidence without overwriting a prior result.

To explore a closed-loop maximum under this client count, use `-rps 0`. Do not compare a closed-loop peak with a fixed-arrival-rate result as though they measure the same thing. A stable capacity claim requires longer, repeated runs, identical conditions and real runtime evidence.

### k6

Install k6 from a trusted official source. No cloud k6 service is required. Run from the repository root; all scripts use the fixed local ports:

```bash
k6 run -e MODE=baseline -e RATE=100 load/http.js
k6 run -e MODE=indexed -e RATE=100 load/http.js
k6 run -e MODE=cached -e RATE=100 load/http.js
k6 run -e MODE=cached -e RATE=100 load/grpc.js
```

The gRPC script requires the full stack. Repeat with identical rate and duration, rotate order, retain raw summaries and note cold/warm conditions. Client scheduling errors are failures, not hidden throughput.

### Profile under load

Full stack: explicitly start the profiler **inside the backend container only**:

```bash
python3 scripts/lab.py start --profile
```

In one terminal run the bounded benchmark; in another:

```bash
python3 scripts/lab.py profile cpu --seconds 15
python3 scripts/lab.py profile heap
```

The launcher saves profiles to new `.lab/*.pprof` files. Use `go tool pprof -top PATH_TO_PROFILE` locally; a graph view may need Graphviz. In native mode, start `go run ./cmd/demo -profile` and use `go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=15` while loading the service. Never expose profiling ports or publish raw profiles without reviewing their contents.

## Verification and release policy

The release-evidence workflow generates CycloneDX inventories for all three exact local runtime images and an unsigned checkout/image receipt after the security and behavior gates. See [release evidence contract](docs/RELEASE.md#release-evidence-contract); no registry publication or signed attestation is implied.

The repository is a **public, protected engineering reference**. [Main run 51579937692](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51579937692) passed all four gates at `88572f786b365572a6a6558a67c137b6706127e5` after the protected squash merge. The [active ruleset](https://github.com/Mishkaaass/high-performance-backend/rules/30421511) requires all four checks with a current base, squash pull requests, no force pushes or deletion, and no bypass actors. See [reviewed main evidence](docs/RELEASE.md#reviewed-main-evidence) and [source releases](https://github.com/Mishkaaass/high-performance-backend/releases). Linux/amd64 is the verified reference; macOS/Windows acceptance, signed image provenance and production deployment remain outside this release claim.

```bash
go test -race -shuffle=on -count=3 ./...
go vet ./...
python3 -m unittest discover -s scripts -p 'test_*.py'
```

The checked-in GitHub Actions workflow runs formatting, race/contract tests, Go checksum and vulnerability checks, secret/configuration scans, exact-image scans, real-stack integration, a correctness benchmark, browser acceptance, real k6 HTTP/gRPC scenarios, a cache outage drill and profiling. The reviewed dependency lock is now checked in. For an independent lock review:

```bash
python3 scripts/lab.py lock
```

Review `.lab/locks-*/go.mod` and `go.sum`. For a new checkout, explicitly adopt the first resolved checksum lock with `python3 scripts/lab.py lock --accept-lock`. This never replaces an existing `go.sum`. Candidate package/registry versions were selected from published releases; the Redis base is pinned to the digest observed in the local Linux build. The exact runtime images passed the referenced Linux hosted scan; new builds and other architectures still require acceptance.

[Release checklist and protected-branch gates](docs/RELEASE.md) · [Security policy](docs/SECURITY.md) · [Evidence limitations](evidence/README.md)

## License

MIT — see [LICENSE](LICENSE). Third-party dependencies and container bases retain their respective licenses.
