import {after, before, test} from 'node:test';
import assert from 'node:assert/strict';
import {createServer} from 'node:http';
import {readFile} from 'node:fs/promises';
import {resolve, sep, extname} from 'node:path';
import {fileURLToPath, pathToFileURL} from 'node:url';

// Isolated module-level tests in a real browser: use the shipped HTML/CSS and
// compiled application modules, replacing only the local service/desktop bridge.
const dist=fileURLToPath(new URL('../dist/',import.meta.url));
const root=resolve(dist);
const MIME={'.html':'text/html; charset=utf-8','.js':'text/javascript; charset=utf-8','.mjs':'text/javascript; charset=utf-8','.css':'text/css; charset=utf-8','.png':'image/png','.webp':'image/webp','.svg':'image/svg+xml'};
let server,browser,origin;
before(async()=>{
 const module=process.env.HB_PLAYWRIGHT_MODULE?pathToFileURL(resolve(process.env.HB_PLAYWRIGHT_MODULE)).href:'playwright';
 const {chromium}=await import(module);
 server=createServer(async(req,res)=>{
  try{
   const url=new URL(req.url,'http://127.0.0.1');
   const name=url.pathname==='/'?'index.html':decodeURIComponent(url.pathname.slice(1));
   const file=resolve(root,name);
   if(req.method!=='GET'||!file.startsWith(root+sep)){res.writeHead(404).end();return;}
   let body=await readFile(file);
   // No application bootstrap or Windows/Wails APIs in the fixture. The tests
   // below import real modules and drive their DOM through their exported init APIs.
   if(name==='index.html'){const html=body.toString();assert.ok(html.includes('<script type="module" src="main.js"></script>'));body=html.replace('<script type="module" src="main.js"></script>','');}
   res.writeHead(200,{'Content-Type':MIME[extname(file)]??'application/octet-stream'}).end(body);
  }catch{res.writeHead(404).end();}
 });
 await new Promise((ok,fail)=>{server.once('error',fail);server.listen(0,'127.0.0.1',ok)});
 origin='http://127.0.0.1:'+server.address().port;
 try{browser=await chromium.launch({headless:true,...(process.env.HB_CHROMIUM_PATH?{executablePath:process.env.HB_CHROMIUM_PATH,args:['--no-sandbox','--disable-dev-shm-usage']}: {})});}
 catch(e){await new Promise(ok=>server.close(ok));throw e;}
});
after(async()=>{try{await browser?.close()}finally{if(server?.listening)await new Promise(ok=>server.close(ok));}});
async function fixture(t,theme='light',viewport={width:1366,height:768}){
 const context=await browser.newContext({viewport,reducedMotion:'reduce'});
 const page=await context.newPage(),errors=[],outside=[];
 t.after(async()=>{try{assert.deepEqual(errors,[],'no uncaught page errors');assert.deepEqual(outside,[],'no external requests')}finally{await context.close()}});
 page.on('pageerror',e=>errors.push(e.message));
 await page.route('**/*',async r=>{
  const url=r.request().url();
  if(url.startsWith(origin+'/')||url.startsWith('data:')||url.startsWith('blob:'))await r.continue();
  else{outside.push(url);await r.abort();}
 });
 await page.goto(origin+'/');
 await page.evaluate(theme=>{document.documentElement.dataset.theme=theme;document.documentElement.dataset.motion='off';},theme);
 return page;
}
const focus=page=>page.evaluate(()=>{
 const e=document.activeElement,r=e.getBoundingClientRect();
 return {id:e.id,key:e.dataset.noticeKey,control:e.dataset.noticeControl,group:e.dataset.groupControl,visible:r.bottom>0&&r.top<innerHeight&&r.right>0&&r.left<innerWidth,tag:e.tagName};
});
const selectSection=(page,section)=>page.evaluate(section=>{
 for(const el of document.querySelectorAll('main > section.page'))el.hidden=el.id!==section;
},section);
async function notices(t,theme='light',viewport,options={}){
 const page=await fixture(t,theme,viewport);
 await selectSection(page,'notifications');
 await page.evaluate(async options=>{
  const {initNotifications,refreshNotifications,notificationsBusy}=await import('/notifications.js');
  const state={items:Array.from({length:64},(_,i)=>({key:'new:'+String(i).padStart(64,'0'),kind:'new',detail:'Учебный документ '+(i+1),period:'2025-03',createdAt:'2025-03-01T00:00:00Z',readAt:'',resolvedAt:''})),rules:[]};
  if(options.noTargetRows)for(const i of options.noTargetRows)state.items[i].key='unmapped:'+i;
  const gate={release:null,pending:false};
  const svc={GetNotifications:async()=>structuredClone(state),GetCatalog:async()=>({accounts:[],providers:[],properties:[]}),ReadNotification:async key=>{
   if(options.delayRead){gate.pending=true;await new Promise(resolve=>{gate.release=resolve;});gate.pending=false;}
   for(const n of state.items)if(!key||n.key===key)n.readAt='2025-03-02T00:00:00Z';
  },SaveReminderRule:async()=>{}};
  initNotifications(()=>svc,()=>{},()=>{});
  window.noticeFixture={state,refreshNotifications,notificationsBusy,gate};
  await refreshNotifications();
 },options);
 return page;
}
const visibleNoticeRows=page=>page.locator('#notice-list .catalog-row');
async function marked(page,button,expectedRows){
 await button.focus();
 await page.keyboard.press('Enter');
 await page.waitForFunction(count=>!window.noticeFixture.notificationsBusy()&&document.querySelectorAll('#notice-list .catalog-row').length===count,expectedRows);
}
test('A11Y-N4: removed notice chooses nearest visible remaining row',{timeout:30000},async t=>{
 const page=await notices(t);
 const rows=visibleNoticeRows(page),row=rows.nth(45),read=row.locator('button[data-notice-control="read"]');
 await read.focus();
 const original=await focus(page),prev=await rows.nth(44).locator('[data-notice-key]').first().getAttribute('data-notice-key'),next=await rows.nth(46).locator('[data-notice-key]').first().getAttribute('data-notice-key');
 await page.keyboard.press('Enter');
 await page.waitForFunction(key=>!window.noticeFixture.notificationsBusy()&&!Array.from(document.querySelectorAll('#notice-list button[data-notice-key]')).some(b=>b.dataset.noticeKey===key),original.key);
 const result=await focus(page);
 assert.ok([prev,next].includes(result.key),'fallback must remain near removed row: '+JSON.stringify(result));
 assert.equal(result.visible,true,'fallback must be visible');
});
test('A11Y-N4: keyboard read all moves focus to refresh',{timeout:30000},async t=>{
 const page=await notices(t);
 await marked(page,page.locator('#notice-read-all'),0);
 assert.equal(await page.locator('#notice-read-all').isDisabled(),true);
 assert.equal((await focus(page)).id,'notice-refresh');
 assert.equal((await focus(page)).visible,true);
});
test('A11Y-N4: skip temporarily unavailable neighbour actions without jumping to first row',{timeout:30000},async t=>{
 const page=await notices(t,'dark',{width:720,height:540},{noTargetRows:[44,45,46]});
 const rows=visibleNoticeRows(page),read=rows.nth(45).locator('[data-notice-control="read"]');
 const prev=await rows.nth(43).locator('[data-notice-key]').first().getAttribute('data-notice-key'),next=await rows.nth(47).locator('[data-notice-key]').first().getAttribute('data-notice-key');
 await read.focus();const removed=(await focus(page)).key;
 await page.keyboard.press('Enter');
 await page.waitForFunction(key=>!window.noticeFixture.notificationsBusy()&&!Array.from(document.querySelectorAll('#notice-list button[data-notice-key]')).some(b=>b.dataset.noticeKey===key),removed);
 const result=await focus(page);
 assert.ok([prev,next].includes(result.key),'fallback must skip rows with no available action: '+JSON.stringify(result));
 assert.equal(result.visible,true);
});
test('A11Y-N4: pending mark does not steal focus after navigation',{timeout:30000},async t=>{
 const page=await notices(t,'light',undefined,{delayRead:true});
 const read=visibleNoticeRows(page).nth(45).locator('[data-notice-control="read"]');
 await read.focus();const removed=(await focus(page)).key;
 await page.keyboard.press('Enter');
 await page.waitForFunction(()=>window.noticeFixture.gate.pending&&window.noticeFixture.notificationsBusy());
 await selectSection(page,'settings');await page.locator('#motion-enabled').focus();
 await page.evaluate(()=>window.noticeFixture.gate.release());
 await page.waitForFunction(key=>!window.noticeFixture.notificationsBusy()&&!Array.from(document.querySelectorAll('#notice-list button[data-notice-key]')).some(b=>b.dataset.noticeKey===key),removed);
 assert.equal((await focus(page)).id,'motion-enabled');
});
test('UX-N1: notice key/action stable, same-row action fallback, no focus stealing, empty list fallback',{timeout:30000},async t=>{
 const page=await notices(t,'dark',{width:720,height:540});
 const open=visibleNoticeRows(page).nth(10).locator('[data-notice-control="open"]');
 await open.focus();const start=await focus(page);
 await page.evaluate(()=>window.noticeFixture.refreshNotifications());assert.equal((await focus(page)).key,start.key);assert.equal((await focus(page)).control,'open');
 await selectSection(page,'settings');await page.locator('#motion-enabled').focus();
 await page.evaluate(()=>window.noticeFixture.refreshNotifications());assert.equal((await focus(page)).id,'motion-enabled');
 await selectSection(page,'notifications');await page.locator('#notice-unread').uncheck();
 const read=visibleNoticeRows(page).nth(4).locator('[data-notice-control="read"]');
 await read.focus();const original=await focus(page);
 await page.keyboard.press('Enter');
 await page.waitForFunction(key=>!window.noticeFixture.notificationsBusy()&&!Array.from(document.querySelectorAll('button[data-notice-key]')).some(b=>b.dataset.noticeKey===key&&b.dataset.noticeControl==='read'),original.key);
 assert.equal((await focus(page)).key,original.key);assert.equal((await focus(page)).control,'open');
 await page.evaluate(()=>{window.noticeFixture.state.items=[];return window.noticeFixture.refreshNotifications()});
 assert.equal((await focus(page)).id,'notice-refresh');
});
test('UX-N2: both row pagination boundaries retain current group and focus',{timeout:30000},async t=>{
 const page=await fixture(t);
 await selectSection(page,'documents');
 await page.evaluate(async()=>{
  const {GroupList}=await import('/group-list.js');
  const root=document.getElementById('document-list');
  const groups=[{key:'a',label:'Первый',rows:[0]},{key:'b',label:'Второй',rows:Array.from({length:60},(_,i)=>i)}];
  const render=(rows,target)=>{for(const i of rows){const r=document.createElement('div');r.className='catalog-row';r.textContent='Строка '+i;target.append(r);}};
  new GroupList('browser-test',false).render(root,{groups,render,empty:'Пусто'});
 });
 const group=page.locator('#document-list [data-group-control="group:b"]');
 await group.focus();await page.keyboard.press('Enter');
 const next=page.locator('#document-list [data-group-control="rows-next"]'),prev=page.locator('#document-list [data-group-control="rows-prev"]');
 for(let i=0;i<2;i++){await next.focus();await page.keyboard.press('Enter');}
 assert.equal(await next.isDisabled(),true);assert.equal((await focus(page)).group,'rows-prev');assert.equal(await group.getAttribute('aria-expanded'),'true');
 for(let i=0;i<2;i++){await prev.focus();await page.keyboard.press('Enter');}
 assert.equal(await prev.isDisabled(),true);assert.equal((await focus(page)).group,'rows-next');assert.equal(await group.getAttribute('aria-expanded'),'true');
});
test('UX-N3: review form preserves unknown, zero and signed amount',{timeout:30000},async t=>{
 const page=await fixture(t,'dark',{width:720,height:540});
 await selectSection(page,'documents');
 await page.evaluate(async()=>{
  const {initDocuments}=await import('/documents.js');
  const recognition={status:'manual',provider:'',account:'',period:'',amount:null,accrued:null};
  const qr={status:'scanned',codes:[],warnings:[],suggestion:recognition};
  const d={id:1,sha256:'0'.repeat(64),originalName:'Учебный PDF',size:200,importedAt:'2025-03-01T00:00:00Z',source:'manual',propertyId:null,accountId:null,period:'',active:true,recognition,qr,amount:null,accrued:null,confirmed:false,preferred:false,confirmationSource:'',autoStatus:'',detectedAddress:''};
  const catalog={properties:[],providers:[],accounts:[]},links=[];
  const svc={GetBillingSnapshot:async()=>({documents:[structuredClone(d)],catalog,payments:[]}),GetDocumentQR:async()=>structuredClone(qr),LinkDocument:async link=>{links.push(structuredClone(link));Object.assign(d,link);}};
  window.reviewFixture=links;
  await initDocuments(()=>svc,()=>undefined,()=>{});
 });
 const open=()=>page.locator('#document-list .doc-row').getByRole('button',{name:/Проверить ·/}).click();
 const amount=page.locator('#review-amount'),accrued=page.locator('#review-accrued'),dialog=page.locator('#link-dialog');
 await open();await dialog.waitFor({state:'visible'});
 assert.equal(await page.getByRole('textbox',{name:'К оплате, ₽ (пусто — неизвестно)'}).count(),1);
 assert.equal(await amount.getAttribute('placeholder'),'Не указано');assert.equal(await amount.inputValue(),'');assert.equal(await accrued.inputValue(),'');
 await page.locator('#link-save').click();await page.waitForFunction(()=>!document.getElementById('link-dialog').open&&!document.getElementById('link-save').disabled);
 let link=await page.evaluate(()=>window.reviewFixture.at(-1));assert.equal(link.amount,null);assert.equal(link.accrued,null);assert.equal(link.confirmed,false);
 await open();await dialog.waitFor({state:'visible'});assert.equal(await amount.inputValue(),'');
 await amount.fill('0,00');await accrued.fill('-23,45');await page.locator('#link-save').click();await page.waitForFunction(()=>!document.getElementById('link-dialog').open&&!document.getElementById('link-save').disabled);
 link=await page.evaluate(()=>window.reviewFixture.at(-1));assert.equal(link.amount,0);assert.equal(link.accrued,-2345);assert.equal(link.confirmed,false);
 await open();await dialog.waitFor({state:'visible'});assert.equal(await amount.inputValue(),'0,00');assert.equal(await accrued.inputValue(),'-23,45');
});

