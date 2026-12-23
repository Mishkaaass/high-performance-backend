# Release checklist — engineering candidate

The initial kit is not a published GitHub repository and is not a stable release. Offline root Go code has been tested; real database/cache/gRPC, module resolution, Docker builds, security scans, k6 and browser acceptance need independent verification. The authoring container has no Docker and outbound module downloads failed. Browser navigation was blocked by administrator policy; no fabricated screenshot is included.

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

- First full-stack compilation, checksum resolution and real PostgreSQL/Redis/gRPC acceptance on Linux amd64.
- Current vulnerability and image scans; Redis official digest locking; verify transitive licenses and SBOM/provenance for release artifacts.
- Real k6 fixed-rate results and profiling under workload, longer-run repeated measurement and resource evidence.
- Actual browser desktop/mobile acceptance and screenshots; verify documented macOS/Windows paths on authorized machines.
- Production-grade authentication, TLS, high availability, durable mutable inventory, distributed admission and capacity planning are outside this local lab's scope.
