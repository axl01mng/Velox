import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {origin,watchRouter} from '../web/router.js';
import {advice,originText,resultText} from '../web/latency.js';
import {byHour,difficult,hoursChart,hoursReport,hoursText,validPoint} from '../web/hours.js';
import {serverText} from '../web/traffic.js';
import {sessionVerdict,validSession} from '../web/sessions.js';
import {translator,visible} from '../tools/translate.mjs';

const result=(box,more={})=>({t:0,ping:20,jitter:2,loadedDown:25,loadedUp:140,down:90,up:10,link:{kind:'wifi'},brief:false,box:{idle:3,count:30,missed:0,...box},...more});
test('La box indique d’où vient le ralentissement',()=>{
  assert.equal(origin(result({up:118,down:4})).where,'home');
  assert.equal(origin(result({up:4,down:3})).where,'line');
  assert.equal(origin(result({up:60,down:3})).where,'both');
  assert.equal(origin(result({up:4,down:3},{loadedUp:30})).where,'none');
  // Slow or uneven without any transfer.
  assert.equal(origin(result({idle:70},{ping:95,loadedUp:100,loadedDown:100})).where,'home');
  assert.equal(origin(result({idle:2},{ping:95,loadedUp:100,loadedDown:100})).where,'line');
  // Nothing certain: silent router, router slower than the path, VPN.
  assert.equal(origin(result({up:400,down:3})).where,'silent');
  assert.equal(origin(result({up:undefined})).where,'silent');
  assert.equal(origin(result({idle:undefined})).where,'silent');
  assert.equal(origin(result({missed:15})).where,'silent');
  assert.equal(origin(result({up:4},{link:{kind:'vpn'}})).where,'vpn');
  for(const r of [null,{},result({},{quick:true}),result({},{box:undefined}),result({count:'x'})])assert.equal(origin(r),null);
});
test('Le bilan et le conseil suivent cette origine',()=>{
  const home=result({up:118,down:4}),line=result({up:4,down:3});
  assert.match(originText(home)[1],/monte lui aussi à 118 ms pendant l’envoi.*Wi-Fi/);
  assert.match(originText(line)[1],/répond toujours en 4 ms pendant l’envoi/);
  assert.match(advice(home),/120 ms en envoi, et la box ralentit elle aussi.*5 ou 6 GHz/);
  assert.doesNotMatch(advice(home),/SQM/);
  assert.match(advice(line),/le Wi-Fi n’est pas en cause.*SQM/);
  assert.match(resultText(line,'ICMP'),/Ping de la box : 3 ms · 3 ms · 4 ms \(repos · réception · envoi\)\nLe ralentissement vient de la ligne\./);
  assert.doesNotMatch(resultText({...line,box:undefined},'ICMP'),/box/);
});
test('La box est mesurée phase par phase',async()=>{
  let ms=2,code=200,calls=0;
  const ask=async()=>{calls++;return {code,ms}};
  const wait=n=>new Promise(resolve=>setTimeout(resolve,n));
  const c=new AbortController();
  let w=watchRouter(ask,c.signal,1);
  await wait(30);ms=50;w.enter('down');await wait(30);ms=4;w.enter('up');await wait(30);
  const r=await w.stop(),after=calls;
  assert.deepEqual([r.idle,r.down,r.up,r.missed],[2,50,4,0]);
  await wait(15);assert.equal(calls,after);
  code=503;w=watchRouter(ask,c.signal,1);await wait(10);
  assert.equal(await w.stop(),undefined);
  code=504;w=watchRouter(ask,c.signal,1);await wait(20);
  const silent=await w.stop();
  assert.equal(silent.count,0);assert.ok(silent.missed>2);assert.equal('idle' in silent,false);
  w=watchRouter(()=>Promise.reject(Error()),c.signal,1);await wait(5);c.abort();
  assert.ok(await w.stop());
  assert.equal(await watchRouter(undefined,new AbortController().signal).stop(),undefined);
});

