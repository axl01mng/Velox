import {appear,pop} from './motion.js';
import {apps,catalogName,games} from './games.js';
import {cap} from './latency.js';
import {count as plural,esc} from './text.js';
import {lang} from './locale.js';

const $=q=>document.querySelector(q);
const presets=[
 ['Choisir sur mon PC',''],['Discord','Discord.exe'],['Google Chrome','chrome.exe'],
 ['Microsoft Edge','msedge.exe'],['Mozilla Firefox','firefox.exe'],['Microsoft Teams','ms-teams.exe'],
 ['Zoom','Zoom.exe'],['OBS Studio','obs64.exe'],['Steam','steam.exe'],['Spotify','Spotify.exe'],
 ...games.slice(1).map(g=>g.slice(0,2))
];
const same=(a,b)=>a.toLowerCase()===b.toLowerCase();
const targetName=s=>catalogName(s)??presets.find(p=>same(s,p[1]))?.[0]??apps.find(a=>same(a[1],s))?.[0]??s.replace(/\.exe$/i,'');

export function initFocus({native,desktop,api,icon,symbol,modal,btn,mb,minutes,notify,getState,propose,myGames,suggesting,suggest}){
  const iconFor=name=>!name?'Monitor':myGames.isGame(name)?'Gamepad2':presets.slice(2,5).some(p=>same(p[1],name))?'Globe':'AppWindow';
  let selected='',names=[],first=true,busy=false,error='',seq=0;
  let previousState='false|false|',filter='all';
  const filters=Array.from(document.querySelectorAll('#focusFilter button'));
  for(const node of filters)node.onclick=()=>{
    if(node.dataset.filter===filter)return;
    filter=node.dataset.filter;
    filters.forEach(el=>el.setAttribute('aria-pressed',el===node));
    drawList();appear(list);
  };
  const list=$('#focusList'),search=$('#focusSearch'),duration=$('#focusDuration'),limit=$('#focusLimit'),offering=$('#focusOffer');
  duration.innerHTML=[15,30,60,120,240].map(d=>'<option value="'+d+'">'+minutes(d)+'</option>').join('');
  duration.value='60';
  $('#focusOfferRow').hidden=!(native&&desktop);
  offering.onchange=()=>{
    const name=(getState().focus||options()).focus;
    if(!name)return;
    myGames.setOffer(name,offering.checked);
    if(offering.checked&&!suggesting())suggest();
    drawList(true);paint();
  };
  // Each program gets back the settings of its last Focus.
  let restored=false;
  function restore(){
    const past=selected&&myGames.recall(selected);
    if(!past&&!restored)return;
    duration.value=past?past.minutes:60;limit.checked=past?past.limit:true;
    restored=!!past;
  }
  if(native){
    $('#focusInfo').textContent='Sélectionnez un programme ouvert dans votre session Windows. Les processus portant le même nom sont regroupés.';
    $('#focusPickerTitle').textContent='Applications ouvertes';
    $('#refreshFocus').hidden=false;
  }else{
    $('#focusInfo').textContent='Préparez votre sélection ici. Dans Velox pour Windows, vous pourrez choisir parmi les applications ouvertes sur votre PC.';
    $('#focusPickerTitle').textContent='Préparer le Focus';
    names=presets.map(p=>p[1]);
  }
  function options(){
    const {last,extra}=getState();
    const open=name=>!same(selected,name)&&names.some(n=>same(n,name));
    const competing=limit.checked?apps.map((_,i)=>i).filter(i=>open(apps[i][1])):[];
    const others=limit.checked?extra.filter(open):[];
    const valid=last&&Date.now()-last.t<600000;
    const rate=valid?cap(last.up,competing.length+others.length,last.loadedUp,last.ping):128;
    return {profile:0,apps:competing,duration:+duration.value,rate,auto:true,focus:selected,...(others.length?{extra:others}:{})};
  }
  const limitedIn=c=>[...c.apps.map(i=>apps[i][0]),...(c.extra||[]).map(n=>n.replace(/\.exe$/i,''))].join(', ');
  // Measure the space left by the search, filters and page controls.
  // Keep the selected or keyboard-focused app visible through a resize.
  const pager=$('#focusPager'),prev=pager.firstElementChild,next=pager.lastElementChild;
  let page=0,capacity=1,matches=[];
  function pageSize(){
    const style=getComputedStyle(list);
    const height=parseFloat(style.getPropertyValue('--rowHeight'));
    if(!desktop||!height)return Infinity;
    const gap=parseFloat(style.rowGap);
    return Math.max(1,Math.floor((list.clientHeight+gap)/(height+gap)));
  }
  function changePage(n,index){
    page=n;
    drawList(true);
    if(index!=null)list.children[index]?.focus();
    else if(document.activeElement===document.body)(prev.disabled?next:prev).focus();
  }
  prev.onclick=()=>changePage(page-1);
  next.onclick=()=>changePage(page+1);
  if(desktop)new ResizeObserver(()=>{
    if(!list.clientHeight||pageSize()===capacity)return;
    const row=list.querySelector('button:focus');
    const focused=row?.title;
    const anchor=focused||list.querySelector('[aria-pressed=true]')?.title||list.querySelector('button')?.title;
    drawList(false,anchor);
    if(focused)list.children[matches.indexOf(focused)%capacity]?.focus();
  }).observe(list);
  function drawList(keepPage=false,anchor=selected){
    const {active,changing}=getState();
    const needle=search.value.trim().toLowerCase();
    matches=names.filter(name=>{
      if(filter!=='all'&&(!name||((filter==='games')!==(iconFor(name)==='Gamepad2'))))return false;
      return (name+' '+targetName(name)).toLowerCase().includes(needle);
    });
    capacity=pageSize();
    const paged=Number.isFinite(capacity);
    const pages=paged?Math.ceil(matches.length/capacity):1;
    if(keepPage!==true)page=paged&&anchor?Math.floor(matches.indexOf(anchor)/capacity):0;
    page=Math.max(0,Math.min(pages-1,page));
    pager.hidden=pages<=1||busy||!!error;
    prev.disabled=page===0;next.disabled=page+1>=pages;
    pager.querySelector('span').textContent=(page+1)+' / '+pages;
    if(paged)list.style.setProperty('--slots',capacity);
    list.setAttribute('aria-busy',busy);
    list.replaceChildren();
    if(busy||error||!matches.length){
      const empty=document.createElement('p');empty.className='appEmpty';
      empty.textContent=busy?'Recherche des applications…':error||(needle||filter!=='all'?'Aucun résultat. Essayez un autre nom ou le filtre Tout.':'Ouvrez l’application, puis cliquez sur Actualiser.');
      list.appendChild(empty);
    }else{
      const visible=paged?matches.slice(page*capacity,(page+1)*capacity):matches;
      for(const name of visible){
        const row=document.createElement('button');
        row.type='button';row.className='appRow';row.title=name;
        row.innerHTML=symbol(iconFor(name),'#72a5ff')+'<span><strong></strong><small></small></span><span class="radio"></span>';
        row.querySelector('strong').textContent=targetName(name);
        row.querySelector('small').textContent=name||'Afficher la liste à l’ouverture de Velox';
        row.setAttribute('aria-pressed',String(same(name,selected)));
        row.disabled=active||changing;
        row.onclick=()=>{
          selected=name;restore();
          for(const node of list.querySelectorAll('button'))node.setAttribute('aria-pressed',String(node===row));
          paint();
          pop(row.querySelector('.radio'));
          appear($('#focusSummary'));
        };
        list.append(row);
      }
    }
    const picked=list.querySelector('[aria-pressed=true]');
    if(!paged)list.scrollTop=selected&&picked?Math.max(0,picked.offsetTop-list.offsetTop-list.clientHeight/2+picked.offsetHeight/2):0;
    const found=matches.filter(Boolean).length;
    $('#focusMessage').textContent=busy||error?'':plural(found,native?'programme':'suggestion')+(desktop?'':native?' dans cette session.':' · La détection se fait sous Windows.');
  }
  function paint(){
    const {active,changing,focus,marking}=getState();
    const c=focus||options(),name=c.focus;
    const summary=$('#focusSummary');
    if(!summary.childElementCount)summary.innerHTML=symbol('Crosshair','#68a5ff')+'<div><b></b><small></small></div>';
    const state=$('#focusState');
    state.textContent=changing?'En cours…':focus?'Actif':active?'Boost actif':busy?'Recherche…':!name?'Sélection':native?'À confirmer':'Prêt à exporter';
    state.classList.toggle('ready',!!name&&!busy&&!changing&&(!active||!!focus));
    summary.querySelector('b').textContent=name?targetName(name):native?'Aucune application choisie':'Choisir sur mon PC';
    summary.querySelector('small').textContent=focus?'Focus actif · '+(marking?{ok:'Marquage confirmé',partial:'Marquage partiel',none:'Marquage absent',unknown:'Marquage non vérifié'}[marking.state]:'TCP et UDP'):name?'Trafic TCP et UDP · '+name:'Règles de priorité Windows';
    summary.title=name;
    if(focus){duration.value=c.duration;limit.checked=!!limitedIn(c)}
    duration.disabled=limit.disabled=active||changing;
    offering.disabled=!name||changing;offering.checked=!!name&&suggesting()&&myGames.offers(name);
    search.disabled=active||changing||busy;
    $('#refreshFocus').disabled=active||changing||busy;
    $('#refreshFocus').setAttribute('aria-busy',busy);
    filters.forEach(el=>el.disabled=active||changing||busy);
    $('#focusLimitInfo').textContent=!limit.checked?'Aucune autre application ne sera limitée.':!native?'Velox proposera de plafonner les envois des logiciels reconnus ouverts sur votre PC.':limitedIn(c)?mb(c.rate)+' par application · '+limitedIn(c):'Aucun logiciel de synchronisation ou de partage compatible détecté en concurrence.';
    $('#focusLimitInfo').title=$('#focusLimitInfo').textContent;
    const buttons=$('#focusButtons');
    if(native){
      const html=btn(active?'stopFocus':'startFocus',changing?'Veuillez patienter…':active?(focus?'Arrêter le Focus':'Arrêter le boost'):'Activer le Focus',active?'Square':'Crosshair','wide primary');
      if(buttons.dataset.actionText!==html){buttons.innerHTML=html;buttons.dataset.actionText=html}
      buttons.firstChild.disabled=changing||!active&&(busy||!selected||!names.includes(selected));
    }else{
      const preset=Math.max(0,presets.findIndex(p=>same(p[1],selected)));
      if(!buttons.childElementCount){
        buttons.innerHTML='<a class="btn primary wide" download>'+icon('Download')+'Télécharger pour Windows</a>';
        buttons.firstChild.onclick=()=>notify('Téléchargement demandé. Extrayez le ZIP et ouvrez Velox.exe pour confirmer le Focus.',6500);
      }
      buttons.firstChild.href='/Velox-Windows.zip?focus=1&preset='+preset+'&minutes='+Number(duration.value)+'&limit='+Number(limit.checked);
    }
    $('#focusFoot').textContent=!native?'Windows 10 et 11 x64 · ZIP portable non signé. Extrayez le ZIP et ouvrez Velox.exe pour vérifier la sélection.':active&&!focus?'Arrêtez le boost en cours avant de changer de priorité.':focus?'Le Focus s’arrête à la fermeture de l’application ou à la fin du minuteur.':'Vérifiez les réglages avant la demande d’autorisation Windows.';
  }
  function sync(force=false){
    const {active,changing,focus}=getState();
    const state=[active,changing,focus?.focus].join('|');
    if(previousState!==state||force){
      previousState=state;
      if(focus)selected=focus.focus;
      drawList();paint();
    }else if(!active&&!changing&&!$('#focus').hidden)paint();
  }
  async function refresh(){
    if(!native){sync(true);return}
    const id=++seq;
    busy=true;error='';sync(true);
    try{
      const result=await api('apps');
      if(seq!==id)return;
      names=result.names;
      names.sort((a,b)=>Number(iconFor(a)==='AppWindow')-Number(iconFor(b)==='AppWindow')||a.localeCompare(b,lang));
      if(first&&result.plan){
        const p=result.plan;
        duration.value=p.minutes;limit.checked=p.limit;
        selected=presets[p.preset]?.[1]||'';
      }
      if(getState().focus)selected=getState().focus.focus;
      if(selected&&!names.some(n=>same(n,selected))){
        notify('Application introuvable. Ouvrez-la puis actualisez la liste.');
        selected='';
      }
      if(selected)selected=names.find(n=>same(n,selected))||'';
      first=false;
    }catch{names=[];selected='';error='Liste indisponible. Relancez Velox.exe si le problème persiste.'}
    finally{if(seq===id){busy=false;sync(true)}}
  }
  function confirm(){
    const {active,changing}=getState();
    if(!native||busy||active||changing||!names.includes(selected)||!selected)return;
    const c=options();
    const detail=limitedIn(c)?'Envois limités à '+mb(c.rate)+' chacun · '+esc(limitedIn(c)):'Aucun autre programme limité.';
    modal('Activer le Focus ?', '<div class="summary">'+symbol('Crosshair','#72a4ff')+'<div><b id="confirmTarget"></b><small>TCP et UDP · '+minutes(c.duration)+'</small></div></div><p>'+detail+'</p><p>Windows demandera votre autorisation. La priorité dépend du réseau. Les règles seront retirées à la fermeture du programme, à l’arrêt du Focus ou à la fin du minuteur.</p>',btn('close','Annuler')+btn('apply','Activer maintenant','ShieldCheck','primary'));
    $('#confirmTarget').textContent=selected;propose(c);
  }
  search.onkeydown=e=>{
    if(e.key==='ArrowDown' || e.key==='Enter'){
      const match=list.querySelector('button:not(:disabled)');
      if(!match)return;
      if(e.key==='Enter'&&matches.length===1)match.click();
      match.focus();e.preventDefault();
    }
  };
  list.onkeydown=e=>{
    if(!['ArrowDown','ArrowUp','Home','End'].includes(e.key))return;
    e.preventDefault();
    const row=e.target;
    if(Number.isFinite(capacity)){
      const index=matches.indexOf(row.title);
      const target=e.key==='Home'?0:e.key==='End'?matches.length-1:index+(e.key==='ArrowDown'?1:-1);
      if(target<0)search.focus();
      else if(target<matches.length){
        const n=Math.floor(target/capacity);
        if(n===page)list.children[target%capacity].focus();
        else changePage(n,target%capacity);
      }
      return;
    }
    const next=e.key==='Home'?list.firstElementChild:e.key==='End'?list.lastElementChild:e.key==='ArrowDown'?row.nextElementSibling:row.previousElementSibling||search;
    next?.focus();
  };
  search.oninput=()=>drawList(false,'');limit.onchange=duration.onchange=paint;
  async function offer(name){
    selected=name;
    await refresh();
    if(selected){restore();paint()}
    if(selected)confirm();
  }
  return {sync,refresh,confirm,offer,remember(){
    if(!selected)return;
    // From now on, these values belong to this program only.
    myGames.remember(selected,+duration.value,limit.checked);restored=true;
  }};
}
