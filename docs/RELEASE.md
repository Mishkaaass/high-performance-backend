# Release checklist — engineering candidate

The private candidate exists at `Mishkaaass/high-performance-backend`; it is not a stable release. On 24 December 2026, all four checks passed at PR #1 head `c47e29c00570ad7fb0a704ebe40825e43b786a0a` ([run 51544543113](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51544543113)). Local Linux amd64 runtime, 5,400-request fixed-rate comparison and CPU profiling were also reported successful. See [evidence provenance](../evidence/README.md).

The original authoring environment could not run Docker or browser acceptance; the later local and hosted environments supplied the missing runtime verification. The repository remains private; at this review GitHub returned HTTP 403 for repository rulesets because the current account plan does not support that feature for this private repository. No publication, paid upgrade, protection bypass or stable tag is authorized by the passing checks alone.

The combined guided-workshop candidate (PR #2 head `73b4e63bd75a511430ac60009753529f340fd0cd`) subsequently passed all four checks in [run 51551373183](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51551373183). Its browser captures and selected raw runtime receipts were downloaded and reviewed; see [retained evidence](../evidence/hosted-51551373183/README.md). The main branch remains unprotected and unchanged. Publication and final exact-main verification are still required.

The subsequent media-only candidate at `4a28cb4d8d434a82ff116c5694f35bce2f73bc3e` also passed all four gates ([run 51566734699](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51566734699)). The next revision adds an independent release-evidence step; its new outputs must be verified, not inferred from this earlier green run.

## Release evidence contract

After the existing runtime, security, browser, k6, cache-outage and profile checks succeed, the hosted integration job generates a CycloneDX SBOM for each exact local image ID (backend, PostgreSQL and Redis). It verifies the passing image-scan receipt and checks that the running containers still use those images before and after collection. A separate report retains detected vulnerabilities at all severities, including unfixed HIGH findings, and detected license fields, without exporting raw image configuration or runtime environment variables. The original critical and fixable-high blocking scans remain unchanged.

The `perflab-release-evidence` artifact contains three SBOMs, three filtered review inventories and a receipt with the actual checkout SHA/tree, PR base/head when applicable, workflow run/attempt, image configuration IDs, tool versions and SHA-256 hashes. For pull requests, the receipt identifies the GitHub synthetic merge checkout rather than pretending to test an unrelated source tree. See [Trivy SBOM documentation](https://trivy.dev/docs/latest/supply-chain/sbom/). Review the artifact and all unfixed HIGH and license findings before release. No images are published. The receipt is unsigned and is not a SLSA attestation or a registry manifest digest; signed provenance for any later published image must refer to that published digest.

## First private candidate

1. Review this source and run the offline tests. Run `python3 scripts/lab.py lock` to resolve the actual Go graph in an approved Docker environment. Inspect the resolved manifest and checksums. `lock --accept-lock` adopts the first lock only; no existing checksum lock is overwritten. Verify official image digests for the chosen architecture and pin the Redis base before stable release. Go and PostgreSQL base digests were reused from independently verified portfolio builds, but this new composition needs fresh acceptance. Do not infer current vulnerability status from old runs.
2. Run `python3 scripts/publish.py` for a dry run. With an authorized GitHub CLI login and explicit approval, `python3 scripts/publish.py --apply --prepare-lock` creates only `Mishkaaass/high-performance-backend` as a new **private** repository after generating the first lock if needed. The helper refuses an existing checkout, the wrong account or an unreviewed lock. Review GitHub-hosted Actions minutes/plan limits before enabling usage; no paid service or cloud workload is required. If the repo already exists, stop; never overwrite it or force-push.
3. Verify the exact first main revision and all four workflow checks:
   - Source quality and concurrency
   - Dependency integrity and vulnerabilities
   - Secret and configuration security
   - Real runtime and performance acceptance
4. Run the actual local Linux reference and retain the verification receipt, SQL plans, k6 results, CPU/heap samples and browser screenshots from the exact revision. Review output for secrets. Hosted evidence should correspond to current commit and actual image identities. No fake screenshots or generated performance numbers.
5. Configure active strict required-status branch protection with no bypass using the four actual check names. On a private repo, verify available plan features before claiming protection. All future changes use a reviewed pull request; do not alter tests to bypass a failure.
6. Resolve any runtime/security failures, re-run every required check, verify current main and compare independent reference results. Confirm no open PRs or unresolved security failures. Only after explicit review and authorization make the repository public, publish a new stable tag and add the project to the GitHub profile. Do not rewrite existing releases or automatically deploy to AWS. No cloud billing is authorized by this kit.

## Known open items

- Establish strict required-status branch protection without bypass; land the reviewed changes and verify the exact main revision. The private account-plan restriction is still open.
- The guided-workshop artifact has been reviewed; retain current vulnerability scans and review transitive licenses. Review the new exact-image SBOMs and unsigned acceptance receipt; attach verified evidence to any release artifacts. Signed provenance for published images, if any, remains separate. Redis is now pinned to the observed base digest.
- Extend the short fixed-rate and CPU profiling experiments to longer repeated runs, controlled cold/warm state and whole-stack resource evidence.
- Actual Linux Chromium desktop/mobile screenshots have been inspected. Verify documented macOS/Windows paths on authorized machines.
- Production-grade authentication, TLS, high availability, durable mutable inventory, distributed admission and capacity planning are outside this local lab's scope.
