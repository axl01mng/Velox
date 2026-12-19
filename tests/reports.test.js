import assert from 'node:assert/strict';
import test from 'node:test';
import {advice,grade,resultText} from '../web/latency.js';
import {compare,judge,measurePhase} from '../web/compare.js';
import {sessionChart,sessionText,sessionVerdict,validSession} from '../web/sessions.js';
import {appLabel,cleanExtra,markingText,validExtra} from '../web/traffic.js';
import {esc,lasting,speed} from '../web/text.js';

const sure={ping:20,loadedDown:22,loadedUp:24,jitter:2,brief:false};
test('La note suit la plus forte hausse et refuse de conclure trop tôt',()=>{
  const letter=r=>grade(r)?.letter;
  assert.equal(letter(sure),'A');
  for(const [up,expected] of [[40,'B'],[60,'C'],[90,'D'],[200,'E'],[600,'F']])assert.equal(letter({...sure,loadedUp:up}),expected);
  assert.equal(letter({...sure,loadedDown:10,loadedUp:12}),'A');
  // A short test proves a problem, never its absence.
  assert.equal(letter({...sure,brief:true}),undefined);
  assert.equal(letter({...sure,brief:undefined}),undefined);
  assert.equal(letter({...sure,brief:true,loadedUp:200}),'E');
  assert.equal(letter({...sure,loadedUp:null}),undefined);
  assert.equal(grade(null),null);
});

test('Les conseils dépendent du type de connexion',()=>{
  const shaky={...sure,jitter:40};
  assert.match(advice({...shaky,link:{kind:'wifi'}}),/Wi-Fi.*5 ou 6 GHz/);
  const wired=advice({...shaky,link:{kind:'ethernet',mbps:1000}});
  assert.match(wired,/déjà en Ethernet/);
  assert.doesNotMatch(wired,/branchez|Essayez un câble/);
  assert.match(advice({...shaky,link:{kind:'vpn'}}),/sans VPN/);
  assert.match(advice(shaky),/Essayez un câble Ethernet/);
  assert.match(advice({...sure,down:94,link:{kind:'ethernet',mbps:100}}),/100 Mbit\/s.*câble/);
  assert.doesNotMatch(advice({...sure,down:30,link:{kind:'ethernet',mbps:100}}),/câble/);
});

test('Le bilan copié reste lisible hors de Velox',()=>{
  const text=resultText({...sure,t:Date.now(),down:412.34,up:null,link:{kind:'wifi'},active:true},'ICMP');
  assert.match(text,/Note : A/);
  assert.match(text,/Téléchargement : 412,3 Mbit\/s/);
  assert.match(text,/Envoi : non mesuré/);
  assert.match(text,/ICMP vers Cloudflare, en Wi-Fi, priorité active/);
});

const phase=(median,p95=median+5,loss=0)=>({median,p95,loss});
test('Le comparatif ne retient qu’un écart supérieur aux variations',()=>{
  assert.equal(judge([phase(80),phase(76)],[phase(30),phase(33)]).verdict,'gain');
  assert.equal(judge([phase(20),phase(21)],[phase(19),phase(18)]).verdict,'none');
  // 20 ms better on average, but both runs without boost differ by 40 ms.
  assert.equal(judge([phase(40),phase(80)],[phase(40),phase(40)]).verdict,'none');
  assert.equal(judge([phase(20),phase(20)],[phase(60),phase(58)]).verdict,'worse');
  assert.equal(judge([phase(20,90),phase(21,95)],[phase(20,30),phase(20,33)]).verdict,'gain');
  assert.equal(judge([phase(20,90),phase(20,90)],[phase(40,50),phase(40,50)]).verdict,'none');
});

