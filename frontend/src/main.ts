import {readMotion,saveMotion} from './appearance.js';
import {readUI,writeUI} from './ui-state.js';
import {initMeters,refreshMeters,metersBusy,type MeterService} from "./meters.js";
import {initAnalytics,refreshAnalytics,analyticsBusy,type AnalyticsService} from "./analytics.js";
import {initNotifications,refreshNotifications,notificationsBusy,type NotificationService,type NoticeTarget} from "./notifications.js";
import {initDocuments,refreshDocuments,showDocumentPage,refreshOverview,importDropped,documentsBusy,clearImportReport,processWatched,setNoticeTarget,clearOverviewTarget,type WatchSettings,type Report,type DocumentService,type DesktopService,type BackgroundSettings} from "./documents.js";
import {initCatalog, refreshCatalog, catalogBusy} from "./catalog.js";
type Theme = 'system' | 'light' | 'dark';
type Preferences = { theme: Theme; period: string };
type AppState = { version: string; schemaVersion: number; preferences: Preferences; currentPeriod: string };
type Service = MeterService & AnalyticsService & NotificationService & DocumentService & { CheckIntegrity():Promise<void>; Bootstrap(): Promise<AppState>; SavePreferences(p: Preferences): Promise<Preferences>; ResetDatabase(confirmation:string):Promise<void>;GetWatchSettings():Promise<WatchSettings>;SaveWatchSettings(p:WatchSettings):Promise<WatchSettings>;ScanWatchFolder():Promise<{report:Report;pending:number[];waiting:number;message:string}> };
declare global { interface Window { go?: { app?: { Service?: Service }; main?: { Desktop?: DesktopService } } ; runtime?: {EventsOn?(name:string,callback:()=>void):()=>void;OnFileDrop?(callback:(x:number,y:number,paths:string[])=>void,useDropTarget:boolean):void} } }
const el = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const period = el<HTMLInputElement>('period');
const themeGroup = el<HTMLFieldSetElement>('theme-group');
const reset = el<HTMLButtonElement>('reset-period');
const status = el<HTMLDivElement>('status');
const motion=el<HTMLInputElement>('motion-enabled');
function applyMotion(enabled:boolean){motion.checked=enabled;document.documentElement.dataset.motion=enabled?'on':'off';}
applyMotion(readMotion());
motion.onchange=()=>{applyMotion(motion.checked);const saved=saveMotion(motion.checked);el('motion-note').textContent=(saved?'Сохранено.':'Не удалось сохранить; действует до закрытия окна.')+' Системное ограничение движения имеет приоритет.';};
document.querySelector<HTMLAnchorElement>('.skip-link')!.onclick=e=>{e.preventDefault();el('page-title').focus();};

