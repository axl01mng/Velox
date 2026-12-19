import {initUpdates} from './updates.js';
import {version} from '../package.json';
import {animate,appear,initMotion,pop,reduceMotion,reveal} from './motion.js';
import {initFocus} from './focus.js';
import {makePing} from './ping.js';
import {cap,advice,grade,originText,resultText} from './latency.js';
import {watchRouter} from './router.js';
import {initHours} from './hours.js';
import {apps,catalogName,gameOrder,games,makeGames} from './games.js';
import {initWifi} from './wifi.js';
import {initDossier} from './dossier.js';
import {csv as csvStyle,lang,locale} from './locale.js';
import {initSessions} from './sessions.js';
import {initCompare} from './compare.js';
import {cleanExtra,initTraffic,validExtra} from './traffic.js';
import {clock,count,day,esc} from './text.js';
import {LayoutDashboard, SlidersHorizontal, History, Settings, Gauge, Zap, ChevronDown, Pause, Play, Info, ArrowLeft, ArrowDown, ArrowUp, Activity, AudioLines, Gamepad2, MonitorPlay, Globe, MonitorDown, Trash2, Download, X, Cloud, HardDrive, FolderSync, RefreshCw, Square, CircleCheck, Monitor, ShieldCheck, Lightbulb, Image, PackageOpen, Crosshair, Search, AppWindow, Copy, Plus, ScanSearch, ChartLine, Scale, CalendarClock, Router, Printer, Wifi} from 'lucide';
import {median,jitter,plans,throughput,variations} from './probe.js';
import {spark,drawChart,fmt,time} from './graph.js';
const icons={LayoutDashboard,SlidersHorizontal,History,Settings,Gauge,Zap,ChevronDown,Pause,Play,Info,ArrowLeft,ArrowDown,ArrowUp,Activity,AudioLines,Gamepad2,MonitorPlay,Globe,MonitorDown,Trash2,Download,X,Cloud,HardDrive,FolderSync,RefreshCw,Square,CircleCheck,Monitor,ShieldCheck,Lightbulb,Image,PackageOpen, Crosshair, Search, AppWindow, Copy, Plus, ScanSearch, ChartLine, Scale, CalendarClock, Router, Printer, Wifi};
const $=q=>document.querySelector(q), $$=q=>Array.from(document.querySelectorAll(q));
const icon=name=>'<svg class="'+name.toLowerCase()+'" aria-hidden="true" width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round">'+icons[name].map(([tag,attr])=>'<'+tag+' '+Object.entries(attr).map(([k,v])=>k+'="'+v+'"').join(' ')+'/>').join('')+'</svg>';
$$('[data-i]').forEach(el=>el.outerHTML=icon(el.dataset.i));
const key=$('meta[name=app-key]').content;
const desktop=window.go?.main?.Desktop;
const native=!!desktop||key.length===64;
const probe=makePing(key,desktop);
let connectedToDesktop=false;
if(desktop)document.documentElement.classList.add('desktop');
const sourceName=m=>m==='icmp'?'ICMP':m==='http'?'HTTP':'Auto';
const sourceTarget=m=>m==='icmp'?'1.1.1.1':'speed.cloudflare.com';
let sourceInChart=probe.mode;
let focusActive=null,marking=null;

const profiles=[
  {name:'Ping minimal',icon:'Gamepad2',color:'#69a4ff',rate:128,duration:60,desc:'Limite automatique des envois et priorité UDP pour le jeu choisi sur les réseaux compatibles.'},
  {name:'Streaming',icon:'MonitorPlay',color:'#b08bff',rate:1000,duration:120,desc:'Limite les envois concurrents pendant un direct.'},
  {name:'Navigation',icon:'Globe',color:'#34cfbc',rate:2000,duration:30,desc:'Garde un peu plus de débit pour les sauvegardes.'}
];
const rates=[32,64,128,250,500,1000,2000,5000,10000],durations=[15,30,60,120,240];
const mb=v=>v<1000?v+' kbit/s':(v/1000)+' Mbit/s';
const minutes=v=>v<60?v+' min':v/60+' h';
const metrics=[
  ['down','Téléchargement','Mbit/s','ArrowDown','#4d96ff','Débit reçu pendant environ trois secondes sur quatre transferts simultanés. Les tests rapides ou à données limitées gardent le meilleur débit de quelques transferts courts et peuvent sous-estimer une ligne rapide.'],
  ['up','Envoi','Mbit/s','ArrowUp','#ac7bff','Débit envoyé pendant environ trois secondes sur quatre transferts simultanés. Les tests rapides ou à données limitées utilisent quelques transferts courts. Quand des sauvegardes saturent l’envoi, un boost peut améliorer la réactivité.'],
  ['ping','Ping','ms','Activity','#2fd6a4','Médiane des cinq dernières réponses vers Cloudflare. Pendant un transfert, les délais de cette phase sont affichés séparément. La latence vers le serveur du jeu peut être différente.'],
  ['jitter','Gigue','ms','AudioLines','#ffb451','Écart moyen entre deux temps de réponse consécutifs. Plus la valeur est faible, plus la latence est régulière.']
];
function read(k,d){try{return JSON.parse(localStorage.getItem('velox.'+k))??d}catch{return d}}
let storage=true;
function save(k,v){try{localStorage.setItem('velox.'+k,JSON.stringify(v))}catch{storage=false}}
const defaults={profile:0,rate:128,duration:60,apps:[0],auto:true};
const valid=s=>s && !s.focus && validExtra(s.extra) && (!s.game||Number.isInteger(s.game)&&games[s.game]&&s.profile===0) && profiles[s.profile] && Number.isInteger(s.profile)&&rates.includes(s.rate)&&durations.includes(s.duration)&&Array.isArray(s.apps)&&s.apps.every(i=>Number.isInteger(i)&&apps[i]);
let config=read('options',null);
if(!valid(config))config={...defaults};
if(config.profile===0&&config.rate===500&&config.auto===undefined)config={...config,rate:128,auto:true};
let proposed=null,confirmed=null;

