import test from 'node:test';
import assert from 'node:assert/strict';
import {catalogName,gameOrder,games,makeGames,validEntry} from '../web/games.js';
import {level,signalChart,wifiAdvice,wifiFacts} from '../web/wifi.js';
import {dossierHTML,facts,usable} from '../web/dossier.js';
import {manifests} from '../tools/winget.mjs';
import {momentsTable,sessionTarget,sessionText,sessionVerdict,validSession} from '../web/sessions.js';

// The same object as the page: values are kept as JSON.
const memory=(start={})=>{
  const kept={...start};
  return {kept,read:(k,v)=>kept[k]===undefined?v:JSON.parse(kept[k]),save:(k,v)=>{kept[k]=JSON.stringify(v)}};
};

test('Le catalogue garde ses positions et n’a aucun doublon',()=>{
  // Saved profiles point at these positions.
  for(const [i,name] of [[0,'Aucun jeu sélectionné'],[1,'Apex Legends'],[3,'Counter-Strike 2'],[15,'VALORANT']])assert.equal(games[i][0],name);
  const names=games.slice(1).map(g=>g[0]),exes=games.slice(1).flatMap(g=>g.slice(1));
  assert.equal(new Set(names).size,names.length);
  assert.equal(new Set(exes.map(e=>e.toLowerCase())).size,exes.length);
  assert.ok(games.slice(1).every(g=>g.length>1&&g.slice(1).every(e=>/^[\w .&+'-]+\.exe$/i.test(e))));
  assert.deepEqual([...gameOrder].sort((a,b)=>a-b),games.map((_,i)=>i));
  assert.equal(gameOrder[0],0);
  assert.equal(catalogName('CS2.EXE'),'Counter-Strike 2');
  assert.equal(catalogName('notepad.exe'),undefined);
});

test('Chaque programme garde sa proposition et ses réglages de Focus',()=>{
  const m=memory();
  let changes=0;
  const mine=makeGames({...m,changed:()=>changes++});
  assert.ok(mine.offers('cs2.exe')&&!mine.offers('MonJeu.exe')&&!mine.isGame('MonJeu.exe'));
  assert.deepEqual(mine.options(),{games:[],skip:[]});
  mine.setOffer('MonJeu.exe',true);
  mine.setOffer('cs2.exe',false);
  assert.ok(mine.isGame('monjeu.EXE')&&mine.offers('MONJEU.exe')&&!mine.offers('cs2.exe')&&mine.isGame('cs2.exe'));
  assert.deepEqual(mine.options(),{games:['MonJeu.exe'],skip:['cs2.exe']});
  assert.equal(mine.recall('MonJeu.exe'),null);
  mine.remember('monjeu.exe',120,false);
  assert.equal(changes,3);
  // A new start finds the same choices, under one entry per program.
  const again=makeGames(m);
  assert.deepEqual(again.recall('MonJeu.exe'),{minutes:120,limit:false});
  assert.ok(again.offers('MonJeu.exe'));
  assert.equal(JSON.parse(m.kept.games).length,2);
  // Back to the default: nothing is left to send.
  again.setOffer('cs2.exe',true);again.setOffer('MonJeu.exe',false);
  assert.deepEqual(again.options(),{games:[],skip:[]});
});

test('Les programmes enregistrés sont vérifiés et leur nombre limité',()=>{
  assert.ok(validEntry({exe:'a.exe'})&&validEntry({exe:'A b.EXE',offer:false,minutes:15,limit:true}));
  for(const bad of [null,{},{exe:'a'},{exe:'C:\\a.exe'},{exe:'<b>.exe'},{exe:'a.exe',offer:1},{exe:'a.exe',minutes:7,limit:true},{exe:'a.exe',minutes:15},{exe:'x'.repeat(200)+'.exe'}])assert.ok(!validEntry(bad),JSON.stringify(bad));
  const broken=makeGames(memory({games:'{"a":1}'}));
  assert.deepEqual(broken.options(),{games:[],skip:[]});
  const m=memory(),mine=makeGames(m);
  for(let i=0;i<70;i++)mine.setOffer('Jeu'+i+'.exe',true);
  assert.equal(mine.options().games.length,60);
  assert.ok(mine.offers('Jeu69.exe')&&!mine.offers('Jeu0.exe'));
});

test('Les conseils Wi-Fi suivent le signal, la bande et la box',()=>{
  const w=(signal,band='5')=>({state:'ok',signal,band,mbps:400}),steady=Array(10).fill(3);
  assert.equal(level(100)[1],'Très bon signal');
  assert.equal(level(0)[1],'Signal très faible');
  assert.match(wifiAdvice(w(45)),/5 GHz traverse mal les murs.*Rapprochez/);
  assert.doesNotMatch(wifiAdvice(w(45,'2.4')),/murs/);
  assert.match(wifiAdvice(w(80,'2.4'),steady),/souvent encombrée/);
  assert.match(wifiAdvice(w(80),steady),/bon état/);
  assert.match(wifiAdvice(w(80),[...steady,60,70,-1]),/irrégulièrement/);
  assert.match(wifiAdvice(w(80,'2.4'),Array(10).fill(22)),/la bande 5 GHz ou un câble/);
  // Too few replies prove nothing.
  assert.match(wifiAdvice(w(80),[60,3]),/bon état/);
  assert.match(wifiAdvice(w(80,''),steady),/bon état/);
  assert.match(wifiAdvice({state:'unknown'}),/ne donne pas/);
  assert.match(wifiAdvice({state:'none'}),/n’utilise pas/);
  assert.equal(wifiFacts(w(48,'2.4')),'Signal faible (48 %), 2,4 GHz');
  assert.equal(wifiFacts(w(80,'')),'Très bon signal (80 %)');
  assert.equal(wifiFacts({state:'unknown'})+wifiFacts(undefined),'');
  const svg=signalChart([0,50,100]);
  assert.match(svg,/M579\.7 100\.0L589\.8 50\.0L600\.0 0\.0"/);
});

const now=new Date(2026,11,19,21,0,0).getTime();
const full=(more={})=>({t:now-3600000,kind:'full',ping:18,jitter:2,down:300,up:20,loadedDown:34,loadedUp:96,brief:false,link:{kind:'wifi'},box:{count:40,missed:0,idle:3,down:4,up:5},...more});
test('Le dossier ne retient que les tests complets sans boost',()=>{
  assert.ok(usable(full()));
  for(const bad of [{quick:true},{kind:'ping'},{active:true},{mixed:true},{down:null},{up:undefined},{ping:null}])assert.ok(!usable(full(bad)),JSON.stringify(bad));
  const tests=[full({down:100}),full({down:200}),full({down:900,active:true})];
  const told=Object.fromEntries(facts({tests,plan:{down:500,up:0}}));
  assert.equal(told['Réception médiane'],'150 Mbit/s, soit 30 % des 500 Mbit/s prévus par l’offre');
  assert.equal(told['Envoi médian'],'20 Mbit/s');
  assert.equal(told['Ping médian'],'18 ms au repos, 34 ms en réception, 96 ms en envoi');
  assert.match(told.Origine,/^2 tests avec un ralentissement\. Dans 2 cas, la box répondait normalement/);
  assert.equal(told.Coupures,undefined);
});

test('Le dossier reste lisible, même vide, et sans nom de programme',()=>{
  const sessions=[{target:'cs2.exe',outage:9000,worst:now},{target:'secret.exe',outage:0,worst:now}];
  const points=Array.from({length:48},(_,i)=>({h:Math.floor(now/3600000)-47+i,n:58,median:20,late:0,lost:0,home:0}));
  const tests=Array.from({length:30},(_,i)=>full({t:now-i*86400000,link:{kind:i?'wifi':'ethernet'}}));
  const page=dossierHTML({tests,points,sessions,plan:{down:500,up:50},version:'9.9.9',now});
  assert.match(page,/Mesures du 20\/11\/2026 au 19\/12\/2026\./);
  assert.match(page,/19\/12\/2026 à 21:00 \(9 s\)/);
  assert.equal(page.match(/<tr>/g).length,11);
  assert.match(page,/1 test sur 30 par câble Ethernet/);
  assert.doesNotMatch(page,/cs2|secret|Counter|undefined|NaN|Infinity/);
  const none=dossierHTML({tests:[],version:'9.9.9',now});
  assert.match(none,/Aucun test complet sans boost/);
  assert.doesNotMatch(none,/undefined|NaN|Infinity|<table/);
});

const moment=(more={})=>({at:now,lasts:2000,ms:140,lost:0,up:18400,down:-1,cause:'up',...more});
const report={id:now-2700000,end:now,target:'cs2.exe',count:2700,lost:11,median:24,p95:31,max:312,spikes:60,worst:now-600000,outage:0,series:[22,95],losses:[0,2],cause:'up',place:'home',moments:[moment(),moment({ms:-1,lost:4,cause:'line'}),moment({lasts:0,lost:2,cause:''})]};
test('Les pics sont rapprochés du trafic de ce PC',()=>{
  assert.ok(validSession(report));
  for(const moments of [{},Array(9).fill(moment()),[null],[moment({cause:'<b>'})],[moment({cause:undefined})],[moment({up:-2})],[moment({ms:1.5})]])assert.ok(!validSession({...report,moments}),JSON.stringify(moments));
  assert.ok(!validSession({...report,cause:'home'}));
  // Reports from older versions have neither.
  assert.ok(validSession({...report,cause:undefined,moments:undefined}));
  // A line filled by this PC explains the router too.
  assert.match(sessionVerdict(report),/gros envois de ce PC/);
  assert.doesNotMatch(sessionVerdict(report),/La box/);
  assert.match(sessionVerdict({...report,cause:'down'}),/grosses réceptions/);
  assert.match(sessionVerdict({...report,cause:'other'}),/utilisait peu la connexion à ces moments\. La box répondait mal/);
  assert.doesNotMatch(sessionVerdict({...report,cause:'',place:undefined}),/undefined/);
  const table=momentsTable(report);
  assert.match(table,/140 ms<\/td><td>18,4 Mbit\/s<\/td><td>—<\/td><td>Gros envoi de ce PC/);
  assert.match(table,/aucune réponse<\/td>/);
  assert.match(table,/21:00:00<\/th><td>140 ms <small>2 pertes/);
  assert.doesNotMatch(table,/undefined|NaN/);
  assert.match(sessionText(report),/21:00:00 · aucune réponse · Ligne ou autre appareil/);
  assert.equal(sessionTarget({target:'CS2.exe'}),'Counter-Strike 2');
  assert.equal(sessionTarget({target:'Mon jeu.exe'}),'Mon jeu');
});

test('Les fichiers winget décrivent la version publiée',()=>{
  const sha='a1'.repeat(32),files=manifests({version:'9.8.7',sha,date:'2026-12-19',license:'MIT'});
  assert.deepEqual(Object.keys(files),['axl01mng.Velox.yaml','axl01mng.Velox.installer.yaml','axl01mng.Velox.locale.en-US.yaml','axl01mng.Velox.locale.fr-FR.yaml']);
  for(const text of Object.values(files)){
    assert.match(text,/\nPackageVersion: "9\.8\.7"\n/);
    assert.doesNotMatch(text,/undefined|: ""/);
  }
  const installer=files['axl01mng.Velox.installer.yaml'];
  assert.match(installer,/\n- Architecture: "x64"\n  InstallerUrl: "https:\/\/github\.com\/axl01mng\/Velox\/releases\/download\/v9\.8\.7\/Velox\.exe"\n  InstallerSha256: "(A1){32}"\n/);
  for(const wrong of [{version:'9.8'},{sha:'a1'},{date:''},{license:''}])assert.throws(()=>manifests({version:'9.8.7',sha,date:'2026-12-19',license:'MIT',...wrong}));
});