let state: AppState | undefined;
let busy = false;
let statusTimer=0;
function report(message: string, type = '') {
 window.clearTimeout(statusTimer);
 // Keep the live region mounted, including after the visual confirmation times out.
 status.hidden=false;status.textContent=message;
 status.className=['status',type].filter(Boolean).join(' ');
 if(message.startsWith('Локальное хранилище готово'))status.classList.add('status-quiet');
 if(type==='success')statusTimer=window.setTimeout(()=>status.classList.add('status-quiet'),7000);
}
function setControls() { const disabled = busy || !state; period.disabled = disabled;el<HTMLButtonElement>('prev-month').disabled=disabled;el<HTMLButtonElement>('next-month').disabled=disabled; themeGroup.disabled = disabled; reset.disabled = disabled;el<HTMLButtonElement>('overview-import').disabled=disabled; el<HTMLButtonElement>("reset-database").disabled=disabled; }
function render() {
 if (!state) return;
 const p = state.preferences;
 document.documentElement.dataset.theme = p.theme;
 period.value = p.period || state.currentPeriod;
 const date=new Date(period.value+'-01T12:00:00');
 const month=date.toLocaleString('ru-RU',{month:'long'});
 el('month-name').textContent=month[0].toUpperCase()+month.slice(1)+' '+period.value.slice(0,4);
 el('version').textContent = state.version;
 el('schema').textContent = String(state.schemaVersion);
 document.querySelectorAll<HTMLInputElement>('input[name=theme]').forEach(x => x.checked = x.value === p.theme);
 setControls();refreshOverview();
}
const bridge = () => window.go?.app?.Service;
let activePage='overview',navigationEpoch=0;
function switchPage(page: string) {
 if (!['overview','settings','catalog','documents','payments','notifications','analytics','meters'].includes(page)) return;
 const changed=activePage!==page;activePage=page;navigationEpoch++;writeUI('page',page);
 for (const id of ['overview','settings','catalog','documents','payments','notifications','analytics','meters']) el(id).hidden = id !== page;
 el('month-tools').hidden=page!=='overview';
 if(page==='settings')void loadBackground();
 if(page==='meters')void refreshMeters();
 if(page==='analytics')void refreshAnalytics();
 if(page==='notifications')void refreshNotifications();
 if(page==='catalog')void refreshCatalog().catch(()=>report('Не удалось обновить справочник','error'));
 if(page==='documents'||page==='overview'||page==='payments')void showDocumentPage().catch(()=>report('Не удалось обновить архив','error'));
 el('page-title').textContent = page === 'overview' ? 'Обзор' : page === 'catalog' ? 'Объекты и счета' : page === 'documents' ? 'Квитанции' : page === 'payments' ? 'Платежи' : page === 'meters' ? 'Счётчики' : page === 'analytics' ? 'Статистика' : page === 'notifications' ? 'Уведомления' : 'Настройки';
 document.querySelectorAll<HTMLButtonElement>('.nav').forEach(button => {
  const active = button.dataset.page === page; button.classList.toggle('active',active);
  if (active) button.setAttribute('aria-current','page'); else button.removeAttribute('aria-current');
 });
 if(changed){window.scrollTo(0,0);el('page-title').focus({preventScroll:true});}
}
async function save(p: Preferences):Promise<boolean> {
 if (!state || busy) return false;
 const service = bridge(); if (!service) { render(); report('Локальное приложение недоступно.', 'error'); return false; }
 busy = true; setControls(); report('Сохраняем настройки…');
 try { state.preferences = await service.SavePreferences(p); report('Настройки сохранены. Данные хранятся локально.','success');return true; }
 catch { report('Не удалось сохранить настройки. Предыдущие значения сохранены в интерфейсе.','error');return false; }
 finally { busy = false; render(); }
}
period.addEventListener('change',()=> { if (state&&!busy){clearOverviewTarget();void save({...state.preferences,period:period.value});} });
let openingNotice=false;
async function openNotice(target:NoticeTarget){
 if(openingNotice)return;
 if(!state||workActive()){report('Дождитесь завершения текущей операции.','error');return;}
 openingNotice=true;
 try{
 const epoch=navigationEpoch;
 try{await refreshDocuments();}catch{report('Не удалось открыть выбранное уведомление. Повторите проверку.','error');return;}
 if(epoch!==navigationEpoch)return;
 if(workActive()){report('Дождитесь завершения текущей операции и откройте уведомление снова.','error');return;}
 if(target.page==='overview'&&period.value!==target.period){
  if(!await save({...state.preferences,period:target.period})||epoch!==navigationEpoch)return;
 }
 setNoticeTarget(target);switchPage(target.page);
 }finally{openingNotice=false;}
}
for (const input of document.querySelectorAll<HTMLInputElement>('input[name=theme]')) input.addEventListener('change',()=>{ if (state && input.checked) void save({...state.preferences,theme:input.value as Theme}); });
reset.addEventListener('click',()=> { if (state){clearOverviewTarget();void save({...state.preferences,period:''});} });
for (const button of document.querySelectorAll<HTMLButtonElement>('.nav')) button.addEventListener('click',()=>switchPage(button.dataset.page ?? ''));
el('import-watch-settings').addEventListener('click',()=>switchPage('settings'));
const overviewImport=(folder=false)=>{if(!workActive()){switchPage('documents');el(folder?'import-folder':'import-files').click()}};
el('overview-import').onclick=()=>overviewImport();
document.addEventListener('overview-import',e=>overviewImport((e as CustomEvent<boolean>).detail));
document.addEventListener('overview-review',()=>{switchPage('documents');el('archive-heading').scrollIntoView({block:'start'});el('archive-heading').focus({preventScroll:true});});
for(const button of document.querySelectorAll<HTMLButtonElement>('[data-settings-target]'))button.onclick=()=>{
 const section=el(button.dataset.settingsTarget!);section.scrollIntoView({block:'start'});section.querySelector<HTMLElement>('h2')?.focus({preventScroll:true});
};
for(const [id,delta] of [['prev-month',-1],['next-month',1]] as const)el(id).onclick=()=>{
 if(!state||busy||period.disabled)return;
 const date=new Date(period.value+'-01T12:00:00');date.setMonth(date.getMonth()+delta);
 if(date.getFullYear()<1||date.getFullYear()>9999)return;
 period.value=String(date.getFullYear()).padStart(4,'0')+'-'+String(date.getMonth()+1).padStart(2,'0');
 period.dispatchEvent(new Event('change'));
};
const resetDialog=el<HTMLDialogElement>('reset-dialog'), resetInput=el<HTMLInputElement>('reset-confirm-text'), resetSubmit=el<HTMLButtonElement>('reset-submit');
let resetting=false;
let watch:WatchSettings={folder:'',enabled:false,intervalSeconds:60};
let watchReady=false,watchBusy=false;
const workActive=()=>busy||watchBusy||documentsBusy()||catalogBusy()||notificationsBusy()||analyticsBusy()||metersBusy();
function renderWatch(proposed?:boolean){
 el('watch-path').textContent=watch.folder||'Папка не выбрана';
 el<HTMLInputElement>('watch-enabled').checked=proposed??watch.enabled;
 el<HTMLInputElement>('watch-enabled').disabled=!watchReady||watchBusy||!watch.folder;
 el<HTMLButtonElement>('watch-choose').disabled=!watchReady||watchBusy;
 el<HTMLSelectElement>('watch-interval').value=String(watch.intervalSeconds);
 el<HTMLSelectElement>('watch-interval').disabled=!watchReady||watchBusy;
 el<HTMLButtonElement>('watch-scan').disabled=!watchReady||watchBusy||!watch.enabled;el<HTMLButtonElement>('open-watch-folder').disabled=!watchReady||watchBusy||!watch.folder||!window.go?.main?.Desktop?.OpenWatchFolder;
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
 scheduleWatch(0);
}
let watchTimer=0,nextWatchDue=0;
function scheduleWatch(delay=watch.intervalSeconds*1000,followup=false){
 window.clearTimeout(watchTimer);nextWatchDue=0;
 if(watchReady&&watch.enabled){nextWatchDue=Date.now()+delay;watchTimer=window.setTimeout(()=>{nextWatchDue=0;void pollWatch(followup)},delay);}
}
async function pollWatch(followup=false){
 if(!watchReady||!watch.enabled)return;
 if(openingNotice||workActive()||document.querySelector('dialog[open]')){scheduleWatch();return;}
 watchBusy=true;renderWatch();
 let waiting=0;
 try{await processWatched(async()=>{const result=await bridge()!.ScanWatchFolder();waiting=result.waiting;return result;},watchStatus);}
 finally{watchBusy=false;renderWatch();scheduleWatch(waiting>0&&!followup?3500:watch.intervalSeconds*1000,waiting>0&&!followup);void refreshNotifications();}
}
el('watch-choose').addEventListener('click',()=>void configureWatch(()=>window.go!.main!.Desktop!.ChooseWatchFolder()));
el('watch-enabled').addEventListener('change',()=>{const enabled=el<HTMLInputElement>('watch-enabled').checked;void configureWatch(()=>bridge()!.SaveWatchSettings({...watch,enabled}),enabled);});
el('open-watch-folder').addEventListener('click',async()=>{try{await window.go!.main!.Desktop!.OpenWatchFolder();}catch(err){report(typeof err==='string'?err:err instanceof Error?err.message:'Не удалось открыть выбранную папку','error');}});
el('watch-scan').addEventListener('click',()=>scheduleWatch(0));
el('watch-interval').addEventListener('change',()=>{const intervalSeconds=Number(el<HTMLSelectElement>('watch-interval').value);void configureWatch(()=>bridge()!.SaveWatchSettings({...watch,intervalSeconds}));});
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
  state=await svc.Bootstrap();await loadWatch();scheduleWatch();await refreshCatalog();await refreshDocuments();render();resetDialog.close();report('База очищена. Можно импортировать квитанции заново.','success');
 }catch(err){report(deleted?'База очищена. Перезапустите приложение, чтобы обновить интерфейс.':typeof err==='string'?err:err instanceof Error?err.message:'Не удалось сбросить базу.','error');resetDialog.close();}
 finally{busy=false;resetting=false;resetInput.disabled=false;el<HTMLButtonElement>('reset-cancel').disabled=false;setControls();}
});
async function start() {
 try { const service = bridge(); if (!service) throw new Error('Для работы с базой запустите приложение Home Bills.'); state = await service.Bootstrap(); render(); await initCatalog(bridge,report); await initDocuments(bridge,()=>window.go?.main?.Desktop,report); switchPage(readUI('page')||'overview'); window.runtime?.OnFileDrop?.((_x,_y,paths)=>{if(!busy&&!resetting&&!document.querySelector("dialog[open]"))importDropped(paths)},true); report('Локальное хранилище готово. Подключение к интернету не требуется.','success'); await loadWatch();scheduleWatch(0);window.runtime?.EventsOn?.("homebills:background-tick",()=>{if(nextWatchDue&&Date.now()>=nextWatchDue&&!workActive())scheduleWatch(0);});void refreshNotifications();window.setInterval(()=>void refreshNotifications(),60000); }
 catch (err) { report(typeof err === 'string' ? err : err instanceof Error ? err.message : 'Не удалось открыть хранилище. Перезапустите приложение.','error'); setControls(); }
}
const legacyDialog=el<HTMLDialogElement>('legacy-dialog'),legacyText=el<HTMLInputElement>('legacy-text'),legacySubmit=el<HTMLButtonElement>('legacy-submit');
let cleaning=false;
el('legacy-clean').onclick=()=>{if(workActive())return;legacyText.value='';legacySubmit.disabled=true;legacyDialog.showModal();};
legacyText.oninput=()=>{legacySubmit.disabled=cleaning||legacyText.value!=='УДАЛИТЬ ПРОФИЛИ';};
el('legacy-cancel').onclick=()=>{if(!cleaning)legacyDialog.close();};
legacyDialog.addEventListener('cancel',e=>{if(cleaning)e.preventDefault();});
el<HTMLFormElement>('legacy-form').onsubmit=async e=>{
 e.preventDefault();if(cleaning||workActive()||legacyText.value!=='УДАЛИТЬ ПРОФИЛИ')return;
 cleaning=true;busy=true;legacySubmit.disabled=true;legacyText.disabled=true;el<HTMLButtonElement>('legacy-cancel').disabled=true;
 try{const count=await window.go!.main!.Desktop!.CleanLegacyProfiles(legacyText.value);legacyDialog.close();report(count?'Удалено старых профилей: '+count:'Старых профилей нет.','success');}
 catch(err){legacyDialog.close();report(typeof err==='string'?err:'Не удалось очистить старые профили.','error');}
 finally{cleaning=false;busy=false;legacyText.disabled=false;el<HTMLButtonElement>('legacy-cancel').disabled=false;}
};
const backupDialog=el<HTMLDialogElement>('backup-dialog'),backupConfirm=el<HTMLInputElement>('backup-confirm'),backupSubmit=el<HTMLButtonElement>('backup-submit');
let backing=false;
function backupStatus(s:string){el('backup-status').textContent=s;}
async function backupWork(fn:()=>Promise<void>){
 if(!state||workActive())return;
 busy=true;backing=true;setControls();el<HTMLButtonElement>('backup-save').disabled=true;el<HTMLButtonElement>('backup-restore').disabled=true;backupSubmit.disabled=true;backupConfirm.disabled=true;el<HTMLButtonElement>('backup-cancel').disabled=true;
 try{await fn()}catch(e){backupStatus(typeof e==='string'?e:e instanceof Error?e.message:'Операция не выполнена');}
 finally{busy=false;backing=false;setControls();el<HTMLButtonElement>('backup-save').disabled=false;el<HTMLButtonElement>('backup-restore').disabled=false;backupConfirm.disabled=false;el<HTMLButtonElement>('backup-cancel').disabled=false;backupSubmit.disabled=backupConfirm.value!=='ВОССТАНОВИТЬ';backupDialog.close();}
}
el('backup-save').onclick=()=>void backupWork(async()=>{backupStatus('Создаём согласованную копию…');const ok=await window.go!.main!.Desktop!.SaveBackup();backupStatus(ok?'Резервная копия сохранена.':'Сохранение отменено.');});
el('backup-restore').onclick=async()=>{if(!state||workActive())return;
 busy=true;setControls();el<HTMLButtonElement>('backup-restore').disabled=true;backupStatus('Проверяем выбранную копию…');
 try{const p=await window.go!.main!.Desktop!.PreviewTransfer();if(!p){backupStatus('Выбор отменён.');return;}
 el('transfer-preview').textContent='Схема '+p.schema+' · объектов: '+p.properties+' · ЛС: '+p.accounts+' · PDF: '+p.documents+' · записей платежей: '+p.payments+' · чеков: '+p.receipts+' · PDF с показаниями: '+p.meters+'.';
 backupConfirm.value='';backupSubmit.disabled=true;backupStatus('Копия проверена. Ожидается подтверждение.');backupDialog.showModal();
 }catch(e){backupStatus(typeof e==='string'?e:'Не удалось проверить копию.');}finally{busy=false;setControls();el<HTMLButtonElement>('backup-restore').disabled=false;}
};
backupConfirm.oninput=()=>{backupSubmit.disabled=backing||backupConfirm.value!=='ВОССТАНОВИТЬ';};
el('backup-cancel').onclick=()=>{if(!backing)backupDialog.close();};backupDialog.addEventListener('cancel',e=>{if(backing)e.preventDefault()});
el<HTMLFormElement>('backup-form').onsubmit=e=>{e.preventDefault();if(backupConfirm.value!=='ВОССТАНОВИТЬ')return;void backupWork(async()=>{backupStatus('Проверяем и восстанавливаем копию…');const safety=await window.go!.main!.Desktop!.RestoreTransfer(backupConfirm.value);if(!safety){backupStatus('Восстановление отменено.');return;}clearImportReport();state=await bridge()!.Bootstrap();await loadWatch();scheduleWatch();await refreshCatalog();await refreshDocuments();render();void refreshNotifications();backupStatus('База восстановлена. Автоимпорт выключен. Страховочная копия: '+safety);});};
let bg:BackgroundSettings|undefined;
const bgKeys=['tray','autostart','notifications','backup'] as const;
function renderBackground(){for(const k of bgKeys){const c=el<HTMLInputElement>('bg-'+k);c.disabled=!bg;c.checked=bg?.[k]??false;}el<HTMLButtonElement>('bg-save').disabled=!bg;if(bg)el('bg-status').textContent=bg.status|| (bg.trayAvailable?'Значок Windows доступен.':'Значок Windows пока недоступен.');}
async function loadBackground(){try{bg=await window.go?.main?.Desktop?.GetBackgroundSettings();}catch{bg=undefined;}renderBackground();}
el('bg-save').onclick=async()=>{if(!bg||workActive())return;const p={...bg};for(const k of bgKeys)p[k]=el<HTMLInputElement>('bg-'+k).checked;try{bg=await window.go!.main!.Desktop!.SaveBackgroundSettings(p);renderBackground();el('bg-status').textContent='Настройки сохранены. '+(bg.status||'');}catch{await loadBackground();el('bg-status').textContent='Не удалось сохранить все настройки. Показано фактическое состояние.';}};
el('check-integrity').onclick=async()=>{if(workActive()||!bridge())return;busy=true;setControls();const b=el<HTMLButtonElement>('check-integrity');b.disabled=true;el('integrity-status').textContent='Проверяем SQLite…';try{await bridge()!.CheckIntegrity();el('integrity-status').textContent='Целостность SQLite и связей подтверждена.';}catch{el('integrity-status').textContent='Проверка не пройдена или прервана. Не сбрасывайте базу; сохраните существующие копии.';}finally{busy=false;b.disabled=false;setControls();}};
initMeters(bridge,workActive);
initAnalytics(bridge,f=>window.go!.main!.Desktop!.ExportAnalytics(f));
initNotifications(bridge,report,target=>void openNotice(target));
void start();
export {};