// Local time on purpose: the habits of a connection follow the clock.
const at=(day,hour)=>new Date(2026,11,day,hour).getTime()/3600000;
const week=(quality)=>Array.from({length:7},(_,d)=>Array.from({length:24},(_,h)=>{
  const [late=0,lost=0,home=0]=quality(d,h)||[];
  return {h:at(10+d,h),n:60,median:late>30?70:20,late,lost,home};
})).flat();
test('Les heures difficiles se répètent d’un jour à l’autre',()=>{
  const evening=week((d,h)=>h>=20&&h<23?[15,3,1]:null);
  assert.ok(evening.every(validPoint));
  let v=difficult(evening);
  assert.deepEqual([v.state,v.ranges],['hours',[{from:20,to:23}]]);
  assert.match(hoursText(v).join(' '),/entre 20 h et 23 h 30 % des minutes.*vient de la ligne/);
  v=difficult(week((d,h)=>h>=22||h<2?[20,0,20]:null));
  assert.deepEqual(v.ranges,[{from:22,to:2}]);
  assert.match(hoursText(v)[1],/Wi-Fi ou le câble est le premier suspect/);
  v=difficult(week((d,h)=>h===8||h===23?[20,0,8]:null));
  assert.deepEqual(v.ranges,[{from:8,to:9},{from:23,to:0}]);
  assert.match(hoursText(v)[0],/entre 8 h et 9 h, entre 23 h et minuit/);
  // One bad evening is an incident, not a habit.
  assert.equal(difficult(week((d,h)=>d===2&&h>=20?[60,0,0]:null)).state,'good');
  assert.equal(difficult(week((d,h)=>(d*7+h)%9===0?[30,0,0]:null)).state,'scattered');
  assert.equal(difficult(week(()=>[25,0,0])).state,'always');
  assert.equal(difficult(week(()=>null)).state,'good');
  assert.equal(difficult(evening.slice(0,20)).state,'short');
  for(const state of ['good','short','scattered','always'])assert.equal(hoursText({state,share:.1,home:.5,measured:90}).filter(Boolean).length,2);
});
test('Le tableau et le texte des heures restent lisibles',()=>{
  const points=week((d,h)=>h>=20&&h<23?[15,3,1]:h===4?[1,0,0]:null),now=new Date(2026,11,16,22).getTime();
  const svg=hoursChart(points,now);
  assert.equal(svg.match(/<title>/g).length,7*24);
  assert.equal(svg.match(/fill="#ff7b78"/g).length,21);
  assert.doesNotMatch(svg,/NaN|undefined/);
  assert.equal(hoursChart(points,now+30*86400000).match(/<title>/g),null);
  const text=hoursReport(points);
  assert.match(text,/du 10\/12\/2026 au 16\/12\/2026/);
  assert.match(text,/\n20 h · 30 % de minutes difficiles sur 420\n/);
  assert.equal(byHour(points)[20].days.size,7);
  for(const p of [null,{},{h:1,n:61,median:1,late:0,lost:0,home:0},{h:1,n:5,median:1,late:4,lost:2,home:0},{h:1,n:5,median:1,late:1,lost:0,home:2},{h:1,n:5,median:-2,late:0,lost:0,home:0}])assert.ok(!validPoint(p));
});
test('Le serveur de jeu et l’origine d’une coupure sont expliqués',()=>{
  const games=[['',''],['Counter-Strike 2','cs2.exe']];
  assert.equal(serverText(undefined,games),null);
  assert.deepEqual(serverText({app:'CS2.exe',state:'ok',ms:34},games)[0],'Serveur de jeu · 34 ms');
  assert.match(serverText({app:'cs2.exe',state:'silent',ms:0},games)[1],/Counter-Strike 2 ignore les pings/);
  assert.match(serverText({app:'Autre.exe',state:'unsupported',ms:0},games)[1],/IPv6.*Autre\.$/);
  const s={id:1e12,end:1e12+9e5,target:'',count:900,lost:9,median:20,p95:25,max:90,spikes:1,worst:1e12,outage:8000,series:[20,20],losses:[0,1]};
  assert.ok(validSession(s)&&validSession({...s,place:'line'})&&!validSession({...s,place:'<b>'}));
  assert.match(sessionVerdict(s),/Coupure.*Vérifiez le Wi-Fi/);
  assert.match(sessionVerdict({...s,place:'line'}),/Coupure.*La box répondait normalement/);
  assert.match(sessionVerdict({...s,place:'home'}),/Coupure.*cherchez du côté du Wi-Fi/);
});

test('Aucun texte visible n’échappe à la traduction',()=>{
  for(const s of ['Envoi','par appli','pic','à','sur 3','l’envoi','. Le plus haut a atteint','% en','Coupure'])assert.ok(visible(s),s);
  for(const s of ['#focus .diag p','boostBtn','ArrowDown','Gamepad2','image/png','ms','details[open]','wide primary','&rate='])assert.ok(!visible(s),s);
  const t=translator({texts:{'Envoi':'Upload','Fermer':'Close',' %':'%'},unchanged:['Ping']});
  assert.equal(t.script(`a='<b title="Fermer">Envoi</b> Ping';b=' %';c='.x'`),`a="<b title=\\"Close\\">Upload<\\/b> Ping";b="%";c='.x'`);
  assert.equal(t.script(`a='<i aria-label="Fermer '+n+'">Envoi</i>'`),`a="<i aria-label=\\"Close "+n+"\\">Upload<\\/i>"`);
  t.check();
  t.script(`a='Oubli'`);
  assert.throws(()=>t.check(),/À traduire.*Oubli/);
  assert.throws(()=>translator({texts:{Rien:'None'}}).check(),/inutilisée.*Rien/);
  assert.throws(()=>translator({texts:{Envoi:'Upload'}}).script('a=`Envoi`'),/gabarit/);
});
test('La version anglaise ne contient plus de français',()=>{
  const {texts,unchanged}=JSON.parse(readFileSync('web/en.json','utf8'));
  for(const [fr,en] of Object.entries(texts)){
    assert.ok(en&&!/[à-öø-ÿœ’«»]/.test(en),en);
    // Figures must survive the translation.
    const numbers=s=>(s.match(/\d+([.,]\d+)*/g)||[]).map(n=>n.replace(',','.')).join(' ');
    assert.equal(numbers(en),numbers(fr),fr);
    const ends=s=>/[.…?]$/.test(s);
    assert.equal(ends(en),ends(fr),fr);
  }
  assert.equal(new Set(unchanged).size,unchanged.length);
  const html=readFileSync('site/en/index.html','utf8');
  assert.match(html,/<html lang="en">/);
  assert.match(html,/src="\/app\.en\.js"/);
  assert.doesNotMatch(html,/[à-öø-ÿœ’]/);
  assert.match(readFileSync('site/en/index.html','utf8'),/<title>Velox • Dashboard</);
});
