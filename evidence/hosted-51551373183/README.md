# Hosted reference acceptance — 24 December 2026

- Repository: `Mishkaaass/high-performance-backend`
- Source head: `73b4e63bd75a511430ac60009753529f340fd0cd` (PR #2)
- Workflow: [run 51551373183](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51551373183), all four jobs succeeded.
- Original artifact: [17753678425](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51551373183/artifacts/17753678425), SHA-256 of downloaded ZIP: `a3b01eb9ebd9cf6e510bbc7e83d42a81a021d1898f3f976e4c9443519efc3994`.

The seven JSON files here are the exact bytes extracted from that artifact (the browser receipt is flattened to this directory). The five PNG files under `docs/media/captures/` are the original Chromium screenshots from the same artifact. The preview GIF is a slideshow of cropped, resized screenshots of three completed experiments; it is not a continuous recording or a simulated dashboard. The quote-trace detail is a crop of the original quote-trace screenshot. Captured results were visually inspected; figures in the screenshots were not modified.

## Independently inspected outputs

- The Go closed-loop correctness report records 3,600/3,600 successful quotes with zero drops or other errors, across two rounds and three modes (8 clients, 2 visible CPUs, Go 1.27.5).
- The SQL verification receipt records 100,000 products, read-only DB role, quote/gRPC parity and a cache hit. The non-indexed plan filtered 99,999 rows and touched 1,031 shared buffer blocks (14.218 ms execution); the indexed plan touched four blocks (0.104 ms execution). Both reported zero physical shared reads, so this is a warm-buffer execution comparison, not a disk I/O benchmark.
- k6 HTTP iterations: baseline 1,500; indexed 1,501; cached 1,501. gRPC: 1,501. All four exported summaries report zero dropped iterations and failed checks.
- Browser receipt: 1,080/1,080 correct responses in the fair comparison, no page errors. The screenshot sequence also contains the hot-key and 32-client experiments and the four correct quote-source responses. The hot-key screenshot shows 120 cache hits and zero store reads for 120 cached requests; p95 is 29.00 ms cached versus 25.00 ms indexed. This illustrates why cache hit rate and latency must be evaluated separately.
- Desktop and mobile captures are genuine CI screenshots, not a claim of native macOS/Windows acceptance.

These hosted closed-loop measurements are not directly comparable to the separate operator-reported fixed-rate laptop experiment. They are not release capacity promises. Security scan conclusions refer to the source and images checked in that run; this folder contains selected runtime evidence, not a proof of absence of every vulnerability.