const plan={seconds:.08,settle:.001,gap:1};
test('Le comparatif active le boost une seule fois et le retire toujours',async()=>{
  const calls=[],steps=new Set();
  let on=false;
  const toggle=async value=>{calls.push(value);on=value};
  const r=await compare({measure:async()=>on?20:90,toggle,signal:new AbortController().signal,onStep:(i,p,w)=>steps.add(i+':'+w),plan});
  assert.deepEqual(calls,[true,false]);
  assert.deepEqual([...steps],['0:false','1:true','2:true','3:false']);
  assert.equal(r.verdict,'gain');

  calls.length=0;
  const c=new AbortController();
  await assert.rejects(compare({measure:async()=>{if(on)c.abort();return 10},toggle,signal:c.signal,plan}),{name:'AbortError'});
  assert.deepEqual(calls,[true,false]);

  calls.length=0;
  await assert.rejects(compare({measure:async()=>10,signal:new AbortController().signal,plan,
    toggle:async v=>{calls.push(v);if(v)throw Error('denied')}}),/denied/);
  assert.deepEqual(calls,[true,false]);

  on=false;calls.length=0;
  await assert.rejects(compare({measure:async()=>{if(on)throw Error('perte');return 10},toggle,signal:new AbortController().signal,plan}),/replies/);
  assert.deepEqual(calls,[true,false]);
});

test('Une phase compte les réponses perdues',async()=>{
  let n=0;
  const r=await measurePhase(async()=>{if(++n%4===0)throw Error('perte');return n},new AbortController().signal,{seconds:.12,gap:1});
  assert.ok(r.loss>15&&r.loss<30);
  assert.ok(r.p95>=r.median);
});

const at=new Date(2026,11,19,21,0,0).getTime();
const report={id:at,end:at+2700000,target:'cs2.exe',count:2700,lost:11,median:24,p95:31,max:312,spikes:3,worst:at+840000,outage:0,series:[22,-1,95],losses:[0,9,2]};
test('Le rapport de session est validé, résumé et dessiné',()=>{
  assert.ok(validSession(report));
  for(const bad of [null,{id:0},{...report,lost:2700},{...report,series:[1]},{...report,losses:[0]},{...report,series:['<b>',1,2]},{...report,end:at-1},{...report,max:1.5}])assert.ok(!validSession(bad));
  assert.match(sessionVerdict(report),/stable, avec 3 pics isolés.*312 ms à 21:14/);
  assert.match(sessionVerdict({...report,spikes:1}),/1 pic isolé\./);
  assert.match(sessionVerdict({...report,spikes:60}),/irrégulière/);
  assert.match(sessionVerdict({...report,lost:90}),/perdues/);
  assert.match(sessionVerdict({...report,outage:9000}),/Coupure d’environ 9 s à 21:14/);
  assert.match(sessionVerdict({...report,spikes:0}),/toute la session/);
  const text=sessionText(report);
  assert.match(text,/Counter-Strike 2\n19\/12\/2026 · 21:00 – 21:45 \(45 min\)/);
  assert.match(text,/Pertes : 0,4 %/);
  const svg=sessionChart(report);
  assert.equal(svg.match(/<rect/g).length,3);
  assert.equal(svg.match(/<rect[^>]*#ff7b78/g).length,2);
  assert.doesNotMatch(svg,/NaN|undefined/);
});

test('Les programmes ajoutés évitent les doublons et le jeu prioritaire',()=>{
  const apps=[['OneDrive','OneDrive.exe']];
  assert.deepEqual(cleanExtra(['steam.exe','STEAM.exe','onedrive.exe','cs2.exe'],apps,['cs2.exe']),['steam.exe']);
  assert.equal(cleanExtra([],apps),undefined);
  assert.equal(cleanExtra(['a.exe','b.exe','c.exe','d.exe','e.exe'],apps).length,4);
  assert.ok(validExtra(undefined)&&validExtra(['Mon outil.exe']));
  for(const bad of [[],'a.exe',['a'],['C:\\a.exe'],[1],['<b>.exe'],['a.exe','b.exe','c.exe','d.exe','e.exe']])assert.ok(!validExtra(bad));
});

test('Textes du marquage et des programmes',()=>{
  assert.match(markingText({state:'ok',udp:98,tcp:-1})[1],/98 % en UDP\)/);
  assert.match(markingText({state:'none',udp:0,tcp:0})[0],/absent/);
  assert.equal(markingText({state:'autre'}),null);
  assert.equal(appLabel('svchost.exe'),'Services Windows');
  assert.equal(appLabel(''),'Autres programmes');
  assert.equal(esc('<a href="x">&\'</a>'),'&#60;a href=&#34;x&#34;&#62;&#38;&#39;&#60;/a&#62;');
  assert.equal(speed(850),'850 kbit/s');
  assert.equal(speed(8400),'8,4 Mbit/s');
  assert.deepEqual([4000,2700000,3900000,7200000].map(lasting),['4 s','45 min','1 h 05','2 h']);
});
