import {catalogName} from './games.js';
import {clock,count,day,esc,fmt,lasting,speed,time} from './text.js';

const KEPT=20;
export function validSession(r){
  const int=n=>Number.isSafeInteger(n)&&n>=0;
  return !!r&&['id','end','count','lost','median','p95','max','spikes','worst','outage'].every(k=>int(r[k]))&&r.id>0&&r.end>=r.id&&r.count>0&&r.lost<r.count&&
    typeof r.target==='string'&&r.target.length<=260&&Array.isArray(r.series)&&r.series.length>1&&r.series.length<=120&&
    r.series.every(n=>Number.isInteger(n)&&n>=-1)&&Array.isArray(r.losses)&&r.losses.length===r.series.length&&r.losses.every(int)&&(r.place===undefined||['home','line','both'].includes(r.place))&&
    (r.cause===undefined||['up','down','other'].includes(r.cause))&&(r.moments===undefined||Array.isArray(r.moments)&&r.moments.length<=8&&r.moments.every(validMoment));
}
const validMoment=m=>!!m&&[m.at,m.lasts,m.lost].every(n=>Number.isSafeInteger(n)&&n>=0)&&[m.ms,m.up,m.down].every(n=>Number.isSafeInteger(n)&&n>=-1)&&['','up','down','home','line','other'].includes(m.cause);
export const lossRate=r=>r.lost*100/r.count;
export const sessionTarget=r=>r.target?catalogName(r.target)||r.target.replace(/\.exe$/i,''):'Boost réseau';
export function sessionFacts(r){
  return [
    ['Médiane',fmt(r.median,0)+' ms'],['95 % sous',fmt(r.p95,0)+' ms'],
    ['Pics',fmt(r.spikes,0)],['Pertes',fmt(lossRate(r))+' %']
  ];
}
const places={
  home:' La box répondait mal elle aussi : cherchez du côté du Wi-Fi ou du câble.',
  line:' La box répondait normalement : le problème se trouve au-delà, sur la ligne ou sur Internet.',
  both:' La box répondait mal une partie du temps : le Wi-Fi ou le câble n’explique pas tout.'
};
const causes={
  up:' Ces moments tombent pendant de gros envois de ce PC : analysez le trafic pour trouver le programme, puis limitez-le.',
  down:' Ces moments tombent pendant de grosses réceptions de ce PC : mettez les téléchargements en pause.',
  other:' Ce PC utilisait peu la connexion à ces moments.'
};
export function sessionVerdict(r){
  // A line filled by this PC slows the router down too: that comes first.
  const where=causes[r.cause]&&r.cause!=='other'?causes[r.cause]:(causes[r.cause]||'')+(places[r.place]||'');
  if(r.outage)return 'Coupure d’environ '+lasting(r.outage)+' à '+clock(r.worst)+'.'+(where||' Vérifiez le Wi-Fi ou le câble, puis la box.');
  const perHour=r.spikes*3600000/Math.max(r.end-r.id,600000);
  if(lossRate(r)>=1)return 'Des réponses ont été perdues. Un jeu ou un appel peut le ressentir par des à-coups.'+where;
  if(perHour>=12||r.p95-r.median>=30)return 'Connexion irrégulière. Le pire moment était à '+clock(r.worst)+' avec '+fmt(r.max,0)+' ms.'+(where||' Analysez le trafic si cela se reproduit.');
  if(r.spikes)return 'Connexion stable, avec '+count(r.spikes,'pic isolé','pics isolés')+'. Le plus haut a atteint '+fmt(r.max,0)+' ms à '+clock(r.worst)+'.';
  return 'Connexion stable pendant toute la session.';
}
export function sessionText(r){
  return ['Velox · Rapport de session · '+sessionTarget(r),day(r.id)+' · '+clock(r.id)+' – '+clock(r.end)+' ('+lasting(r.end-r.id)+')',
    ...sessionFacts(r).map(([k,v])=>k+' : '+v),sessionVerdict(r),...(r.moments||[]).map(m=>time(m.at)+' · '+(m.ms<0?'aucune réponse':fmt(m.ms,0)+' ms')+' · '+reasons[m.cause]),'Mesure ICMP vers 1.1.1.1, une fois par seconde.'].join('\n');
}
const reasons={up:'Gros envoi de ce PC',down:'Grosse réception de ce PC',home:'Wi-Fi ou câble',line:'Ligne ou autre appareil',other:'Autre chose que ce PC','':'Inconnue'};
// What happened at each of the worst moments, oldest first.
export function momentsTable(r){
  const rate=v=>v<0?'—':speed(v);
  return '<table class="trafficTable momentTable"><thead><tr><th scope="col">Heure</th><th scope="col">Ping</th><th scope="col">Envoi</th><th scope="col">Réception</th><th scope="col">Cause probable</th></tr></thead><tbody>'+
    r.moments.map(m=>'<tr><th scope="row">'+time(m.at)+(m.lasts>=1000?' <small>'+lasting(m.lasts)+'</small>':'')+'</th><td>'+(m.ms<0?'aucune réponse':fmt(m.ms,0)+' ms'+(m.lost?' <small>'+count(m.lost,'perte','pertes')+'</small>':''))+'</td><td>'+rate(m.up)+'</td><td>'+rate(m.down)+'</td><td>'+reasons[m.cause]+'</td></tr>').join('')+'</tbody></table>';
}
// One vertical bar per interval: its highest reply. Red marks lost replies.
export function sessionChart(r){
  const top=Math.max(50,...r.series),w=600/r.series.length;
  const bars=r.series.map((v,i)=>{
    const h=v<0?100:Math.max(2,v*100/top),x=(i*w).toFixed(1),width=Math.max(1,w-1).toFixed(1);
    const color=r.losses[i]?'#ff7b78':v-r.median>=30?'#ffb451':'#4d96ff';
    return '<rect x="'+x+'" y="'+(100-h).toFixed(1)+'" width="'+width+'" height="'+h.toFixed(1)+'" fill="'+color+'"'+(v<0?' opacity=".45"':'')+'/>';
  }).join('');
  return '<figure class="sessionChart"><svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="Latence maximale au fil de la session, jusqu’à '+fmt(r.max,0)+' ms">'+bars+'</svg>'+
    '<figcaption><span>'+clock(r.id)+'</span><span>Maximum '+fmt(r.max,0)+' ms · <i class="late"></i>pic · <i class="lost"></i>perte</span><span>'+clock(r.end)+'</span></figcaption></figure>';
}

