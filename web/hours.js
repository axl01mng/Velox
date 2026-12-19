import {day,fmt} from './text.js';
import {hour,locale} from './locale.js';

const HOUR=3600000,DAYS=7;
const ENOUGH=24,PER_HOUR=40;
const int=n=>Number.isSafeInteger(n)&&n>=0;
export const validPoint=p=>!!p&&int(p.h)&&p.h>0&&int(p.n)&&p.n>0&&p.n<=60&&Number.isInteger(p.median)&&p.median>=-1&&[p.late,p.lost,p.home].every(int)&&p.late+p.lost<=p.n&&p.home<=p.late+p.lost;
const bad=p=>p.late+p.lost;
const midnight=t=>{const d=new Date(t);d.setHours(0,0,0,0);return d.getTime()};
// Gather the same hour of every day, in the time zone of this PC.
export function byHour(points){
  const hours=Array.from({length:24},()=>({n:0,bad:0,home:0,days:new Set()}));
  for(const p of points){
    const at=new Date(p.h*HOUR),h=hours[at.getHours()];
    h.n+=p.n;h.bad+=bad(p);h.home+=p.home;
    // One slow minute does not make a bad day.
    if(bad(p)*20>=p.n&&bad(p)>=2)h.days.add(midnight(at));
  }
  return hours;
}
// An hour is difficult when it is slow more often than the others, on
// several days. Neighbouring hours are merged, across midnight if needed.
export function difficult(points){
  const hours=byHour(points),n=hours.reduce((s,h)=>s+h.n,0),total=hours.reduce((s,h)=>s+h.bad,0);
  if(n<ENOUGH*60)return {state:'short',measured:n};
  const usual=total/n;
  const hard=hours.map(h=>h.n>=PER_HOUR&&h.days.size>=2&&h.bad/h.n>=Math.max(.08,usual*1.5));
  const ranges=[];
  if(hard.every(Boolean)||usual>=.25)return {state:'always',share:usual,home:hours.reduce((s,h)=>s+h.home,0)/Math.max(1,total)};
  const first=hard.findIndex((v,i)=>v&&!hard[(i+23)%24]);
  if(first<0)return {state:total/n>=.03?'scattered':'good',share:usual,home:total?hours.reduce((s,h)=>s+h.home,0)/total:0};
  for(let i=0;i<24;i++){
    const h=(first+i)%24;
    if(!hard[h])continue;
    if(i&&hard[(h+23)%24])ranges.at(-1).to=(h+1)%24;
    else ranges.push({from:h,to:(h+1)%24});
  }
  const picked=hours.filter((_,i)=>hard[i]),sum=k=>picked.reduce((s,h)=>s+h[k],0);
  return {state:'hours',ranges,share:sum('bad')/sum('n'),home:sum('home')/sum('bad')};
}
const rangeText=r=>'entre '+hour(r.from)+' et '+hour(r.to||24);
export function hoursText(v){
  const percent=Math.round((v.share||0)*100)+' %';
  const cause=v.home>=.6?'La box répondait mal elle aussi : le Wi-Fi ou le câble est le premier suspect.':v.home<=.3?'La box répondait normalement : le problème vient de la ligne ou du fournisseur.':'La cause varie : tantôt votre réseau local, tantôt la ligne.';
  switch(v.state){
    case 'short':return ['Encore trop peu de mesures','Il faut au moins 24 heures de mesures pour repérer une habitude. Velox en a '+fmt(v.measured/60,0)+'.'];
    case 'good':return ['Connexion régulière','Aucune heure de la journée ne se distingue.'];
    case 'scattered':return ['Ralentissements sans horaire fixe',percent+' des minutes mesurées étaient lentes ou sans réponse, à des heures variables. '+cause];
    case 'always':return ['Connexion souvent perturbée',percent+' des minutes mesurées étaient lentes ou sans réponse, à toute heure. '+cause];
  }
  return ['Heures difficiles · '+v.ranges.map(rangeText).join(', '),percent+' des minutes étaient lentes ou sans réponse pendant ces heures. '+cause];
}
const color=p=>{const share=bad(p)/p.n;return share>=.25?'#ff7b78':share>=.08?'#ffb451':share>0?'#5e8fd8':'#34d5a5'};
export function hoursChart(points,now=Date.now()){
  const days=Array.from({length:DAYS},(_,i)=>{const d=new Date(midnight(now));d.setDate(d.getDate()-(DAYS-1-i));return d.getTime()});
  const left=52,w=22.8,h=15;
  let cells='';
  for(const [row,start] of days.entries()){
    cells+='<text x="0" y="'+(row*h+11)+'">'+new Date(start).toLocaleDateString(locale,{weekday:'short',day:'numeric'})+'</text>';
    for(let i=0;i<24;i++)cells+='<rect x="'+(left+i*w).toFixed(1)+'" y="'+row*h+'" width="'+(w-2)+'" height="'+(h-2)+'" rx="2" fill="#212a3b"/>';
  }
  for(const p of points){
    const at=new Date(p.h*HOUR),row=days.indexOf(midnight(at));
    if(row<0)continue;
    const tip=day(at)+' · '+hour(at.getHours())+' · '+(p.median<0?'sans réponse':fmt(p.median,0)+' ms')+' · '+Math.round(bad(p)*100/p.n)+' % de minutes difficiles';
    cells+='<rect x="'+(left+at.getHours()*w).toFixed(1)+'" y="'+row*h+'" width="'+(w-2)+'" height="'+(h-2)+'" rx="2" fill="'+color(p)+'"><title>'+tip+'</title></rect>';
  }
  const bottom=DAYS*h;
  for(const i of [0,6,12,18,23])cells+='<text x="'+(left+i*w+(w-2)/2)+'" y="'+(bottom+12)+'" text-anchor="middle">'+hour(i)+'</text>';
  return '<figure class="hoursChart"><svg viewBox="0 0 600 '+(bottom+16)+'" role="img" aria-label="Qualité de la connexion heure par heure sur 7 jours">'+cells+'</svg>'+
    '<figcaption><span><i style="background:#34d5a5"></i>régulier</span><span><i style="background:#5e8fd8"></i>rares écarts</span><span><i style="background:#ffb451"></i>difficile</span><span><i style="background:#ff7b78"></i>très difficile</span></figcaption></figure>';
}
export function hoursReport(points){
  const v=difficult(points),[title,text]=hoursText(v),hours=byHour(points);
  const total=points.reduce((s,p)=>s+p.n,0),from=day(points[0].h*HOUR),to=day(points.at(-1).h*HOUR);
  return ['Velox · Suivi de la connexion · du '+from+' au '+to,title+'. '+text,'',
    ...hours.map((h,i)=>h.n?hour(i)+' · '+Math.round(h.bad*100/h.n)+' % de minutes difficiles sur '+h.n:'').filter(Boolean),'',
    fmt(total,0)+' minutes mesurées vers 1.1.1.1, uniquement quand ce PC n’utilisait pas la connexion.'].join('\n');
}