test('Developer support: only explicit activation delegates to native browser, both themes, no network',{timeout:30000},async t=>{
 for(const theme of ['light','dark']){
  const page=await fixture(t,theme,{width:720,height:540});
  await selectSection(page,'settings');
  await page.evaluate(async()=>{
   window.supportCalls=0;window.supportFailure=false;
   const {initDeveloperSupport}=await import('/help.js');
   initDeveloperSupport(()=>({OpenDeveloperSupport:async()=>{window.supportCalls++;if(window.supportFailure)throw Error('test failure');}}));
  });
  const button=page.getByRole('button',{name:'Поддержать разработчика',exact:true});
  assert.equal(await button.count(),1);
  assert.equal(await page.evaluate(()=>window.supportCalls),0);
  assert.equal(await button.isVisible(),true);
  assert.ok(await button.evaluate(e=>e.closest('#settings-about')!==null&&e.getBoundingClientRect().right<=innerWidth));
  await button.focus();
  await page.keyboard.press('Enter');
  await page.waitForFunction(()=>window.supportCalls===1);
  assert.equal(await page.locator('#developer-support-status').textContent(),'');
  await page.evaluate(()=>{window.supportFailure=true;});
  await button.click();
  await page.waitForFunction(()=>document.getElementById('developer-support-status').textContent.includes('Не удалось открыть'));
  assert.equal(await page.evaluate(()=>window.supportCalls),2);
  assert.equal(await button.isEnabled(),true);
  await page.evaluate(()=>{window.supportFailure=false;});
  await button.click();
  await page.waitForFunction(()=>window.supportCalls===3&&document.getElementById('developer-support-status').textContent==='');
 }
});
