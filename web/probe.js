// Les mesures se font uniquement entre ce navigateur et le serveur de test.
const host='https://speed.cloudflare.com/';
const clock=()=>performance.now();
export function median(values){
  const sorted=[...values].sort((a,b)=>a-b),n=sorted.length;
  return n?(sorted[(n-1)>>1]+sorted[n>>1])/2:null;
}
export function variations(values){
  return values.slice(1).map((v,i)=>Math.abs(v-values[i]));
}
export function jitter(values){
  const delta=variations(values);
  return delta.length?delta.reduce((a,b)=>a+b)/delta.length:null;
}
async function request(path,data,signal,timeout=6000){
  const ctrl=new AbortController(),cancel=()=>ctrl.abort();
  if(signal?.aborted)throw new DOMException('Annulé','AbortError');
  signal?.addEventListener('abort',cancel,{once:true});
  const timer=setTimeout(cancel,timeout);
  try{
    const t=clock();
    const res=await fetch(host+path,{method:data?'POST':'GET',body:data,credentials:'omit',
      cache:'no-store',referrerPolicy:'no-referrer',signal:ctrl.signal});
    if(!res.ok)throw Error('HTTP '+res.status);
    const buf=await res.arrayBuffer();
    const elapsed=clock()-t;
    if(data){
      const size=res.headers.get('cf-meta-upload-bytes');
      if(size!=null && +size!==data.byteLength)throw Error("Envoi incomplet");
    }else if(buf.byteLength!==Number(path.split('=')[1]))throw Error("Réception incomplète");
    return Math.max(.1,elapsed);
  }finally{clearTimeout(timer);signal?.removeEventListener('abort',cancel)}
}
export const ping=signal=>request('__down?bytes=0',undefined,signal,3400);
function payload(n){
  const b=new Uint8Array(n);
  for(let i=0;i<n;i+=65536)crypto.getRandomValues(b.subarray(i,i+65536));
  return b;
}
const MB=1e6;
// The quick and limited plans only send a few short transfers. The full plan
// uses them to estimate the rate, then keeps the line busy for several seconds.
// Cloudflare refuses some larger downloads, so block sizes stay below 10 MB.
export const plans={
  quick:{down:{sizes:[160000,320000,520000]},up:{sizes:[48000,80000,120000]}},
  limited:{down:{sizes:[250000,750000,2*MB,5*MB]},up:{sizes:[100000,250000,650000,MB]}},
  full:{
    down:{sizes:[250000,750000,2*MB,5*MB],hold:{ms:3000,budget:150*MB,blocks:[100000,250000,MB,3*MB,10*MB]}},
    up:{sizes:[100000,250000,650000,MB],hold:{ms:3000,budget:100*MB,blocks:[64000,250000,MB,4*MB]}}
  }
};
// GRACE lets the last blocks finish; a stalled request is then abandoned.
const STREAMS=4,SLOW=2000,RAMPED=500,CONCLUSIVE=1000,GRACE=600,REPLY=1600;
const pause=ms=>new Promise(resolve=>setTimeout(resolve,ms));
// Largest block that each stream should finish in about 250 ms.
export function blockSize(mbps,blocks){
  const target=mbps*1000/8*250/STREAMS;
  return blocks.findLast(n=>n<=target)??blocks[0];
}
// Collect latency only while the matching transfer is in flight.
function watchLoad(direction,signal,measure,onPing,maxValues,maxMissed){
  const values=[];
  let busy=true,missed=0;
  const done=(async()=>{
    await pause(12);
    while(busy&&!signal.aborted&&values.length<maxValues){
      try{
        const value=await measure(signal);
        if(signal.aborted)break;
        values.push(value);
        onPing(value,direction);
      }catch{if(signal.aborted||++missed>=maxMissed)break}
      if(busy)await pause(90);
    }
    return {values,missed};
  })();
  return {stop(){busy=false},done};
}
// Derive a signal that also stops on demand, whatever the caller's signal does.
function linked(signal){
  const ctrl=new AbortController(),cancel=()=>ctrl.abort();
  if(signal.aborted)cancel();
  signal.addEventListener('abort',cancel,{once:true});
  return {signal:ctrl.signal,cancel,release(){signal.removeEventListener('abort',cancel)}};
}
async function hold(direction,{ms,budget,blocks},estimate,signal,onRate,measure,onPing){
  const down=direction==='down',transfer=linked(signal);
  // A probe stuck behind the transfer must not consume the whole phase.
  const reply=async outer=>{
    const probe=linked(outer),timer=setTimeout(probe.cancel,REPLY);
    try{return await measure(probe.signal)}finally{clearTimeout(timer);probe.release()}
  };
  const bodies=new Map();
  const bodyOf=n=>{
    if(down)return undefined;
    if(!bodies.has(n))bodies.set(n,payload(n));
    return bodies.get(n);
  };
  let level=blocks.indexOf(blockSize(estimate,blocks));
  bodyOf(blocks[level]);
  const start=clock(),load=watchLoad(direction,signal,reply,onPing,Infinity,3);
  const deadline=setTimeout(transfer.cancel,ms+GRACE);
  let reserved=0,received=0,elapsed=0,failed=false;
  await Promise.all(Array.from({length:STREAMS},async()=>{
    while(!failed&&!transfer.signal.aborted&&clock()-start<ms){
      const used=level,size=blocks[used];
      if(reserved+size>budget)break;
      reserved+=size;
      let time;
      try{time=await request(down?'__down?bytes='+size:'__up',bodyOf(size),transfer.signal,10000)}
      catch{if(!transfer.signal.aborted)failed=true;break}
      received+=size;elapsed=clock()-start;
      // The first estimate can be far too low. Grow until blocks last long enough.
      if(time<125&&used===level&&level<blocks.length-1)level++;
      if(!signal.aborted)onRate(received*8/1000/elapsed,Math.max(elapsed/ms,reserved/budget));
    }
    // From here fewer streams remain: later replies are no longer comparable.
    load.stop();
  }));
  clearTimeout(deadline);transfer.release();
  const {values,missed}=await load.done;
  return {rate:received?received*8/1000/elapsed:null,values,missed,conclusive:!failed&&elapsed>=CONCLUSIVE};
}
// conclusive: the transfer lasted long enough for a missing latency rise to mean something.
export async function throughput(direction,plan,signal,onSamples,measure=ping,onPing=()=>{},ready=async()=>{}){
  const down=direction==='down',{sizes,hold:held}=plan[direction],rampShare=held?.3:1;
  let samples=[],loaded=[],value=null,missed=0,conclusive=false,steady=!!held;
  const rounds=[];
  for(const n of sizes){
    if(signal.aborted)break;
    const body=down?undefined:payload(n);
    // Finish any ICMP pacing before the timed transfer, never during a probe.
    await ready();
    if(signal.aborted)break;
    const start=clock();
    const requests=Promise.allSettled([0,1].map(()=>request(down?'__down?bytes='+n:'__up',body,signal,10000)));
    const load=watchLoad(direction,signal,measure,onPing,8,1);
    // Time throughput independently of the final latency response.
    const results=await requests, duration=clock()-start;
    load.stop();
    const probes=await load.done;
    missed+=probes.missed;
    const ok=results.filter(item=>item.status==='fulfilled');
    if(signal.aborted || !ok.length){steady=false;break}
    if(ok.length===2)loaded.push(...probes.values);
    for(const result of ok)samples.push(n*8/1000/result.value);
    const rate=ok.length*n*8/1000/(ok.length===2?duration:ok[0].value);
    rounds.push(rate);value=Math.max(...rounds);
    onSamples(rate,samples,rampShare*rounds.length/sizes.length);
    if(ok.length<2){steady=false;break}
    // One stalled request is not a slow line: both must have taken that long.
    if(Math.min(...ok.map(item=>item.value))>SLOW){conclusive=true;steady=false;break}
    if(duration>(held?RAMPED:SLOW))break;
  }
  if(steady&&!signal.aborted){
    await ready();
    const series=[...rounds];
    const result=await hold(direction,held,value,signal,(rate,portion)=>{
      series.push(rate);
      onSamples(rate,series,rampShare+(1-rampShare)*Math.min(1,portion));
    },measure,onPing);
    missed+=result.missed;conclusive=result.conclusive;
    if(result.rate!=null){value=result.rate;samples=series}
    // Short ramp transfers rarely fill a fast line. Do not dilute the result.
    if(result.values.length>=2)loaded=result.values;
    else conclusive=false;
  }
  return {value,samples,loaded:loaded.length>=2?median(loaded):null,count:loaded.length,missed,conclusive};
}
