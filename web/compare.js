import {fmt} from './text.js';

// Without, with, with, without: one Windows approval is enough, and a slow
// drift of the connection weighs equally on both sides.
export const PHASES=[false,true,true,false];
export const PLAN={seconds:20,settle:3,gap:150};
const median=sorted=>(sorted[(sorted.length-1)>>1]+sorted[sorted.length>>1])/2;
const pause=(ms,signal)=>new Promise((resolve,reject)=>{
  const stop=()=>{clearTimeout(timer);reject(new DOMException('Annulé','AbortError'))};
  const timer=setTimeout(()=>{signal.removeEventListener('abort',stop);resolve()},ms);
  if(signal.aborted)stop();else signal.addEventListener('abort',stop,{once:true});
});
export async function measurePhase(measure,signal,{seconds,gap},onProgress=()=>{}){
  const start=performance.now(),values=[];
  let missed=0;
  for(let spent=0;spent<seconds*1000;spent=performance.now()-start){
    onProgress(spent/seconds/1000);
    try{values.push(await measure(signal))}
    catch(e){if(signal.aborted)throw e;missed++}
    await pause(gap,signal);
  }
  if(values.length<5||missed>values.length)throw Error('replies');
  values.sort((a,b)=>a-b);
  return {median:median(values),p95:values[Math.ceil(values.length*.95)-1],loss:missed*100/(missed+values.length),count:values.length};
}
// A difference counts only when it exceeds what varies between two identical
// phases, with a floor for the one millisecond resolution of Windows.
export function judge(off,on){
  const mean=(list,k)=>(list[0][k]+list[1][k])/2,spread=(list,k)=>Math.abs(list[0][k]-list[1][k]);
  const result={};
  for(const [k,floor] of [['median',3],['p95',8]]){
    const gain=mean(off,k)-mean(on,k),noise=Math.max(floor,spread(off,k),spread(on,k));
    result[k]={off:mean(off,k),on:mean(on,k),gain,noise,sign:Math.abs(gain)>noise?Math.sign(gain):0};
  }
  result.loss={off:mean(off,'loss'),on:mean(on,'loss')};
  const signs=[result.median.sign,result.p95.sign];
  result.verdict=signs.includes(1)&&!signs.includes(-1)?'gain':signs.includes(-1)&&!signs.includes(1)?'worse':'none';
  return result;
}
// toggle(true|false) applies or removes the boost and rejects on failure. The
// boost is always removed, whatever happens in between.
export async function compare({measure,toggle,signal,onStep=()=>{},plan=PLAN}){
  const off=[],on=[];
  let active=false;
  try{
    for(const [i,wanted] of PHASES.entries()){
      if(signal.aborted)throw new DOMException('Annulé','AbortError');
      onStep(i,0,wanted);
      if(wanted!==active){
        // Assume that rules may exist as soon as they have been requested.
        if(wanted)active=true;
        await toggle(wanted);
        active=wanted;
        await pause(plan.settle*1000,signal);
      }
      (wanted?on:off).push(await measurePhase(measure,signal,plan,p=>onStep(i,p,wanted)));
      onStep(i,1,wanted);
    }
    return judge(off,on);
  }finally{if(active)await toggle(false).catch(()=>{})}
}

