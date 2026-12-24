# Evidence provenance

The original memory-mode files are actual outputs from the Go-only memory path in the authoring Linux amd64 environment (Go 1.23.2, five visible logical CPUs). They are deliberately **not** a database/Redis, k6, production or cloud benchmark. Results were captured during initial candidate development before final documentation and UI edits. All tested quote semantics and algorithms were the same; final source must receive its own release evidence.

- `memory-microbench.txt`: `go test ./catalog -run '^$' -bench '^BenchmarkMemoryLookup$' -benchmem -benchtime=300ms -count=3`.
- `memory-http-closed-loop.json`: local `demo -rate 100000 -burst 4096`; `bench -n 600 -workers 8 -rps 0 -repeats 3`. 5,400 successful offers; 0 dropped, rejected or incorrect. Short closed-loop runs on the same host are not peak server capacity measurements.
- `memory-http-fixed-rate.json`: same server; `bench -n 400 -workers 8 -rps 200 -repeats 2 -allow-errors`. Offered requests with scheduling/worker drops are retained. Compare only with explicit error/dropped counts; no fixed-rate success claim is made for all offers.
- `memory-profile-top.txt`: actual `go tool pprof -top` from the linear-scan memory microbenchmark. Only the text summary is retained; raw profiles and binaries are excluded.
- `offline-verification.txt`: actual offline source/race tests, static analysis, Python launcher tests and JavaScript syntax check. Not hosted CI evidence.

Browser automation navigation was blocked by the environment's administrator policy. No browser screenshot or acceptance receipt was invented. The real-stack workflow includes an actual browser acceptance script and will capture desktop/mobile evidence after runtime gates pass. That was the initial authoring limitation; subsequent Linux local and hosted verification succeeded.

## Full-stack evidence (24 December 2026)

- [HTTP fixed-rate JSON](full-stack-http-fixed-rate-2026-12-24.json): numeric values transcribed from the operator's complete pasted benchmark JSON, not a byte-for-byte copy of the original file. Client checkout `b19a655ece658301aedf206f389621f778baa46d`, Go 1.26.8, Linux amd64, 8 visible logical CPUs; 5,400 / 5,400 correct replies, no drops. Backend was built earlier; an exact runtime image receipt was not supplied alongside this report. Cache state was not reset between rounds. Only the numeric report is retained, not local paths, credentials or host configuration.
- [CPU profile comparison](full-stack-cpu-profile-2026-12-24.md): operator-reported summaries, 4,800 / 4,800 correct replies, no drops. No raw binary profiles.
- [Hosted run](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51544543113) and [measured artifact](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51544543113/artifacts/17751523846): four successful checks at exact code revision `c47e29c00570ad7fb0a704ebe40825e43b786a0a`. Artifact metadata verified; individual artifact contents have not been independently downloaded or visually inspected.

Do not pool memory-only and full-stack measurements or infer production capacity. Read [release gates](../docs/RELEASE.md).

## Guided workshop reference

The later [hosted run 51551373183](hosted-51551373183/README.md) was downloaded and its selected numeric reports and screenshots were independently inspected. The permanent screenshot montage and raw captures are under `docs/media/`. This evidence refers to the exact PR #2 source head, not an untested subsequent revision.

## Protected main acceptance

[Run 51579937692](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51579937692) passed all four gates after the public protected merge, on main `88572f786b365572a6a6558a67c137b6706127e5`. The [exact-main release-evidence artifact](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51579937692/artifacts/17766995032) was downloaded; its ZIP and all six report hashes were checked, and the receipt identifies that main revision. See [review and limitations](../docs/RELEASE.md#reviewed-main-evidence). Subsequent commits require their own acceptance.
