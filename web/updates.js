import {version} from '../package.json';
import {locale} from './locale.js';

// The desktop bridge supplies one release tag and accepts only that tag back.
// Both signature verification and file replacement are handled by Go.
export function initUpdates({desktop,modal,icon,read,save,notify,isBusy}){
  const $=q=>document.querySelector(q);
  const header=$('#download');
  const day=86400000;
  let auto=read('updates',true)!==false;
  let retryAfter=0,tag='',checking=false,installing=false,message='',warning=false;
  const lastCheck=()=>Number(read('lastCheck',0));
  const failures={
    busy:'Arrêtez le boost ou le Focus avant la mise à jour.',
    stale:'La version proposée a changé. Vérifiez à nouveau.',
    signature:'Signature ou empreinte incorrecte. Installation bloquée.',
    download:'Téléchargement impossible. Vérifiez votre connexion et réessayez.',
    install:'Remplacement impossible. Vérifiez les droits du dossier, l’espace libre et la présence d’une ancienne sauvegarde.',
    restore:'La restauration a échoué. Fermez Velox et renommez le fichier .v'+version+'.bak dans son dossier pour rétablir l’application.'
  };
  function render(){
    header.classList.toggle('updateReady',!!tag);
    header.title=tag?'Mise à jour disponible · '+tag:'Velox '+version+' · Mises à jour';
    header.setAttribute('aria-label',header.title);
    if(!$('#updateStatus'))return;
    const status=$('#updateStatus'),check=$('#checkUpdate'),apply=$('#getUpdate');
    const t=lastCheck();
    status.textContent=installing?'Vérification de la signature et installation…':checking?'Recherche sur GitHub…':
      message||(tag?'Version '+tag.slice(1)+' disponible':t?'Dernière vérification le '+new Date(t).toLocaleString(locale):'Aucune vérification récente.');
    status.classList.toggle('warning',warning);
    status.classList.toggle('available',!!tag&&!checking&&!warning);
    check.disabled=checking||installing;
    check.setAttribute('aria-busy',checking);
    apply.hidden=!tag;
    apply.disabled=checking||installing;
    $('#autoUpdates').checked=auto;
    $('#autoUpdates').disabled=installing;
  }
  async function check(manual){
    if(installing||checking)return;
    const age=Date.now()-lastCheck();
    if(!manual&&(!auto||!navigator.onLine||document.hidden||isBusy()||Date.now()<retryAfter||
       (!read('pendingUpdate',false)&&age>=0&&age<day)||tag))return;
    checking=true;warning=false;message='';render();
    try{
      const latest=await desktop.CheckUpdate();
      if(typeof latest!=='string'||(latest&&!/^v\d+\.\d+\.\d+$/.test(latest)))throw Error();
      retryAfter=0;tag=latest;
      save('lastCheck',Date.now());
      save('pendingUpdate',!!tag);
      if(!tag)message='Velox est à jour.';
      if(tag&&!manual&&!$('#dialog').open)notify('Velox '+tag.slice(1)+' disponible · Ouvrez Mises à jour en haut à droite.',6000,'ok');
    }catch{
      retryAfter=Date.now()+3600000;tag='';warning=true;message='Vérification impossible. Réessayez plus tard.';
    }finally{checking=false;render()}
  }
  function show(){
    modal('Velox pour Windows',
      '<div class="summary updateVersion">'+icon('Monitor')+'<div><b>Velox '+version+' · Windows x64</b><small id="updateStatus" role="status"></small></div></div>'+
      '<label class="switchRow"><span><strong>Recherche automatique</strong><small>Une fois par jour sur GitHub. Installation avec votre accord.</small></span><input id="autoUpdates" type="checkbox"></label>'+
      '<p class="sm">Avant installation, Velox vérifie la provenance signée par GitHub et l’empreinte SHA-256. Windows peut indiquer « Éditeur inconnu ».</p>'+
      '<p class="sm">Les tests utilisent Cloudflare. Réduire la fenêtre garde la priorité réseau active. Quitter Velox l’arrête.</p>'+
      '<p class="sm">Ctrl + 1 à 4 pour changer de vue · Ctrl + virgule pour les paramètres.</p>',
      '<button class="btn" id="checkUpdate">'+icon('RefreshCw')+'Vérifier</button>'+
      '<button class="btn primary" id="getUpdate" hidden>'+icon('Download')+'Mettre à jour</button>');
    $('#checkUpdate').onclick=()=>check(true);
    $('#getUpdate').onclick=confirm;
    $('#autoUpdates').onchange=e=>{
      auto=e.target.checked;save('updates',auto);
      if(auto)check(false);
    };
    render();
  }
  function confirm(){
    if(!tag||checking||installing)return;
    if(isBusy()){message='Terminez le test, le boost ou le Focus avant de continuer.';warning=true;render();return}
    const target=tag;
    modal('Installer Velox '+target.slice(1)+' ?',
      '<div class="summary updateVersion">'+icon('ShieldCheck')+'<div><b>Version '+version+' → '+target.slice(1)+'</b><small>Signature GitHub et empreinte SHA-256 vérifiées avant le remplacement.</small></div></div>'+
      '<p>Velox téléchargera la mise à jour puis se fermera. Rouvrez votre fichier .exe au même emplacement.</p>'+
      '<p class="sm">Vos réglages et votre historique sont conservés. Une copie de l’ancien fichier restera dans le dossier avec le suffixe .v'+version+'.bak.</p>',
      '<button class="btn" id="backUpdate">Annuler</button><button class="btn primary" id="installUpdate">'+icon('Download')+'Installer et quitter</button>');
    $('#backUpdate').onclick=show;
    $('#installUpdate').onclick=async()=>{
      if(installing||target!==tag)return;
      if(isBusy()){message=failures.busy;warning=true;show();return}
      installing=true;warning=false;show();
      let result;
      try{result=await desktop.InstallUpdate(target)}catch{result='download'}
      if(result==='installed')return;
      installing=false;warning=true;
      message=failures[result]||failures.download;
      if(result==='stale'||result==='signature')tag='';
      render();
      if(!$('#updateStatus'))notify(message,8000);
    };
  }
  const scheduled=()=>check(false);
  header.innerHTML=icon('RefreshCw');
  render();
  setTimeout(scheduled,15000);
  setInterval(scheduled,60000);
  window.addEventListener('online',scheduled);
  return {show};
}
