import {ping as httpPing} from './probe.js';

// An entire measurement (idle + both directions) uses the same protocol.
export function makePing(key){
  const native=key.length===64;
  let mode=native?'auto':'http',fallback=false;
  let sentAt=-Infinity;
  async function ready(){
    const remaining=40-(performance.now()-sentAt);
    if(remaining>0)await new Promise(resolve=>setTimeout(resolve,remaining));
  }
  async function icmp(signal,retry=true){
    await ready();
    const c=new AbortController(),cancel=()=>c.abort();
    if(signal?.aborted)throw new DOMException('Annulé','AbortError');
    signal?.addEventListener('abort',cancel,{once:true});
    const timer=setTimeout(cancel,2600);
    try{
      sentAt=performance.now();
      const res=await fetch('/api/ping',{method:'POST',headers:{'X-Velox':key,'Content-Type':'application/json'},cache:'no-store',body:'{}',signal:c.signal});
      // A quick reload can fall inside the helper's 25 ms rate limit.
      // Only a reply measured by the OS is used as the sample.
      if(res.status===429&&retry){
        await new Promise(resolve=>setTimeout(resolve,65));
        return icmp(signal,false);
      }
      if(!res.ok)throw Error('Écho indisponible');
      const {ms}=await res.json();
      if(!Number.isInteger(ms)||ms<0||ms>10000)throw Error('Délai invalide');
      return ms;
    }finally{clearTimeout(timer);signal?.removeEventListener('abort',cancel)}
  }
  async function choose(signal,preferNative=false){
    if(!native||(!preferNative&&mode!=='auto'))return;
    try{
      await icmp(signal);
      if(!signal.aborted){mode='icmp';fallback=false}
    }catch(e){
      if(signal.aborted)throw e;
      mode='http';fallback=true;
    }
  }
  async function measure(signal){
    if(mode==='icmp'){
      return icmp(signal);
    }
    return httpPing(signal);
  }
  return {choose,measure,ready,get mode(){return mode},get fallback(){return fallback},
    reset(){mode=native?'auto':'http';fallback=false},
    useHttp(){mode='http';fallback=native}};
}