const prefs={auto:!navigator.connection?.saveData,limited:!!navigator.connection?.saveData,live:true,history:true,tray:true,keep:false,suggest:true,watch:false,...read('prefs',{})};
// The helpers below only run once every constant of this file exists.
const myGames=makeGames({read,save,changed:()=>syncOptions()});
// Go keeps working while the window sleeps: it must know these choices.
const best=key=>Math.round(Math.max(0,...history.map(h=>h[key]||0))*1000);
const syncOptions=()=>desktop?.SetOptions?.({tray:!!prefs.tray,keep:!!prefs.tray&&!!prefs.keep,suggest:!!prefs.suggest,watch:!!prefs.watch,up:best('up'),down:best('down'),...myGames.options()});
reduceMotion(prefs.reduce);
const transitionTo=initMotion();
let history=read('history',[]);
if(!Array.isArray(history))history=[];
history=history.filter(h=>h && Number.isFinite(h.t)&&[...metrics.map(m=>m[0]),"loadedUp","loadedDown"].every(k=>h[k]==null||Number.isFinite(h[k]))&&(+h.profile>=0&&+h.profile<profiles.length&&Number.isInteger(h.profile))).slice(0,100);
syncOptions();
let active=false,changing=false,until=0,controller=null,monitor=null,timeoutId=0,timer=0,failed=false,firstRun=true,quiet=false,appError='';
let data={down:null,up:null,ping:null,jitter:null},samples={down:[],up:[],ping:[],jitter:[]},points=[],last=null;
const elMetrics=$('#metrics'),dialog=$('#dialog');
if(desktop){
  const about=$('#download');
  about.className='iconBtn';
  about.title='À propos de Velox · Tests via Cloudflare';
  about.setAttribute('aria-label','À propos de Velox');
  $('.head .separator').after(about);
}
let toastTimer;
const toast=$('#toast');
function dismiss(){clearTimeout(toastTimer);toast.hidden=true}
function notify(msg,delay=3800,kind='info',report=false){
  dismiss();
  if(desktop)$('.page:not([hidden]) .titlebar').prepend(toast);
  toast.className=kind;
  toast.innerHTML=icon(kind==='ok'?'CircleCheck':'Info')+'<span></span>'+(report?'<button class="link" data-action="'+(report.action||'loadInfo')+'">'+(report.label||'Voir le bilan')+'</button>':'')+'<button class="iconBtn" aria-label="Fermer la notification" data-action="dismiss">'+icon('X')+'</button>';
  toast.querySelector('span').title=toast.querySelector('span').textContent=msg;toast.hidden=false;
  animate(toast,[{translate:'0 14px',opacity:.25},{translate:'0 0',opacity:1}],245);
  if(kind==='ok')pop(toast.firstChild);
  const expire=()=>{
    clearTimeout(toastTimer);
    toastTimer=setTimeout(()=>{if(!toast.matches(':hover,:focus-within'))dismiss()},delay);
  };
  toast.onpointerleave=toast.onfocusout=expire;
  expire();
}
async function copyText(text){
  try{
    if(desktop&&window.runtime?.ClipboardSetText){if(await window.runtime.ClipboardSetText(text)===false)throw Error()}
    else await navigator.clipboard.writeText(text);
    // The click ripple can be the last child: look for the label itself.
    const label=[...($('#modal [data-action^=copy]')?.childNodes||[])].find(n=>n.nodeType===3);
    if(label&&dialog.open){label.data='Copié';setTimeout(()=>{label.data='Copier'},1800)}
    else notify('Bilan copié.',2600,'ok');
  }catch{notify('Copie impossible. Réessayez.')}
}
const gradeBadge=g=>'<span class="grade g'+g.letter+'">'+g.letter+'</span>';
function modal(title,body,buttons=''){
  $('#modal').innerHTML='<div class="cardHead"><h2 id="modalHeading">'+title+'</h2><button class="iconBtn" aria-label="Fermer" data-action="close">'+icon('X')+'</button></div><div class="dialogBody">'+body+'</div>'+ (buttons?'<div class="actions">'+buttons+'</div>':'');
  if(!dialog.open)dialog.showModal();
  else if(!$('#quickGame'))appear($('#modal'));
}
dialog.addEventListener('click',e=>{if(e.target===dialog)dialog.close()});
const btn=(a,t,ic='',cls='')=>'<button class="btn '+cls+'" data-action="'+a+'">'+(ic?icon(ic):'')+t+'</button>';
const symbol=(ic,color)=>'<span class="symbol" style="--accent:'+color+'">'+icon(ic)+'</span>';
elMetrics.innerHTML=metrics.map(([id,label,unit,ic,c])=>'<button class="card metric" style="--ink:'+c+'" data-action="metric" data-id="'+id+'" id="'+id+'" title="Comprendre la mesure"><span class="inline metricTitle">'+symbol(ic,c)+label+'</span><span class="metricVal"><b>—</b><span>'+unit+'</span><svg class="spark" viewBox="0 0 100 42" preserveAspectRatio="none" aria-hidden="true"></svg></span></button>').join('');
function renderMetrics(){
  metrics.forEach(([id,label,unit,ic,c])=>{
    const el=$('#'+id+' b'),val=data[id];
    const value=fmt(val,(id==='ping'||val>=100)?0:val<1?2:1);
    if(el.textContent!==value){
      el.textContent=value;
      el.classList.toggle('long',value.length>5);
      if(val!=null&&!$('#accueil').hidden)animate(el,[{translate:'0 3px',color:c},{translate:'0 0',color:'#f6f8ff'}],180);
    }
    const svg=$('#'+id+' .spark'),points=samples[id];
    if(svg.series===points&&svg.count===points.length)return;
    const fresh=!svg.childElementCount;
    svg.series=points;svg.count=points.length;
    svg.innerHTML=spark(id,c,points);
    if(fresh&&svg.childElementCount&&!$('#accueil').hidden)reveal(svg);
  });
}
function chart(){
  const live=(prefs.live||!!controller)&&navigator.onLine&&!failed;
  const empty=!navigator.onLine?'Hors ligne':failed?'Mesure indisponible':live?'Mesure en cours…':'Suivi en pause';
  drawChart($('#plot'),points,+$('#range').value,empty,live);
}
function clearPing(){
  points=[];data.ping=null;data.jitter=null;samples.ping=[];samples.jitter=[];
  renderMetrics();chart();
}
function sourceInfo(){
  const m=probe.mode;
  const message=m==='icmp'?'Windows utilise les réponses ICMP de 1.1.1.1, en millisecondes. Une réponse de moins de 1 ms peut être arrondie à 0 par Windows.':m==='auto'?'Le prochain test tentera une mesure ICMP vers 1.1.1.1.':(native?'Le ping ICMP est indisponible. ':'')+'Le délai HTTP mesure un aller-retour vers speed.cloudflare.com et inclut le traitement de la requête.';
  modal('Mesure du ping','<p>'+message+'</p><p>Le graphique affiche les réponses individuelles et la carte Ping la médiane des cinq dernières réponses hors transfert. Les valeurs sous le graphique correspondent au dernier test terminé.</p><p>Pour vérifier le gain dans une application, comparez son propre indicateur de latence sur le même serveur avec et sans Focus.</p>',btn('close','Compris','','primary'));
}
function updateSource(){
  if(sourceInChart!==probe.mode){clearPing();sourceInChart=probe.mode}
  $('#source').textContent=sourceName(probe.mode);
  $('#source').title=probe.fallback?'ICMP indisponible · Mesure HTTP':probe.mode==='auto'?'Sélection automatique':sourceTarget(probe.mode);
  $('#source').classList.toggle('fallback',probe.fallback);
}

