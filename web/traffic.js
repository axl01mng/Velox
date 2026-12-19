import {esc,fmt,speed} from './text.js';

export const MAX_EXTRA=4;
const gameOf=(games,exe)=>games.slice(1).find(g=>g.slice(1).some(n=>same(n,exe)))?.[0]??exe.replace(/\.exe$/i,'');
// The address never reaches the interface: only a delay, or its absence.
export function serverText(s,games){
  if(!s)return null;
  const name=gameOf(games,s.app);
  if(s.state==='ok')return ['Serveur de jeu · '+fmt(s.ms,0)+' ms','Délai vers le serveur ou le relais utilisé par '+name+'. C’est la mesure la plus proche du ping affiché dans le jeu.'];
  return ['Serveur de jeu non mesurable',s.state==='silent'?'Le serveur utilisé par '+name+' ignore les pings, ce qui est fréquent. Fiez-vous au ping affiché dans le jeu.':'Velox ne sait pas encore mesurer les serveurs en IPv6. Fiez-vous au ping affiché dans '+name+'.'];
}
const same=(a,b)=>a.toLowerCase()===b.toLowerCase();
export const validExtra=list=>list===undefined||Array.isArray(list)&&list.length>0&&list.length<=MAX_EXTRA&&list.every(n=>typeof n==='string'&&n.length<=161&&/^[^\\/:*?"<>|]+\.exe$/i.test(n));
// Keep only programs that the catalog, the game and the Focus do not cover.
export function cleanExtra(list,apps,game=[]){
  const out=[];
  for(const name of list||[]){
    if([...out,...apps.map(a=>a[1]),...game].some(n=>same(n,name)))continue;
    if(out.length<MAX_EXTRA)out.push(name);
  }
  return out.length?out:undefined;
}
export const appLabel=name=>!name?'Autres programmes':/^svchost\.exe$/i.test(name)?'Services Windows':/^system$/i.test(name)?'Windows (système)':name.replace(/\.exe$/i,'');
export function markingText(m){
  const rates=[['UDP',m.udp],['TCP',m.tcp]].filter(([,v])=>v>=0).map(([k,v])=>v+' % en '+k).join(', ');
  return {
    ok:['Marquage confirmé','Windows marque les paquets de l’application prioritaire ('+rates+'). Votre box décide ensuite d’en tenir compte.'],
    partial:['Marquage partiel','Seule une partie des paquets est marquée ('+rates+'). Rétablissez les connexions de l’application puis relancez l’analyse.'],
    none:['Marquage absent','Les règles existent, mais Windows ne marque aucun paquet. Le Focus n’a pas d’effet sur ce PC.'],
    unknown:['Marquage non vérifié','L’application prioritaire a envoyé trop peu de données pendant l’analyse. Utilisez-la puis recommencez.']
  }[m.state]||null;
}
const errors={
  busy:'Une analyse ou une mise à jour est déjà en cours.',
  denied:'Autorisation refusée. Aucune analyse effectuée.',
  unsupported:'L’outil pktmon est absent. L’analyse demande Windows 10 version 2004 ou Windows 11.',
  capture:'Windows n’a pas pu capturer le trafic. Une autre capture est peut-être en cours. Redémarrez Windows si le problème persiste.',
  failed:'L’analyse n’a pas abouti. Réessayez.'
};

export function initTraffic({desktop,modal,btn,icon,symbol,apps,games,getConfig,setExtra,toggleApp,blocked,onMarking,notify,$}){
  let running=false;
  const known=name=>apps.findIndex(a=>same(a[1],name));
  const limited=name=>{const c=getConfig(),i=known(name);return i>=0?c.apps.includes(i):!!c.extra?.some(n=>same(n,name))};
  function ask(){
    if(running){notify('Une analyse est déjà en cours.');return}
    modal('Analyser le trafic','<p>Velox observe la connexion pendant 10 secondes pour montrer quels programmes envoient et reçoivent des données. Si un Focus est actif, Velox vérifie aussi que Windows marque ses paquets. Si un jeu reconnu est en partie, il mesure le délai vers son serveur.</p>'+
      '<p class="sm">Windows demandera votre autorisation. Seuls les en-têtes des paquets sont lus, sur ce PC, puis effacés.</p>',btn('close','Annuler')+btn('startTraffic','Analyser','ScanSearch','primary'));
  }
  async function start(){
    if(running)return;
    running=true;
    modal('Analyse en cours','<div class="empty busy">'+icon('RefreshCw')+'<p role="status">Observation du trafic pendant 10 secondes…</p></div>');
    let result;
    try{result=await desktop.Inspect()}catch{result={error:'failed'}}
    running=false;
    if(result.focus)onMarking(result.focus);
    // The user may have closed the window or opened another message meanwhile.
    if(!$('.empty.busy')||!$('#dialog').open){
      if(!result.error)notify('Analyse du trafic terminée.',3800,'ok');
      last=result;return;
    }
    show(result);
  }
  let last=null;
  function show(result=last){
    last=result;
    if(result.error){modal('Analyse du trafic','<p>'+(errors[result.error]||errors.failed)+'</p>',btn('close','Fermer','','primary'));return}
    const m=result.focus&&markingText(result.focus),server=serverText(result.server,games);
    const color={ok:'#39dfa8',partial:'#ffb451',none:'#ff7b78'}[result.focus?.state]||'#78a9ff';
    const rows=result.apps.map(a=>{
      const can=a.limit&&!blocked()&&a.up>0,on=limited(a.name);
      return '<tr><th scope="row" title="'+esc(a.name)+'">'+esc(appLabel(a.name))+'</th><td>'+speed(a.up)+'</td><td>'+speed(a.down)+'</td><td>'+
        (on?'<span class="stepTag ready">Limité</span>':can?'<button class="link" data-action="limitApp" data-name="'+esc(a.name)+'" aria-label="Limiter '+esc(appLabel(a.name))+'">Limiter</button>':'')+'</td></tr>';
    }).join('');
    const note=(m?'<div class="summary">'+symbol(result.focus.state==='ok'?'ShieldCheck':'Info',color)+'<div><b>'+m[0]+'</b><small>'+m[1]+'</small></div></div>':'')+
      (server?'<div class="summary">'+symbol('Gamepad2','#78a9ff')+'<div><b>'+esc(server[0])+'</b><small>'+esc(server[1])+'</small></div></div>':'');
    modal('Analyse du trafic',(m&&server?'<div class="pair">'+note+'</div>':note)+
      (rows?'<table class="trafficTable"><thead><tr><th scope="col">Programme</th><th scope="col">Envoi</th><th scope="col">Réception</th><td></td></tr></thead><tbody>'+rows+'</tbody></table><p class="sm">Débits moyens estimés sur 10 secondes. Limiter ajoute le programme à votre boost, sans l’activer.</p>':'<p>Aucun trafic notable pendant l’analyse.</p>'),
      btn('traffic','Recommencer','RefreshCw')+btn('close','Fermer','','primary'));
  }
  function limit(el){
    const name=el.dataset.name,i=known(name);
    if(blocked())return;
    if(i>=0)toggleApp(i);
    else{
      const extra=getConfig().extra||[];
      if(extra.length>=MAX_EXTRA){notify('Vous pouvez ajouter '+MAX_EXTRA+' programmes au maximum.');return}
      setExtra([...extra,name]);
    }
    show();
  }
  // Choose any open program, in addition to the known services.
  async function pick(){
    let names=[];
    try{names=(await desktop.Apps()).names}catch{notify('Liste des programmes indisponible.');return}
    const chosen=getConfig().extra||[];
    const options=[...chosen,...names.filter(n=>known(n)<0&&!/^msedgewebview2\.exe$/i.test(n)&&!chosen.some(c=>same(c,n)))];
    modal('Autres programmes à limiter','<p class="sm">Jusqu’à '+MAX_EXTRA+' programmes. Analysez le trafic pour trouver ceux qui envoient vraiment des données.</p><div class="pickList">'+
      options.map(n=>'<label class="switchRow"><span><strong>'+esc(appLabel(n))+'</strong><small>'+esc(n)+'</small></span><input type="checkbox" value="'+esc(n)+'"'+(chosen.includes(n)?' checked':'')+'></label>').join('')+'</div>',
      btn('traffic','Analyser le trafic','ScanSearch')+btn('saveExtra','Enregistrer','CircleCheck','primary'));
    const list=$('.pickList');
    const cap=()=>{const full=list.querySelectorAll(':checked').length>=MAX_EXTRA;list.querySelectorAll('input:not(:checked)').forEach(el=>el.disabled=full)};
    list.onchange=cap;cap();
  }
  const saveExtra=()=>{setExtra([...document.querySelectorAll('.pickList :checked')].map(el=>el.value));$('#dialog').close()};
  return {ask,start,limit,pick,saveExtra};
}
