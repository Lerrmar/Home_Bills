import {initDocuments,refreshDocuments,refreshOverview,importDropped,type DocumentService,type DesktopService} from "./documents.js";
import {initCatalog, refreshCatalog, type CatalogService} from "./catalog.js";
type Theme = 'system' | 'light' | 'dark';
type Preferences = { theme: Theme; period: string };
type AppState = { version: string; schemaVersion: number; preferences: Preferences; currentPeriod: string };
type Service = CatalogService & DocumentService & { Bootstrap(): Promise<AppState>; SavePreferences(p: Preferences): Promise<Preferences> };
declare global { interface Window { go?: { app?: { Service?: Service }; main?: { Desktop?: DesktopService } } ; runtime?: {OnFileDrop?(callback:(x:number,y:number,paths:string[])=>void,useDropTarget:boolean):void} } }
const el = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
const period = el<HTMLInputElement>('period');
const themeGroup = el<HTMLFieldSetElement>('theme-group');
const reset = el<HTMLButtonElement>('reset-period');
const status = el<HTMLDivElement>('status');
let state: AppState | undefined;
let busy = false;
function report(message: string, type = '') { status.textContent = message; status.className = ['status',type].filter(Boolean).join(' '); }
function setControls() { const disabled = busy || !state; period.disabled = disabled; themeGroup.disabled = disabled; reset.disabled = disabled; }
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
 if (!['overview','settings','catalog','documents','payments'].includes(page)) return;
 for (const id of ['overview','settings','catalog','documents','payments']) el(id).hidden = id !== page;
 if(page==='catalog')void refreshCatalog().catch(()=>report('Не удалось обновить справочник','error'));
 if(page==='documents'||page==='overview'||page==='payments')void refreshDocuments().catch(()=>report('Не удалось обновить архив','error'));
 el('page-title').textContent = page === 'overview' ? 'Обзор' : page === 'catalog' ? 'Объекты и счета' : page === 'documents' ? 'Квитанции' : page === 'payments' ? 'Платежи' : 'Настройки';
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
el('overview-import').addEventListener('click',()=>switchPage('documents'));
async function start() {
 try { const service = bridge(); if (!service) throw new Error('Для работы с базой запустите приложение Home Bills.'); state = await service.Bootstrap(); render(); await initCatalog(bridge,report); await initDocuments(bridge,()=>window.go?.main?.Desktop,report); window.runtime?.OnFileDrop?.((_x,_y,paths)=>importDropped(paths),true); report('Локальное хранилище готово. Подключение к интернету не требуется.','success'); }
 catch (err) { report(typeof err === 'string' ? err : err instanceof Error ? err.message : 'Не удалось открыть хранилище. Перезапустите приложение.','error'); setControls(); }
}
void start();
export {};
