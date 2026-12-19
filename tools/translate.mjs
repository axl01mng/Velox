// Builds the English interface from the French source. Each visible text of
// web/ must have an entry in web/en.json, or the build stops and lists it.
import {parse} from 'acorn';

const ATTRIBUTES=/\b(aria-label|title|placeholder|alt)="([^"]*)"/g;
// Selectors, class lists, MIME types and other values that nobody reads.
const technical=s=>/^([#.][\w-]|[[&\\])/.test(s)||/^\p{Lu}[\p{Ll}\d]+(\p{Lu}[\p{Ll}\d]*)+$|^\p{Lu}\p{Ll}+\d$/u.test(s)||/[=#_{}\\]|--|:[a-z(]|\w\.\w+\(/.test(s)||/^[a-z][a-z0-9-]*( [a-z][a-z0-9-]*)* ?$/.test(s);
// French shows through accents, typographic apostrophes and small words, or as
// words that start with a capital letter or follow one another.
const FRENCH=/(^|[^\p{L}])(à|au|avec|chacun|de|des|difficile|disponible|du|en|entre|et|la|le|les|mesure|par|pendant|perte|pic|pour|programme|restantes|sans|sonde|sous|sur)(?![\p{L}-])/u;
export function visible(s){
  if(/[À-ÖØ-öø-ÿŒœ’«»]/.test(s)||FRENCH.test(s))return true;
  if(!/\p{L}{2}/u.test(s))return false;
  return !technical(s)&&(/(^|[^\p{L}])\p{Lu}\p{Ll}+/u.test(s)||/\p{L}{2,} \p{L}/u.test(s));
}
export function translator({texts={},unchanged=[]}){
  const dictionary={...texts,...Object.fromEntries(unchanged.map(s=>[s,s]))};
  const used=new Set(),missing=new Set();
  function text(s,force=false){
    if(Object.hasOwn(dictionary,s)){used.add(s);return dictionary[s]}
    const core=s.trim();
    if(core&&Object.hasOwn(dictionary,core)){
      used.add(core);
      return s.replace(core,()=>dictionary[core]);
    }
    if(force||visible(core))missing.add(core);
    return s;
  }
  // Tags stay as they are, except for the attributes that are read aloud.
  function markup(s){
    if(Object.hasOwn(dictionary,s)){used.add(s);return dictionary[s]}
    if(!/[<>]|="/.test(s))return text(s);
    // A text may begin inside a tag that the previous one left open.
    return s.split(/(^[^<]*?>|<[^<>]*>?)/).map(part=>{
      if(!part)return part;
      if(/^<|="|>$/.test(part))return part.replace(ATTRIBUTES,(all,name,value)=>name+'="'+text(value)+'"').replace(/\b(aria-label|title|placeholder|alt)="([^"]*)$/,(all,name,value)=>name+'="'+text(value));
      return text(part);
    }).join('');
  }
  function script(code){
    const tokens=[];
    parse(code,{ecmaVersion:'latest',sourceType:'module',onToken:t=>{if(t.type.label==='string'||t.type.label==='template')tokens.push(t)}});
    let out='',at=0;
    for(const t of tokens){
      const before=t.value,after=markup(before);
      if(before===after)continue;
      if(t.type.label==='template')throw Error('Texte visible dans un gabarit : '+before);
      out+=code.slice(at,t.start)+JSON.stringify(after).replace(/<\//g,'<\\/');
      at=t.end;
    }
    return out+code.slice(at);
  }
  const html=s=>markup(s.replace('<html lang="fr">','<html lang="en">').replace('src="/app.js"','src="/app.en.js"'));
  return {script,html,text,
    check(){
      const unused=Object.keys(dictionary).filter(k=>!used.has(k));
      if(missing.size||unused.length)throw Error([
        ...[...missing].map(s=>'À traduire dans web/en.json : '+JSON.stringify(s)),
        ...unused.map(s=>'Traduction inutilisée : '+JSON.stringify(s))].join('\n'));
    }};
}
