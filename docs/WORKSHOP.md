# Operator workshop

## 1. Start with the contract

Open the UI. First select **Inspect one quote** to examine four real replies for one SKU, including a repeated cached lookup. Choose **Fair comparison**. Run the smallest comparison with 1 client, then increase to 8. Predict whether indexed lookup reduces latency. Compare all three paths. Inspect counts; a faster incorrect response does not count.

In the full stack, run `python3 scripts/lab.py explain`. Inspect the actual JSON file, especially Node Type, Actual Rows, Shared Hit Blocks, Shared Read Blocks, Planning Time and Execution Time. A fast plan with warm buffers is not an I/O benchmark. PostgreSQL's buffer cache and Redis are distinct layers.

## 2. Measure cache reuse

Run the same workload twice within the 120-second TTL. Compare cache hits, misses and DB reads. Choose **Repeated hot key** for a one-SKU workload. The new measurement-window table excludes this run's warm-up when request/outcome deltas reconcile; the separate live counters are lifetime totals. Other clients can still contaminate the window. Use a quiet lab and retain CLI reports. Don't assume a lower p95 if cache serialization and network RTT outweigh an already-fast query. The dataset is immutable and cache entries use a versioned namespace; writes would require a separate invalidation and consistency design.

## 3. Examine overload

Choose **Capacity exploration** for a bounded 32-client closed-loop experiment. Rejections are not guaranteed on every host. For a visible rate-budget drill, in native mode stop your own demo and start `go run ./cmd/demo -rate 40 -burst 10`. Use a small browser run with 8 clients. Observe 429 and 503 if present. These mean different things: token budget vs capacity. For a fixed offered rate use the CLI with `-rps 100 -workers 8 -allow-errors`; warm-up itself must succeed, so if the CLI refuses a low-rate warmup, use the browser or start with a larger burst. Do not treat an overloaded run as a successful performance claim. Increase capacity one change at a time.

## 4. Cold-key coalescing

Run `go test -race ./catalog -run TestColdKeyCoalesces -count=10`. It synchronizes concurrent requests behind one store read and verifies shared outcomes. Use a fresh synthetic key in the running cache to inspect `coalesced` during concurrent misses; a zero count can mean fills complete before other requests arrive. There is no artificial server sleep in runtime measurements.

## 5. Outage and recovery

Full stack only: `python3 scripts/lab.py cache-drill`. This explicitly stops only the owned Redis service, requests a correct quote, verifies increased cache errors and DB reads, and restarts Redis in a `finally` block. It does not stop the database or touch other projects. Re-run verification after Redis is healthy. Consider what happens if PostgreSQL also fails: health is separate from readiness, and the service fails closed rather than returning fabricated product data.

## 6. Profile and explain

Use the README profile commands while a baseline workload runs, then repeat with indexed mode. Inspect `go tool pprof -top` output and actual CPU, allocation and goroutine profiles. A profile samples work; short/idle runs may contain few samples. For a pure in-memory hotspot, `go test ./catalog -run '^$' -bench 'BenchmarkMemoryLookup/scan' -cpuprofile scan.pprof` is a targeted microbenchmark. Compare algorithms at the same contract. Do not combine numbers from different hosts into one speedup claim.

## 7. Test protocols

Run the real-stack verifier for HTTP/gRPC parity, then the k6 scripts at the same offered rate. gRPC includes connection establishment per VU and protobuf encoding; HTTP includes JSON and transport/client behavior. Use warm-up, repeated runs and record the exact transport. Neither protocol is universally faster.

## 8. Explain the result like an engineer

Write a short report with hypothesis, hardware, revision, workload, warm-up, offered rate, successful goodput, error counts, latency quantiles, SQL plan, cache behavior, profile hotspots and remaining constraints. Do not cherry-pick a run or publish a benchmark without its raw evidence.