export function initHours({desktop,modal,btn,icon,symbol,prefs,change,copy,notify,$}){
  let points=[];
  async function show(){
    try{points=((await desktop.Hours())||[]).filter(validPoint)}catch{points=[]}
    draw();
  }
  function draw(){
    const row=(id,label,desc,on,off)=>'<label class="switchRow"><span><strong>'+label+'</strong><small>'+desc+'</small></span><input type="checkbox" id="'+id+'"'+(on?' checked':'')+(off?' disabled':'')+'></label>';
    const v=points.length?difficult(points):null,text=v&&hoursText(v);
    modal('Heures difficiles',(v?'<div class="summary">'+symbol(v.state==='good'?'CircleCheck':'Info',{good:'#39dfa8',short:'#78a9ff'}[v.state]||'#ffb451')+'<div><b>'+text[0]+'</b><small>'+text[1]+'</small></div></div>'+hoursChart(points):
      '<p>Velox peut mesurer la connexion une fois par minute pendant plusieurs jours, puis montrer les heures où elle se dégrade. Vous saurez aussi si la box était en cause.</p>')+
      '<div class="pair">'+row('watchHours','Suivre la connexion','Cinq pings par minute vers 1.1.1.1 et la box, sauf quand ce PC utilise la ligne.',prefs.watch)+
      row('keepOpen','Rester près de l’horloge','Fermer la fenêtre ne quitte plus Velox. Le suivi s’arrête quand Velox est quitté.',prefs.keep&&prefs.tray,!prefs.tray)+'</div>'+
      '<p class="sm">Les 14 derniers jours restent sur ce PC.</p>',
      (points.length?btn('eraseHours','Effacer','Trash2')+btn('copyHours','Copier','Copy'):'')+btn('close','Fermer','','primary'));
    $('#watchHours').onchange=e=>{change({watch:e.target.checked})};
    $('#keepOpen').onchange=e=>{change({keep:e.target.checked})};
  }
  return {show,copy:()=>points.length&&copy(hoursReport(points)),
    async erase(){
      try{await desktop.EraseHours();points=[];draw()}
      catch{notify('Effacement impossible. Réessayez.')}
    }};
}
