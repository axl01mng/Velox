// Pure formatting helpers, shared by the interface and the tests.
import {locale} from './locale.js';
export const fmt=(n,d=1)=>n==null?'—':Intl.NumberFormat(locale,{maximumFractionDigits:d}).format(n);
export const time=t=>new Date(t).toLocaleTimeString(locale,{hour:'2-digit',minute:'2-digit',second:'2-digit',hourCycle:'h23'});
export const clock=t=>time(t).slice(0,5);
export const day=t=>new Date(t).toLocaleDateString(locale);
// Program names come from Windows and can hold any character.
export const esc=s=>String(s).replace(/[&<>"']/g,c=>'&#'+c.charCodeAt(0)+';');
export const speed=kbps=>kbps<1000?fmt(kbps,0)+' kbit/s':fmt(kbps/1000)+' Mbit/s';
export const count=(n,one,many=one+'s')=>fmt(n,0)+' '+(n>1?many:one);
export function lasting(ms){
  const s=Math.round(ms/1000),m=Math.round(s/60);
  return s<60?s+' s':m<60?m+' min':Math.floor(m/60)+' h'+(m%60?' '+String(m%60).padStart(2,'0'):'');
}
