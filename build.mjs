import {build} from 'esbuild';
import {copyFileSync, mkdirSync, readFileSync, readdirSync, writeFileSync} from 'node:fs';
import {execFileSync} from 'node:child_process';
import {translator} from './tools/translate.mjs';

mkdirSync('site/en', {recursive:true});
for (const folder of ['web','assets']) {
  for (const f of readdirSync(folder,{withFileTypes:true})) {
    if (f.isFile() && !/\.js$|^en\.json$|^\./.test(f.name)) {
      copyFileSync(folder+'/'+f.name,'site/'+f.name);
    }
  }
}
const settings={entryPoints:['web/app.js'],bundle:true,minify:true,legalComments:'none',target:'es2020'};
const english=translator(JSON.parse(readFileSync('web/en.json','utf8')));
// Same source, with another locale file and every visible text replaced.
const translate={name:'english',setup(b){
  b.onLoad({filter:/[\\/]web[\\/]\w+\.js$/},({path})=>{
    const own=path.replace(/locale\.js$/,'locale.en.js'),code=readFileSync(own,'utf8');
    return {loader:'js',contents:own===path?english.script(code):code};
  });
  b.onLoad({filter:/[\\/]assets[\\/]catalog\.json$/},({path})=>{
    const catalog=JSON.parse(readFileSync(path,'utf8'));
    catalog.games[0][0]=english.text(catalog.games[0][0],true);
    return {loader:'json',contents:JSON.stringify(catalog)};
  });
}};
await Promise.all([
  build({...settings,outfile:'site/app.js'}),
  build({...settings,outfile:'site/app.en.js',plugins:[translate]})
]);
writeFileSync('site/en/index.html',english.html(readFileSync('web/index.html','utf8')));
english.check();
if (process.argv.includes('--windows')) {
  mkdirSync('dist', {recursive:true});
  execFileSync('go', [
    'build','-tags=desktop,production','-buildvcs=false','-trimpath','-ldflags=-s -w -H=windowsgui',
    '-o','dist/Velox.exe','.'
  ], {stdio:'inherit',env:{...process.env, GOOS:'windows', GOARCH:'amd64', CGO_ENABLED:'0'}});
  console.log('Velox pour Windows x64 est prêt dans dist/Velox.exe.');
}
