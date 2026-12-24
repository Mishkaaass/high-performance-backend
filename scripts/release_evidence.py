#!/usr/bin/env python3
"""Produce unsigned CI build/acceptance receipts for exactly the scanned local images.

The existing scan-before-start gates are mandatory and unchanged. The additional
report is an inventory for review, not a replacement gate or a license approval.
No runtime container configuration, credentials, environment dump or raw profile
is written to the evidence directory. No image is pushed or exported.
"""
import hashlib
import json
import os
import platform
import re
import subprocess
import sys
from datetime import datetime, timezone
from pathlib import Path

import lab

ROLES = ('backend', 'postgres', 'redis')
IMAGE_ID = re.compile(r'sha256:[0-9a-f]{64}')
GIT_ID = re.compile(r'[0-9a-f]{40}')
INPUTS = ('Dockerfile', 'Dockerfile.postgres', 'Dockerfile.redis', 'compose.yaml',
          'go.mod', 'stack/go.mod', 'stack/go.sum', 'stack/proto/catalog.proto',
          'deploy/init.sql', 'scripts/setup-trivy.sh', '.github/workflows/ci.yml')


def sha256(path):
    return hashlib.sha256(path.read_bytes()).hexdigest()


def validate_images(receipt, current, project):
    expected = {project + '-' + role + ':local' for role in ROLES}
    if receipt.get('scanned') is not True or set(current) != expected:
        raise RuntimeError('A passing scan receipt for all three owned images is required.')
    if current != receipt.get('images') or any(not IMAGE_ID.fullmatch(v) for v in current.values()):
        raise RuntimeError('Image identity changed or is invalid.')
    return {role: current[project + '-' + role + ':local'] for role in ROLES}


def validate_sbom(data):
    if data.get('bomFormat') != 'CycloneDX' or not data.get('specVersion'):
        raise RuntimeError('Invalid CycloneDX output.')
    components = data.get('components')
    if not isinstance(components, list) or not components:
        raise RuntimeError('Empty component inventory; inspect image detection.')
    if any(not isinstance(c, dict) or not c.get('name') for c in components):
        raise RuntimeError('Invalid SBOM component.')
    return len(components)


def sanitize_inventory(data, image_id):
    """Retain package findings, not image Config/Env, paths or arbitrary metadata."""
    metadata = data.get('Metadata') or {}
    if metadata.get('ImageID') != image_id:
        raise RuntimeError('Scanner did not report the expected local image ID.')
    results = data.get('Results')
    if not isinstance(results, list) or not results:
        raise RuntimeError('Scanner did not report package targets.')
    def fields(item, allowed):
        return {key: item[key] for key in allowed if key in item}
    targets = []
    for result in results:
        targets.append({
            'class': result.get('Class', ''),
            'type': result.get('Type', ''),
            'vulnerabilities': [
                fields(v, ('VulnerabilityID', 'PkgName', 'InstalledVersion',
                           'FixedVersion', 'Severity', 'Status'))
                for v in (result.get('Vulnerabilities') or [])
            ],
            'licenses': [
                fields(lic, ('Name', 'PkgName', 'Category', 'Severity', 'Confidence'))
                for lic in (result.get('Licenses') or [])
            ],
        })
    return {'image_id': image_id, 'targets': targets}


def source_identity(env):
    def git(*args):
        return lab.call(['git', *args], env, True, 30).strip()
    if env.get('GITHUB_ACTIONS') != 'true' or env.get('GITHUB_REPOSITORY') != 'Mishkaaass/high-performance-backend':
        raise RuntimeError('Generate release evidence only in the owned GitHub Actions workflow.')
    checkout = git('rev-parse', 'HEAD')
    tree = git('rev-parse', 'HEAD^{tree}')
    if not GIT_ID.fullmatch(checkout) or not GIT_ID.fullmatch(tree) or checkout != env.get('GITHUB_SHA'):
        raise RuntimeError('Checkout does not match the workflow revision.')
    if git('status', '--porcelain', '--untracked-files=all'):
        raise RuntimeError('Tracked or unignored source changed since checkout.')
    event = env.get('GITHUB_EVENT_NAME')
    if event not in ('pull_request', 'push', 'workflow_dispatch'):
        raise RuntimeError('Unexpected workflow event.')
    identity = {'checkout_sha': checkout, 'tree_sha': tree, 'event': event,
                'repository': env['GITHUB_REPOSITORY'],
                'run_id': int(env['GITHUB_RUN_ID']),
                'run_attempt': int(env['GITHUB_RUN_ATTEMPT'])}
    if event == 'pull_request':
        pr = json.loads(Path(env['GITHUB_EVENT_PATH']).read_text())['pull_request']
        head, base = pr['head']['sha'], pr['base']['sha']
        if not GIT_ID.fullmatch(head) or not GIT_ID.fullmatch(base):
            raise RuntimeError('Invalid pull request revision.')
        # The default checkout tests the synthetic PR merge commit, not a
        # byte-for-byte standalone checkout of the PR head. Shallow history
        # still contains parent IDs in the raw commit object.
        parents = [line.split()[1] for line in git('cat-file', '-p', checkout).split('\n\n', 1)[0].splitlines()
                   if line.startswith('parent ')]
        if parents != [base, head]:
            raise RuntimeError('PR merge commit does not match event base/head.')
        identity.update(pr_number=int(pr['number']), pr_head_sha=head, pr_base_sha=base)
    return identity


