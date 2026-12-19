// The router is probed next to the normal measures, phase by phase. Its delay
// tells whether a slowdown starts at home or beyond.
const median=sorted=>(sorted[(sorted.length-1)>>1]+sorted[sorted.length>>1])/2;
const GAP=110,ENOUGH=3;
export function watchRouter(ask,signal,gap=GAP){
  const found={idle:[],down:[],up:[]};
  let phase='idle',running=!!ask,present=true,missed=0,count=0;
  const done=(async()=>{
    while(running&&!signal.aborted){
      const at=phase;
      const reply=await ask().catch(()=>({code:504}));
      // A reply that spans two phases describes neither of them.
      if(!running||signal.aborted)break;
      if(reply.code===503){present=false;break}
      if(reply.code===200&&Number.isFinite(reply.ms)){count++;if(at===phase)found[at].push(reply.ms)}
      else if(reply.code!==429)missed++;
      await new Promise(resolve=>setTimeout(resolve,gap));
    }
  })();
  return {
    enter(name){phase=name},
    async stop(){
      running=false;await done;
      if(!ask||!present)return undefined;
      const result={count,missed};
      for(const [name,values] of Object.entries(found)){
        if(values.length>=ENOUGH)result[name]=median(values.sort((a,b)=>a-b));
      }
      return result;
    }
  };
}
const number=v=>typeof v==='number'&&Number.isFinite(v)&&v>=0;
// home: the router slows down as much as Internet. line: it stays fast.
// none: nothing to explain. Anything else means that Velox cannot tell.
export function origin(r){
  if(!r||r.ping==null||r.quick)return null;
  if(r.link?.kind==='vpn')return {where:'vpn'};
  const b=r.box;
  if(!b||!number(b.count))return null;
  if(!number(b.idle)||b.count<b.missed*3)return {where:'silent'};
  const phases=[['up',r.loadedUp],['down',r.loadedDown]].filter(([,v])=>v!=null).map(([k,v])=>({k,rise:v-r.ping,seen:v}));
  const worst=phases.sort((a,c)=>c.rise-a.rise)[0];
  if(worst&&worst.rise>=30){
    const near=b[worst.k];
    if(!number(near))return {where:'silent'};
    // A router slower than the whole path only neglects its own replies.
    if(near>worst.seen*1.3+15)return {where:'silent'};
    const rise=Math.max(0,near-b.idle),share=rise/worst.rise;
    return {where:share>=.6?'home':share<=.3?'line':'both',phase:worst.k,rise:worst.rise,box:rise,idle:b.idle,near};
  }
  if(b.idle>r.ping*1.3+15)return {where:'silent'};
  // The path is slow or uneven even without any transfer.
  if(r.ping>80||r.jitter>20){
    return {where:b.idle>=Math.max(15,r.ping*.5)?'home':b.idle<=Math.max(10,r.ping*.2)?'line':'both',idle:b.idle,near:b.idle};
  }
  return {where:'none',idle:b.idle};
}