new ResizeObserver(chart).observe($('#plot'));
$('#range').onchange=()=>{chart();reveal($('#chart'))};
function connection(){
  updateSource();
  const connected=navigator.onLine;
  $('#latencyStats').classList.toggle('old',!connected||failed);
  $('#status').classList.toggle('off',!connected||failed);
  $('#network').textContent=!connected?'Hors ligne':failed?'Test indisponible':'En ligne';
  const live=(prefs.live||!!controller) && connected && !failed;
  $('#live').classList.toggle('off',!live);
  $('#live span').textContent=!connected?'Hors ligne':failed?'Indisponible':controller?'Test':prefs.live?'En direct':'En pause';
  $('#pause').innerHTML=icon(prefs.live?'Pause':'Play');
  $('#pause').title=prefs.live?'Suspendre le suivi':'Reprendre le suivi';
  $('#pause').setAttribute('aria-label',$('#pause').title);
  chart();
}
function addPoint(v,phase='idle'){
  updateSource();
  if(points.length && Date.now()-points.at(-1).t>30000){points=[];samples.ping=[]}
  points.push({v,t:Math.max(Date.now(),(points.at(-1)?.t||0)+1),phase});points=points.slice(-750);
  // Keep the idle window independent of the loaded chart series. Its first
  // post-test reply extends the tested baseline instead of erasing jitter.
  if(phase==='idle'){
    const a=[...samples.ping,v].slice(-24);
    samples.ping=a;samples.jitter=variations(a);
    data.ping=median(a.slice(-5));data.jitter=jitter(a);
  }
  failed=false;connection();renderMetrics();
}
let liveFailures=0;
function schedule(delay=2000){
  clearTimeout(timer);
  if(!prefs.live||changing||controller||quiet||document.hidden||!navigator.onLine||$('#accueil').hidden)return;
  timer=setTimeout(async()=>{
    if(monitor)return;
    const c=monitor=new AbortController();
    try{
      await probe.choose(c.signal);
      const v=await probe.measure(c.signal);
      if(!c.signal.aborted){liveFailures=0;addPoint(v)}
    }catch{
      if(!c.signal.aborted){
        liveFailures++;failed=true;clearPing();
        if(liveFailures>=2&&probe.mode==='icmp')probe.useHttp();
        connection()
      }
    }
    finally{if(monitor===c){monitor=null;schedule(failed?(liveFailures<3?1200:6000):points.length<16?300:2000)}}
  },delay);
}
function pauseMonitor(){clearTimeout(timer);monitor?.abort();monitor=null}
function setLive(val){prefs.live=val;save('prefs',prefs);pauseMonitor();connection();schedule(0)}
const isPartial=result=>!!result&&['down','up','loadedDown','loadedUp'].some(key=>result[key]==null);
const phases=['Latence','Réception','Envoi'];
const progress=$('#testProgress');
function advance(step,portion){
  const done=step+Math.max(0,Math.min(1,portion));
  [...progress.children].forEach((el,i)=>el.style.setProperty('--done',Math.min(1,Math.max(0,done-i))));
  progress.setAttribute('aria-valuenow',Math.round(done*100/3));
  progress.setAttribute('aria-valuetext',phases[step]+' · Étape '+(step+1)+' sur 3');
}
function testState(step){
  const running=step!==undefined;
  const phase=running?phases[step]+' · '+(step+1)+'/3':'';
  document.body.classList.toggle('testing',running);
  $$('.testBtn').forEach(el=>{
    el.innerHTML=running?icon('Square')+'<span>Arrêter le test</span><span class="short">Arrêter</span>':icon('Gauge')+'Lancer un test';
    el.title=running?'Arrêter le test · '+phase:prefs.limited?'Test à données limitées · 20 Mo au maximum':'Test complet · 270 Mo au maximum selon le débit';
    el.setAttribute('aria-label',running?'Arrêter le test · '+phase:'Lancer un test');
  });
  const out=$('#lastTest');
  out.hidden=!running&&!last;
  out.disabled=running;
  const partial=isPartial(last),note=grade(last);
  out.classList.toggle('incomplete',!!partial);
  out.innerHTML=running?phase:last?icon(partial?'Info':'CircleCheck')+'<span>Dernier test à '+clock(last.t)+(note?' · Note '+note.letter:'')+'</span><span class="short">Bilan</span>':'';
  out.title=running?phase:partial?'Test partiel · Voir les mesures disponibles':'Voir le bilan du dernier test';
  out.setAttribute('aria-label',running?phase:last?out.title+' à '+time(last.t):'');
  progress.hidden=!running;
  if(running)advance(step,0);
  $$('.metric').forEach(el=>el.classList.toggle('measuring',el.id===['ping','down','up'][step]));
}
const emptyHistory=()=>'<div class="empty">'+icon('History')+'<p class="muted">'+(prefs.history?'Aucun test enregistré.':'L’enregistrement des tests est désactivé.')+'</p>'+btn('test','Lancer un test','Gauge','testBtn')+'</div>';
function renderLoaded(){
  $('#latencyStats').title=last?'Dernier test · '+time(last.t)+' · '+sourceName(last.source||'http'):'Mesures du dernier test';
  $('#latencyStats').innerHTML=[['Au repos',last?.ping,'#34d5a5'],['En réception',last?.loadedDown,'#69a5ff'],['En envoi',last?.loadedUp,'#bb97ff']].map(([label,v,c])=>'<span style="--c:'+c+'">'+label+' <b>'+(v==null?'—':fmt(v,0)+' ms')+'</b></span>').join('');
}
function loadInfo(){
  const show=(v,n)=>{
    if(v==null||last.ping==null)return 'Pas assez de réponses';
    const d=v-last.ping;
    return fmt(v)+' ms · '+(d>0?'+':'')+fmt(d)+' ms · '+count(n,'mesure');
  };
  const n=key=>Number.isSafeInteger(last[key])?last[key]:0;
  dismiss();
  const report=last?'<div class="report">'+metrics.map(([id,label,unit,ic,c])=>'<div style="--ink:'+c+'">'+icon(ic)+'<span>'+label+'</span><b>'+fmt(last[id])+(last[id]!=null?' '+unit:'')+'</b></div>').join('')+'</div>':'';
  const g=grade(last);
  const score=g?'<div class="summary score">'+gradeBadge(g)+'<div><b>'+g.label+'</b><small>'+(g.rise>=1?'Le ping monte de '+fmt(g.rise,0)+' ms au maximum pendant les transferts.':'Le ping ne monte pas pendant les transferts.')+'</small></div></div>':'';
  const from=originText(last);
  const where=from?'<div class="summary origin">'+symbol('Router','#78a9ff')+'<div><b>'+from[0]+'</b><small>'+from[1]+'</small></div></div>':'';
  const note=isPartial(last)?'<div class="partialNote">'+icon('Info')+'Test partiel · Certaines mesures manquent.</div>':'';
  modal(last?'Bilan du test':'Ping pendant les transferts',note+score+where+report+
    (last?'<div class="summary">'+symbol('Activity','#2fd6a4')+'<div><b>'+sourceName(last.source||'http')+' · Au repos · '+fmt(last.ping)+' ms</b><small>En réception · '+show(last.loadedDown,n('samplesDown'))+'</small><small>En envoi · '+show(last.loadedUp,n('samplesUp'))+'</small><small>'+count(n('missed'),'sonde')+' sans réponse · '+time(last.t)+'</small></div></div>':'')+
    '<p>'+advice(last).replace(/^Test partiel[.] /,'')+'</p><p class="sm">Le test compare la latence médiane au repos et pendant les transferts vers Cloudflare. Le ping sur un serveur de jeu peut être différent.</p>',btn('close','Fermer')+(last?btn('copyResult','Copier','Copy'):'')+(last?.link?.kind==='wifi'&&desktop?.Wifi?btn('wifi','Wi-Fi','Wifi'):'')+btn('configure','Optimisation','SlidersHorizontal','primary'));
  $$('.report>div').forEach((v,i)=>appear(v,i*28));
}
const testName=h=>h.quick?'Rapide':h.kind==='limited'?'Limité':'Complet';
// Full tests saved before the sustained transfer used today's limited plan.
const testPlan=h=>h.quick?'quick':h.kind||'limited';
function comparison(){
  const el=$('#compare');
  el.hidden=true;
  const all=history.filter(h=>h.ping!=null && h.jitter!=null && !h.mixed);
  const a=all[0];
  if(!a)return;
  const b=all.find(h=>testPlan(h)===testPlan(a) && (h.source||'http')===(a.source||'http') && h.active!==a.active);
  if(!b){
    if(all.some(h=>h.active!==a.active)){
      el.innerHTML='<div class="summary">'+symbol('Info','#78a9ff')+'<div><b>Comparer le ping</b><small>Pour comparer les résultats, lancez deux tests du même type avec la même méthode (ICMP ou HTTP), un avec et un sans boost.</small></div></div>';
      el.hidden=false;
    }
    return;
  }
  const on=a.active?a:b,off=a.active?b:a;
  const delta=v=>(v>0?'+':'')+fmt(v)+' ms';
  const extra=[['Réception','loadedDown'],['Envoi','loadedUp']].filter(([,k])=>on[k]!=null&&off[k]!=null).map(([label,k])=>label+' '+delta(on[k]-off[k])).join(' · ');
  const date=t=>day(t)+' à '+time(t);
  el.innerHTML='<div class="summary">'+symbol('Activity','#47d7af')+'<div><b>Écart avec le boost · Ping '+delta(on.ping-off.ping)+' · Gigue '+delta(on.jitter-off.jitter)+'</b>'+(extra?'<small>'+extra+'</small>':'')+'<small>'+testName(on)+' · test avec boost du '+date(on.t)+' comparé au test sans boost du '+date(off.t)+'. Une valeur négative indique une baisse. Les conditions de test peuvent varier.</small></div></div>';
  el.hidden=false;
}
function renderHistory(){
  comparison();
  $('#export').disabled=$('#clear').disabled=!history.length;
  $('#count').textContent=count(history.length,'test');
  const cell=(n,unit)=>'<td>'+fmt(n)+' <span>'+(n!=null?unit:'')+'</span></td>';
  $('#records').innerHTML=history.length?'<table><thead><tr><th>Date et heure</th><th>Téléchargement</th><th>Envoi</th><th>Au repos</th><th>En réception</th><th>En envoi</th><th>Gigue</th><th>Boost</th></tr></thead><tbody>'+history.map(h=>'<tr><td>'+day(h.t)+' · '+time(h.t)+'<br><span>'+testName(h)+' · '+sourceName(h.source||'http')+(isPartial(h)?' · Partiel':'')+(grade(h)?' · Note '+grade(h).letter:'')+'</span></td>'+cell(h.down,'Mbit/s')+cell(h.up,'Mbit/s')+cell(h.ping,'ms')+cell(h.loadedDown,'ms')+cell(h.loadedUp,'ms')+cell(h.jitter,'ms')+'<td class="'+(h.active?'boosted':'')+'">'+(h.mixed?'Modifié pendant le test':h.active?h.focus?'Mode Focus':((Number.isInteger(h.game)&&h.game>0&&games[h.game]?.[0])||profiles[h.profile].name):'Inactif')+'</td></tr>').join('')+'</tbody></table>':emptyHistory();
}
async function exportCSV(){
  const lines=history.map(h=>[new Date(h.t).toISOString(),testName(h),sourceName(h.source||'http'),...[h.down,h.up,h.ping,h.loadedDown,h.loadedUp,h.jitter].map(v=>v==null?'':v.toFixed(2).replace('.',csvStyle.decimal)),h.mixed?'Modifié pendant le test':h.active?h.focus?'Mode Focus':((Number.isInteger(h.game)&&h.game>0&&games[h.game]?.[0])||profiles[h.profile].name):'Inactif',grade(h)?.letter||'',...['idle','down','up'].map(k=>h.box?.[k]==null?'':h.box[k].toFixed(2).replace('.',csvStyle.decimal))].join(csvStyle.separator));
  const titles=['Date UTC','Test','Méthode','Téléchargement (Mbit/s)','Envoi (Mbit/s)','Ping au repos (ms)','Ping en réception (ms)','Ping en envoi (ms)','Gigue (ms)','Boost','Note','Box au repos (ms)','Box en réception (ms)','Box en envoi (ms)'];
  const csv='\ufeff'+titles.join(csvStyle.separator)+'\r\n'+lines.join('\r\n');
  if(desktop){
    const button=$('#export');
    button.disabled=true;
    try{
      if(await desktop.SaveCSV(csv))notify('Historique enregistré.',3400,'ok');
    }catch{notify('Export impossible. Choisissez un fichier .csv dans un dossier accessible.',5200)}
    finally{button.disabled=!history.length}
    return;
  }
  const a=document.createElement('a');
  a.href=URL.createObjectURL(new Blob([csv],{type:'text/csv;charset=utf-8'}));
  a.download='Velox-tests.csv';a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1000);
}
async function test(quick=false){
  if(changing){notify('Attendez la fin du changement de priorité.');return}
  if(controller){controller.abort();return}
  if(!navigator.onLine){notify('Reconnectez-vous à Internet pour lancer le test.');return}
  pauseMonitor();
  const c=controller=new AbortController(),signal=c.signal;
  const oldData={...data},oldSamples={...samples},values=[],before=points.slice(),oldSource=sourceInChart;
  let missed=0,near=null;
  const load={},kind=quick?undefined:prefs.limited?'limited':'full',plan=plans[kind||'quick'];
  const onStart=active,originalEnd=until,profile=config.profile,game=config.game||0,focus=!!focusActive;
  let completed=false;
  try{
    dismiss();testState(0);connection();
    const link=await desktop?.Link?.().catch(()=>null);
    const wifi=link?.kind==='wifi'&&!quick?await desktop.Wifi?.().catch(()=>null):null;
    if(signal.aborted)return;
    await probe.choose(signal,true);
    if(!quick&&desktop?.Router)near=watchRouter(()=>desktop.Router(),signal);
    let fallbackTried=false;
    for(;;){
      if(signal.aborted)return;
      updateSource();
      // Warm the transport separately. Keep the two protocols out of each
      // other's baselines even when the network filters ICMP partway through.
      const wanted=quick?5:10;
      let failures=0;
      for(let i=0;i<=wanted+2&&values.length<wanted;i++){
        try{
          const v=await probe.measure(signal);
          if(signal.aborted)return;
          if(i>0){if(!values.length)samples.ping=[];values.push(v);advance(0,values.length/wanted);addPoint(v)}
        }catch{
          if(signal.aborted)return;
          if(i>0)missed++;
          if(++failures>=2)break;
        }
      }
      if(values.length>=Math.ceil(wanted*.7))break;
      if(probe.mode==='icmp'&&!fallbackTried){
        probe.useHttp();values.length=0;missed=0;fallbackTried=true;continue;
      }
      throw Error('baseline');
    }
    liveFailures=0;
    for(const dir of ['down','up']){
      const step=dir==='down'?1:2;testState(step);near?.enter(dir);
      const result=await throughput(dir,plan,signal,(value,a,portion)=>{advance(step,portion);data[dir]=value;samples[dir]=a;renderMetrics()},probe.measure,(v,phase)=>{if(!signal.aborted)addPoint(v,phase)},probe.ready);
      if(signal.aborted)return;
      load[dir]=result;
      data[dir]=result.value;samples[dir]=result.samples;renderMetrics();
    }
    const box=await near?.stop();
    if(signal.aborted)return;
    last={...data,focus,box,source:probe.mode,missed:missed+load.down.missed+load.up.missed,loadedUp:load.up.loaded,loadedDown:load.down.loaded,samplesUp:load.up.count,samplesDown:load.down.count,ping:median(values),jitter:jitter(values),quick,kind,link:link?.kind?link:undefined,wifi:wifi?.state==='ok'?wifi:undefined,brief:!load.down.conclusive||!load.up.conclusive,t:Date.now(),active:active&&onStart,mixed:onStart!==active||originalEnd!==until||active&&Date.now()>=until,profile,game};
    if(prefs.history){history=[last,...history].slice(0,100);save('history',history);syncOptions()}
    completed=true;renderHistory();renderLoaded();showConfig();
    const partial=isPartial(last);
    const fallback=probe.fallback?' · ICMP indisponible, mesure HTTP':'';
    if(partial)notify('Test partiel · Certaines mesures sont indisponibles'+fallback,6500,'info',true);
    else if(!quick||probe.fallback)notify('Test terminé · '+fmt(last.ping)+' ms au repos'+fallback,7000,'ok',true);
    if(!quick&&!partial&&!$('#accueil').hidden){
      pop($('#ping .symbol'));
      animate($('#latencyStats'),[{backgroundColor:'#36dbae20'},{backgroundColor:'transparent'}],700);
    }
  }catch{if(!signal.aborted){failed=true;notify('Pas assez de réponses pour mesurer le ping. Vérifiez votre connexion.',5200)}}
  finally{
    near?.stop();
    if(!completed){
      data=oldData;samples=oldSamples;points=before;
      if(!navigator.onLine||failed||oldSource!==probe.mode){clearPing()}
      if(signal.aborted&&navigator.onLine)notify('Test arrêté.');
    }else{
      data.ping=median(values.slice(-5));data.jitter=last.jitter;
      samples.ping=values;samples.jitter=variations(values);
    }
    controller=null;testState();renderMetrics();connection();diagnostic();schedule(failed?2200:200);
  }
}
function diagnostic(){
  $('#diag').innerHTML='<h2>'+icon('Lightbulb')+'Conseil réseau</h2><p>'+advice(last)+'</p>';
}
function currentRate(){
  if(!config.auto||active||changing)return config.rate;
  if(!last?.up||Date.now()-last.t>600000)return 128;
  return cap(last.up,limitedCount(),last.loadedUp,last.ping);
}
const limitedCount=()=>config.apps.length+(config.extra?.length||0);
const limitedNames=()=>[...config.apps.map(i=>apps[i][0]),...(config.extra||[]).map(n=>n.replace(/\.exe$/i,''))];
function isReady(){return limitedCount()>0 || !!config.game}
function autoLabel(){
  const count=limitedCount();
  if(!count)return 'Aucun envoi limité. Seule la priorité du jeu sera appliquée si un jeu est choisi.';
  if(!config.auto)return 'Plafond individuel pendant le boost. Les transferts sélectionnés peuvent prendre plus de temps.';
  const txt=mb(currentRate())+' par application. ';
  if(active)return txt+'Limite fixée au démarrage du boost.';
  if(!last?.up||Date.now()-last.t>600000)return txt+'Un test récent permet d’ajuster le plafond.';
  const share=last.loadedUp!=null && last.loadedUp-last.ping>=30?4:8;
  return txt+'Cible de '+share+' % du débit d’envoi mesuré, répartie entre les applications cochées. Plafonds de 32 à 250 kbit/s.';
}
async function detectApps(){
  if(!native||active||changing)return;
  const note=$('#detectionNote');
  if($('#detect').getAttribute('aria-busy')==='true')return;
  $('#detect').setAttribute('aria-busy','true');
  note.textContent='Recherche des applications ouvertes…';
  try{
    const found=await api('detect');
    if(active||changing)return;
    const known=found.apps.filter(i=>Number.isInteger(i)&&apps[i]);
    const g=found.games.filter(i=>i>0&&Number.isInteger(i)&&games[i]);
    if(!known.length&&!g.length){note.textContent='Aucun programme de la liste détecté. Vérifiez vos sélections manuellement.';return}
    config.apps=known;
    if(g.length){
      if(config.profile!==0){config.profile=0;config.auto=true;config.rate=128}
      config.game=g.includes(config.game)?config.game:g[0];
    }
    note.textContent='Programmes ouverts reconnus · '+[...known.map(i=>apps[i][0]),...g.map(i=>games[i][0])].join(', ')+'. Vérifiez les choix avant activation. Un programme ouvert ne transfère pas forcément des données.';
    commit();
    $$('#appList details').forEach(d=>{if(d.querySelector(':checked'))d.open=true});
  }catch{note.textContent='Détection indisponible. Vous pouvez choisir les applications manuellement.'}
  finally{$('#detect').removeAttribute('aria-busy');note.title=note.textContent;
    if(desktop&&getComputedStyle(note).display==='none')notify(note.textContent);
  }
}
const options=(a,fn)=>a.map(v=>'<option value="'+v+'">'+fn(v)+'</option>').join('');
$('#mode').innerHTML=options([0,1,2],v=>profiles[v].name);
$('#duration').innerHTML=options(durations,minutes);
$('#game').innerHTML=options(gameOrder,i=>games[i][0]);
$('#detect').hidden=$('#detectionNote').hidden=!native;
$('#rate').innerHTML='<option value="auto">Automatique</option>'+options(rates,mb);
$('#profiles').innerHTML=profiles.map(({icon:ic,name,color},i)=>'<button class="profile" style="--accent:'+color+'" data-action="profile" data-profile="'+i+'">'+icon(ic)+name+'<span class="radio"></span></button>').join('');
const appGroups=[['Synchronisation',0,6],['Partage de fichiers',6,apps.length]];
$('#appList').innerHTML=appGroups.map(([label,from,to],idx)=>{
  const rows=apps.slice(from,to).map(([name,exe,ic,c],n)=>'<label class="appRow" title="'+exe+'">'+symbol(ic,c)+'<span><strong>'+name+'</strong><small>'+exe+'</small></span><input type="checkbox" value="'+(from+n)+'" aria-label="Limiter '+name+'"></label>').join('');
  const more=native&&idx===appGroups.length-1?'<button type="button" class="appRow" id="moreApps" data-action="moreApps">'+symbol('Plus','#9fb4d8')+'<span><strong>Autres programmes</strong><small></small></span><span class="stepTag"></span></button>':'';
  return '<details '+(desktop||!idx||config.apps.some(i=>i>=from&&i<to)?'open':'')+'><summary>'+label+'<small></small>'+icon('ChevronDown')+'</summary><div class="groupRows">'+rows+more+'</div></details>';
}).join('');
function showConfig(){
  const blocked=active||changing;
  focusMode.sync();
  document.body.classList.toggle('boosting',active);
  document.body.classList.toggle('changing',changing);
  $$('#appList details').forEach(group=>{
    group.querySelector('small').textContent=[...group.querySelectorAll('input')].filter(el=>config.apps.includes(+el.value)).length+' / '+group.querySelectorAll('input').length;
  });
  for(const name of ['mode','rate','duration']){
    $('#'+name).value=config[name==='mode'?'profile':name];$('#'+name).disabled=blocked;
  }
  if(config.auto&&!active&&!changing)config.rate=currentRate();
  if(config.auto)$('#rate').value='auto';
  $('#rate').disabled=blocked||!limitedCount();
  if($('#moreApps')){
    const extra=config.extra||[];
    $('#moreApps').disabled=blocked;
    $('#moreApps').title=extra.length?'Limités aussi · '+extra.join(', '):'Choisir d’autres programmes à limiter';
    $('#moreApps small').textContent=extra.length?extra.map(n=>n.replace(/\.exe$/i,'')).join(', '):'Choisir un programme ouvert';
    $('#moreApps .stepTag').textContent=extra.length;
    $('#moreApps .stepTag').hidden=!extra.length;
  }
  $('#autoRate').textContent=autoLabel();
  $('#gameField').hidden=config.profile!==0;
  $('#game').value=config.game||0;
  $('#game').disabled=$('#detect').disabled=blocked;
  $('#gameDescription').textContent=config.game?'Windows marque le trafic UDP de '+games[config.game][0]+' comme prioritaire (DSCP 46). L’effet dépend du routeur.':'Choisissez un jeu pour donner la priorité à ses paquets UDP sur les réseaux compatibles.';
  const detail=config.game?games[config.game][0]+' · Priorité UDP':(config.auto?'Envoi auto · ':'Envoi · ')+mb(config.rate)+' par appli';
  $('#profileDetail').innerHTML='<span>'+(!isReady()?'Sélectionner les applications':detail)+'</span>'+icon('SlidersHorizontal');
  $$('.profile').forEach((el,i)=>{el.setAttribute('aria-pressed',config.profile===i);el.disabled=blocked});
  $$('#appList input').forEach((el,i)=>{el.checked=config.apps.includes(i);el.disabled=blocked});
  $('#saveInfo').textContent=blocked?'Les réglages seront disponibles après l’arrêt du boost.':storage?'Réglages enregistrés sur cet appareil.':'Réglages conservés jusqu’à la fermeture de la fenêtre.';
  $$('.boostBtn').forEach(b=>{
    b.innerHTML=changing?icon('RefreshCw')+'Veuillez patienter…':active?icon('Square')+'Arrêter le boost':icon('Zap')+'Activer le boost';b.disabled=changing;
  });
  $('#badge').classList.toggle('on',active);
  $('#badge span').textContent=active?'Actif':'Inactif';
  $('.heroHeading h2').textContent=focusActive?'Mode Focus':'Boost réseau';
  if(focusActive){
    $('#profileDetail').href='#focus';$('#profileDetail span').textContent='Focus · '+focusActive.focus;
    $$('.profile').forEach(b=>b.setAttribute('aria-pressed','false'));
    if(!changing)$$('.boostBtn').forEach(b=>b.innerHTML=icon('Square')+'Arrêter le Focus');
  }else $('#profileDetail').href='#optimisation';
  $('#profileDetail').title=$('#profileDetail span').textContent;
  updateClock();
}
function updateClock(){
  const t=Math.max(0,Math.ceil((until-Date.now())/1000));
  const track=$('.hero .sessionTrack');
  track.hidden=!active;
  $('#focusTrack').hidden=!focusActive;
  if(active)document.body.style.setProperty('--done',Math.min(1,Math.max(0,1-t/((focusActive||config).duration*60))));
  if(focusActive&&!changing)$('#focusState').textContent='Actif · '+Math.floor(t/60)+':'+String(t%60).padStart(2,'0');
  const desc=$('#heroDesc');
  const game=config.game?games[config.game][0]:'';
  if(active){
    if(!desc.firstElementChild)desc.innerHTML='<span></span><span></span>';
    desc.firstElementChild.textContent=focusActive||game?'Priorité à '+(focusActive?.focus||game):profiles[config.profile].name+' · '+mb(config.rate)+' par application';
    desc.lastElementChild.textContent=' · '+Math.floor(t/60)+' min '+String(t%60).padStart(2,'0')+' s restantes.';
    desc.title=desc.textContent;
    return;
  }
  const base=config.profile===0?(game?'Priorisez les paquets de '+game+' sur les réseaux compatibles.':'Réduisez les pics de ping en limitant les envois en arrière-plan.'):'Libérez de la bande passante en limitant les envois en arrière-plan.';
  desc.title=desc.textContent=base;
}
function commit(){
  const extra=cleanExtra(config.extra,apps,config.game?games[config.game].slice(1):[]);
  if(extra)config.extra=extra;else delete config.extra;
  save('options',config);showConfig();
}
function changeProfile(id){
  if(changing||active)return;
  const p=profiles[id];
  config={...config,profile:id,rate:p.rate,duration:p.duration,auto:id===0};
  if(id!==0)delete config.game;
  commit();
  notify(p.name+' · '+(config.auto?'Envoi automatique':mb(p.rate)+' par application')+' pendant '+minutes(p.duration));
}
$('#mode').onchange=e=>changeProfile(+e.target.value);
$('#rate').onchange=e=>{config.auto=e.target.value==='auto';config.rate=config.auto?128:+e.target.value;commit()};
$('#game').onchange=e=>{if(+e.target.value)config.game=+e.target.value;else delete config.game;commit()};
$('#duration').onchange=e=>{config.duration=+e.target.value;commit()};
$('#appList').onchange=()=>{config.apps=$$('#appList input:checked').map(el=>+el.value);commit()};
function showProfiles(){
  modal('Profils de boost','<p>Chaque profil propose une limite d’envoi par application et une durée. Ajustez-les dans Optimisation.</p>'+profiles.map(p=>'<div class="summary">'+symbol(p.icon,p.color)+'<div><b>'+p.name+'</b> · '+(p===profiles[0]?'Auto':mb(p.rate))+' · '+minutes(p.duration)+'<small>'+p.desc+'</small></div></div>').join(''),btn('configure','Configurer','SlidersHorizontal','primary'));
}
function applyArt(image){
  const validImage=typeof image==='string' && /^data:image\/(png|jpeg|webp);base64,[A-Za-z0-9+\/=]+$/.test(image);
  $('.art').style.backgroundImage=validImage?'url("'+image+'")':'';
  $('.art').classList.toggle('custom',validImage);
}
applyArt(read('art',null));
$('#customArt').onchange=async e=>{
  const file=e.target.files[0];e.target.value='';
  if(!file)return;
  dialog.close();
  if(!['image/png','image/jpeg','image/webp'].includes(file.type)||file.size>3000000){notify('Choisissez une image PNG, JPG ou WebP de moins de 3 Mo.');return}
  const reader=new FileReader();
  reader.onload=async()=>{
    try{
      const img=document.createElement('img');img.src=reader.result;await img.decode();
      localStorage.setItem('velox.art',JSON.stringify(reader.result));
      applyArt(reader.result);notify('Image enregistrée sur cet appareil.');
    }catch{notify('Impossible de charger cette image. Essayez un fichier plus léger.')}
  };
  reader.readAsDataURL(file);
};
const tabs=[['measures','Mesures'],['app','Application']];
function showTab(name){
  for(const [id] of tabs){
    $('#tab-'+id).setAttribute('aria-selected',id===name);
    $('#pane-'+id).hidden=id!==name;
  }
}
function settings(){
  const row=(id,label,desc)=>'<label class="switchRow"><span><strong>'+label+'</strong><small>'+desc+'</small></span><input type="checkbox" id="pref-'+id+'" '+(prefs[id]?'checked':'')+'></label>';
  modal('Paramètres',
    '<div class="tabs" role="tablist">'+tabs.map(([id,label])=>'<button type="button" role="tab" id="tab-'+id+'" aria-controls="pane-'+id+'" data-action="tab" data-tab="'+id+'">'+label+'</button>').join('')+'</div>'+
    '<div id="pane-measures" role="tabpanel" aria-labelledby="tab-measures">'+
    row('auto','Test rapide au démarrage','Jusqu’à 2,5 Mo de données par ouverture.')+
    row('limited','Limiter les données','Test de 20 Mo au maximum, moins fiable sur une ligne rapide.')+
    row('live','Latence en direct','Mesures légères lorsque le tableau de bord est visible.')+
    row('history','Enregistrer les résultats','Les 100 derniers tests restent sur cet appareil.')+
    '<p class="sm">Les tests contactent Cloudflare (speed.cloudflare.com et, sur Windows, 1.1.1.1), qui reçoit votre adresse IP. Le test complet utilise jusqu’à 270 Mo selon le débit, ou 20 Mo avec Limiter les données. Les mesures HTTP restent indicatives.</p></div>'+
    '<div id="pane-app" role="tabpanel" aria-labelledby="tab-app">'+
    (desktop?'<label class="switchRow"><span><strong>Langue</strong><small>Language</small></span><span class="pick"><select id="pref-lang"><option value="fr" lang="fr">Français</option><option value="en" lang="en">English</option></select>'+icon('ChevronDown')+'</span></label>'+
    row('tray','Icône près de l’horloge','Latence en direct et arrêt du Focus. Un ping toutes les 5 secondes.')+
    row('keep','Rester actif après la fermeture','La croix cache la fenêtre. Pour quitter, clic droit sur l’icône.')+
    row('startup','Lancer avec Windows','Velox démarre caché, près de l’horloge.')+
    row('suggest','Proposer le Focus','Quand un jeu reconnu démarre. Rien ne s’active sans votre accord.'):'')+
    row('reduce','Réduire les animations','Le réglage de réduction des mouvements du système est toujours respecté.')+
    '<div class="localImage">'+btn('upload','Changer le fond','Image')+'<button class="link" data-action="resetArt">Fond d’origine</button></div><p class="sm">Image stockée localement · PNG, JPG ou WebP (3 Mo max.).</p>'+
    '<button class="link" data-action="windows">'+icon('Monitor')+(desktop?'Version et mises à jour':native?'À propos de Velox':'Télécharger la version Windows')+'</button></div>',
    btn('save','Enregistrer','CircleCheck','primary'));
  showTab('measures');
  $('.tabs').onkeydown=e=>{
    if(!['ArrowLeft','ArrowRight'].includes(e.key))return;
    const other=$('.tabs [aria-selected=false]');
    other.click();other.focus();e.preventDefault();
  };
  if(!desktop)return;
  $('#pref-lang').value=lang;
  const tray=$('#pref-tray'),keep=$('#pref-keep'),startup=$('#pref-startup');
  // Without the icon, a hidden Velox would be impossible to find.
  let known=false;
  (tray.onchange=()=>{
    keep.disabled=!tray.checked;startup.disabled=!tray.checked||!known;
    if(!tray.checked)keep.checked=startup.checked=false;
  })();
  startup.dataset.state='';
  desktop.Startup?.().then(state=>{
    if(state==='unavailable')return;
    known=true;startup.dataset.state=state;startup.checked=state==='on'&&tray.checked;tray.onchange();
    if(state==='blocked')startup.closest('label').querySelector('small').textContent='Bloqué par Windows. Autorisez Velox dans Paramètres Windows → Applications → Démarrage.';
  }).catch(()=>{});
}
function setOption(values){Object.assign(prefs,values);save('prefs',prefs);syncOptions()}
async function saveSettings(){
  for(const id of ['reduce','auto','history','limited','tray','keep','suggest'])if($('#pref-'+id))prefs[id]=$('#pref-'+id).checked;
  const wanted=$('#pref-lang')?.value,startup=$('#pref-startup'),before=startup?.dataset.state;
  let refused=false;
  if(before&&startup.checked!==(before==='on')){
    const state=await desktop.SetStartup(startup.checked).catch(()=>'');
    refused=state!==(startup.checked?'on':'off');
  }
  reduceMotion(prefs.reduce);syncOptions();
  if(!controller)testState();
  setLive($('#pref-live').checked);renderHistory();dialog.close();
  if(refused)notify('Windows n’a pas accepté le lancement automatique. Vérifiez Paramètres Windows → Applications → Démarrage.',7000);
  else notify(storage?'Paramètres enregistrés.':'Stockage local indisponible.',3300,storage?'ok':'info');
  if(!wanted||wanted===lang)return;
  if(controller||changing){notify('Terminez le test avant de changer de langue.');return}
  try{
    await desktop.SetLanguage(wanted);
    // The page comes back in the other language. Skip the test of a first start.
    try{sessionStorage.setItem('velox.reload','1')}catch{}
    location.reload();
  }catch{notify('Changement de langue impossible. Réessayez.')}
}
function recap(){
  const limit=limitedCount()?'<small>'+mb(config.rate)+' par application'+(config.auto?' · Automatique':'')+'</small><small>'+esc(limitedNames().join(', '))+'</small>':'';
  const game=config.game?'<small>Priorité UDP · '+games[config.game][0]+' (DSCP 46)</small>':'';
  return '<div class="summary">'+symbol('Zap','#78a9ff')+'<div><b>'+profiles[config.profile].name+' · '+minutes(config.duration)+'</b>'+game+limit+'</div></div>';
}
function chooseGame(){
  if(config.profile!==0)return '';
  return '<label class="formfield">Jeu prioritaire (facultatif)<div class="pick"><select id="quickGame">'+options(gameOrder,i=>games[i][0])+'</select>'+icon('ChevronDown')+'</div></label>';
}
function quickGame(){
  const el=$('#quickGame');
  if(!el)return;
  el.value=config.game||0;
  el.onchange=()=>{
    if(+el.value)config.game=+el.value;else delete config.game;
    commit();boost();
    $('#quickGame')?.focus();
  };
}
let updates;
function windowsInfo(){
  if(updates){updates.show();return}
  if(!native&&!isReady()){dialog.close();location.hash='optimisation';notify('Sélectionnez une application à inclure dans votre profil.');return}
  if(native){
    modal('Velox pour Windows','<p>Version '+version+' · Windows 10 et 11 x64. Velox fonctionne dans sa propre fenêtre et conserve les données sur ce PC. Les mesures réseau utilisent Cloudflare.</p><p>Le boost applique des règles temporaires de qualité de service (QoS). Le gain dépend du trafic des applications choisies et de la prise en charge par Windows.</p><p>Réduisez la fenêtre pour garder la priorité active. Quitter Velox arrête la session réseau.</p><p class="sm">Raccourcis · Ctrl + 1 à 4 pour changer de vue, Ctrl + virgule pour les paramètres.</p>',btn('close','Compris','','primary'));
    return;
  }
  modal('Boost pour Windows','<p>Le navigateur peut tester la connexion. Pour appliquer les règles de priorité et d’envoi sur ce PC, utilisez Velox pour Windows 10 ou 11 (64 bits).</p>'+chooseGame()+recap()+
    '<ol><li>Extrayez le dossier ZIP sur votre PC.</li><li>Ouvrez <b>Velox.exe</b> pour retrouver ce panneau.</li><li>Cliquez sur <b>Activer le boost</b> et validez la demande de Windows.</li></ol><p class="sm">Application portable non signée. Vos réglages sont inclus dans le ZIP, avec le code source. Le boost n’augmente pas la vitesse de votre forfait.</p>',
    btn('configure','Configurer')+'<a class="btn primary" download href="/Velox-Windows.zip?profile='+config.profile+'&amp;rate='+config.rate+'&amp;duration='+config.duration+'&amp;game='+(config.game||0)+'&amp;auto='+(config.auto?1:0)+'&amp;apps='+config.apps.join(',')+'">'+icon('Download')+'Télécharger le ZIP</a>');
  $('#modal a[download]').onclick=()=>{
    const steps=$('#modal ol');
    steps.classList.add('next');
    appear(steps);
    $('#modalHeading').textContent='Téléchargement demandé';
  };
  quickGame();
}
function boost(){
  if(active){applyBoost('stop');return}
  if(!isReady()){dialog.close();location.hash='optimisation';notify('Sélectionnez une application à limiter ou un jeu prioritaire.');return}
  if(!native){windowsInfo();return}
  proposed={...config,apps:[...config.apps]};
  modal('Activer le boost ?',chooseGame()+recap()+'<p>Windows demandera votre autorisation. '+(config.game?'La priorité du jeu dépend de la prise en charge du marquage DSCP par le réseau. ':'')+(limitedCount()?'Les envois limités peuvent prendre plus de temps.':'')+'</p><p>Les règles QoS seront retirées à la fin du minuteur ou à l’arrêt du boost. En cas d’arrêt brutal, redémarrez Windows pour supprimer toute règle restante.</p>',
    btn('close','Annuler')+btn('apply','Activer maintenant','ShieldCheck','primary'));
  quickGame();
}
const failures={
  closed:'Cette application n’est plus ouverte. Actualisez la liste et sélectionnez un programme en cours.',
  denied:'Autorisation refusée ou indisponible. Aucune limite appliquée.',
  failed:'Windows n’a pas confirmé les règles. Vérifiez la disponibilité du module NetQos et vos droits.',
  cleanup:'Suppression des règles non confirmée. Redémarrez Windows pour effacer les limites temporaires.',
  session:'Le panneau local ne répond plus. Relancez Velox.exe. Si une limite persiste, redémarrez Windows.'
};
async function api(action){
  if(desktop){
    switch(action){
      case 'start':return desktop.Start(confirmed);
      case 'stop':return desktop.Stop();
      case 'status':return desktop.Status();
      case 'apps':return desktop.Apps();
      case 'detect':return desktop.Detect();
      default:throw Error('session');
    }
  }
  const res=await fetch('/api/'+action,{method:'POST',headers:{'X-Velox':key,'Content-Type':'application/json'},body:JSON.stringify(action==='start'?confirmed:{}),cache:'no-store'});
  if(!res.ok)throw Error('session');
  return res.json();
}
function displayError(code){modal('Boost réseau','<p>'+(failures[code]||failures.failed)+'</p>',btn('close','Fermer','','primary'))}
let stateVersion=0;
async function status(initial=false){
  const version=stateVersion;
  if(!native||changing)return;
  try{
    const s=await api('status');if(changing||version!==stateVersion)return;
    const woke=quiet&&!s.quiet;quiet=!!s.quiet;
    if(woke&&!initial)begin();
    if(desktop&&initial){
      connectedToDesktop=true;
      if(s.openFocus){window.history.replaceState(null,'','#focus');route()}
      else window.runtime.WindowSetTitle(document.title);
    }
    const was=active,wasFocus=!!focusActive;active=s.active;until=s.until||0;focusActive=active&&s.config?.focus?s.config:null;
    const firstImport=initial&&!active&&valid(s.config)&&read('imported',null)!==JSON.stringify(s.config);
    if(valid(s.config)&&(active||firstImport||initial&&!read('options',null))){
      config=s.config;save('options',config);
      if(firstImport)save('imported',JSON.stringify(config));
    }
    if(was!==active&&!controller){pauseMonitor();clearPing();schedule(0)}
    if(!active)marking=null;
    if(was&&!active&&!s.error)notify((wasFocus?'Focus terminé.':'Boost terminé.')+' Règles retirées.',4800,'ok');
    if(!active&&(was||initial))sessions.collect();
    offerGame(s.game);
    if(s.error&&s.error!==appError)displayError(s.error);
    appError=s.error||'';
    showConfig();
  }catch{if(!changing&&version===stateVersion&&appError!=='session'){appError='session';active=false;focusActive=null;showConfig();displayError('session')}}
}
async function switchState(action){
  stateVersion++;changing=true;marking=null;showConfig();
  try{
    const s=await api(action);active=s.active;until=s.until||0;focusActive=active&&s.config?.focus?s.config:null;
    if(active&&valid(s.config)){config=s.config;save('options',config)}
    appError=s.error||'';
    return s;
  }finally{changing=false}
}
// Velox only proposes: the Focus always needs a click, then Windows' approval.
let offered='';
function offerGame(exe){
  if(!exe){offered='';return}
  if(exe===offered||quiet||document.hidden||dialog.open||controller||active||changing)return;
  offered=exe;desktop.GameSeen?.();
  const name=catalogName(exe)||exe.replace(/\.exe$/i,'');
  focusGame.target=exe;
  notify(name+' est ouvert. Activer le Focus ?',20000,'info',{action:'focusGame',label:'Choisir'});
}
async function focusGame(exe=focusGame.target){
  if(!exe||active||changing)return;
  if(location.hash!=='#focus'){window.history.pushState(null,'','#focus');route()}
  await focusMode.offer(exe);
}
async function applyBoost(action){
  if(!native||changing)return;
  if(action==='start'){
    if(!proposed)return;
    confirmed=proposed;proposed=null;
  }
  if(controller)controller.abort();
  pauseMonitor();
  const wasFocus=!!focusActive,wasActive=active;
  dialog.close();
  try{
    const s=await switchState(action);
    if(appError)displayError(s.error);
    else if(active){if(focusActive)focusMode.remember();notify((focusActive?'Focus activé · '+focusActive.focus:'Boost activé')+' · '+minutes(s.config.duration),4800,'ok')}
    else notify((wasFocus?'Focus arrêté.':'Boost arrêté.')+' Règles retirées.',4800,'ok');
  }catch{appError='session';active=false;focusActive=null;displayError(appError)}
  finally{
    clearPing();showConfig();schedule(0);
    if(!$('#focus').hidden)focusMode.refresh();
    if(wasActive&&!active)sessions.collect();
  }
}
const focusMode=initFocus({native,desktop,api,icon,symbol,modal,btn,mb,minutes,notify,
  getState:()=>({active,changing,focus:focusActive,last,marking,extra:config.extra||[]}),propose:s=>{proposed=s},
  myGames,suggesting:()=>!!prefs.suggest,suggest:()=>{setOption({suggest:true});notify('Les propositions de Focus sont de nouveau activées.')}});
