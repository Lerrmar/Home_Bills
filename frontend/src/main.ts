import {initConnections,refreshConnections,type ConnectionService} from "./connections.js";
import {initDocuments,refreshDocuments,refreshOverview,importDropped,documentsBusy,clearImportReport,processWatched,type WatchSettings,type Report,type DocumentService,type DesktopService} from "./documents.js";
import {initCatalog, refreshCatalog, catalogBusy, type CatalogService} from "./catalog.js";
type Theme = 'system' | 'light' | 'dark';
type Preferences = { theme: Theme; period: string };
type AppState = { version: string; schemaVersion: number; preferences: Preferences; currentPeriod: string };
type Service = CatalogService & DocumentService & { Bootstrap(): Promise<AppState>; SavePreferences(p: Preferences): Promise<Preferences>; ResetDatabase(confirmation:string):Promise<void>;GetWatchSettings():Promise<WatchSettings>;SaveWatchSettings(p:WatchSettings):Promise<WatchSettings>;ScanWatchFolder():Promise<{report:Report;pending:number[];waiting:number;message:string}> };
declare global { interface Window { go?: { app?: { Service?: Service }; main?: { Desktop?: DesktopService }; connections?: { Manager?: ConnectionService } } ; runtime?: {OnFileDrop?(callback:(x:number,y:number,paths:string[])=>void,useDropTarget:boolean):void} } }
const el = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const period = el<HTMLInputElement>('period');
const themeGroup = el<HTMLFieldSetElement>('theme-group');
const reset = el<HTMLButtonElement>('reset-period');
const status = el<HTMLDivElement>('status');
let state: AppState | undefined;
let busy = false;
function report(message: string, type = '') { status.textContent = message; status.className = ['status',type].filter(Boolean).join(' '); }
function setControls() { const disabled = busy || !state; period.disabled = disabled; themeGroup.disabled = disabled; reset.disabled = disabled; el<HTMLButtonElement>("reset-database").disabled=disabled; }
function render() {
 if (!state) return;
 const p = state.preferences;
 document.documentElement.dataset.theme = p.theme;
 period.value = p.period || state.currentPeriod;
 el('version').textContent = state.version;
 el('schema').textContent = String(state.schemaVersion);
 document.querySelectorAll<HTMLInputElement>('input[name=theme]').forEach(x => x.checked = x.value === p.theme);
 setControls();refreshOverview();
}
const bridge = () => window.go?.app?.Service;
function switchPage(page: string) {
 if (!['overview','settings','catalog','documents','payments','connections'].includes(page)) return;
 for (const id of ['overview','settings','catalog','documents','payments','connections']) el(id).hidden = id !== page;
 if(page==='connections')void refreshConnections();
 if(page==='catalog')void refreshCatalog().catch(()=>report('Не удалось обновить справочник','error'));
 if(page==='documents'||page==='overview'||page==='payments')void refreshDocuments().catch(()=>report('Не удалось обновить архив','error'));
 el('page-title').textContent = page === 'overview' ? 'Обзор' : page === 'catalog' ? 'Объекты и счета' : page === 'documents' ? 'Квитанции' : page === 'payments' ? 'Платежи' : page === 'connections' ? 'Подключения' : 'Настройки';
 document.querySelectorAll<HTMLButtonElement>('.nav').forEach(button => {
  const active = button.dataset.page === page; button.classList.toggle('active',active);
  if (active) button.setAttribute('aria-current','page'); else button.removeAttribute('aria-current');
 });
}
async function save(p: Preferences) {
 if (!state || busy) return;
 const service = bridge(); if (!service) { render(); report('Локальное приложение недоступно.', 'error'); return; }
 busy = true; setControls(); report('Сохраняем настройки…');
 try { state.preferences = await service.SavePreferences(p); report('Настройки сохранены. Данные хранятся локально.','success'); }
 catch { report('Не удалось сохранить настройки. Предыдущие значения сохранены в интерфейсе.','error'); }
 finally { busy = false; render(); }
}
period.addEventListener('change',()=> { if (state) void save({...state.preferences,period:period.value}); });
for (const input of document.querySelectorAll<HTMLInputElement>('input[name=theme]')) input.addEventListener('change',()=>{ if (state && input.checked) void save({...state.preferences,theme:input.value as Theme}); });
reset.addEventListener('click',()=> { if (state) void save({...state.preferences,period:''}); });
for (const button of document.querySelectorAll<HTMLButtonElement>('.nav')) button.addEventListener('click',()=>switchPage(button.dataset.page ?? ''));
el('import-watch-settings').addEventListener('click',()=>switchPage('settings'));
el('overview-import').addEventListener('click',()=>switchPage('documents'));
const resetDialog=el<HTMLDialogElement>('reset-dialog'), resetInput=el<HTMLInputElement>('reset-confirm-text'), resetSubmit=el<HTMLButtonElement>('reset-submit');
let resetting=false;
let watch:WatchSettings={folder:'',enabled:false};
let watchReady=false,watchBusy=false;
const workActive=()=>busy||watchBusy||documentsBusy()||catalogBusy();
function renderWatch(proposed?:boolean){
 el('watch-path').textContent=watch.folder||'Папка не выбрана';
 el<HTMLInputElement>('watch-enabled').checked=proposed??watch.enabled;
 el<HTMLInputElement>('watch-enabled').disabled=!watchReady||watchBusy||!watch.folder;
 el<HTMLButtonElement>('watch-choose').disabled=!watchReady||watchBusy;
 el<HTMLButtonElement>('watch-scan').disabled=!watchReady||watchBusy||!watch.enabled;
}
function watchStatus(s:string){el('watch-status').textContent=s;}
async function loadWatch(){
 try{watch=await bridge()!.GetWatchSettings();watchReady=true;watchStatus(watch.enabled?'Ожидание проверки папки':'Автоимпорт выключен');}
 catch{watchReady=false;watchStatus('Настройки папки недоступны');}
 renderWatch();
}
async function configureWatch(fn:()=>Promise<WatchSettings>,proposed?:boolean){
 if(!watchReady||workActive()){renderWatch();return;}
 watchBusy=true;renderWatch(proposed);
 try{watch=await fn();watchStatus(watch.enabled?'Ожидание проверки папки':'Автоимпорт выключен');}
 catch(err){watchStatus(typeof err==='string'?err:err instanceof Error?err.message:'Не удалось сохранить папку');}
 finally{watchBusy=false;renderWatch();}
 void pollWatch();
}
async function pollWatch(){
 if(!watchReady||!watch.enabled||workActive()||document.querySelector('dialog[open]'))return;
 watchBusy=true;renderWatch();
 try{await processWatched(()=>bridge()!.ScanWatchFolder(),watchStatus);}
 finally{watchBusy=false;renderWatch();}
}
el('watch-choose').addEventListener('click',()=>void configureWatch(()=>window.go!.main!.Desktop!.ChooseWatchFolder()));
el('watch-enabled').addEventListener('change',()=>{const enabled=el<HTMLInputElement>('watch-enabled').checked;void configureWatch(()=>bridge()!.SaveWatchSettings({...watch,enabled}),enabled);});
el('watch-scan').addEventListener('click',()=>void pollWatch());
el('reset-database').addEventListener('click',()=>{
 if(workActive()){report('Дождитесь завершения текущей операции.','error');return;}
 resetInput.value='';resetSubmit.disabled=true;resetDialog.showModal();
});
resetInput.addEventListener('input',()=>{resetSubmit.disabled=resetInput.value!=='УДАЛИТЬ'||resetting;});
el('reset-cancel').addEventListener('click',()=>{if(!resetting)resetDialog.close();});
resetDialog.addEventListener('cancel',e=>{if(resetting)e.preventDefault();});
el('reset-form').addEventListener('submit',async e=>{
 e.preventDefault();if(workActive()||resetInput.value!=='УДАЛИТЬ')return;
 const svc=bridge();if(!svc)return;
 busy=true;resetting=true;setControls();resetSubmit.disabled=true;resetInput.disabled=true;el<HTMLButtonElement>('reset-cancel').disabled=true;
 let deleted=false;
 try{
  await svc.ResetDatabase(resetInput.value);deleted=true;clearImportReport();
  state=await svc.Bootstrap();await loadWatch();await refreshCatalog();await refreshDocuments();render();resetDialog.close();report('База очищена. Можно импортировать квитанции заново.','success');
 }catch(err){report(deleted?'База очищена. Перезапустите приложение, чтобы обновить интерфейс.':typeof err==='string'?err:err instanceof Error?err.message:'Не удалось сбросить базу.','error');resetDialog.close();}
 finally{busy=false;resetting=false;resetInput.disabled=false;el<HTMLButtonElement>('reset-cancel').disabled=false;setControls();}
});
async function start() {
 try { const service = bridge(); if (!service) throw new Error('Для работы с базой запустите приложение Home Bills.'); state = await service.Bootstrap(); render(); await initCatalog(bridge,report); await initDocuments(bridge,()=>window.go?.main?.Desktop,report); window.runtime?.OnFileDrop?.((_x,_y,paths)=>{if(!resetting&&!resetDialog.open)importDropped(paths)},true); report('Локальное хранилище готово. Подключение к интернету не требуется.','success'); await loadWatch();void pollWatch();window.setInterval(()=>void pollWatch(),5000); }
 catch (err) { report(typeof err === 'string' ? err : err instanceof Error ? err.message : 'Не удалось открыть хранилище. Перезапустите приложение.','error'); setControls(); }
}
initConnections(()=>window.go?.connections?.Manager);
void start();
export {};
