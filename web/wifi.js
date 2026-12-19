import {fmt} from './text.js';

const KEPT=60,EVERY=1000;
const median=list=>{const a=[...list].sort((x,y)=>x-y);return a.length?a[a.length>>1]:null};
export const bandName=band=>band?fmt(+band)+' GHz':'';
const levels=[[70,'Très bon signal','#39dfa8'],[55,'Signal correct','#39dfa8'],[40,'Signal faible','#ffb451'],[0,'Signal très faible','#ff7b78']];
export const level=signal=>levels.find(([from])=>signal>=from);
// What to try first, from the radio link and the replies of the router.
export function wifiAdvice(w,box=[]){
  if(w.state==='none')return 'Ce PC n’utilise pas le Wi-Fi pour aller sur Internet.';
  if(w.state!=='ok')return 'Windows ne donne pas le signal de ce Wi-Fi. Comparez la réponse de la box à différents endroits.';
  if(w.signal<55)return (w.band==='5'||w.band==='6'?'La bande '+bandName(w.band)+' traverse mal les murs. ':'')+
    'Rapprochez ce PC de la box, dégagez ce qui se trouve entre les deux ou branchez un câble Ethernet.';
  const usual=median(box),late=box.filter(v=>v<0||v-usual>=15).length;
  if(box.length>=8&&(usual>=15||late*5>=box.length))return 'Le signal suffit, mais la box répond irrégulièrement. Un autre appareil ou un réseau voisin occupe peut-être le Wi-Fi. Essayez '+(w.band==='2.4'?'la bande 5 GHz ou ':'')+'un câble Ethernet.';
  if(w.band==='2.4')return 'Le signal suffit, mais la bande 2,4 GHz est souvent encombrée. Choisissez le réseau 5 GHz si votre box le propose.';
  return 'Le Wi-Fi semble en bon état. Un câble Ethernet reste plus régulier pour jouer.';
}
// One short sentence for the result of a test.
export function wifiFacts(w){
  if(w?.state!=='ok')return '';
  return [level(w.signal)[1]+' ('+w.signal+' %)',bandName(w.band)].filter(Boolean).join(', ');
}
export function signalChart(list){
  const step=600/(KEPT-1),from=(KEPT-list.length)*step;
  const path=list.map((v,i)=>(i?'L':'M')+(from+i*step).toFixed(1)+' '+(100-v).toFixed(1)).join('');
  return '<svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="Signal Wi-Fi depuis une minute"><path d="M0 45H600" stroke="#2c3444" stroke-dasharray="6 6" vector-effect="non-scaling-stroke"/>'+
    '<path d="'+path+'" fill="none" stroke="#69a5ff" stroke-width="2" stroke-linejoin="round" vector-effect="non-scaling-stroke"/></svg>';
}

export function initWifi({desktop,modal,btn,$}){
  let turn=0;
  async function show(){
    const mine=++turn,signals=[],box=[];
    modal('Votre Wi-Fi','<div class="wifi" id="wifi"><div class="wifiHead"><b id="wifiSignal">—</b><div><strong id="wifiLevel">Mesure en cours…</strong><small id="wifiLink"></small></div></div>'+
      '<figure id="wifiChart"></figure><p id="wifiAdvice"></p></div><p class="sm">Déplacez-vous avec le PC pour trouver le meilleur endroit. La courbe montre la dernière minute. Le nom du réseau n’est pas lu.</p>',btn('close','Fermer','','primary'));
    while(mine===turn&&$('#wifi')&&$('#dialog').open){
      if(!document.hidden){
        const [w,r]=await Promise.all([desktop.Wifi().catch(()=>({state:'unknown'})),desktop.Router().catch(()=>({code:504}))]);
        if(mine!==turn||!$('#wifi'))return;
        if(w.state==='ok'){signals.push(w.signal);if(signals.length>KEPT)signals.shift()}
        if(r.code===200||r.code===504){box.push(r.code===200?r.ms:-1);if(box.length>20)box.shift()}
        const ok=w.state==='ok',[,label,color]=ok?level(w.signal):[];
        const answered=box.filter(v=>v>=0);
        $('#wifiSignal').textContent=ok?w.signal+' %':'—';
        $('#wifiSignal').style.color=color||'';
        $('#wifiLevel').textContent=ok?label:w.state==='none'?'Pas de Wi-Fi':'Signal inconnu';
        $('#wifiLink').textContent=[ok&&bandName(w.band),w.mbps>0&&'liaison '+fmt(w.mbps,0)+' Mbit/s',answered.length&&'box en '+fmt(median(answered),0)+' ms'].filter(Boolean).join(' · ');
        if(signals.length>1)$('#wifiChart').innerHTML=signalChart(signals);
        const advice=wifiAdvice(w,box);
        if($('#wifiAdvice').textContent!==advice)$('#wifiAdvice').textContent=advice;
      }
      await new Promise(done=>setTimeout(done,EVERY));
    }
  }
  return {show};
}
