# Performance methodology

## Measurements are not interchangeable

- **Latency** measures a request's elapsed time. p95 means 95% of successful observations are at or below the reported value. The browser/CLI use actual successful response observations; server p95 is an upper histogram-bucket bound. Failed/rejected requests are accounted separately; never infer an SLA from success-only percentiles.
- **Throughput / goodput** is successful, validated requests per elapsed second. Offered rate, admitted work, failures and dropped offers are different. A fast 429 is not a successful quote.
- **Closed loop** sends the next operation when a worker is free, which can under-sample slow periods. Use a constant arrival rate to examine behavior under a fixed offered load. The Go client reserves at most one in-flight or dispatched job per logical client. It reports SchedulerDropped (offer more than one interval late) and CapacityDropped (all client slots reserved) separately; both count in Dropped and fail the default benchmark. Latencies include the bounded dispatch-to-worker scheduling delay, not the time before an offer is dispatched. Historical memory-mode evidence predates the split counters and uses HTTP request timing; retain it unchanged and do not pool the two measurement definitions. The full-stack report from 24 December uses dispatch-inclusive latency and split counters.
- **k6** constant-arrival-rate tests use bounded VUs and fail checks, HTTP errors and dropped iterations. Increase rate gradually on an approved local lab; never use the scripts to load-test a third-party service.

## Fair experiment controls

Same deterministic key sequence (80% hot 32-key set, 20% spread), quantities, API contract, dataset, machine, resource limits, run length and client count. Record warm/cold cache and DB-buffer state. Rotate mode order, repeat, keep all outcomes, and use a clean dedicated environment. For peak throughput use longer runs with measured CPU and memory; for saturation curves use fixed offered load. Use a separate approved load generator for production studies to avoid client CPU contention. This kit deliberately keeps its targets loopback-only.

## Before a release

Run actual PostgreSQL/Redis acceptance, inspect SQL plan and database pool behavior, verify cache fallback and gRPC response parity, run k6 for all modes, capture profiles under load, and retain raw receipts with exact revision and image IDs. Add cold-cache, warm-cache and failure runs; assess confidence intervals across repeats and quantify errors/drops. Do not require an arbitrary absolute latency threshold on shared hosted runners. Correctness and security are hard gates; reference hardware performance comparisons are evidence, not a fabricated universal SLO.

## Interpreting the local full-stack reference

At a fixed 100 requests/s, the measured p95 improved from 30.481 ms (baseline) to 1.204 ms (indexed) and 1.121 ms (cached). The cache avoided 1,696 of 1,800 store reads compared with indexed. The first cached round had higher p95 than its indexed counterpart, and rounds two and three reused warm keys. The separate Go CPU profiles sampled only the application process. Measure database and cache CPU and memory as well, repeat with controlled cache state, and do not interpret a short latency result as a throughput multiplier. See [numeric evidence](../evidence/full-stack-http-fixed-rate-2026-12-24.json) and [profile notes](../evidence/full-stack-cpu-profile-2026-12-24.md).
