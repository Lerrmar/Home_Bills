const {chromium}=require(process.env.HB_PLAYWRIGHT_MODULE || 'playwright');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({headless:true,...(process.env.HB_CHROMIUM_PATH?{executablePath:process.env.HB_CHROMIUM_PATH}: {})});
 const page=await browser.newPage({viewport:{width:720,height:540}});
 const errors=[],external=[];page.on('pageerror',e=>errors.push(e.message));page.on('request',r=>{if(!r.url().startsWith('http://127.0.0.1:18725/')&&!r.url().startsWith('data:')&&!r.url().startsWith('blob:'))external.push(r.url())});
 await page.addInitScript(()=>{
  const service=new Proxy({}, {get:(_,m)=>async(...args)=>{const r=await fetch('/bridge/'+m,{method:'POST',body:JSON.stringify(args)});const d=await r.json();if(m==='Bootstrap')d.preferences.period='2026-03';if(!r.ok)throw d;return d;}});
  window.go={app:{Service:service},main:{Desktop:{GetBackgroundSettings:async()=>({tray:false,autostart:false,backup:false,notifications:false,status:"",trayAvailable:true})}}};
 });
 const call=(m,...args)=>page.evaluate(([m,args])=>window.go.app.Service[m](...args),[m,args]);
 const nav=async name=>page.locator('.nav[data-page='+name+']').click();
 const wait=async (id,regex)=>page.waitForFunction(([id,source])=>new RegExp(source).test(document.getElementById(id).textContent),[id,regex.source]);
 await page.goto('http://127.0.0.1:18725/');await page.waitForSelector('.bill');
 // Preexisting filters would otherwise hide the target. Another LS shares its property and provider.
 await page.locator('#bill-filters summary').click();await page.locator('#overview-property').selectOption('1');
 await wait('overview-scope',/Synthetic Apartment/);await page.locator('#bill-filters summary').click();
 assert.match(await page.locator('#overview-scope').textContent(),/Synthetic Apartment/);
 await page.locator('#prev-month').click();await page.waitForFunction(()=>document.querySelector('#period').value==='2026-02'&&!document.querySelector('#period').disabled);
 const state=await call('GetNotifications');console.log('counts',Object.fromEntries(['new','review','due','missing'].map(k=>[k,state.items.filter(x=>x.kind===k&&!x.resolvedAt).length])));
 const locate=async(kind,period,number)=>{
  await nav('notifications');await page.waitForSelector('#notice-list .catalog-row');
  return page.locator('#notice-list .catalog-row').filter({hasText:kind}).filter({hasText:period}).filter({hasText:number}).first();
 };
 let row=await locate('Напоминание об оплате','2026-03','000002');await row.getByRole('button',{name:'Открыть счёт'}).click();
 await wait('overview-scope',/000002.*2026-03/);await page.waitForSelector('#overview:not([hidden])');
 assert.equal(await page.locator('#period').inputValue(),'2026-03');
 assert.equal(await page.locator('#overview .bill').count(),1);
 assert.match(await page.locator('#overview .bill').textContent(),/000002/);
 assert.equal(await page.locator('#overview-property').isDisabled(),true);
 assert.match(await page.locator('#overview-remaining').textContent(),/1\s234,56/);
 await page.locator('.bill-more summary').click();await page.locator('.bill-more summary').focus();
 // Redraw triggered by a real new snapshot, preserve focus and open state.
 await page.evaluate(()=>document.dispatchEvent(new Event('catalog-changed')));
 await page.locator('.nav[data-page=overview]').evaluate(b=>b.click());
 await page.waitForTimeout(300);
 assert.equal(await page.locator('.bill-more').evaluate(d=>d.open),true);
 assert.equal(await page.evaluate(()=>document.activeElement?.textContent),'Подробнее');
 await page.evaluate(()=>window.scrollTo(0,0));await page.screenshot({path:'.ui-check/096-target.jpg',type:'jpeg',quality:78,fullPage:true});
 // Missing event shows the targeted account and no unrelated bill or QR.
 row=await locate('Нет квитанции','2026-02','000003');await row.getByRole('button',{name:'Открыть счёт'}).click();
 await wait('overview-scope',/000003.*2026-02/);
 assert.equal(await page.locator('#overview .bill').count(),1);assert.match(await page.locator('#review-rows').textContent(),/000003.*Нет квитанции/s);
 assert.equal(await page.locator('#overview .bill-actions button').count(),0);
 await page.locator('#overview-clear').click();await wait('overview-scope',/Все объекты/);
 assert.equal(await page.locator('#overview-property').isDisabled(),false);
 // Document target overrides old date and property filters, not another document.
 await nav('documents');await page.locator('#document-period').fill('2026-01');await page.locator('#document-filter').selectOption('1');
 await nav('notifications');row=page.locator('#notice-list .catalog-row').filter({hasText:'Требуется проверка'}).filter({hasText:'synthetic-draft.pdf'}).first();
 await row.getByRole('button',{name:'Открыть квитанцию'}).click();await page.waitForSelector('#archive-target:not([hidden])');
 assert.equal(await page.locator('#document-list .doc-row').count(),1);assert.match(await page.locator('#document-list').textContent(),/synthetic-draft.pdf/);
 await page.locator('#archive-clear').click();assert.equal(await page.locator('#document-period').inputValue(),'2026-01');assert.match(await page.locator('#document-list').textContent(),/2026-01.pdf/);
 await nav('notifications');row=page.locator('#notice-list .catalog-row').filter({hasText:'Новая квитанция'}).filter({hasText:'synthetic-second-1-2026-03.pdf'}).first();
 await row.getByRole('button',{name:'Открыть квитанцию'}).click();await page.waitForSelector('#archive-target:not([hidden])');
 assert.equal(await page.locator('#document-list .doc-row').count(),1);
 assert.match(await page.locator('#document-list').textContent(),/synthetic-second-1-2026-03.pdf/);
 await page.locator('#archive-clear').click();
 await page.locator('#document-period').fill('');await page.locator('#document-filter').selectOption('');
 const draft=page.locator('#document-list .doc-row').filter({hasText:'synthetic-draft.pdf'});
 assert.equal(await draft.getByRole('button',{name:'Скрыть',exact:true}).isVisible(),false);await draft.locator('summary').click();assert.equal(await draft.getByRole('button',{name:'Скрыть',exact:true}).isVisible(),true);
 await page.locator('.nav[data-page=documents]').evaluate(b=>b.click());assert.equal(await draft.locator('details').evaluate(d=>d.open),true);
 // Navigation with header focus, from deep settings at narrow and desktop sizes.
 for(const w of [480,720,1120,1586]){
  await page.setViewportSize({width:w,height:540});
  await nav('settings');await page.locator('#backup-save').scrollIntoViewIfNeeded();await nav('overview');
  const metrics=await page.evaluate(()=>({w:innerWidth,scroll:scrollY,heading:document.querySelector('#page-title').getBoundingClientRect().top,nav:document.querySelector('.sidebar').getBoundingClientRect().bottom,focus:document.activeElement.id,overflow:document.documentElement.scrollWidth}));
  assert.equal(metrics.scroll,0,JSON.stringify(metrics));assert.ok(metrics.heading>=metrics.nav-1,JSON.stringify(metrics));assert.equal(metrics.focus,'page-title');assert.equal(metrics.overflow,metrics.w,JSON.stringify(metrics));
 }
 await page.setViewportSize({width:720,height:540});await nav('settings');await page.locator('input[name=theme][value=dark]').check();await wait('status',/Настройки сохранены/);assert.equal(await page.locator('#status').isVisible(),true);await nav('overview');await page.evaluate(()=>window.scrollTo(0,0));await page.screenshot({path:'.ui-check/096-dark.jpg',type:'jpeg',quality:78,fullPage:true});
 assert.deepEqual(errors,[]);assert.deepEqual(external,[]);console.log('PASS exact notice targets (due, missing, new, review), scoped filters, focus/expansion, settings feedback, 4 widths, no JS/external requests');
 await browser.close();
})().catch(e=>{console.error(e);process.exit(1)});