const updateCheck=el<HTMLButtonElement>('update-check'),updateDownload=el<HTMLButtonElement>('update-download');
const updateFolder=el<HTMLButtonElement>('update-folder'),updateCancel=el<HTMLButtonElement>('update-cancel'),updateOpen=el<HTMLButtonElement>('update-open'),updateInstall=el<HTMLButtonElement>('update-install');
const updateBar=el<HTMLProgressElement>('update-progress');
let updateBusy=false, chosenUpdateFolder='', offerSize=0;
const updateAPI=()=>window.go!.main!.Desktop!;
const updateError=(err:unknown)=>typeof err==='string'?err:err instanceof Error?err.message:'Операция не выполнена. Повторите попытку.';
const updateStatus=(s:string)=>{if(el('update-status').textContent!==s)el('update-status').textContent=s;};
const bytes=(n:number)=>n>=1048576?(n/1048576).toFixed(2)+' МиБ':(n/1024).toFixed(1)+' КиБ';
function showUpdatePaths(){el('update-path').textContent=chosenUpdateFolder?'Папка сохранения: '+chosenUpdateFolder:'Выберите локальную папку.';el('update-bytes').textContent=offerSize?'Размер установщика: '+bytes(offerSize):'';}
function renderUpdate(p:import('./documents.js').UpdateProgress){
 if(!p.stage)return;
 updateStatus(p.message); if(p.path)el('update-path').textContent='Установщик: '+p.path;
 el('update-backup').textContent=p.backup?'Страховочная копия: '+p.backup:'';
 updateBar.hidden=!p.running&&!p.ready;
 if(p.total>0){updateBar.max=p.total;updateBar.value=Math.min(p.done,p.total);}else updateBar.removeAttribute('value');
 el('update-bytes').textContent=p.total>0?bytes(p.done)+' / '+bytes(p.total)+' · '+Math.floor(Math.min(100,p.done/p.total*100))+'%'+(p.speed?' · '+bytes(p.speed)+'/с':''):'';
 updateOpen.hidden=!p.path||p.running;
 updateInstall.hidden=!p.ready||p.running;
 updateCancel.hidden=!p.running;
 updateDownload.textContent=p.stage==='error'||p.stage==='cancelled'?'Повторить загрузку':'Скачать установщик с проверкой SHA-256';
}
updateCheck.onclick=async()=>{if(updateBusy||!state)return;updateBusy=true;updateCheck.disabled=true;updateDownload.hidden=true;el('update-panel').hidden=true;updateStatus('Проверяем опубликованный релиз GitHub…');
try{const offer=await updateAPI().CheckUpdate();updateStatus((offer.available?'Версия '+offer.version+'. ':'')+offer.message);updateDownload.hidden=!offer.downloadable;
 if(offer.downloadable){offerSize=offer.size;let initial='';try{initial=localStorage.getItem('homebills-update-folder')||'';}catch{}chosenUpdateFolder=await updateAPI().UpdateFolder(initial);el('update-panel').hidden=false;updateBar.hidden=true;updateOpen.hidden=true;updateInstall.hidden=true;updateCancel.hidden=true;el('update-backup').textContent='';updateDownload.textContent='Скачать установщик с проверкой SHA-256';showUpdatePaths();}
}catch(err){updateStatus(updateError(err));}finally{updateBusy=false;updateCheck.disabled=false;}};
updateFolder.onclick=async()=>{if(updateBusy)return;try{const p=await updateAPI().ChooseUpdateFolder(chosenUpdateFolder);if(p){chosenUpdateFolder=p;try{localStorage.setItem('homebills-update-folder',p);}catch{}showUpdatePaths();}}catch(e){updateStatus(updateError(e));}};
updateCancel.onclick=async()=>{updateCancel.disabled=true;try{await updateAPI().CancelUpdate();updateStatus('Отменяем операцию…');}catch(e){updateStatus(updateError(e));}};
updateOpen.onclick=async()=>{try{await updateAPI().OpenUpdateFolder();}catch(e){updateStatus(updateError(e));}};
updateInstall.onclick=async()=>{if(updateBusy)return;try{await updateAPI().InstallUpdate();updateStatus('Установщик запущен. При необходимости завершите Home Bills через трей.');}catch(e){updateStatus(updateError(e));}};
updateDownload.onclick=async()=>{if(updateBusy||workActive())return;if(!chosenUpdateFolder){updateStatus('Сначала выберите папку сохранения.');return;}updateBusy=true;busy=true;setControls();updateCheck.disabled=true;updateDownload.disabled=true;updateFolder.disabled=true;updateCancel.disabled=false;updateOpen.hidden=true;updateInstall.hidden=true;updateStatus('Подготовка…');
 let active=true;let timer:number|undefined;
 const poll=async()=>{try{const p=await updateAPI().GetUpdateProgress();if(active)renderUpdate(p);}catch{}if(active)timer=window.setTimeout(poll,400);};
 try{const task=updateAPI().DownloadUpdate(chosenUpdateFolder);timer=window.setTimeout(poll,150);await task;}catch(err){updateStatus(updateError(err));}finally{active=false;window.clearTimeout(timer);try{renderUpdate(await updateAPI().GetUpdateProgress());}catch{}updateBusy=false;busy=false;setControls();updateCheck.disabled=false;updateDownload.disabled=false;updateFolder.disabled=false;updateCancel.hidden=true;}};
