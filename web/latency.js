import {locale} from './locale.js';
import {fmt} from './text.js';
import {origin} from './router.js';
import {wifiAdvice,wifiFacts} from './wifi.js';
// Pick a conservative cap from the fixed set accepted by the native helper.
export function cap(uploadMbps,numberOfApps,loadedMs,idleMs) {
  if(!(uploadMbps>0) || numberOfApps<1)return 128;
  const fraction=loadedMs!=null && idleMs!=null && loadedMs-idleMs>=30 ? .04 : .08;
  const perApp=uploadMbps*1000*fraction/numberOfApps;
  return [250,128,64,32].find(n=>n<=perApp)??32;
}
// Velox's own scale: the highest latency rise during transfers, in ms.
const scale=[[15,'A','Excellente stabilité'],[30,'B','Bonne stabilité'],[60,'C','Hausse sensible en jeu'],[120,'D','Forte hausse pendant les transferts'],[250,'E','Connexion très perturbée'],[Infinity,'F','Connexion saturée']];
export function grade(r){
  if(!r||r.ping==null||r.loadedUp==null||r.loadedDown==null)return null;
  const rise=Math.max(0,r.loadedUp-r.ping,r.loadedDown-r.ping);
  // A test that was too short can prove a problem, never its absence.
  if(rise<30&&r.brief!==false)return null;
  const [,letter,label]=scale.find(([limit])=>rise<limit);
  return {letter,label,rise};
}
export function resultText(r,source){
  const n=(v,unit)=>v==null?'non mesuré':(Math.round(v*10)/10).toLocaleString(locale)+' '+unit,g=grade(r),o=originText(r);
  const link={wifi:'Wi-Fi',ethernet:'Ethernet',mobile:'réseau mobile',vpn:'VPN'}[r.link?.kind];
  return ['Velox · Bilan du test · '+new Date(r.t).toLocaleString(locale),
    ...(g?['Note : '+g.letter+' ('+g.label+')']:[]),
    'Téléchargement : '+n(r.down,'Mbit/s'),'Envoi : '+n(r.up,'Mbit/s'),
    'Ping au repos : '+n(r.ping,'ms'),'Ping en réception : '+n(r.loadedDown,'ms'),'Ping en envoi : '+n(r.loadedUp,'ms'),'Gigue : '+n(r.jitter,'ms'),
    ...(r.box?.idle!=null?['Ping de la box : '+[r.box.idle,r.box.down,r.box.up].map(v=>n(v,'ms')).join(' · ')+' (repos · réception · envoi)']:[]),
    ...(o?[o[0]+'. '+o[1]]:[]),
    ...(wifiFacts(r.wifi)?['Wi-Fi : '+wifiFacts(r.wifi)]:[]),
    'Mesure : '+source+' vers Cloudflare'+(link?', en '+link:'')+(r.active?', priorité active':'')].join('\n');
}
// What to try depends on how this PC is connected, when Windows knows it.
const steadier={
  wifi:'Vous êtes en Wi-Fi. Rapprochez-vous de la box, choisissez la bande 5 ou 6 GHz ou branchez un câble Ethernet.',
  ethernet:'Vous êtes déjà en Ethernet. Cherchez plutôt un appareil qui utilise la ligne, puis redémarrez la box. Si cela persiste, contactez votre fournisseur.',
  mobile:'Les réseaux mobiles varient beaucoup. Déplacez l’appareil vers une fenêtre ou utilisez une connexion fixe.',
  vpn:'Vous utilisez un VPN. Refaites le test sans VPN pour savoir s’il en est la cause.'
};
const steady=r=>r.link?.kind==='wifi'&&r.wifi?.state==='ok'?wifiFacts(r.wifi)+'. '+wifiAdvice(r.wifi):steadier[r.link?.kind];
// One title and one explanation for what the router revealed.
export function originText(r){
  const o=origin(r);
  if(!o)return null;
  const kind=r.link?.kind,box=fmt(o.near,0)+' ms',loaded=o.phase==='up'?'pendant l’envoi':'pendant la réception';
  switch(o.where){
    case 'home':return ['Le ralentissement vient de chez vous',
      (o.phase?'Le ping vers la box monte lui aussi à '+box+' '+loaded+'. ':'La box met déjà '+box+' à répondre. ')+
      (kind==='wifi'?'Le Wi-Fi est le premier suspect.'+(r.wifi?.state==='ok'?' '+wifiFacts(r.wifi)+'.':''):kind==='ethernet'?'Vérifiez le câble, le port de la box et un éventuel boîtier CPL.':'Vérifiez le Wi-Fi ou le câble entre ce PC et la box.')];
    case 'line':return ['Le ralentissement vient de la ligne',
      (o.phase?'La box répond toujours en '+box+' '+loaded+'. ':'La box répond en '+box+'. ')+
      'Votre Wi-Fi ou votre câble n’est pas en cause : l’attente se forme au-delà, sur la ligne ou chez le fournisseur.'];
    case 'both':return ['Le ralentissement vient des deux côtés','La box répond en '+box+', un peu plus lentement que d’habitude, et la ligne ajoute le reste. Commencez par rapprocher ce PC de la box ou par brancher un câble.'];
    case 'none':return ['Aucun ralentissement à localiser','La box répond en '+fmt(o.idle,0)+' ms et Internet en '+fmt(r.ping,0)+' ms.'];
    case 'vpn':return ['Origine impossible à déterminer','Un VPN masque la box. Refaites le test sans VPN pour séparer votre réseau de la ligne.'];
  }
  return ['Origine impossible à déterminer','Votre box ne répond pas assez aux pings pour séparer votre réseau de la ligne.'];
}
export function advice(r){
  if(!r)return 'Lancez un test pour mesurer le ping sans transfert, en réception et en envoi.';
  const up=r.loadedUp==null?null:r.loadedUp-r.ping;
  const down=r.loadedDown==null?null:r.loadedDown-r.ping;
  const tip=' Si votre box propose la gestion intelligente des files d’attente (SQM), essayez CAKE ou FQ-CoDel avec une limite proche de 90 % du débit stable de votre ligne.';
  const where=origin(r)?.where;
  if(Math.max(up,down)>=30){
    const send=up>=down;
    if(where==='home')return 'Le ping augmente de '+Math.round(send?up:down)+' ms '+(send?'en envoi':'en réception')+', et la box ralentit elle aussi. '+(steady(r)||'Vérifiez le Wi-Fi ou le câble entre ce PC et la box.');
    return 'Le ping augmente de '+Math.round(send?up:down)+' ms '+(send?'en envoi. Limitez les sauvegardes actives ou mettez-les en pause.':'en réception. Mettez les téléchargements en pause dans les lanceurs de jeux. Les règles d’envoi seules ne corrigent pas cette saturation.')+(where==='line'?' La box répond normalement : le Wi-Fi n’est pas en cause.':'')+tip;
  }
  const kind=r.link?.kind;
  if(r.jitter>20)return 'La latence varie beaucoup. '+(steady(r)||'Essayez un câble Ethernet ou rapprochez-vous de la box.')+' Suspendez les sauvegardes puis refaites le test.';
  if(r.ping>80)return 'Le délai est déjà élevé avant les transferts. '+(steady(r)||'Essayez Ethernet.')+' Dans un jeu, choisissez la région la plus proche. Un boost local ne raccourcit pas la distance au serveur.';
  if(up===null||down===null)return 'Test partiel. Lancez le test complet pour comparer les délais pendant les transferts.';
  if(kind==='ethernet'&&r.link.mbps===100&&r.down>80)return 'Votre liaison Ethernet est limitée à 100 Mbit/s. Si votre forfait est plus rapide, changez le câble (catégorie 5e ou plus) ou le port de la box.';
  if(r.brief)return 'Pas de forte hausse, mais les transferts étaient trop courts pour saturer la ligne. '+(r.quick||r.kind==='limited'?
    'Lancez un test complet sans l’option Limiter les données pour conclure.':'Ce résultat ne permet pas d’exclure une hausse lors d’un long transfert.');
  return 'Pas de forte hausse pendant ce test. Si les ralentissements surviennent pendant une sauvegarde, comparez le ping avec et sans boost dans les mêmes conditions.';
}
