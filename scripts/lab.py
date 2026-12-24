#!/usr/bin/env python3
"""Project-owned, local-only lifecycle. No cloud, global Docker prune, or volume deletion."""
import argparse
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import secrets
import shutil
import subprocess
import sys
import time
import urllib.request
import urllib.error

ROOT = Path(__file__).resolve().parents[1]
STATE = ROOT / '.lab'
PROJECT = 'perflab-' + hashlib.sha256(str(ROOT).encode()).hexdigest()[:12]
ENVFILE = STATE / 'environment'
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

OPENER = urllib.request.build_opener(urllib.request.ProxyHandler({}), NoRedirect())


def fail(message):
    raise RuntimeError(message)


def checked_path(path):
    if path.is_symlink():
        fail('Refusing a symlink in the project state: ' + path.name)


def write_new(path, text, mode=0o600):
    checked_path(path)
    fd = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, mode)
    with os.fdopen(fd, 'w', encoding='utf-8', newline='\n') as out:
        out.write(text)


def prepare():
    checked_path(STATE)
    STATE.mkdir(mode=0o700, exist_ok=True)
    if os.name == 'posix':
        STATE.chmod(0o700)
    checked_path(ENVFILE)
    acl = STATE / 'redis.acl'
    checked_path(acl)
    if ENVFILE.exists():
        values = dict(line.split('=', 1) for line in ENVFILE.read_text().splitlines() if '=' in line)
        if values.get('LAB_PROJECT') != PROJECT:
            fail('This state belongs to another checkout. Preserve it; use a fresh extracted directory.')
        required = ('LAB_DB_PASSWORD', 'LAB_APP_PASSWORD', 'LAB_REDIS_PASSWORD')
        if any(len(values.get(k, '')) != 64 or any(c not in '0123456789abcdef' for c in values[k]) for k in required):
            fail('Invalid state. Do not regenerate credentials over an existing database.')
        if not acl.is_file() or acl.read_text() != acl_text(values['LAB_REDIS_PASSWORD']):
            fail('Redis ACL differs from owned state; preserve the database and inspect local state.')
        return values
    if acl.exists() or any(STATE.iterdir()):
        # Reports/binaries may exist from native mode, but never reuse a partial credential setup.
        if acl.exists():
            fail('Partial credential state exists; inspect before proceeding.')
    values = {'LAB_PROJECT': PROJECT, **{k: secrets.token_hex(32) for k in ('LAB_DB_PASSWORD','LAB_APP_PASSWORD','LAB_REDIS_PASSWORD')}}
    write_new(ENVFILE, ''.join(f'{k}={v}\n' for k,v in values.items()))
    # Readable inside the unprivileged Redis container; parent directory is owner-only on POSIX.
    write_new(acl, acl_text(values['LAB_REDIS_PASSWORD']), 0o644)
    return values


def acl_text(password):
    return f'user default on >{password} ~perflab:v1:* -@all +get +set +ping +hello +select +client|setinfo +client|setname\n'


def env_for_docker(profile=False, rate=2000):
    env = {k:v for k,v in os.environ.items() if not (k.startswith('LAB_') or k.startswith('COMPOSE_'))}
    env['LAB_PROFILE'] = '1' if profile else '0'
    env['LAB_RATE'] = str(rate)
    return env


def call(args, env=None, capture=False, timeout=1800):
    result = subprocess.run(args, cwd=ROOT, env=env, check=True, timeout=timeout,
                            stdout=subprocess.PIPE if capture else None, text=capture)
    return result.stdout if capture else None


def docker_local(env):
    if not shutil.which('docker'):
        fail('Docker with Compose v2 is required for the full stack. See README for the Go-only option.')
    endpoint = env.get('DOCKER_HOST')
    if endpoint and not endpoint.startswith(('unix://','npipe://')):
        fail('Remote Docker endpoints are not supported; no remote resources will be touched.')
    if not endpoint or env.get('DOCKER_CONTEXT'):
        args=['docker','context','inspect']
        if env.get('DOCKER_CONTEXT'):args.append(env['DOCKER_CONTEXT'])
        endpoint = call(args+['--format','{{.Endpoints.docker.Host}}'],env,True,20).strip()
    if not endpoint.startswith(('unix://','npipe://')):
        fail('Remote Docker endpoints are not supported; no remote resources will be touched.')
    call(['docker','compose','version'],env,timeout=20)


def network_override(edge, storage):
    """Accept only small, disjoint RFC1918 IPv4 subnets; never arbitrary Compose overrides."""
    private = [ipaddress.ip_network(n) for n in ('10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16')]
    subnets = [ipaddress.ip_network(n, strict=True) for n in (edge, storage)]
    for subnet in subnets:
        if subnet.version != 4 or not 24 <= subnet.prefixlen <= 28 or not any(
                subnet.subnet_of(pool) for pool in private):
            fail('Choose an RFC1918 IPv4 subnet with prefix /24 through /28.')
    if subnets[0].overlaps(subnets[1]):
        fail('Edge and storage subnets overlap.')
    return {'networks': {name: {'ipam': {'config': [{'subnet': str(subnet)}]}}
                         for name, subnet in zip(('edge', 'storage'), subnets)}}


