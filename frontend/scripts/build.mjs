import { mkdirSync, copyFileSync, watch } from 'node:fs';
import { spawnSync } from 'node:child_process';
const build = () => {
  const result = spawnSync(process.execPath, ['node_modules/typescript/bin/tsc'], {stdio:'inherit'});
  if (result.status !== 0) { if (!process.argv.includes('--watch')) process.exit(result.status ?? 1); return; }
  mkdirSync('dist', {recursive:true});
  for (const f of ['index.html','style.css']) copyFileSync('src/'+f,'dist/'+f);
};
build();
if (process.argv.includes('--watch')) { let timeout; watch('src',()=>{clearTimeout(timeout);timeout=setTimeout(build,100);}); }
