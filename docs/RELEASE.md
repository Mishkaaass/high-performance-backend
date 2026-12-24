# Release checklist — public engineering reference

The project began as a private candidate at `Mishkaaass/high-performance-backend`. On 24 December 2026, all four checks passed at PR #1 head `c47e29c00570ad7fb0a704ebe40825e43b786a0a` ([run 51544543113](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51544543113)). Local Linux amd64 runtime, 5,400-request fixed-rate comparison and CPU profiling were also reported successful. See [evidence provenance](../evidence/README.md).

The original authoring environment could not run Docker or browser acceptance; the later local and hosted environments supplied the missing runtime verification. The initial private repository did not support rulesets on its account plan. The owner explicitly authorized public visibility on 24 December 2026; the repository is now public with active strict protection. Passing checks alone do not authorize cloud deployment or paid services.

The combined guided-workshop candidate (PR #2 head `73b4e63bd75a511430ac60009753529f340fd0cd`) subsequently passed all four checks in [run 51551373183](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51551373183). Its browser captures and selected raw runtime receipts were downloaded and reviewed; see [retained evidence](../evidence/hosted-51551373183/README.md). This is historical PR evidence, separate from the later exact-main acceptance.

The subsequent media-only candidate at `4a28cb4d8d434a82ff116c5694f35bce2f73bc3e` also passed all four gates ([run 51566734699](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51566734699)). The next revision added the release-evidence step and passed all four checks in [run 51572287663](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51572287663).

## Reviewed main evidence

PR #1 was closed as superseded by PR #2. PR #2 was squash-merged under [ruleset 30421511](https://github.com/Mishkaaass/high-performance-backend/rules/30421511), with no bypass actors and all four checks required. [Main run 51579937692](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51579937692) passed all four checks on `88572f786b365572a6a6558a67c137b6706127e5`. Its tree is `e21dd11e72592868170ebcc8b0c097f853bde6a5`, identical to the reviewed PR head tree.

The downloaded [release-evidence artifact 17766995032](https://github.com/Mishkaaass/high-performance-backend/actions/runs/51579937692/artifacts/17766995032) had SHA-256 `db741414ee7c2e5b9790e2712c2ee2ea4dfba6eb30fe604852d3644f4856d9b1`, matching GitHub's digest. Its receipt identifies the exact main push revision and the three tested local images; the six SBOM/inventory hashes matched the receipt. The component inventories contain 18 backend, 55 PostgreSQL and 24 Redis entries (not necessarily unique across images); no vulnerabilities were listed in those three reports. This is revision- and scanner-specific, not proof of universal security. License output includes GPL/LGPL and other terms for OS packages; license detection is incomplete and redistribution requires separate review.

The first release is intended to be **source only**, with checked-in documentation, workshop media and reference evidence. Publish a version tag only from a protected exact-main revision whose four checks pass, and attach its matching verified release-evidence archive. Do not distribute prebuilt third-party images or claim signed provenance. Refer to the repository [Releases page](https://github.com/Mishkaaass/high-performance-backend/releases) for published versions. Future documentation revisions still require normal pull-request and main acceptance.

## Release evidence contract

After the existing runtime, security, browser, k6, cache-outage and profile checks succeed, the hosted integration job generates a CycloneDX SBOM for each exact local image ID (backend, PostgreSQL and Redis). It verifies the passing image-scan receipt and checks that the running containers still use those images before and after collection. A separate report retains detected vulnerabilities at all severities, including unfixed HIGH findings, and detected license fields, without exporting raw image configuration or runtime environment variables. The original critical and fixable-high blocking scans remain unchanged.

The `perflab-release-evidence` artifact contains three SBOMs, three filtered review inventories and a receipt with the actual checkout SHA/tree, PR base/head when applicable, workflow run/attempt, image configuration IDs, tool versions and SHA-256 hashes. For pull requests, the receipt identifies the GitHub synthetic merge checkout rather than pretending to test an unrelated source tree. See [Trivy SBOM documentation](https://trivy.dev/docs/latest/supply-chain/sbom/). Review the artifact and all unfixed HIGH and license findings before release. No images are published. The receipt is unsigned and is not a SLSA attestation or a registry manifest digest; signed provenance for any later published image must refer to that published digest.

## Initial creation procedure (historical; do not recreate this repository)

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

- Keep the active strict required-status ruleset without bypass. Recheck every exact main revision and release target.
- The guided-workshop and exact-main release artifacts have been reviewed; keep fresh vulnerability scans, attach the matching unsigned receipt and SBOMs to source releases, and review transitive licenses before any binary or image redistribution. Signed provenance for published images, if any, remains separate. Redis is pinned to the observed base digest.
- Extend the short fixed-rate and CPU profiling experiments to longer repeated runs, controlled cold/warm state and whole-stack resource evidence.
- Actual Linux Chromium desktop/mobile screenshots have been inspected. Verify documented macOS/Windows paths on authorized machines.
- Production-grade authentication, TLS, high availability, durable mutable inventory, distributed admission and capacity planning are outside this local lab's scope.