def compose_files():
    files = ['-f', str(ROOT/'compose.yaml')]
    path = STATE/'networks.compose.json'
    checked_path(path)
    if path.exists():
        try:
            value = json.loads(path.read_text())
            networks = value['networks']
            expected = network_override(*(networks[name]['ipam']['config'][0]['subnet']
                                          for name in ('edge', 'storage')))
            if value != expected:
                fail('Unexpected network override fields.')
        except (KeyError, TypeError, IndexError, ValueError) as exc:
            raise RuntimeError('Invalid project network override.') from exc
        files += ['-f', str(path)]
    return files


def compose_args():
    return ['docker','compose','--project-directory',str(ROOT),'--env-file',str(ENVFILE),
            '-p',PROJECT,*compose_files()]


def compose(args, env, capture=False, timeout=1800):
    return call([*compose_args(),*args],env,capture,timeout)


def configure_networks(env, edge, storage):
    """First-time configuration only; inspect but never remove existing networks."""
    if not edge or not storage:
        fail('Specify both --edge-subnet and --storage-subnet.')
    if not sys.platform.startswith('linux') or not shutil.which('ip'):
        fail('Explicit subnet preflight currently requires Linux iproute2.')
    value = network_override(edge, storage)
    path = STATE/'networks.compose.json'
    checked_path(path)
    if path.exists():
        if json.loads(path.read_text()) != value:
            fail('This checkout already has network settings; use a fresh checkout to change them.')
        compose_files()
        print('Existing project network settings unchanged.')
        return
    if compose(['ps','-a','-q'],env,True,30).strip():
        fail('Existing lab containers found; refusing to change their network configuration.')
    requested = [ipaddress.ip_network(n) for n in (edge, storage)]
    ids = call(['docker','network','ls','-q'],env,True,30).split()
    networks = json.loads(call(['docker','network','inspect',*ids],env,True,30)) if ids else []
    occupied = []
    for net in networks:
        if (net.get('Labels') or {}).get('com.docker.compose.project') == PROJECT:
            fail('Existing lab network found; refusing to change its configuration.')
        for item in net.get('IPAM',{}).get('Config') or []:
            if item.get('Subnet'):
                occupied.append((net['Name'], ipaddress.ip_network(item['Subnet'], strict=False)))
    for route in json.loads(call(['ip','-j','-4','route','show','table','all'],env,True,20)):
        dst = route.get('dst','default')
        if dst != 'default':
            occupied.append(('host route '+dst, ipaddress.ip_network(dst, strict=False)))
    for subnet in requested:
        for owner, existing in occupied:
            if existing.version == 4 and subnet.overlaps(existing):
                fail(f'{subnet} overlaps {owner} ({existing}); choose another subnet.')
    write_new(path, json.dumps(value, indent=2)+'\n')
    print('Configured only this lab:', edge, storage)
    print('No Docker networks or host settings were changed; start the lab separately.')


def json_get(path, timeout=5):
    # Fixed loopback target; disable proxy and reject redirects.
    with OPENER.open('http://127.0.0.1:18085'+path, timeout=timeout) as response:
        if response.geturl() != 'http://127.0.0.1:18085'+path:
            fail('Unexpected redirect')
        return json.load(response)


def image_ids(env):
    names = [PROJECT+'-backend:local',PROJECT+'-postgres:local',PROJECT+'-redis:local']
    return {name:call(['docker','image','inspect','--format','{{.Id}}',name],env,True,30).strip() for name in names}


def verify_images(env, expected):
    for role,suffix in [('backend','backend'),('db','postgres'),('redis','redis')]:
        cid=compose(['ps','-q',role],env,True,30).strip()
        if not cid or '\n' in cid:
            fail('Missing or ambiguous lab container: '+role)
        actual=call(['docker','inspect','--format','{{.Image}}',cid],env,True,30).strip()
        if actual != expected[PROJECT+'-'+suffix+':local']:
            fail('Running container does not match reviewed local image: '+role)


def build(env, scan=False):
    compose(['build','--pull'],env)
    ids=image_ids(env)
    if scan:
        if not shutil.which('trivy'):
            fail('Install a trusted local Trivy CLI or run the hosted security workflow. No scan bypass.')
        for digest in ids.values():
            call(['trivy','image','--image-src','docker','--scanners','vuln','--severity','CRITICAL','--exit-code','1',digest],env)
            call(['trivy','image','--image-src','docker','--scanners','vuln','--severity','HIGH','--ignore-unfixed','--exit-code','1',digest],env)
    path=STATE/'built-images.json'
    checked_path(path)
    temp=STATE/('build-'+secrets.token_hex(8)+'.json')
    write_new(temp,json.dumps({'images':ids,'scanned':scan},indent=2)+'\n')
    temp.replace(path)
    return ids


