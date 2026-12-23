import grpc from 'k6/net/grpc';
import { check } from 'k6';
import exec from 'k6/execution';
const mode=__ENV.MODE||'cached';if(!['baseline','indexed','cached'].includes(mode))throw Error('invalid mode');
const rate=Number(__ENV.RATE||'100');if(!Number.isInteger(rate)||rate<1||rate>1000)throw Error('RATE must be an integer 1..1000');
const client=new grpc.Client();client.load(['../stack/proto'],'catalog.proto');let connected=false;
export const options={scenarios:{rpc:{executor:'constant-arrival-rate',rate,timeUnit:'1s',duration:'30s',preAllocatedVUs:16,maxVUs:64}},thresholds:{checks:['rate==1'],dropped_iterations:['count==0']}};
export default function(){if(!connected){client.connect('127.0.0.1:15051',{plaintext:true,timeout:'4s'});connected=true;}const i=exec.scenario.iterationInTest,id=i%5!==4?95000+(i*17)%32:1+(i*7919)%100000,qty=1+i%5,sku=`sku-${String(id).padStart(6,'0')}`,price=499+(id*37)%25000;const r=client.invoke('perflab.v1.Catalog/GetQuote',{sku,quantity:qty,mode},{timeout:'4s'});check(r,{'gRPC OK':v=>v.status===grpc.StatusOK,'same contract':v=>v.status===grpc.StatusOK&&v.message.product.sku===sku&&v.message.product.name===`Workshop product ${String(id).padStart(6,'0')}`&&Number(v.message.product.priceCents)===price&&v.message.product.available===id%101&&v.message.quantity===qty&&Number(v.message.totalCents)===price*qty&&v.message.canFulfill===(id%101>=qty)});}
