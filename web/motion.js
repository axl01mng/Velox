// Les animations sont décoratives. Aucune action ne dépend de leur durée.
const system=matchMedia('(prefers-reduced-motion: reduce)');
const running=new Set();
let userReduced=false;
function syncMotion(){
  const off=userReduced||system.matches;
  document.documentElement.dataset.motion=off?'reduced':'full';
  if(off)for(const a of running)a.cancel();
}
export function reduceMotion(value){userReduced=value;syncMotion()}
system.addEventListener('change',syncMotion);

export function animate(el,frames,duration=210,delay=0){
  if(!el?.animate||userReduced||system.matches||document.hidden)return;
  const a=el.animate(frames,{duration,delay,fill:'backwards',easing:'cubic-bezier(.2,.8,.25,1)'});
  running.add(a);
  a.onfinish=a.oncancel=()=>running.delete(a);
  return a;
}
export function appear(el,delay=0){
  animate(el,[{opacity:.55,transform:'translateY(8px)'},{opacity:1,transform:'translateY(0)'}],240,delay);
}
export function pop(el){
  animate(el,[{transform:'scale(.78)'},{transform:'scale(1.09)',offset:.62},{transform:'scale(1)'}],280);
}
export function reveal(svg){
  animate(svg,[{clipPath:'inset(0 100% 0 0)'},{clipPath:'inset(0)'}],340);
}
export function initMotion(){
  const nav=document.querySelector('nav');
  const bar=document.createElement('span');
  bar.className='navBar';bar.setAttribute('aria-hidden','true');
  nav.append(bar);
  function align(){
    const tab=nav.querySelector('.selected');
    bar.style.transform='translate3d('+(tab.offsetLeft+1)+'px,0,0) scaleX('+Math.max(1,tab.offsetWidth-2)+')';
  }
  const obs=new ResizeObserver(align);
  obs.observe(nav);
  nav.querySelectorAll('a').forEach(el=>obs.observe(el));
  align();
  requestAnimationFrame(()=>nav.classList.add('ready'));
  document.addEventListener('pointerdown',e=>{
    if(e.button!==0||userReduced||system.matches)return;
    const target=e.target.closest('.btn,.appRow,.profile,.metric,#focusFilter button');
    if(!target||target.matches(':disabled,:has(input:disabled)'))return;
    const rect=target.getBoundingClientRect();
    const r=Math.hypot(rect.width,rect.height);
    const ripple=document.createElement('span');
    ripple.setAttribute('aria-hidden','true');
    ripple.className='ripple';
    ripple.style.cssText='width:'+2*r+'px;height:'+2*r+'px;left:'+(e.clientX-rect.left-r)+'px;top:'+(e.clientY-rect.top-r)+'px';
    target.append(ripple);
    const a=animate(ripple,[{transform:'scale(0)',opacity:.23},{transform:'scale(1)',opacity:0}],440);
    if(a)a.finished.then(()=>ripple.remove(),()=>ripple.remove());
    else ripple.remove();
  },{passive:true});
  document.addEventListener('toggle',e=>{
    if(e.target.matches('details[open]'))for(const node of e.target.querySelectorAll(':scope>p,:scope>.groupRows'))appear(node);
  },true);
  return page=>{
    align();
    const section=document.getElementById(page);
    pop(nav.querySelector('.selected svg'));
    section.querySelectorAll('.hero,.card').forEach((el,i)=>appear(el,Math.min(i*23,120)));
  };
}