def query(env, sql):
    # Only called by fixed verification/explain routines; never accepts user SQL.
    return compose(['exec','-T','db','psql','-X','-qAt','-U','lab_admin','-d','perflab','-v','ON_ERROR_STOP=1','-c',sql],env,True,40).strip()


def plans(env):
    result={}
    for mode,predicate in [('baseline',"lower(sku) = 'sku-095000'"),('indexed',"sku = 'sku-095000'")]:
        sql='SET ROLE perf_reader; EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON) SELECT sku,name,price_cents,available FROM perf.products WHERE '+predicate+';'
        result[mode]=json.loads(query(env,sql))[0]
    return result


def walk_plan(node):
    yield node.get('Node Type','')
    for child in node.get('Plans',[]):
        yield from walk_plan(child)


def quote(mode, sku='sku-095000', quantity=3):
    result=json_get(f'/api/v1/{mode}/quote/{sku}?quantity={quantity}')
    i=int(sku[4:]); expected={'sku':sku,'name':f'Workshop product {i:06d}','price_cents':499+(i*37)%25000,'available':i%101}
    if result['product']!=expected or result['quantity']!=quantity or result['total_cents']!=expected['price_cents']*quantity or result['can_fulfill']!=(expected['available']>=quantity):
        fail('Quote mismatch: '+mode)
    return result


def verify(env):
    if json_get('/readyz')['status']!='ready': fail('Service not ready')
    before=json_get('/api/stats')
    if before['backend']!='PostgreSQL + Redis (real local stack)':fail('Not the full stack; stop native demo first.')
    for mode in ('baseline','indexed','cached'):
        quote(mode)
    if quote('cached')['source']!='cache-hit':fail('Redis warm-hit contract failed')
    after=json_get('/api/stats')
    if after['modes']['cached']['cache_hits']<=before['modes']['cached']['cache_hits']:fail('Cache counter did not increase')
    if query(env,"SELECT count(*) FROM perf.products;")!='100000':fail('Dataset mismatch')
    for role,uid in [('backend','10001'),('redis','999')]:
        cid=compose(['ps','-q',role],env,True,30).strip()
        if call(['docker','inspect','--format','{{.Config.User}}',cid],env,True,30).strip().split(':')[0]!=uid:fail('Non-root container identity mismatch: '+role)
    # PostgreSQL has a root bootstrap solely for volume initialization, then drops to UID 70.
    if compose(['exec','-T','db','sh','-c',"awk '/^Uid:/ {print $2}' /proc/1/status"],env,True,20).strip()!='70':fail('PostgreSQL did not drop startup privileges')
    if query(env,"SELECT has_table_privilege('perf_reader','perf.products','INSERT') OR has_table_privilege('perf_reader','perf.products','UPDATE') OR has_table_privilege('perf_reader','perf.products','DELETE');")!='f':fail('Read-only role contract failed')
    explain=plans(env)
    if 'Seq Scan' not in list(walk_plan(explain['baseline']['Plan'])):fail('Baseline no longer performs a sequential scan; update experiment methodology.')
    if not any('Index' in n for n in walk_plan(explain['indexed']['Plan'])):fail('Indexed plan did not use an index')
    compose(['exec','-T','backend','/backend','grpc-check'],env,timeout=20)
    for path,code in [('/debug/pprof/',404),('/api/v1/cached/quote/sku-000000',400)]:
        try:json_get(path);fail('Expected HTTP rejection: '+path)
        except urllib.error.HTTPError as error:
            if error.code!=code:raise
    receipt={'backend':after['backend'],'dataset_rows':100000,'quote_parity':True,'cache_hit':True,'read_only_role':True,'grpc_parity':True,'plans':explain}
    receipt_path=STATE/('verification-'+str(time.time_ns())+'.json');write_new(receipt_path,json.dumps(receipt,indent=2)+'\n')
    print('PASS: real SQL plan differences, read-only role, HTTP and gRPC parity, Redis hit, profile isolation')
    print('Evidence:',receipt_path)


