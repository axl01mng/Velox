// Pick a conservative cap from the fixed set accepted by the native helper.
export function cap(uploadMbps,numberOfApps,loadedMs,idleMs) {
  if(!(uploadMbps>0) || numberOfApps<1)return 128;
  const fraction=loadedMs!=null && idleMs!=null && loadedMs-idleMs>=30 ? .04 : .08;
  const perApp=uploadMbps*1000*fraction/numberOfApps;
  return [250,128,64,32].find(n=>n<=perApp)??32;
}
export function advice(r){
  if(!r)return 'Lancez un test pour mesurer le ping sans transfert, en réception et en envoi.';
  const up=r.loadedUp==null?null:r.loadedUp-r.ping;
  const down=r.loadedDown==null?null:r.loadedDown-r.ping;
  const tip=' Si votre box propose la gestion intelligente des files d’attente (SQM), essayez CAKE ou FQ-CoDel avec une limite proche de 90 % du débit stable de votre ligne.';
  if(Math.max(up,down)>=30){
    const send=up>=down;
    return 'Le ping augmente de '+Math.round(send?up:down)+' ms '+(send?'en envoi. Limitez les sauvegardes actives ou mettez-les en pause.':'en réception. Mettez les téléchargements en pause dans les lanceurs de jeux. Les règles d’envoi seules ne corrigent pas cette saturation.')+tip;
  }
  if(r.jitter>20)return 'La latence varie beaucoup. Essayez un câble Ethernet ou rapprochez-vous de la box. Suspendez les sauvegardes puis refaites le test.';
  if(r.ping>80)return 'Le délai est déjà élevé avant les transferts. Essayez Ethernet et choisissez la région de jeu la plus proche. Un boost local ne raccourcit pas la distance au serveur.';
  if(up===null||down===null)return 'Test partiel. Lancez le test complet pour comparer les délais pendant les transferts.';
  if(r.brief)return 'Pas de forte hausse, mais les transferts étaient trop courts pour saturer la ligne. '+(r.quick||r.kind==='limited'?
    'Lancez un test complet sans l’option Limiter les données pour conclure.':'Ce résultat ne permet pas d’exclure une hausse lors d’un long transfert.');
  return 'Pas de forte hausse pendant ce test. Si les ralentissements surviennent pendant une sauvegarde, comparez le ping avec et sans boost dans les mêmes conditions.';
}