const verdicts={
  gain:['Gain mesuré','Le boost réduit la latence dans les conditions de ce test.'],
  none:['Pas d’effet mesurable','L’écart ne dépasse pas les variations normales de votre connexion. C’est attendu si aucun programme limité n’envoyait de données.'],
  worse:['Latence plus élevée avec le boost','Recommencez pour confirmer. Si l’écart se répète, n’utilisez pas ce réglage.']
};
export function initCompare({modal,btn,icon,symbol,probe,begin,end,toggle,notify,desktop,tracked,limited,busy,$}){
  let run=null;
  const ms=v=>fmt(v,0)+' ms';
  function ask(){
    if(busy()){notify('Arrêtez le test, le boost ou le Focus avant de comparer.');return}
    if(!limited()){
      modal('Comparatif guidé','<p>Sélectionnez d’abord au moins une application à limiter dans Optimisation.</p>',btn('close','Fermer')+btn('configure','Configurer','SlidersHorizontal','primary'));
      return;
    }
    modal('Comparatif guidé','<p>Velox mesure la latence quatre fois pendant '+PLAN.seconds+' secondes : sans boost, deux fois avec, puis sans.</p>'+
      '<p>Pour un résultat utile, lancez maintenant l’envoi qui vous gêne d’habitude, comme une sauvegarde, et laissez-le tourner.</p>'+
      '<p class="sm">Environ une minute et demie. Windows demandera votre autorisation une fois. Aucun test de débit n’est lancé.</p>',
      btn('close','Annuler')+btn('startCompare','Commencer','Play','primary'));
  }
  async function start(){
    if(run||busy())return;
    const c=run=begin();
    let finished=false;
    modal('Comparatif en cours','<div class="steps" role="progressbar" aria-label="Comparatif" aria-valuemin="0" aria-valuemax="100"><i></i><i></i><i></i><i></i></div><p id="compareStep" role="status"></p><p class="sm">Laissez la fenêtre ouverte et ne changez rien à vos envois. Fermer ce message annule le comparatif et retire le boost.</p>',btn('close','Arrêter','Square'));
    const dialog=$('#dialog'),cancel=()=>c.abort();
    dialog.addEventListener('close',cancel,{once:true});
    desktop?.SetTracking?.(false);
    try{
      await probe.choose(c.signal,true);
      const mode=probe.mode;
      const r=await compare({signal:c.signal,toggle,
        measure:async signal=>{if(probe.mode!==mode)throw Error('mode');await probe.ready();return probe.measure(signal)},
        onStep(i,portion,wanted){
          const bars=$('.steps');if(!bars)return;
          [...bars.children].forEach((el,n)=>el.style.setProperty('--done',n<i?1:n===i?Math.min(1,portion):0));
          bars.setAttribute('aria-valuenow',Math.round((i+Math.min(1,portion))*25));
          const label='Mesure '+(i+1)+' sur 4 · '+(wanted?'Avec boost':'Sans boost');
          if($('#compareStep').textContent!==label)$('#compareStep').textContent=label;
        }});
      finished=true;
      const [title,text]=verdicts[r.verdict];
      const row=(name,k)=>'<tr><th scope="row">'+name+'</th><td>'+ms(r[k].off)+'</td><td>'+ms(r[k].on)+'</td></tr>';
      dialog.removeEventListener('close',cancel);
      modal('Résultat du comparatif','<div class="summary verdict '+r.verdict+'">'+symbol(r.verdict==='gain'?'CircleCheck':'Info',r.verdict==='gain'?'#39dfa8':r.verdict==='worse'?'#ffb451':'#78a9ff')+'<div><b>'+title+'</b><small>'+text+'</small></div></div>'+
        '<table class="compareTable"><thead><tr><td></td><th scope="col">Sans boost</th><th scope="col">Avec boost</th></tr></thead><tbody>'+row('Médiane','median')+row('95 % sous','p95')+
        '<tr><th scope="row">Pertes</th><td>'+fmt(r.loss.off)+' %</td><td>'+fmt(r.loss.on)+' %</td></tr></tbody></table>'+
        '<p class="sm">Mesure vers Cloudflare. Elle ne reflète pas la priorité donnée à un jeu. Le boost est maintenant arrêté.</p>',
        btn('close','Fermer')+(r.verdict==='gain'?btn('boost','Activer le boost','Zap','primary'):btn('compare','Recommencer','RefreshCw')));
    }catch(e){
      dialog.removeEventListener('close',cancel);
      if(!c.signal.aborted)modal('Comparatif interrompu','<p>'+({denied:'Autorisation refusée. Aucune limite n’a été appliquée.',replies:'Pas assez de réponses pour comparer. Vérifiez votre connexion.',mode:'La méthode de mesure a changé pendant le comparatif. Recommencez.'}[e.message]||'Windows n’a pas confirmé le changement de priorité.')+'</p>',btn('close','Fermer','','primary'));
      else notify('Comparatif arrêté. Boost retiré.');
    }finally{
      run=null;desktop?.SetTracking?.(tracked());end(c,finished);
    }
  }
  return {ask,start};
}
