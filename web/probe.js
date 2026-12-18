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
export async function throughput(direction,quick,signal,onSamples,measure=ping,onPing=()=>{},ready=async()=>{}){
  const down=direction==='down',sizes=quick?
    (down?[160000,320000,520000]:[48000,80000,120000]):
    (down?[250000,750000,2000000,5000000]:[100000,250000,650000,1000000]);
  const samples=[],rounds=[],loaded=[];
  let missed=0;
  for(const n of sizes){
    if(signal.aborted)break;
    const body=down?undefined:payload(n);
    // Finish any ICMP pacing before the timed transfer, never during a probe.
    await ready();
    if(signal.aborted)break;
    const start=clock();
    const requests=Promise.allSettled([0,1].map(()=>request(down?'__down?bytes='+n:'__up',body,signal,10000)));
    // Start the latency requests while the transfer is still in flight.
    // Time throughput independently of the final latency response.
    let busy=true;
    const watch=async()=>{
      const values=[];
      await new Promise(resolve=>setTimeout(resolve,12));
      while(busy && !signal.aborted && values.length<8){
        try{
          const value=await measure(signal);
          if(signal.aborted)break;
          values.push(value);
          onPing(value,direction);
        }catch{if(!signal.aborted)missed++;break}
        if(busy)await new Promise(resolve=>setTimeout(resolve,90));
      }
      return values;
    };
    const probes=watch();
    const results=await requests, duration=clock()-start;
    busy=false;
    const values=await probes;
    const ok=results.filter(item=>item.status==='fulfilled');
    if(signal.aborted || !ok.length)break;
    if(ok.length===2)loaded.push(...values);
    for(const result of ok)samples.push(n*8/1000/result.value);
    const rate=ok.length*n*8/1000/(ok.length===2?duration:ok[0].value);
    rounds.push(rate);onSamples(rate,samples,rounds.length,sizes.length);
    if(duration>2000 || ok.length<2)break;
  }
  return {value:rounds.length?Math.max(...rounds):null,samples,loaded:loaded.length>=2?median(loaded):null,count:loaded.length,missed};
}