def write_json(path, data):
    lab.write_new(path, json.dumps(data, indent=2, sort_keys=True) + '\n')


def main():
    env = lab.env_for_docker(profile=True, rate=100000)
    source = source_identity(env)
    lab.checked_path(lab.STATE)
    receipt_path = lab.STATE / 'built-images.json'
    lab.checked_path(receipt_path)
    receipt = json.loads(receipt_path.read_text())
    lab.prepare()
    lab.docker_local(env)
    current = lab.image_ids(env)
    images = validate_images(receipt, current, lab.PROJECT)
    lab.verify_images(env, current)

    out = lab.STATE / 'release-evidence'
    lab.checked_path(out)
    out.mkdir(mode=0o700)
    reports = []
    for role, image_id in images.items():
        sbom_path = out / (role + '.cdx.json')
        # Generate the package inventory from the exact local image ID,
        # rather than a mutable tag or remote registry lookup.
        lab.call(['trivy', 'image', '--image-src', 'docker', '--format',
                  'cyclonedx', '--output', str(sbom_path), image_id], env)
        count = validate_sbom(json.loads(sbom_path.read_text()))

        # Existing critical/fixable-high gates already succeeded on these
        # IDs. This additional report retains findings at every severity,
        # including unfixed high findings, for independent release review.
        raw = lab.call(['trivy', 'image', '--image-src', 'docker', '--scanners',
                        'vuln,license', '--format', 'json', '--exit-code', '0',
                        image_id], env, True, 600)
        inventory = sanitize_inventory(json.loads(raw), image_id)
        inv_path = out / (role + '.inventory.json')
        write_json(inv_path, inventory)
        reports.append({'role': role, 'image_id': image_id, 'components': count,
                        'sbom': sbom_path.name, 'inventory': inv_path.name,
                        'sbom_sha256': sha256(sbom_path),
                        'inventory_sha256': sha256(inv_path)})
        print(f'PASS: {role} — {count} detected components, exact local image ID')

    # Fail if any tested container or image changed during collection.
    if lab.image_ids(env) != current:
        raise RuntimeError('Image identity changed during evidence generation.')
    lab.verify_images(env, current)
    if source_identity(env) != source:
        raise RuntimeError('Source identity changed during evidence generation.')
    write_json(out / 'receipt.json', {
        'schema': 1,
        'kind': 'unsigned CI build and acceptance receipt',
        'created_at': datetime.now(timezone.utc).isoformat(),
        'source': source,
        'runner': {'os': platform.system(), 'architecture': platform.machine()},
        'tools': {
            'trivy': lab.call(['trivy', '--version'], env, True, 30).strip(),
            'docker_server': lab.call(['docker', 'version', '--format', '{{.Server.Version}}'], env, True, 30).strip(),
            'go': lab.call(['go', 'version'], env, True, 30).strip(),
        },
        'input_sha256': {name: sha256(lab.ROOT / name) for name in INPUTS},
        'scan_receipt_sha256': sha256(receipt_path),
        'required_image_scan_policy': ['all CRITICAL', 'fixable HIGH'],
        'images': reports,
        'limitations': [
            'Local image configuration IDs are not registry manifest digests.',
            'Unsigned receipt is not a signed SLSA attestation.',
            'Inventory is limited to components detected by Trivy; license review remains manual.',
            'This receipt does not claim deterministic rebuilds or production capacity.',
        ],
    })
    print('PASS: exact-source and image evidence, all three SBOMs and review inventories')


if __name__ == '__main__':
    try:
        main()
    except (RuntimeError, OSError, ValueError, KeyError, TypeError,
            subprocess.CalledProcessError, subprocess.TimeoutExpired) as exc:
        print('STOP:', exc, file=sys.stderr)
        sys.exit(1)
