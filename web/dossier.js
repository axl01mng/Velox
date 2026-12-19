import {day,fmt,lasting,clock,time,count} from './text.js';
import {origin} from './router.js';
import {grade} from './latency.js';
import {difficult,hoursChart,hoursText} from './hours.js';

const SHOWN=10;
const median=list=>{const a=list.filter(Number.isFinite).sort((x,y)=>x-y);return a.length?(a[(a.length-1)>>1]+a[a.length>>1])/2:null};
const links={wifi:'Wi-Fi',ethernet:'Ethernet',mobile:'Réseau mobile',vpn:'VPN'};
const ms=v=>v==null?'—':fmt(v,0)+' ms',mega=v=>v==null?'—':fmt(v)+' Mbit/s';
// Only complete tests without any boost describe the line itself.
export const usable=h=>!h.quick&&h.kind==='full'&&!h.active&&!h.mixed&&h.ping!=null&&h.down!=null&&h.up!=null;
export function facts({tests,points=[],sessions=[],plan={}}){
  const good=tests.filter(usable),out=[];
  const speed=(key,promised,label)=>{
    const v=median(good.map(t=>t[key]));
    if(v!=null)out.push([label,mega(v)+(promised>0?', soit '+fmt(v*100/promised,0)+' % des '+fmt(promised)+' Mbit/s prévus par l’offre':'')]);
  };
  speed('down',plan.down,'Réception médiane');speed('up',plan.up,'Envoi médian');
  if(good.length)out.push(['Ping médian',ms(median(good.map(t=>t.ping)))+' au repos, '+ms(median(good.map(t=>t.loadedDown)))+' en réception, '+ms(median(good.map(t=>t.loadedUp)))+' en envoi']);
  const slow=good.map(t=>origin(t)?.where).filter(w=>['home','line','both'].includes(w));
  if(slow.length){
    const beyond=slow.filter(w=>w==='line').length;
    out.push(['Origine',count(slow.length,'test')+' avec un ralentissement. Dans '+beyond+' cas, la box répondait normalement : l’attente se formait sur la ligne ou au-delà.']);
  }
  if(points.length){const [title,text]=hoursText(difficult(points));out.push(['Suivi horaire',title+'. '+text])}
  const cuts=sessions.filter(s=>s.outage>0);
  if(cuts.length)out.push(['Coupures',cuts.slice(0,6).map(s=>day(s.worst)+' à '+clock(s.worst)+' ('+lasting(s.outage)+')').join(', ')]);
  return out;
}
// A page for the provider: light, without any name, address or program.
export function dossierHTML({tests,points=[],sessions=[],plan={},version,now=Date.now()}){
  const good=tests.filter(usable),rows=good.slice(0,SHOWN);
  const dates=[...good.map(t=>t.t),...(points.length?[points[0].h*3600000,points.at(-1).h*3600000]:[])];
  const cable=good.filter(t=>t.link?.kind==='ethernet').length;
  return '<header><h1>Suivi de la connexion Internet</h1><p>'+(dates.length?'Mesures du '+day(Math.min(...dates))+' au '+day(Math.max(...dates))+'. ':'')+'Document établi le '+day(now)+' avec Velox '+version+'.</p></header>'+
    '<h2>Résumé</h2><dl>'+(facts({tests,points,sessions,plan}).map(([k,v])=>'<div><dt>'+k+'</dt><dd>'+v+'</dd></div>').join('')||'<div><dd>Aucun test complet sans boost dans l’historique.</dd></div>')+'</dl>'+
    (points.length?'<h2>Heure par heure</h2>'+hoursChart(points,now)+'<p>Une mesure par minute, uniquement quand ce PC n’utilisait pas la connexion.</p>':'')+
    (rows.length?'<h2>'+(good.length>rows.length?'Derniers tests complets':'Tests complets')+'</h2><table><thead><tr><th>Date</th><th>Réception</th><th>Envoi</th><th>Ping au repos</th><th>En réception</th><th>En envoi</th><th>Box</th><th>Note</th><th>Liaison</th></tr></thead><tbody>'+
      rows.map(t=>'<tr><td>'+day(t.t)+' '+time(t.t).slice(0,5)+'</td><td>'+mega(t.down)+'</td><td>'+mega(t.up)+'</td><td>'+ms(t.ping)+'</td><td>'+ms(t.loadedDown)+'</td><td>'+ms(t.loadedUp)+'</td><td>'+ms(t.box?.up??t.box?.idle)+'</td><td>'+(grade(t)?.letter||'—')+'</td><td>'+(links[t.link?.kind]||'—')+'</td></tr>').join('')+'</tbody></table>':'')+
    '<h2>Méthode</h2><p>Débits estimés avec quatre transferts HTTP simultanés vers speed.cloudflare.com, pendant environ trois secondes par sens. Ping mesuré vers Cloudflare (1.1.1.1) et vers la box. La colonne Box donne sa réponse pendant l’envoi. '+
    (good.length?cable===good.length?'Tous les tests ont été faits par câble Ethernet.':cable?count(cable,'test')+' sur '+good.length+' par câble Ethernet.':'Aucun test par câble Ethernet : un essai par câble rendrait ces mesures plus solides.':'')+'</p>';
}

export function initDossier({desktop,modal,btn,read,save,history,sessions,version,notify,$}){
  const speeds=()=>{const p=read('plan',{})||{};return {down:p.down>0?+p.down:0,up:p.up>0?+p.up:0}};
  function ask(){
    const p=speeds(),ready=history().some(usable);
    const field=(id,label,v)=>'<label class="formfield">'+label+'<input type="number" id="plan-'+id+'" min="0" max="100000" step="any" inputmode="decimal" placeholder="Mbit/s" value="'+(v||'')+'"></label>';
    modal('Exporter','<p><b>Dossier pour votre fournisseur</b><br>Une page à imprimer ou à enregistrer en PDF : débits, ping, heures difficiles et coupures. Aucun nom de programme n’y figure.</p>'+
      '<div class="pair">'+field('down','Réception prévue par l’offre (facultatif)',p.down)+field('up','Envoi prévu par l’offre (facultatif)',p.up)+'</div>'+
      (ready?'':'<p class="sm">Le dossier utilise les tests complets lancés sans boost. Il n’y en a pas encore.</p>')+
      '<p><b>Tableau CSV</b><br>Tous les tests enregistrés, pour un tableur.</p>',
      btn('exportCSV','Tableau CSV','Download')+btn('printDossier','Créer le dossier','Printer','primary'));
  }
  async function print(){
    const value=id=>Math.max(0,+$('#plan-'+id)?.value||0);
    save('plan',{down:value('down'),up:value('up')});
    let points=[];
    try{points=await desktop?.Hours?.()||[]}catch{}
    $('#dialog').close();
    document.getElementById('dossier')?.remove();
    const page=document.createElement('article');
    page.id='dossier';
    page.innerHTML=dossierHTML({tests:history(),points,sessions:sessions(),plan:speeds(),version});
    document.body.append(page);
    // Windows offers the title of the page as a file name.
    const title=document.title,date=new Date(),two=n=>String(n).padStart(2,'0');
    document.title='Velox - Suivi de connexion '+date.getFullYear()+'-'+two(date.getMonth()+1)+'-'+two(date.getDate());
    window.addEventListener('afterprint',()=>{page.remove();document.title=title},{once:true});
    try{window.print()}catch{page.remove();document.title=title;notify('Impression indisponible. Réessayez.')}
  }
  return {ask,print};
}
