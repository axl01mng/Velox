import assert from 'node:assert/strict';
import test from 'node:test';
import {advice} from '../web/latency.js';
import {blockSize,plans,throughput} from '../web/probe.js';

const wait=(ms,signal)=>new Promise((resolve,reject)=>{
  const timer=setTimeout(resolve,ms);
  signal?.addEventListener('abort',()=>{clearTimeout(timer);reject(new DOMException('Annulé','AbortError'))},{once:true});
});
// Simulated server: each transfer takes delay(n, index) milliseconds.
function server(t,delay,fail=()=>false){
  const log={sizes:[],active:0,peak:0};
  t.mock.method(globalThis,'fetch',async(url,{body,signal})=>{
    const n=body?body.byteLength:+url.split('=')[1],index=log.sizes.push(n)-1;
    log.peak=Math.max(log.peak,++log.active);
    try{await wait(delay(n,index),signal)}finally{log.active--}
    if(fail(index))return new Response(null,{status:403});
    return new Response(body?null:new Uint8Array(n));
  });
  return log;
}
const plan=(hold,sizes=[1000,2000])=>({down:{sizes,hold},up:{sizes,hold}});
const held={ms:1100,budget:1e6,blocks:[1000]};
const run=(p,measure,{direction='down',signal=new AbortController().signal,onSamples=()=>{}}={})=>throughput(direction,p,signal,onSamples,measure);

test('La taille des blocs suit le débit estimé',()=>{
  const {blocks}=plans.full.down.hold;
  assert.equal(blockSize(1,blocks),100000);
  assert.equal(blockSize(150,blocks),1e6);
  assert.equal(blockSize(1000,blocks),3e6);
  assert.equal(blockSize(9000,blocks),10e6);
});

test('Les plafonds correspondent aux volumes annoncés',()=>{
  const ramp=p=>['down','up'].reduce((s,d)=>s+2*p[d].sizes.reduce((a,b)=>a+b),0);
  const total=ramp(plans.full)+plans.full.down.hold.budget+plans.full.up.hold.budget;
  assert.ok(ramp(plans.quick)<=2.5e6);
  assert.ok(ramp(plans.limited)<=20e6);
  assert.ok(total<=270e6);
});

for(const direction of ['down','up'])test('Le transfert continu isole la latence en charge · '+direction,async t=>{
  const log=server(t,()=>40);
  const portions=[];
  // 10 ms during the four ramp requests, 90 ms once the line is really busy.
  const result=await run(plan(held),async()=>log.sizes.length>4?90:10,{direction,onSamples:(v,a,p)=>portions.push(p)});
  assert.equal(log.peak,4);
  assert.equal(result.loaded,90);
  assert.ok(result.count>=3);
  assert.equal(result.conclusive,true);
  assert.ok(result.value>0&&result.value<=4*1000*8/1000/40*1.05);
  assert.ok(portions.every((p,i)=>p<=1&&(!i||p>=portions[i-1])));
});

test('Le budget de données n’est jamais dépassé et un test trop court le signale',async t=>{
  const log=server(t,()=>15);
  const result=await run(plan({...held,budget:10500}),async()=>12);
  assert.equal(log.sizes.slice(4).reduce((a,b)=>a+b,0),10000);
  assert.equal(result.conclusive,false);
});

test('Le mode limité garde les seuls transferts courts',async t=>{
  const log=server(t,()=>20);
  const result=await run(plan(undefined),async()=>12);
  assert.deepEqual(log.sizes,[1000,1000,2000,2000]);
  assert.equal(result.conclusive,false);
});

test('Une ligne lente conclut sans transfert continu',async t=>{
  const log=server(t,()=>2050);
  const result=await run(plan(held),async()=>70);
  assert.deepEqual(log.sizes,[1000,1000]);
  assert.equal(result.loaded,70);
  assert.equal(result.conclusive,true);
});

test('Un refus du serveur conserve les mesures des transferts courts',async t=>{
  server(t,()=>30,index=>index>=4);
  const result=await run(plan(held),async()=>20);
  assert.ok(result.value>0);
  assert.equal(result.loaded,20);
  assert.equal(result.conclusive,false);
});

test('Des sondes perdues n’arrêtent pas la mesure en charge',async t=>{
  const log=server(t,()=>30);
  let calls=0;
  const result=await run(plan(held),async()=>{
    if(log.sizes.length>4&&++calls<=2)throw Error('perte');
    return 50;
  });
  assert.equal(result.missed,2);
  assert.ok(result.count>=2);
  assert.equal(result.conclusive,true);
});

test('Une requête bloquée ne prolonge pas la phase et ne fausse pas le débit',async t=>{
  server(t,(n,index)=>index===5?9000:40);
  const start=performance.now();
  const result=await run(plan(held),async()=>50);
  assert.ok(performance.now()-start<2500);
  assert.ok(result.value>3*1000*8/1000/40*.6);
  assert.equal(result.conclusive,true);
});

test('Une seule requête lente au départ ne fait pas passer la ligne pour lente',async t=>{
  const log=server(t,(n,index)=>index===1?2100:40);
  const result=await run(plan(held),async()=>50);
  assert.ok(log.sizes.length>6);
  assert.equal(result.conclusive,true);
});

test('Les blocs grandissent quand la première estimation est trop basse',async t=>{
  const log=server(t,(n,index)=>index<4?200:30);
  await run(plan({...held,blocks:[1000,4000,16000]}),async()=>50);
  assert.equal(log.sizes[4],1000);
  assert.equal(log.sizes.at(-1),16000);
});

test('Une sonde sans réponse n’occupe pas toute la phase',async t=>{
  const log=server(t,()=>30);
  let stuck=true;
  const result=await run(plan({...held,ms:2300}),async signal=>{
    if(log.sizes.length>4&&stuck){stuck=false;await wait(9000,signal)}
    return 50;
  });
  assert.equal(result.missed,1);
  assert.ok(result.count>=2);
});

test('L’arrêt interrompt les quatre transferts',async t=>{
  const log=server(t,(n,index)=>index<4?10:5000);
  const c=new AbortController();
  setTimeout(()=>c.abort(),250);
  const start=performance.now();
  await run(plan(held),async()=>12,{signal:c.signal});
  assert.ok(performance.now()-start<1500);
  assert.equal(log.sizes.length,8);
  assert.equal(log.active,0);
});

test('Un test trop court ne conclut pas à l’absence de hausse',()=>{
  const r={ping:20,jitter:2,loadedDown:22,loadedUp:23};
  assert.match(advice({...r,brief:true,kind:'limited'}),/trop courts.*Limiter les données/);
  assert.match(advice({...r,brief:true,kind:'full'}),/ne permet pas d’exclure/);
  assert.match(advice({...r,brief:false,kind:'full'}),/^Pas de forte hausse pendant/);
  assert.match(advice({...r,loadedUp:90,brief:true}),/70 ms en envoi/);
});
