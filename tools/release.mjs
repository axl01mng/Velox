// Prépare une version : numéro, ressources Windows, documentation, binaire de
// référence. Usage : npm run release -- 1.7.0
// Rien n'est commité, poussé ou publié.
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
import {readFileSync,writeFileSync} from 'node:fs';

const fail=text=>{console.error(text);process.exit(1)};
const run=(cmd,args,env={})=>execFileSync(cmd,args,{stdio:'inherit',env:{...process.env,...env}});
const next=process.argv[2];
if(!/^\d+\.\d+\.\d+$/.test(next||''))fail('Indiquez une version, par exemple : npm run release -- 1.7.0');
const current=JSON.parse(readFileSync('package.json','utf8')).version;
const newer=(a,b)=>{const x=a.split('.').map(Number),y=b.split('.').map(Number);const i=x.findIndex((n,k)=>n!==y[k]);return i>=0&&x[i]>y[i]};
if(!newer(next,current))fail('La version '+next+' doit être supérieure à '+current+'.');

// Every replacement must match the expected number of times, or nothing is written.
const edits=[
  ['package.json','"version": "'+current+'"','"version": "'+next+'"',1],
  ['package-lock.json','"version": "'+current+'"','"version": "'+next+'"',2],
  ['winres/winres.json',current,next,5],
  ['README.md','# Velox '+current+'\n','# Velox '+next+'\n',1],
  ['README.md','de Velox 1.4.x à la '+current,'de Velox 1.4.x à la '+next,1],
  ['LISEZ-MOI.txt','VELOX '+current+' ','VELOX '+next+' ',1]
];
const files=new Map();
for(const [file,from,to,count] of edits){
  const text=files.get(file)??readFileSync(file,'utf8'),parts=text.split(from);
  if(parts.length-1!==count)fail(file+' : « '+from.trim()+' » trouvé '+(parts.length-1)+' fois au lieu de '+count+'. Aucun fichier modifié.');
  files.set(file,parts.join(to));
}
// The workflow rejects a binary built with another Go version.
const go=/go-version: '([\d.]+)'/.exec(readFileSync('.github/workflows/windows-release.yml','utf8'))?.[1];
if(!go)fail('Version de Go introuvable dans windows-release.yml.');
for(const [file,text] of files)writeFileSync(file,text);

run('go',['run','github.com/tc-hib/go-winres@v0.3.3','make','--arch','amd64']);
run('npm',['ci','--no-fund','--no-audit']);
run('npm',['run','windows'],{GOTOOLCHAIN:'go'+go});
const sha=createHash('sha256').update(readFileSync('dist/Velox.exe')).digest('hex');
console.log(`
Velox ${next} est prêt avec Go ${go}. SHA-256 de référence :
${sha}

Étapes suivantes :
1. Lancez npm test, puis relisez git diff.
2. Commitez et poussez sur main.
3. Créez le brouillon v${next} sur ce commit, avec ses notes.
4. Lancez le workflow « Exécutable Windows » avec le commit, l’identifiant du brouillon et l’empreinte.`);
