import catalog from '../assets/catalog.json' with {type:'json'};

export const {apps,games}=catalog;
const KEPT=60;
const same=(a,b)=>a.toLowerCase()===b.toLowerCase();
export const catalogName=exe=>games.slice(1).find(g=>g.slice(1).some(n=>same(n,exe)))?.[0];
// Saved lists store positions in the catalog, so new games go at its end.
// Only their order on screen is alphabetical.
export const gameOrder=[0,...games.map((_,i)=>i).slice(1).sort((a,b)=>games[a][0].localeCompare(games[b][0]))];
export const validEntry=e=>!!e&&typeof e.exe==='string'&&e.exe.length<=161&&/^[^\\/:*?"<>|]+\.exe$/i.test(e.exe)&&
  (e.offer===undefined||typeof e.offer==='boolean')&&(e.minutes===undefined||[15,30,60,120,240].includes(e.minutes)&&typeof e.limit==='boolean');

// What the user decided for each program: whether its launch is worth a
// proposal, and the Focus settings of the last time.
export function makeGames({read,save,changed=()=>{}}){
  const stored=read('games',[]);
  let list=(Array.isArray(stored)?stored:[]).filter(validEntry).slice(0,KEPT);
  const find=exe=>list.find(e=>same(e.exe,exe));
  function put(exe,values){
    const old=find(exe);
    list=[{...old,exe,...values},...list.filter(e=>e!==old)].slice(0,KEPT);
    save('games',list);changed();
  }
  return {
    isGame:exe=>!!catalogName(exe)||find(exe)?.offer===true,
    offers:exe=>find(exe)?.offer??!!catalogName(exe),
    setOffer:(exe,offer)=>put(exe,{offer}),
    remember:(exe,minutes,limit)=>put(exe,{minutes,limit}),
    recall(exe){const e=find(exe);return e?.minutes?{minutes:e.minutes,limit:e.limit}:null},
    options:()=>({
      games:list.filter(e=>e.offer===true&&!catalogName(e.exe)).map(e=>e.exe),
      skip:list.filter(e=>e.offer===false&&catalogName(e.exe)).map(e=>e.exe)
    })
  };
}