export function initSessions({desktop,modal,btn,icon,read,save,notify,copy}){
  const $=q=>document.querySelector(q);
  const stored=read('sessions',[]);
  let list=(Array.isArray(stored)?stored:[]).filter(validSession).slice(0,KEPT),shown=0;
  const tracked=()=>read('track',true)!==false;
  desktop?.SetTracking?.(tracked());
  function show(index=0){
    shown=Math.min(Math.max(0,+index||0),Math.max(0,list.length-1));
    const r=list[shown];
    const toggle='<label class="switchRow"><span><strong>Mesurer pendant les sessions</strong><small>Un ping par seconde vers 1.1.1.1, même fenêtre réduite.</small></span><input id="trackSessions" type="checkbox"'+(tracked()?' checked':'')+'></label>';
    const pick=list.length>1?'<label class="formfield"><span class="srOnly">Session</span><div class="pick"><select id="sessionPick">'+list.map((s,i)=>'<option value="'+i+'"'+(i===shown?' selected':'')+'>'+esc(day(s.id)+' · '+clock(s.id)+' · '+sessionTarget(s))+'</option>').join('')+'</select>'+icon('ChevronDown')+'</div></label>':'';
    modal('Rapport de session',r?
      pick+(list.length>1?'':'<p><b>'+esc(sessionTarget(r))+'</b> · '+day(r.id)+' à '+clock(r.id)+'</p>')+
      '<div class="report plain">'+sessionFacts(r).map(([k,v])=>'<div><span>'+k+'</span><b>'+v+'</b></div>').join('')+'</div>'+sessionChart(r)+
      '<p>'+lasting(r.end-r.id)+' · '+sessionVerdict(r)+'</p>'+toggle:
      '<p>Velox mesure la latence pendant un boost ou un Focus, même si la fenêtre est réduite. Le rapport s’affiche à la fin de la session, après au moins une minute.</p>'+toggle,
      (r?btn('eraseSessions','Effacer','Trash2')+btn('copySession','Copier','Copy')+(r.moments?.length?btn('moments','Pires moments','Search'):''):'')+btn('close','Fermer','','primary'));
    if($('#sessionPick'))$('#sessionPick').onchange=e=>show(e.target.value);
    $('#trackSessions').onchange=e=>{save('track',e.target.checked);desktop?.SetTracking?.(e.target.checked)};
  }
  function moments(){
    const r=list[shown];
    if(!r?.moments?.length)return;
    modal('Pires moments','<p>'+(causes[r.cause]||' Velox compare chaque moment difficile au trafic de ce PC et à la réponse de la box.').trim()+'</p>'+momentsTable(r)+
      '<p class="sm">Envoi et réception sont les débits de ce PC à ce moment. La cause reste une estimation.</p>',btn('sessionBack','Retour','ArrowLeft')+btn('traffic','Analyser le trafic','ScanSearch','primary'));
  }
  // Ask Go for a finished session, store it, then let Go forget it.
  async function collect(){
    if(!desktop?.Report)return false;
    try{
      const r=await desktop.Report();
      if(!validSession(r))return false;
      if(!list.some(s=>s.id===r.id)){list=[r,...list].slice(0,KEPT);save('sessions',list)}
      await desktop.ReportSaved(r.id);
      notify('Session terminée · '+fmt(r.median,0)+' ms de médiane, '+count(r.spikes,'pic'),9000,'ok',{action:'sessions',label:'Voir le rapport'});
      return true;
    }catch{return false}
  }
  return {show,moments,collect,tracked,latest:()=>list,back:()=>show(shown),copy:()=>list[shown]&&copy(sessionText(list[shown])),
    erase(){list=[];save('sessions',list);show()}};
}
