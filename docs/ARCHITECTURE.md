# Architecture and engineering decisions

The workload is a synthetic immutable inventory/catalog. A quote is `unit price × quantity` plus a stock availability decision; it never reserves stock or creates orders. One HTTP and one generated protobuf gRPC entry point call the same domain service. Price uses integer cents, quantity is limited to 1–100, SKU must be a known-shaped lowercase `sku-000001` through `sku-100000`. Business output is checked against a deterministic seed formula, not merely compared to another possibly wrong path.

| Layer | Implementation | Reason |
|---|---|---|
| Contract | `catalog/service.go` | One domain result; transport and storage details kept outside |
| Offline | `catalog/memory.go` | Dependency-free reproducible exercise; explicitly not a DB emulator |
| Real store | `stack/cmd/backend/adapters.go`, `deploy/init.sql` | pgx pool, exact parameterized predicates, SQL index, restricted role |
| Cache | Redis JSON value, `perflab:v1:` namespace, TTL | No repeated DB work for hot immutable products; finite memory |
| Coalescing | Map of active fills and closed completion channels | One leader per cold key; followers may cancel; map bounded by admission |
| Backpressure | Shared token bucket, 64 service slots, 16 DB slots | Reject excess work before building unbounded queues |
| Measurements | `catalog/metrics.go`, browser, `cmd/bench` | Fixed metric cardinality and explicit error accounting |
| Transport | `webui/server.go`, `stack/proto/catalog.proto` | HTTP and protobuf RPC, same service contract |
| Lifecycle | `scripts/lab.py` | Local project ownership, credentials, image identity checks, safe stop |

## Request lifecycle

1. Validate mode, SKU and quantity. Reject invalid input before backend work.
2. Consume a token from the shared monotonic token bucket. Return HTTP 429 or gRPC ResourceExhausted when exhausted.
3. Acquire a bounded service slot without waiting in an unbounded queue; reject saturation with HTTP 503.
4. Establish a request deadline of at most two seconds; preserve caller cancellation.
5. Baseline/Indexed acquire a database slot and perform the chosen query. Cached tries Redis with a 100ms child budget, checks a per-key flight and rechecks Redis before fetching through the indexed path. If Redis fails, it records the error and falls back to bounded database access. The leader's deadline also bounds its followers; cancellation can fail the shared fill and later requests may retry. No goroutine is launched per cache miss.
6. Return validated integer-price quote and source; release slots and record outcome. Error strings do not expose credentials or SQL internals.

A token bucket is an average rate + finite burst control, not a per-user quota. This is one process; a distributed production system needs a coordinated limit, identity-based fairness, trusted ingress, TLS, resource and connection protection, and a cache invalidation/versioning policy for mutable data. The lab intentionally avoids misrepresenting those production concerns as solved.

The `lower(sku)` query illustrates a common query shape mistake. The same table has an ordinary primary-key index; the optimized path normalizes input and uses `sku = $1`. PostgreSQL chooses its actual plans, so acceptance inspects measured EXPLAIN nodes and refuses to call the experiment a scan/index comparison if plans change. A functional index could also optimize the first query; try that later in a disposable separate branch, not by mutating the verified lab's owned data.