def main():
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('command',choices=['prepare','lock','build','up','start','verify','status','stop','logs','explain','cache-drill','profile','network'])
    p.add_argument('kind',nargs='?',choices=['cpu','heap','goroutine'])
    p.add_argument('--edge-subnet',help='explicit private IPv4 subnet, /24 through /28')
    p.add_argument('--storage-subnet',help='explicit private IPv4 subnet, /24 through /28')
    p.add_argument('--accept-lock',action='store_true',help='explicitly adopt first resolved stack Go lock; never replace an existing lock')
    p.add_argument('--scan',action='store_true',help='require local Trivy before recording built images')
    p.add_argument('--require-scan',action='store_true',help='start only images with recorded passing scans')
    p.add_argument('--profile',action='store_true',help='enable pprof on container loopback, not a published port')
    p.add_argument('--rate',type=int,default=2000,help='shared request budget 1..100000')
    p.add_argument('--seconds',type=int,default=15)
    a=p.parse_args()
    if not 1<=a.rate<=100000 or not 1<=a.seconds<=30:fail('Rate or profile duration out of range')
    prepare()
    if a.command=='prepare':print('Prepared project-owned state:',STATE);return
    env=env_for_docker(a.profile,a.rate);docker_local(env)
    if a.command=='network':
        configure_networks(env,a.edge_subnet,a.storage_subnet);return
    if a.command=='lock':
        dest=STATE/('locks-'+str(time.time_ns()));dest.mkdir(mode=0o700)
        call(['docker','build','--target','lockfiles','--output','type=local,dest='+str(dest),'.'],env)
        if a.accept_lock:
            target=ROOT/'stack'/'go.sum';mod=ROOT/'stack'/'go.mod'
            checked_path(target);checked_path(mod)
            if target.exists():fail('Existing go.sum will not be overwritten; review '+str(dest))
            original=mod.read_text();resolved=(dest/'go.mod').read_text();checksums=(dest/'go.sum').read_text()
            if not checksums.strip() or not resolved.startswith('module github.com/Mishkaaass/high-performance-backend/stack'):
                fail('Invalid resolved module')
            # Save the original manifest inside ignored state before adopting the reviewed build output.
            write_new(dest/'original-go.mod',original)
            write_new(target,checksums,0o644)
            mod.write_text(resolved,encoding='utf-8')
            print('Adopted the first checksum lock from the successful candidate build. Review stack/go.mod and stack/go.sum before publishing.')
        else:print('Review generated go.mod and go.sum in',dest,'before copying into stack/. Existing files were not overwritten.')
        return
    if a.command=='build':build(env,a.scan);print('Candidate images built.');return
    if a.command in ('up','start'):
        if a.command=='up':build(env,a.scan)
        receipt=STATE/'built-images.json';checked_path(receipt)
        reviewed=json.loads(receipt.read_text());ids=image_ids(env)
        if ids!=reviewed['images'] or (a.require_scan and not reviewed['scanned']):fail('Image identity or scan gate differs; build and review again.')
        compose(['up','-d','--no-build','--pull','never','--wait','--wait-timeout','150'],env,timeout=210)
        verify_images(env,ids)
        print('READY: http://127.0.0.1:18085/ | gRPC 127.0.0.1:15051');return
    if a.command=='verify':verify(env)
    elif a.command=='status':compose(['ps'],env)
    elif a.command=='stop':compose(['stop','-t','15'],env);print('Stopped only this project. Named database volume preserved.')
    elif a.command=='logs':compose(['logs','--tail','80'],env)
    elif a.command=='explain':
        value=plans(env);out=STATE/('sql-plans-'+str(time.time_ns())+'.json');write_new(out,json.dumps(value,indent=2)+'\n')
        for mode,plan in value.items():print(mode,list(walk_plan(plan['Plan'])),'execution ms:',plan.get('Execution Time'))
        print('Full measured plan:',out)
    elif a.command=='cache-drill':
        running=compose(['ps','--status','running','--services'],env,True).splitlines()
        if 'redis' not in running or 'backend' not in running:fail('Start the full lab first; refusing to alter a previously stopped cache.')
        before=json_get('/api/stats')['modes']['cached'];compose(['stop','-t','5','redis'],env)
        try:
            q=quote('cached');after=json_get('/api/stats')['modes']['cached']
            if after['cache_errors']<=before['cache_errors'] or after['db_reads']<=before['db_reads']:fail('Cache fallback was not observed')
            print('PASS: Redis stopped; correct quote served by bounded PostgreSQL fallback:',q['source'])
        finally:compose(['start','redis'],env)
    elif a.command=='profile':
        if not a.kind:fail('Select cpu, heap or goroutine')
        output=STATE/(f'{a.kind}-'+str(time.time_ns())+'.pprof')
        # Only owned local container; no public profiler listener.
        args=[*compose_args(),'exec','-T','backend','/backend','profile',a.kind,str(a.seconds)]
        with output.open('xb') as f:subprocess.run(args,cwd=ROOT,env=env,stdout=f,check=True,timeout=45)
        print('Profile:',output)

if __name__=='__main__':
    try:main()
    except (RuntimeError, OSError, ValueError, subprocess.CalledProcessError, subprocess.TimeoutExpired) as exc:
        print('STOP:',exc,file=sys.stderr);sys.exit(1)
