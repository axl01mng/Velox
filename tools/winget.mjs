// Prépare les fichiers winget de la version publiée. Usage : npm run winget
// Le résultat est dans dist/winget. Rien n'est envoyé à Microsoft.
import {existsSync,mkdirSync,readFileSync,writeFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';

const owner='axl01mng',repo='https://github.com/'+owner+'/Velox',schema='1.10.0';
const id=owner+'.Velox';
const english={
  ShortDescription:'Measures latency and gives network priority to the app you choose.',
  Description:'Velox measures the ping at rest and while the connection is busy, shows whether a slowdown comes from the Wi-Fi, the router or the line, and can give a temporary network priority to one app with the quality of service rules of Windows. The gain depends on your traffic and on your network.',
  InstallationNotes:'Open a new terminal, then type: velox'
};
const french={
  ShortDescription:'Mesure la latence et donne la priorité réseau à l’application choisie.',
  Description:'Velox mesure le ping au repos et pendant les transferts, montre si un ralentissement vient du Wi-Fi, de la box ou de la ligne, et peut donner une priorité réseau temporaire à une application avec les règles de qualité de service de Windows. Le gain dépend du trafic et du réseau.',
  InstallationNotes:'Ouvrez un nouveau terminal, puis tapez : velox'
};
// Strings are always quoted: a version or a date must stay a text.
function yaml(value,indent=''){
  return Object.entries(value).map(([key,v])=>{
    if(Array.isArray(v))return indent+key+':\n'+v.map(item=>typeof item==='object'?yaml(item,indent+'  ').replace(indent+'  ',indent+'- '):indent+'- '+JSON.stringify(item)+'\n').join('');
    return indent+key+': '+(key==='ReleaseDate'?v:JSON.stringify(v))+'\n';
  }).join('');
}
export function manifests({version,sha,date,license}){
  if(!/^\d+\.\d+\.\d+$/.test(version)||!/^[0-9a-f]{64}$/i.test(sha)||!/^\d{4}-\d\d-\d\d$/.test(date)||!license)throw Error('Informations incomplètes.');
  const common={PackageIdentifier:id,PackageVersion:version},notes=repo+'/releases/tag/v'+version;
  const about={Publisher:owner,PublisherUrl:'https://github.com/'+owner,PublisherSupportUrl:repo+'/issues',PackageName:'Velox',PackageUrl:repo,License:license,LicenseUrl:repo+'/blob/main/LICENSE'};
  const file=(type,content)=>'# yaml-language-server: $schema=https://aka.ms/winget-manifest.'+type+'.'+schema+'.schema.json\n\n'+yaml({...common,...content,ManifestType:type,ManifestVersion:schema});
  return {
    [id+'.yaml']:file('version',{DefaultLocale:'en-US'}),
    [id+'.installer.yaml']:file('installer',{
      MinimumOSVersion:'10.0.0.0',InstallerType:'portable',Commands:['velox'],ReleaseDate:date,
      // Velox updates itself: winget upgrade --all must not compete with it.
      RequireExplicitUpgrade:true,
      Installers:[{Architecture:'x64',InstallerUrl:repo+'/releases/download/v'+version+'/Velox.exe',InstallerSha256:sha.toUpperCase()}]
    }),
    [id+'.locale.en-US.yaml']:file('defaultLocale',{PackageLocale:'en-US',...about,...english,ReleaseNotesUrl:notes,Tags:['latency','network','ping','qos','wifi']}),
    [id+'.locale.fr-FR.yaml']:file('locale',{PackageLocale:'fr-FR',...about,...french,ReleaseNotesUrl:notes})
  };
}

async function main(){
  const fail=text=>{console.error(text);process.exit(1)};
  const {version}=JSON.parse(readFileSync('package.json','utf8'));
  if(!existsSync('LICENSE'))fail('Ajoutez d’abord un fichier LICENSE : winget demande la licence du programme.');
  const license=/^MIT License/.test(readFileSync('LICENSE','utf8'))?'MIT':fail('Licence non reconnue dans LICENSE.');
  // Only a published release has a lasting address and a final fingerprint.
  const get=async url=>{const r=await fetch(url);if(!r.ok)fail('Version '+version+' introuvable sur GitHub ('+r.status+'). Publiez-la d’abord.');return r};
  const release=await (await get('https://api.github.com/repos/'+owner+'/Velox/releases/tags/v'+version)).json();
  const exe=release.assets.find(a=>a.name==='Velox.exe'),sha=exe?.digest?.replace('sha256:','');
  const listed=(await (await get(repo+'/releases/download/v'+version+'/SHA256.txt')).text()).slice(0,64);
  if(release.draft||!sha||listed.toLowerCase()!==sha)fail('L’empreinte publiée ne correspond pas au fichier. Rien n’a été écrit.');
  const folder='dist/winget/manifests/'+owner[0]+'/'+owner+'/Velox/'+version;
  mkdirSync(folder,{recursive:true});
  for(const [name,text] of Object.entries(manifests({version,sha,date:release.published_at.slice(0,10),license})))writeFileSync(folder+'/'+name,text);
  console.log('Fichiers winget prêts dans '+folder+'.\nSous Windows, contrôlez-les avec : winget validate --manifest '+folder.replace(/\//g,'\\')+'\nRien n’a été envoyé.');
}
if(import.meta.url===pathToFileURL(process.argv[1]||'').href)await main();
