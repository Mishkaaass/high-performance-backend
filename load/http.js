import http from 'k6/http';
import { check } from 'k6';
import exec from 'k6/execution';
const mode=__ENV.MODE||'baseline';
if (!['baseline','indexed','cached'].includes(mode)) throw Error('MODE must be baseline, indexed or cached');
const rate=Number(__ENV.RATE||'100');
if (!Number.isInteger(rate)||rate<1||rate>1000) throw Error('RATE must be an integer 1..1000');
export const options={scenarios:{comparison:{executor:'constant-arrival-rate',rate,timeUnit:'1s',duration:'30s',preAllocatedVUs:16,maxVUs:64}},thresholds:{checks:['rate==1'],http_req_failed:['rate==0'],dropped_iterations:['count==0']},noConnectionReuse:false,discardResponseBodies:false};
export function setup(){for(let i=0;i<32;i++){const id=95000+i;const r=http.get(`http://127.0.0.1:18085/api/v1/${mode}/quote/sku-${String(id).padStart(6,'0')}?quantity=1`,{timeout:'4s',redirects:0});if(r.status!==200)throw Error('Warm-up failed');}}
export default function(){const i=exec.scenario.iterationInTest,id=i%5!==4?95000+(i*17)%32:1+(i*7919)%100000,qty=1+i%5;const sku=`sku-${String(id).padStart(6,'0')}`,price=499+(id*37)%25000;const res=http.get(`http://127.0.0.1:18085/api/v1/${mode}/quote/${sku}?quantity=${qty}`,{timeout:'4s',redirects:0,tags:{name:'GET quote'}});check(res,{'successful response':r=>r.status===200,'correct quote':r=>{try{const v=r.json();return v.product.sku===sku&&v.product.name===`Workshop product ${String(id).padStart(6,'0')}`&&v.product.price_cents===price&&v.product.available===id%101&&v.quantity===qty&&v.total_cents===price*qty&&v.can_fulfill===(id%101>=qty)}catch{return false}}});}
