# Evidence provenance

The included files are actual outputs from the Go-only memory path in the authoring Linux amd64 environment (Go 1.23.2, five visible logical CPUs). They are deliberately **not** a database/Redis, k6, production or cloud benchmark. Results were captured during initial candidate development before final documentation and UI edits. All tested quote semantics and algorithms were the same; final source must receive its own release evidence.

- `memory-microbench.txt`: `go test ./catalog -run '^$' -bench '^BenchmarkMemoryLookup$' -benchmem -benchtime=300ms -count=3`.
- `memory-http-closed-loop.json`: local `demo -rate 100000 -burst 4096`; `bench -n 600 -workers 8 -rps 0 -repeats 3`. 5,400 successful offers; 0 dropped, rejected or incorrect. Short closed-loop runs on the same host are not peak server capacity measurements.
- `memory-http-fixed-rate.json`: same server; `bench -n 400 -workers 8 -rps 200 -repeats 2 -allow-errors`. Offered requests with scheduling/worker drops are retained. Compare only with explicit error/dropped counts; no fixed-rate success claim is made for all offers.
- `memory-profile-top.txt`: actual `go tool pprof -top` from the linear-scan memory microbenchmark. Only the text summary is retained; raw profiles and binaries are excluded.
- `offline-verification.txt`: actual offline source/race tests, static analysis, Python launcher tests and JavaScript syntax check. Not hosted CI evidence.

Browser automation navigation was blocked by the environment's administrator policy. No browser screenshot or acceptance receipt was invented. The real-stack workflow includes an actual browser acceptance script and will capture desktop/mobile evidence after runtime gates pass. Docker, third-party module compilation, gRPC, Redis/PostgreSQL runtime, k6 and all network-dependent security scans are pending. Read [release gates](../docs/RELEASE.md).
