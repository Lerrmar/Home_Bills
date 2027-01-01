const {chromium}=require(process.env.HB_PLAYWRIGHT_MODULE||'playwright');
const assert=require('node:assert/strict');
(async()=>{
 const n=Number(process.argv[2]);
 const browser=await chromium.launch({headless:true,...(process.env.HB_CHROMIUM_PATH?{executablePath:process.env.HB_CHROMIUM_PATH}: {})});
 const page=await browser.newPage({viewport:{width:1120,height:760}});
 const errors=[],external=[],snapshots=[];page.on('pageerror',e=>errors.push(e.message));page.on('request',r=>{if(!r.url().startsWith('http://127.0.0.1:18739/')&&!r.url().startsWith('data:')&&!r.url().startsWith('blob:'))external.push(r.url())});
 page.on('response',async r=>{if(r.url().endsWith('/GetBillingSnapshot')){const rt=await r.finished();if(!rt)snapshots.push((await r.body()).length);}});
 await page.addInitScript(()=>{
  const service=new Proxy({}, {get:(_,m)=>async(...args)=>{const r=await fetch('/bridge/'+m,{method:'POST',body:JSON.stringify(args)});const d=await r.json();if(!r.ok)throw d;return d;}});
  window.go={app:{Service:service},main:{Desktop:{GetBackgroundSettings:async()=>({tray:false,autostart:false,backup:false,notifications:false,status:"",trayAvailable:true})}}};
 });
 console.log('starting',n);const start=Date.now();await page.goto('http://127.0.0.1:18739/');
 await page.waitForFunction(()=>document.querySelector('#status').textContent.includes('хранилище готово'),{timeout:30000});const startup=Date.now()-start;console.log('loaded',startup);
 const nav=async s=>page.locator('.nav[data-page='+s+']').click();
 await nav('documents');await page.waitForSelector('#document-list .doc-row');
 const rows=page.locator('#document-list .doc-row');
 assert.equal(await rows.count(),Math.min(n-1,100));
 const navTimes=await page.evaluate(()=>{const t=[];for(let i=0;i<8;i++){const start=performance.now();document.querySelector('.nav[data-page=overview]').click();document.querySelector('.nav[data-page=documents]').click();t.push(performance.now()-start);}return t;});
 // Search across all rows rather than just the first page.
 const search=page.locator('#document-search');const filterStart=Date.now();await search.fill('Synthetic-00001.pdf');await page.waitForFunction(()=>document.querySelector('#document-list').textContent.includes('Synthetic-00001.pdf')&&document.querySelectorAll('#document-list .doc-row').length===1);const filterMs=Date.now()-filterStart;
 if(process.env.HB_PERF_ONLY==='1'){
  await page.locator('#archive-reset').click();
  await page.locator('#annual-panel summary').click();await page.locator('#annual-year').selectOption('2026');
  assert.equal(await page.locator('#annual-rows tr').count(),25);
  if(n>100){await page.locator('#archive-next').click();assert.match(await page.locator('#archive-page-label').textContent(),/^101/);}
  const cdp=await page.context().newCDPSession(page);await cdp.send('Performance.enable');const get=async()=>Object.fromEntries((await cdp.send('Performance.getMetrics')).metrics.map(x=>[x.name,x.value]));
  const before=await get();await page.waitForTimeout(2000);const after=await get();const heapMiB=Math.round(after.JSHeapUsedSize/1048576*10)/10;
  console.log(JSON.stringify({n,startupMs:startup,navRoundTripMs:navTimes.map(x=>Math.round(x*10)/10),filterUiMs:filterMs,snapshotBytes:snapshots[0],jsHeapMiB:heapMiB,idleTaskMs:Math.round((after.TaskDuration-before.TaskDuration)*1000*10)/10,external:external.length,errors:errors.length}));
  assert.deepEqual(errors,[]);assert.deepEqual(external,[]);await browser.close();return;
 }
 await page.locator('#document-status').selectOption('paid');assert.equal(await rows.count(),1);
 await page.locator('#document-status').selectOption('partial');assert.equal(await rows.count(),0);
 await page.locator('#archive-reset').click();await page.locator('#document-year').selectOption('2026');await page.locator('#document-month').selectOption('03');assert.equal(await rows.count(),2);
 await page.locator('#document-account').selectOption('1');assert.equal(await rows.count(),1);assert.match(await rows.textContent(),/TEST0001/);
 await page.locator('#document-status').selectOption('partial');assert.equal(await rows.count(),1);
 await page.locator('#annual-panel summary').click();await page.locator('#annual-year').selectOption('2026');
 const matrix=page.locator('#annual-rows');assert.equal(await matrix.locator('tr').count(),25);
 const cell=(id,month)=>page.locator('[data-annual-key="'+id+':2026-'+month+'"]');
 assert.equal(await cell(1,'02').getAttribute('class'),'review');await page.locator('#annual-property').selectOption('2');assert.equal(await cell(2,'03').getAttribute('class'),'present');
 await cell(2,'03').click();assert.equal(await rows.count(),1);assert.match(await rows.textContent(),/TEST0002/);
 await page.locator('#archive-clear').click();assert.equal(await rows.count(),1);assert.match(await rows.textContent(),/TEST0001/);
 await cell(2,'04').click();assert.equal(await rows.count(),0);assert.match(await page.locator('#document-list').textContent(),/не означает наличие долга/);
 await page.locator('#archive-clear').click();
 await page.locator('#annual-property').selectOption('');await page.locator('#annual-next').click();assert.equal(await matrix.locator('tr').count(),25);await page.locator('#annual-prev').click();
 // Native preview's PDF.js is real; no native save/dialog emulation.
 await rows.getByRole('button',{name:'Просмотр',exact:true}).click();
 await page.waitForFunction(()=>!document.querySelector('#pdf-canvas').hidden,undefined,{timeout:15000});
 await page.locator('#pdf-close').click();
 // The persisted ordinary filters survive browser reload, not the scoped drilldown.
 console.log('scopes and preview passed');await page.reload();await page.waitForSelector('#documents:not([hidden])');await page.waitForSelector('#document-list .doc-row');
 assert.equal(await page.locator('#document-year').inputValue(),'2026');assert.equal(await page.locator('#document-account').inputValue(),'1');assert.equal(await page.locator('#document-status').inputValue(),'partial');
 assert.equal(await page.locator('#archive-target').isVisible(),false);assert.equal(await page.locator('#annual-panel').evaluate(x=>x.open),true);
 await page.locator('#archive-reset').click();await page.locator('#document-year').selectOption('2026');
 if(n===100){for(const [theme,w] of [['light',1120],['dark',720],['dark',480]]){
  await nav('settings');await page.locator('input[name=theme][value='+theme+']').check();await page.waitForFunction(t=>document.documentElement.dataset.theme===t,theme);
  await page.setViewportSize({width:w,height:760});await nav('documents');await page.locator('#annual-panel').scrollIntoViewIfNeeded();
  await page.locator('#archive-heading').scrollIntoViewIfNeeded();assert.equal(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth+2),true,'page horizontal overflow at '+w);
  await page.locator('#annual-panel summary').scrollIntoViewIfNeeded();await page.screenshot({path:'.ui-check/0910/'+theme+'-'+w+'.png'});
 }}
 const mem=await page.evaluate(()=>performance.memory?Math.round(performance.memory.usedJSHeapSize/1024/1024):null);
 await page.waitForTimeout(1000);
 assert.deepEqual(errors,[]);assert.deepEqual(external,[]);
 console.log(JSON.stringify({n,startupMs:startup,navRoundTripMs:navTimes.map(x=>Math.round(x*10)/10),filterUiMs:filterMs,snapshotBytes:snapshots[0],jsHeapMiB:mem,external:external.length,errors:errors.length}));
 await browser.close();
})().catch(e=>{console.error(e);process.exit(1)});
