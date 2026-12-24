'use strict';
const byId=id=>document.getElementById(id), modes=['baseline','indexed','cached'];
let controller=null, sequence=0;
const scenarios = {
    compare: {count:'360',workers:'8',note:'Compare the same mixed hot/spread workload on all three paths. Predict which path will have the lowest p95.'},
    hot: {count:'120',workers:'8',note:'Every request reads one SKU. Warm-up is excluded; compare cache hits and store reads, not just latency.'},
    pressure: {count:'360',workers:'32',note:'Explore bounded closed-loop concurrency. 429 means rate budget; 503 can mean capacity or backend failure. Rejections are not guaranteed. Not a peak-capacity claim.'}
};
byId('scenario').addEventListener('change',()=>{
    const p=scenarios[byId('scenario').value];
    byId('count').value=p.count;byId('workers').value=p.workers;byId('scenario-note').textContent=p.note;
});
function setBusy(busy){
    for(const id of ['scenario','count','workers','run','trace-run'])byId(id).disabled=busy;
    byId('stop').disabled=!busy;
}
async function snapshot(signal){
    try{const r=await fetch('/api/stats',{signal,cache:'no-store'});return r.ok?await r.json():null}
    catch(e){if(signal.aborted)throw e;return null}
}
function windowDelta(before,after,mode,n,success,errors){
    if(!before||!after||before.backend!==after.backend)return null;
    const a=before.modes?.[mode],b=after.modes?.[mode],d={};
    if(!a||!b)return null;
    for(const k of ['requests','ok','rate_limited','busy','failed','db_reads','cache_hits','cache_misses','coalesced','cache_errors']){
        if(!Number.isSafeInteger(a[k])||!Number.isSafeInteger(b[k])||b[k]<a[k])return null;
        d[k]=b[k]-a[k];
    }
    if(d.requests!==n||d.ok!==success||d.rate_limited!==errors[429]||d.busy+d.failed!==errors[503]+errors.other)return null;
    return d;
}
function finding(results){
    if(results.length!==3||results.some(r=>r.success!==r.n))return 'Inspect rejected and incorrect requests. No equivalent-success speedup is claimed.';
    const b=results.find(r=>r.mode==='baseline'),i=results.find(r=>r.mode==='indexed'),c=results.find(r=>r.mode==='cached');
    let message='All measured responses were correct. P95: baseline '+fmt(b.p95)+' ms; indexed '+fmt(i.p95)+' ms; cached '+fmt(c.p95)+' ms.';
    if(i.p95>0&&c.p95>0)message+=' Baseline/indexed ratio: '+fmt(b.p95/i.p95)+'×; baseline/cached: '+fmt(b.p95/c.p95)+'×.';
    if(i.delta&&c.delta&&i.delta.db_reads>0)message+=' Store-read reduction vs indexed: '+fmt(100*(1-c.delta.db_reads/i.delta.db_reads))+'%.';
    else message+=' Store-read attribution unavailable for this window.';
    return message+' Same request count, closed-loop clients; not a capacity rating.';
}
const fmt=n=>Number.isFinite(n)?n.toFixed(2):'—';
function drawChart(){const el=byId('latency-chart'),rows=[...byId('results').rows].filter(r=>r.cells.length===7);el.replaceChildren();const vals=rows.map(r=>({mode:r.cells[0].textContent,p95:Number.parseFloat(r.cells[3].textContent)})).filter(r=>Number.isFinite(r.p95));const max=Math.max(0.01,...vals.map(r=>r.p95));for(const v of vals){const label=document.createElement('div');label.className='chart-row';const name=document.createElement('span');name.textContent=v.mode;const bar=document.createElement('progress');bar.max=max;bar.value=v.p95;bar.setAttribute('aria-label',v.mode+' p95 latency');const value=document.createElement('strong');value.textContent=fmt(v.p95)+' ms';label.append(name,bar,value);el.append(label)}}
function row(parent,values){const tr=document.createElement('tr');for(const value of values){const td=document.createElement('td');td.textContent=String(value);tr.append(td)}parent.append(tr)}
function idFor(i,scenario){return scenario==='hot'?95000:i%5!==4?95000+(i*17)%32:1+(i*7919)%100000}
function requestPath(mode,i,scenario){return `/api/v1/${mode}/quote/sku-${String(idFor(i,scenario)).padStart(6,'0')}?quantity=${1+i%5}`}
function expected(i,q,scenario){const id=idFor(i,scenario),price=499+(id*37)%25000,qty=1+i%5;return q.product.sku===`sku-${String(id).padStart(6,'0')}`&&q.product.name===`Workshop product ${String(id).padStart(6,'0')}`&&q.product.price_cents===price&&q.product.available===id%101&&q.quantity===qty&&q.total_cents===price*qty&&q.can_fulfill===(id%101>=qty)}
async function request(mode,i,signal,scenario){const start=performance.now();try{const res=await fetch(requestPath(mode,i,scenario),{signal,cache:'no-store'});if(!res.ok)return {code:res.status};const body=await res.json();return expected(i,body,scenario)?{code:200,ms:performance.now()-start,quote:body}:{code:0}}catch(e){if(signal.aborted)throw e;return {code:0}}}
async function measure(mode,n,workers,signal,progress,scenario){
    const before=await snapshot(signal);
    let next=0;const times=[],errors={429:0,503:0,other:0};const start=performance.now();
    await Promise.all(Array.from({length:workers},async()=>{
        while(!signal.aborted){
            const i=next++;if(i>=n)break;
            const r=await request(mode,i,signal,scenario);
            if(r.code===200)times.push(r.ms);else if(r.code===429||r.code===503)errors[r.code]++;else errors.other++;
            progress();
        }
    }));
    if(signal.aborted)throw new Error('Stopped');
    const elapsed=Math.max(.001,(performance.now()-start)/1000);
    times.sort((a,b)=>a-b);
    const q=p=>times.length?times[Math.ceil(p*times.length)-1]:NaN;
    const after=await snapshot(signal);
    return {mode,n,success:times.length,p95:q(.95),delta:windowDelta(before,after,mode,n,times.length,errors),
        cells:[mode,`${times.length} / ${n}`,`${fmt(q(.5))} ms`,`${fmt(q(.95))} ms`,`${fmt(q(.99))} ms`,fmt(times.length/elapsed),`${errors[429]} / ${errors[503]} / ${errors.other}`]};
}
async function refresh(){try{const r=await fetch('/api/stats',{cache:'no-store'});if(!r.ok)throw Error();const s=await r.json();byId('backend').textContent=s.backend;const m=byId('metrics');m.replaceChildren();for(const [label,value] of [['Catalog products',s.rows],['In flight',`${s.inflight} / ${s.inflight_limit}`],['Store capacity',`${s.db_inflight} / ${s.db_limit}`],['Rate budget',`${s.rate} rps`]]){const card=document.createElement('div');card.className='metric';const strong=document.createElement('strong');strong.textContent=value;const small=document.createElement('small');small.textContent=label;card.append(strong,small);m.append(card)}const body=byId('stats');body.replaceChildren();for(const mode of modes){const v=s.modes[mode];row(body,[mode,v.requests,v.db_reads,v.cache_hits,v.cache_misses,v.coalesced,v.cache_errors,`${v.rate_limited} / ${v.busy}`,v.p95_upper_ms===null?'—':`${v.p95_upper_ms} ms`])}}catch{byId('backend').textContent='Service unavailable'}}
byId('refresh').addEventListener('click',refresh);byId('stop').addEventListener('click',()=>controller?.abort());
byId('run').addEventListener('click',async()=>{
    if(controller)return;
    const n=Number(byId('count').value),workers=Number(byId('workers').value),scenario=byId('scenario').value;
    if(!Object.hasOwn(scenarios,scenario)||![120,360,900].includes(n)||![1,4,8,16,32,64].includes(workers))return;
    controller=new AbortController();const signal=controller.signal;
    setBusy(true);
    const body=byId('results'),windows=byId('window-results'),progress=byId('progress');
    body.replaceChildren();windows.replaceChildren();byId('latency-chart').replaceChildren();
    byId('experiment-summary').textContent='Collecting actual responses and counter windows…';
    progress.max=n*3;progress.value=0;
    const order=modes.map((_,i)=>modes[(i+sequence)%3]),results=[];sequence++;
    try{
        for(const mode of order){
            let warmOK=0;
            byId('status').textContent=`Warming ${mode} (32 requests)…`;
            for(let i=0;i<32;i++){
                if(signal.aborted)throw Error('Stopped');
                if((await request(mode,i,signal,scenario)).code===200)warmOK++;
            }
            await new Promise(r=>setTimeout(r,250));
            byId('status').textContent=`Measuring ${mode}…`;
            const r=await measure(mode,n,workers,signal,()=>progress.value++,scenario),d=r.delta;
            results.push(r);row(body,r.cells);
            row(windows,[mode,warmOK+' / 32',d?.db_reads??'—',d?.cache_hits??'—',d?.cache_misses??'—',d?.coalesced??'—',d?.cache_errors??'—',d?'Consistent':'Unavailable / mixed']);
            drawChart();
        }
        byId('experiment-summary').textContent=finding(results);
        byId('status').textContent='Comparison complete. Inspect error counts and repeat with the same workload.';
    }catch{
        byId('status').textContent='Experiment stopped or interrupted. Completed rows only.';
        byId('experiment-summary').textContent=finding(results);
    }finally{controller=null;setBusy(false);await refresh()}
});
byId('trace-run').addEventListener('click',async()=>{
    if(controller)return;
    controller=new AbortController();const signal=controller.signal;
    setBusy(true);
    const body=byId('trace-results'),status=byId('trace-status');
    body.replaceChildren();status.textContent='Reading the same quote from each path…';
    let successes=0;
    try{
        for(const [label,mode] of [['baseline','baseline'],['indexed','indexed'],['cached','cached'],['cached again','cached']]){
            const r=await request(mode,2,signal,'hot');
            if(r.code===200){
                successes++;
                row(body,[label,r.quote.product.sku,r.quote.total_cents,r.quote.can_fulfill?'Yes':'No',r.quote.source,fmt(r.ms)+' ms','Correct']);
            }else row(body,[label,'sku-095000','—','—','—','—',r.code||'Invalid / network']);
        }
        status.textContent='Inspection complete: '+successes+' / 4 correct responses. Source labels are returned by the server.';
    }catch{status.textContent='Inspection interrupted. Completed rows only.'}
    finally{controller=null;setBusy(false);await refresh()}
});
refresh();
