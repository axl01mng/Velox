import {reveal} from './motion.js';
export const fmt=(n,d=1)=>n==null?'—':Intl.NumberFormat('fr-FR',{maximumFractionDigits:d}).format(n);
export const time=t=>new Date(t).toLocaleTimeString('fr-FR',{hour:'2-digit',minute:'2-digit',second:'2-digit'});
const pathOf=points=>points.reduce((s,[x,y],i)=>{
  if(i===0)return 'M'+x+','+y;
  const [a,b]=points[i-1],m=(x-a)*.4;
  return s+'C'+(a+m)+','+b+' '+(x-m)+','+y+' '+x+','+y;
},'');
const grad=(id,c)=>'<defs><linearGradient id="'+id+'" x1="0" x2="0" y1="0" y2="1"><stop stop-color="'+c+'" stop-opacity=".34"/><stop offset="1" stop-color="'+c+'" stop-opacity=".01"/></linearGradient></defs>';
export function spark(id,c,a){
  if(a.length<2)return '';
  const lo=Math.min(...a),hi=Math.max(...a),dy=hi-lo||1;
  const pts=a.map((v,i)=>[i*98/(a.length-1)+1,hi===lo?21:32-28*(v-lo)/dy]),d=pathOf(pts);
  return grad('g'+id,c)+'<path d="'+d+'L99,42H1Z" fill="url(#g'+id+')"/><path d="'+d+'" stroke="'+c+'" fill="none" stroke-width="2" stroke-linecap="round" vector-effect="non-scaling-stroke"/>';
}
export function drawChart(plot,series,seconds,emptyText,live=true){
  const svg=plot.querySelector('svg'),width=plot.clientWidth,height=plot.clientHeight;
  const tip=plot.querySelector('.hint');
  if(!width)return;
  const end=series.at(-1)?.t||Date.now(),a=series.filter(p=>end-p.t<=seconds*1000);
  const max=Math.max(10,...a.map(p=>p.v)),step=Math.max(5,Math.ceil(max*1.1/4/(max>125?25:5))*(max>125?25:5));
  const top=10,bottom=height-28,left=step>=250?59:49,right=width-9;
  const x=i=>left+(right-left)*i,y=v=>bottom-(bottom-top)*v/(4*step);
  let html=grad('fill','#347fff');
  for(let i=0;i<=4;i+=height<100?2:1){
    const cy=y(step*i);
    html+='<text x="0" y="'+(cy+4)+'">'+step*i+' ms</text><path d="M'+left+' '+cy+'H'+right+'" stroke="#2c3444" stroke-dasharray="4 5"/>';
  }
  const cursor=plot.querySelector('.cursor');
  if(a.length<2){
    tip.hidden=cursor.hidden=true;
    plot.onpointerdown=plot.onpointermove=plot.onpointerleave=plot.onfocus=plot.onblur=plot.onkeydown=null;
    plot.inspect=null;plot.offset=null;
    for(const attr of ['tabindex','aria-valuemin','aria-valuemax','aria-valuenow','aria-valuetext'])plot.removeAttribute(attr);
    plot.setAttribute('role','img');
    svg.innerHTML=html+'<text x="53%" y="45%" text-anchor="middle">'+emptyText+'</text>';
    return;
  }
  const span=Math.max(1,end-a[0].t),ticks=width<480?2:4;
  for(let i=0;i<=ticks;i++){
    const last=i===ticks,ts=end-span*(1-i/ticks),s=(end-ts)/1000;
    const label=last?(live?'Maintenant':time(end)):span<500?'−'+fmt(s*1000,0)+' ms':span<6000?'−'+fmt(s)+' s':span<=60000?'-'+Math.round(s)+' s':time(ts);
    html+='<text x="'+(last?width:x(i/ticks))+'" y="'+(height-3)+'" text-anchor="'+(last?'end':i?'middle':'start')+'">'+label+'</text>';
  }
  const coords=a.map(p=>[x((p.t-a[0].t)/span),y(p.v)]);
  const d=pathOf(coords),[lastX,lastY]=coords.at(-1);
  html+='<g><path d="'+d+'V'+bottom+'H'+left+'Z" fill="url(#fill)"/><path d="'+d+'" fill="none" stroke="#4089ff" stroke-width="2.4" stroke-linejoin="round"/><circle class="wave" cx="'+lastX+'" cy="'+lastY+'" r="9" fill="#418aff" opacity=".18"/><circle cx="'+lastX+'" cy="'+lastY+'" r="4.3" fill="#509cff" stroke="#bce3ff" stroke-width="1.5"/>';
  a.forEach((v,i)=>{
    if(v.phase==='up'||v.phase==='down')html+='<circle cx="'+coords[i][0]+'" cy="'+coords[i][1]+'" r="3" fill="'+(v.phase==='up'?'#bc96ff':'#8fc5ff')+'"/>';
  });
  const first=plot.getAttribute('role')!=='slider';
  svg.innerHTML=html+'</g>';
  if(first)reveal(svg.querySelector('g'));
  plot.setAttribute('role','slider');plot.tabIndex=0;
  plot.setAttribute('aria-valuemin',1);plot.setAttribute('aria-valuemax',a.length);
  const describe=k=>time(a[k].t)+' · '+fmt(a[k].v)+' ms'+(a[k].phase==='up'?' · Envoi':a[k].phase==='down'?' · Réception':' · Au repos');
  function select(k,visible){
    plot.setAttribute('aria-valuenow',k+1);
    plot.setAttribute('aria-valuetext',describe(k));
    tip.hidden=cursor.hidden=!visible;
    if(!visible)return;
    const [x,y]=coords[k];
    cursor.style.left=x+'px';
    cursor.style.setProperty('--pos',y+'px');
    tip.textContent=describe(k);
    tip.style.left=Math.max(0,Math.min(width-tip.offsetWidth,x-tip.offsetWidth/2))+'px';
    tip.style.top=Math.max(-8,y-44)+'px';
  }
  function inspect(offset){
    const k=coords.reduce((best,p,i)=>Math.abs(offset-p[0])<Math.abs(offset-coords[best][0])?i:best,0);
    select(k,true);
  }
  function restore(){
    if(plot.offset!=null)inspect(plot.offset);
    else if(plot.inspect!=null)select(Math.max(0,a.findIndex(p=>p.t>=plot.inspect)),true);
    else select(a.length-1,false);
  }
  plot.onpointermove=e=>{plot.offset=e.clientX-plot.getBoundingClientRect().left;inspect(plot.offset)};
  plot.onpointerdown=e=>{
    if(e.pointerType!=='touch')return;
    plot.offset=e.clientX-plot.getBoundingClientRect().left;
    inspect(plot.offset);
    plot.inspect=a[+plot.getAttribute('aria-valuenow')-1].t;
  };
  plot.onpointerleave=()=>{plot.offset=null;restore()};
  plot.onfocus=()=>{if(plot.matches(':focus-visible')){plot.inspect=end;restore()}};
  plot.onblur=()=>{plot.inspect=null;restore()};
  plot.onkeydown=e=>{
    const i=+plot.getAttribute('aria-valuenow')-1;
    const target={ArrowLeft:i-1,ArrowDown:i-1,ArrowUp:i+1,ArrowRight:i+1,Home:0,End:a.length-1};
    if(e.key==='Escape'){plot.inspect=null;plot.offset=null;restore();return}
    if(!Object.hasOwn(target,e.key))return;
    e.preventDefault();
    const k=Math.max(0,Math.min(a.length-1,target[e.key]));
    plot.inspect=a[k].t;plot.offset=null;select(k,true);
  };
  restore();
}
