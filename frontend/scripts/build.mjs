import { mkdirSync, copyFileSync, cpSync, watch, rmSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
const build = () => {
  const result = spawnSync(process.execPath, ['node_modules/typescript/bin/tsc'], {stdio:'inherit'});
  if (result.status !== 0) { if (!process.argv.includes('--watch')) process.exit(result.status ?? 1); return; }
  mkdirSync('dist', {recursive:true});
  for (const f of ['index.html','style.css','kvitan.webp','paper.css']) copyFileSync('src/'+f,'dist/'+f);
  copyFileSync('../packaging/HomeBills.png','dist/HomeBills.png');
  const pdf='node_modules/pdfjs-dist/';
  mkdirSync('dist/pdfjs',{recursive:true});
  for (const f of ['pdf.min.mjs','pdf.worker.min.mjs']) copyFileSync(pdf+'legacy/build/'+f,'dist/pdfjs/'+f);
  for (const d of ['cmaps','standard_fonts']) cpSync(pdf+d,'dist/pdfjs/'+d,{recursive:true});
  copyFileSync(pdf+'LICENSE','dist/pdfjs/LICENSE');
};
rmSync('dist', {recursive:true,force:true});
build();
if (process.argv.includes('--watch')) { let timeout; watch('src',()=>{clearTimeout(timeout);timeout=setTimeout(build,100);}); }