const sessions=initSessions({desktop,modal,btn,icon,read,save,notify,copy:copyText});
const hours=initHours({desktop,modal,btn,icon,symbol,prefs,notify,copy:copyText,$,change:setOption});
const wifi=initWifi({desktop,modal,btn,$});
const dossier=initDossier({desktop,modal,btn,read,save,version,notify,$,history:()=>history,sessions:()=>sessions.latest()});
const traffic=initTraffic({desktop,modal,btn,icon,symbol,apps,games,notify,$,
  getConfig:()=>config,blocked:()=>active||changing,
  setExtra:list=>{config.extra=list;commit()},
  toggleApp:i=>{if(!config.apps.includes(i))config.apps=[...config.apps,i].sort((a,b)=>a-b);commit()},
  onMarking:m=>{if(focusActive){marking=m;focusMode.sync(true)}}});
const comparing=initCompare({modal,btn,icon,symbol,probe,notify,desktop,$,
  tracked:()=>sessions.tracked(),limited:()=>limitedCount()>0,busy:()=>active||changing||!!controller,
  begin(){pauseMonitor();clearPing();return controller=new AbortController()},
  end(){controller=null;clearPing();showConfig();connection();schedule(200)},
  async toggle(on){
    if(on)confirmed={...config,apps:[...config.apps]};
    const s=await switchState(on?'start':'stop');
    showConfig();
    if(s.error||s.active!==on)throw Error(s.error||'failed');
  }});
