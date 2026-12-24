# Local CPU profile comparison — 2026-12-24

Source: operator-supplied terminal transcript, not independently acquired raw profile bytes.
The application was running in Docker on a Linux amd64 development laptop.
The benchmark client checkout was reported as `b19a655ece658301aedf206f389621f778baa46d`; the backend binary was already built before the benchmark-only changes. All three profile summaries reported backend build ID `03e6ea5ba51503258332ae5ec4c47dd0bcb390f8`. An independently verified mapping from this build ID to a source commit is not available.

One run per mode, in baseline/indexed/cached order: 1,600 offered requests, 8 clients, 100 requests/s; each captured an 8-second Go CPU profile during the workload. All 4,800 requests succeeded and no scheduler/capacity drops were reported. Cache state was not reset between experiments.

| Mode | Successful / offered | Profile duration | Sampled Go CPU time | Largest flat sample |
|---|---:|---:|---:|---|
| Baseline | 1,600 / 1,600 | 8 s | 230 ms | Syscall6: 70 ms |
| Indexed | 1,600 / 1,600 | 8 s | 330 ms | Syscall6: 120 ms |
| Cached | 1,600 / 1,600 | 8 s | 430 ms | Syscall6: 120 ms |

The baseline and indexed profiles show PostgreSQL client/pool activity; the cached profile includes Redis connection handling, JSON decoding and scheduling. These are qualitative observations of sampled backend work, not a causal attribution or a statistically reliable CPU comparison.

The profile covers only the Go process, not the PostgreSQL or Redis containers, the load generator or the host. A lower request latency does not prove lower Go CPU time or lower whole-system resource usage. Collect longer repeated profiles and per-container CPU, memory and I/O metrics under identical load before making efficiency or capacity claims. Raw profiles and binaries remain local.
