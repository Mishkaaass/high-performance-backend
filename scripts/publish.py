#!/usr/bin/env python3
"""Create ONLY a new private Mishkaaass/high-performance-backend repository after explicit approval."""
import argparse
import os
from pathlib import Path
import shutil
import subprocess
import sys
ROOT=Path(__file__).resolve().parents[1]
REPO='Mishkaaass/high-performance-backend'

def run(args,capture=False):
    # Do not echo credential values or alter GitHub auth/global Git config.
    r=subprocess.run(args,cwd=ROOT,check=True,stdout=subprocess.PIPE if capture else None,text=capture)
    return r.stdout.strip() if capture else None

def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('--apply',action='store_true',help='explicitly authorize new private repository and first push')
    p.add_argument('--prepare-lock',action='store_true',help='resolve first dependency lock via local Docker before publishing')
    a=p.parse_args()
    print('Target:',REPO,'| PRIVATE | no releases, cloud deployment or existing repository changes')
    if not a.apply:
        print('Dry run only. Add --apply to authorize creation.');return
    for tool in ('git','gh'):
        if not shutil.which(tool):raise RuntimeError(tool+' is required')
    login=run(['gh','api','user','--jq','.login'],True)
    if login!='Mishkaaass':raise RuntimeError('Active GitHub account is not Mishkaaass. No changes made.')
    # Refuse any existing Git checkout, including a containing repo. Creation-only helper.
    result=subprocess.run(['git','rev-parse','--show-toplevel'],cwd=ROOT,capture_output=True,text=True)
    if result.returncode==0 or (ROOT/'.git').exists():raise RuntimeError('Existing Git checkout detected; use normal reviewed Git workflow instead.')
    if not (ROOT/'stack/go.sum').is_file():
        if not a.prepare_lock:raise RuntimeError('No checksum lock. Run scripts/lab.py lock --accept-lock, or explicitly use --prepare-lock.')
        run([sys.executable,'scripts/lab.py','lock','--accept-lock'])
    if not (ROOT/'stack/go.sum').is_file():raise RuntimeError('Lock resolution failed')
    # Check identity before local git init; no global identity changes.
    for field in ('user.name','user.email'):
        result=subprocess.run(['git','config','--get',field],cwd=ROOT,capture_output=True,text=True)
        if result.returncode or not result.stdout.strip():raise RuntimeError('Existing Git author identity is required: '+field)
    run(['git','init','-b','main'])
    # Stage only the reviewed kit paths, never arbitrary files added to the folder.
    allowed=(ROOT/'PACKAGE-FILES.txt').read_text().splitlines()+['stack/go.sum']
    if len(set(allowed))!=len(allowed):raise RuntimeError('Duplicate kit path')
    for name in allowed:
        target=ROOT/name
        if Path(name).is_absolute() or '..' in Path(name).parts or not target.is_file() or target.is_symlink() or not target.resolve().is_relative_to(ROOT):
            raise RuntimeError('Unexpected kit path: '+name)
    run(['git','add','--',*allowed])
    paths=run(['git','diff','--cached','--name-only','-z'],True).split('\0')
    for name in paths:
        if not name:continue
        if name.startswith('.lab/') or '/.env' in '/'+name or name.endswith(('.pprof','.prof','.pem','.key','.p12')):
            raise RuntimeError('Unexpected private artifact staged; review manually: '+name)
    run(['git','diff','--cached','--check'])
    run(['git','commit','-m','Initial performance engineering lab candidate'])
    # gh repo create fails if the name already exists. No force pushes or changes to another repository.
    run(['gh','repo','create',REPO,'--private','--description','Hands-on Go performance engineering lab: PostgreSQL, Redis, gRPC, k6 and profiling.','--source','.','--remote','origin','--push'])
    print('Private candidate created. Review GitHub Actions and branch protection before public release: https://github.com/'+REPO)

if __name__=='__main__':
    try:main()
    except (RuntimeError,OSError,subprocess.CalledProcessError) as e:print('STOP:',e,file=sys.stderr);sys.exit(1)
