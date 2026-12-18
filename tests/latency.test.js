import assert from 'node:assert/strict';
import test from 'node:test';
import {cap,advice} from '../web/latency.js';
import {median,jitter} from '../web/probe.js';
import {makePing} from '../web/ping.js';

test('Plafond individuel selon la charge et le nombre d’applications',()=>{
  assert.equal(cap(2,1,29,25),128);
  assert.equal(cap(2,1,55,25),64);
  assert.equal(cap(2,2,55,25),32);
  assert.equal(cap(2,3,null,25),32);
  assert.equal(cap(60,1,21,21),250);
  assert.equal(cap(.2,8,90,25),32);
  assert.equal(cap(null,3,200,40),128);
});

test('Le conseil distingue la réception, l’envoi et la latence initiale',()=>{
  assert.match(advice({ping:20,loadedDown:200,loadedUp:34}),/180 ms en réception/);
  assert.match(advice({ping:20,loadedDown:50,loadedUp:154}),/134 ms en envoi/);
  assert.match(advice({ping:95,loadedDown:104,loadedUp:104}),/Ethernet/);
});

test('Médiane et gigue, y compris les séries incomplètes',()=>{
  assert.equal(median([100,10,75,25]),50);
  assert.equal(jitter([80,90,70]),15);
  assert.equal(median([]),null);
  assert.equal(jitter([21]),null);
});

test('Une requête ICMP trop rapprochée est réessayée une seule fois',async t=>{
  let count=0;
  t.mock.method(globalThis,'fetch',async()=>{
    count++;
    return count===2||count===3 ? Response.json({ms:23}) : new Response(null,{status:429});
  });
  const service=makePing('x'.repeat(64));
  const signal=new AbortController().signal;
  await service.choose(signal);
  assert.equal(count,2);
  assert.equal(service.mode,'icmp');
  assert.equal(await service.measure(signal),23);
  await service.choose(signal,true);
  assert.equal(count,5);
  assert.equal(service.mode,'http');
  assert.equal(service.fallback,true);
});

test('Le bureau utilise le pont Windows directement, sans service HTTP local',async t=>{
  let count=0;
  t.mock.method(globalThis,'fetch',async()=>assert.fail('Appel HTTP inattendu'));
  const desktop={Ping:async()=>++count===1?{code:429}:{code:200,ms:17}};
  const service=makePing('',desktop);
  const c=new AbortController();
  await service.choose(c.signal);
  assert.equal(service.mode,'icmp');
  assert.equal(await service.measure(c.signal),17);
  desktop.Ping=async()=>({code:504});
  await service.choose(c.signal,true);
  assert.equal(service.mode,'http');
  assert.equal(service.fallback,true);
  c.abort();
  await assert.rejects(service.choose(c.signal,true),{name:'AbortError'});
});