function route(){
  const page=['optimisation','historique','focus'].includes(location.hash.slice(1))?location.hash.slice(1):'accueil';
  $$('.page').forEach(s=>s.hidden=s.id!==page);
  $$('nav a').forEach(a=>{a.classList.toggle('selected',a.dataset.page===page);if(a.dataset.page===page)a.setAttribute('aria-current','page');else a.removeAttribute('aria-current')});
  if(page==='focus')focusMode.refresh();
  if(desktop&&!toast.hidden)$('#'+page+' .titlebar').prepend(toast);
  transitionTo(page);
  document.title='Velox • '+$('#'+page+' h1').textContent;
  if(connectedToDesktop)window.runtime.WindowSetTitle(document.title);
  window.scrollTo(0,0);if(dialog.open)dialog.close();pauseMonitor();chart();schedule(0);
}
const actions={
  dismiss,
  tips:()=>modal('Conseil réseau',$('#diag p').outerHTML+'<p>'+$('#detectionNote').textContent+'</p>'+
    ($('#gameField').hidden?'':'<p>'+$('#gameDescription').textContent+'</p>')+
    '<p>'+autoLabel()+'</p><p>'+$('#saveInfo').textContent+'</p>',(desktop?.Wifi?btn('wifi','Wi-Fi','Wifi'):'')+btn('close','Compris','','primary')),
  rules:()=>modal('Règles temporaires','<p>'+$('#focusInfo').textContent+'</p>'+
    $$('#focus .diag p').map(p=>p.outerHTML).join('')+'<p>'+$('#focusLimitInfo').textContent+'</p><p>'+$('#focusFoot').textContent+'</p>',btn('close','Compris','','primary')),
  refreshFocus:focusMode.refresh,startFocus:focusMode.confirm,stopFocus:()=>applyBoost('stop'),source:sourceInfo,
  boost,settings,windows:windowsInfo,profiles:showProfiles,loadInfo,detect:detectApps,
  copyResult:()=>last&&copyText(resultText(last,sourceName(last.source||'http'))),
  sessions:()=>{dismiss();sessions.show()},copySession:()=>sessions.copy(),moments:()=>sessions.moments(),sessionBack:()=>sessions.back(),eraseSessions:()=>sessions.erase(),
  traffic:()=>traffic.ask(),startTraffic:()=>traffic.start(),limitApp:el=>traffic.limit(el),moreApps:()=>traffic.pick(),saveExtra:()=>traffic.saveExtra(),
  compare:()=>comparing.ask(),startCompare:()=>comparing.start(),
  upload:()=>$('#customArt').click(),
  resetArt:()=>{save('art',null);applyArt(null);dialog.close();notify('Fond d’origine restauré.')},

  profile:el=>changeProfile(+el.dataset.profile),
  apply:()=>applyBoost('start'),close:()=>dialog.close(),
  configure:()=>{dialog.close();location.hash='optimisation'},
  test:()=>{if($('#accueil').hidden)location.hash='accueil';test()},
  metric:el=>{const [id,label,unit,,,desc]=metrics.find(m=>m[0]===el.dataset.id);modal(label,'<p>'+desc+'</p><p>Valeur actuelle · '+fmt(data[id])+' '+unit+'</p>',btn('close','Compris','','primary'))},
  pause:()=>setLive(!prefs.live),
  save:saveSettings,
  export:()=>{dismiss();dossier.ask()},exportCSV:()=>{dialog.close();exportCSV()},printDossier:()=>dossier.print(),wifi:()=>wifi.show(),
  hours:()=>{dismiss();hours.show()},copyHours:()=>hours.copy(),eraseHours:()=>hours.erase(),
  focusGame:()=>{dismiss();focusGame()},
  tab:el=>showTab(el.dataset.tab),
  clear:()=>modal('Effacer l’historique ?','<p>Les résultats enregistrés sur cet appareil seront supprimés définitivement.</p>',btn('close','Annuler')+btn('erase','Effacer','Trash2','danger')),
  erase:()=>{history=[];save('history',history);renderHistory();dialog.close();notify('Historique effacé.')}
};
document.addEventListener('click',e=>{const el=e.target.closest('[data-action]');if(el)actions[el.dataset.action]?.(el)});
if(desktop){
  const tabs=$$('nav a');
  tabs.forEach((tab,i)=>{tab.title=tab.textContent+' (Ctrl + '+(i+1)+')'});
  $('[data-action=settings]').title='Paramètres (Ctrl + ,)';
  window.addEventListener('keydown',e=>{
    if(!e.ctrlKey||e.altKey||e.shiftKey||e.metaKey||dialog.open)return;
    const match=/^Digit([1-4])$/.exec(e.code);
    if(match){e.preventDefault();tabs[+match[1]-1].click()}
    else if(e.key===','){e.preventDefault();settings()}
  });
}
window.onhashchange=route;
window.addEventListener('offline',()=>{controller?.abort();pauseMonitor();failed=false;clearPing();probe.reset();connection()});
window.addEventListener('online',()=>{probe.reset();liveFailures=0;connection();schedule(0)});
function begin(){
  if(document.hidden||quiet)return;
  if(!$('#focus').hidden){firstRun=false;return;}
  if(firstRun&&prefs.auto&&!active&&!$('#accueil').hidden&&navigator.onLine&&!controller)test(true);
  else schedule(0);
  firstRun=false;
}
try{if(sessionStorage.getItem('velox.reload')){sessionStorage.removeItem('velox.reload');firstRun=false}}catch{}
document.addEventListener('visibilitychange',()=>{pauseMonitor();if(document.hidden)controller?.abort();begin();if(native&&!document.hidden)status()});
if(native){
  if(desktop)updates=initUpdates({desktop,modal,icon,read,save,notify,isBusy:()=>!!controller||changing||active||quiet});
  else $('#download').innerHTML=icon('Monitor')+'Velox '+version+' · Windows';
  status(true).then(begin);
  // Opened from the icon near the clock, or from one of its notifications.
  window.runtime?.EventsOn?.('wake',async reason=>{
    const s=await desktop.Status().catch(()=>null);
    quiet=false;firstRun=firstRun&&reason!=='notice';
    if(reason==='notice'&&s?.game&&!s.active){offered=s.game;desktop.GameSeen?.();focusGame(s.game)}
    else await status();
    begin();
  });
  async function check(){await status();setTimeout(check,active?2000:7000)}
  setTimeout(check,3000);setInterval(updateClock,1000);
}
renderMetrics();renderLoaded();renderHistory();diagnostic();testState();showConfig();route();connection();if(!native)begin();else pauseMonitor();
