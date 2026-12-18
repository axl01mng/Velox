import {build} from 'esbuild';
import {copyFileSync, mkdirSync, readdirSync} from 'node:fs';
import {execFileSync} from 'node:child_process';

mkdirSync('site', {recursive:true});
for (const folder of ['web','assets']) {
  for (const f of readdirSync(folder,{withFileTypes:true})) {
    if (f.isFile() && !f.name.endsWith('.js') && !f.name.startsWith('.')) {
      copyFileSync(folder+'/'+f.name,'site/'+f.name);
    }
  }
}
await build({
  entryPoints:['web/app.js'], outfile:'site/app.js', bundle:true,
  minify:true, legalComments:'none', target:'es2020'
});
if (process.argv.includes('--windows')) {
  mkdirSync('dist', {recursive:true});
  execFileSync('go', [
    'build','-tags=desktop,production','-buildvcs=false','-trimpath','-ldflags=-s -w -H=windowsgui',
    '-o','dist/Velox.exe','.'
  ], {stdio:'inherit',env:{...process.env, GOOS:'windows', GOARCH:'amd64', CGO_ENABLED:'0'}});
  console.log('Velox pour Windows x64 est prêt dans dist/Velox.exe.');
}
