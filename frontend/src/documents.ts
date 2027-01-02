import {GroupList} from './group-list.js';
import {groupRows,monthGroup,orderMonths} from './group-model.js';
import {kittenState,completedImport,type KitMood} from './appearance.js';
import {archiveFilter,coverage,normalize,validPeriod,type ArchiveEntry} from './archive-model.js';
import {readUI,writeUI,restoreFields,saveFields,resetUI} from './ui-state.js';
import type {NoticeTarget} from './notifications.js';
import {extractPDF,type QRInput} from './extract.js';
import {refreshCatalog,createFromReview,type Catalog,type CatalogService} from './catalog.js';
import type {PDFDocumentProxy, PDFDocumentLoadingTask, RenderTask} from 'pdfjs-dist';
type Recognition={status:string;provider:string;account:string;period:string;amount:number|null;accrued:number|null};
type PaymentQR={format:string;page:number;fields:Record<string,string>;raw?:string;hasRaw?:boolean;provider:string;account:string;period:string;amount:number|null;issues:string[]};
type QRAnalysis={status:string;codes:PaymentQR[];warnings:string[];suggestion:Recognition};
type DocumentRow={id:number;sha256:string;originalName:string;size:number;importedAt:string;source:string;propertyId:number|null;accountId:number|null;period:string;active:boolean;recognition:Recognition;qr:QRAnalysis;amount:number|null;accrued:number|null;confirmed:boolean;preferred:boolean;confirmationSource:string;autoStatus:string;detectedAddress:string};
type Payment={id:number;documentId:number;accountId:number;period:string;amount:number;paidOn:string;reference:string;note:string;createdAt:string;voidedAt:string;voidReason:string;receiptName:string;receiptSize:number};
type PaymentInput={documentId:number;amount:number;paidOn:string;reference:string;note:string;allowDuplicate:boolean;allowExcess:boolean};
type Receipt={name:string;mime:string;data:string};
export type WatchSettings={folder:string;enabled:boolean;intervalSeconds:number};
export type Report={items:{name:string;status:string;message:string;documentId:number}[];added:number;duplicates:number;failed:number;truncated:boolean};
export type DocumentService={
 FinishWatchNames():Promise<string>;
 GetBillingSnapshot():Promise<{documents:DocumentRow[];catalog:Catalog;payments:Payment[]}>;
 GetDocumentQR(id:number):Promise<QRAnalysis>;
 RecognizeDocumentBundle(id:number,text:string,meterText:string,status:string,codes:QRInput[],retry:boolean):Promise<void>;
 PaymentQRImage(id:number):Promise<string>;
 GetPayments():Promise<Payment[]>;
 AddPayment(p:PaymentInput):Promise<number>;
 VoidPayment(id:number,reason:string):Promise<void>;
 ReadReceipt(id:number):Promise<Receipt>;
 ImportPaths(paths:string[]):Promise<Report>;
 PreviewDocument(id:number):Promise<string>;
 LinkDocument(link:{id:number;propertyId:number|null;accountId:number|null;period:string;amount:number|null;accrued:number|null;confirmed:boolean;preferred:boolean}):Promise<void>;
 DecodeQRImage(png:string):Promise<string[]>;
 RecognizeMeters(id:number,text:string):Promise<void>;
 SetDocumentActive(id:number,active:boolean):Promise<void>;
};
export type BackgroundSettings={tray:boolean;autostart:boolean;notifications:boolean;backup:boolean;status:string;trayAvailable:boolean};
export type TransferPreview={schema:number;properties:number;accounts:number;documents:number;payments:number;receipts:number;meters:number};
export type UpdateProgress={stage:string;message:string;path:string;backup:string;done:number;total:number;speed:number;running:boolean;ready:boolean};
export type UpdateOffer={size:number;version:string;available:boolean;downloadable:boolean;message:string};
export type DesktopService={OpenDeveloperSupport():Promise<void>;PreviewTransfer():Promise<TransferPreview|null>;RestoreTransfer(confirmation:string):Promise<string>;CheckUpdate():Promise<UpdateOffer>;DownloadUpdate(folder:string):Promise<string>;UpdateFolder(initial:string):Promise<string>;ChooseUpdateFolder(initial:string):Promise<string>;GetUpdateProgress():Promise<UpdateProgress>;CancelUpdate():Promise<void>;OpenUpdateFolder():Promise<void>;InstallUpdate():Promise<void>;GetBackgroundSettings():Promise<BackgroundSettings>;SaveBackgroundSettings(p:BackgroundSettings):Promise<BackgroundSettings>;ExportAnalytics(f:import("./analytics.js").Filter):Promise<boolean>;SaveBackup():Promise<boolean>;RestoreBackup(confirmation:string):Promise<string>;OpenWatchFolder():Promise<void>;ChooseWatchFolder():Promise<WatchSettings>;ChoosePDFs():Promise<Report>;ChooseFolder():Promise<Report>;ExportPDF(id:number):Promise<boolean>;ChooseReceipt(id:number):Promise<boolean>;ExportReceipt(id:number):Promise<boolean>};
const el=<T extends HTMLElement>(id:string)=>document.getElementById(id) as T;
const node=<K extends keyof HTMLElementTagNameMap>(tag:K,text='',cls='')=>{const n=document.createElement(tag);n.textContent=text;if(cls)n.className=cls;return n;};
const message=(err:unknown)=>typeof err==='string'?err:err instanceof Error?err.message:'Операция не выполнена';
const pdfDialog=el<HTMLDialogElement>('pdf-dialog');
const linkDialog=el<HTMLDialogElement>('link-dialog');
const canvas=el<HTMLCanvasElement>('pdf-canvas');
let getService:()=> (DocumentService & CatalogService)|undefined;
let getDesktop:()=>DesktopService|undefined;
let reportStatus:(s:string,type?:string)=>void;
let documents:DocumentRow[]=[];
let payments:Payment[]=[];
let paymentTarget:DocumentRow|undefined,voidTarget:Payment|undefined,receiptPreview:number|null=null;
const paymentDialog=el<HTMLDialogElement>('payment-dialog'),voidDialog=el<HTMLDialogElement>('void-payment-dialog');
const receiptImage=el<HTMLImageElement>('receipt-image');
let catalog:Catalog={properties:[],providers:[],accounts:[]};
let ready=false,busy=false,refreshID=0,dirty=true,catalogEpoch=0;
let annualPage=0;
const archiveGroups=new GroupList<DocumentRow>('archive'),scopedGroups=new GroupList<DocumentRow>('scoped',false),paymentGroups=new GroupList<Payment>('payments');
let annualScope:{accountId:number;period:string}|null=null;
let archiveEntries:ArchiveEntry[]=[];
let restorePending=true;
const archiveFields=['document-filter','document-provider','document-account','document-year','document-month','document-status','document-sort','hidden-docs','unlinked-only'] as const;
const annualFields=['annual-year','annual-property','annual-provider','annual-archived'] as const;
const savedFields=[...archiveFields,...annualFields,'overview-property','overview-provider','payment-property','payment-provider','payment-period-filter','payment-show-void','payment-group-by'] as const;
const val=(id:string)=>el<HTMLInputElement|HTMLSelectElement>(id).value;
const check=(id:string)=>el<HTMLInputElement>(id).checked;
const currentMonth=()=>{const t=new Date();return t.getFullYear()+'-'+String(t.getMonth()+1).padStart(2,'0');};
const months=['Янв','Фев','Мар','Апр','Май','Июн','Июл','Авг','Сен','Окт','Ноя','Дек'];
function resetArchiveFilters(){
 for(const id of archiveFields){const n=el<HTMLInputElement|HTMLSelectElement>(id);if(n instanceof HTMLInputElement&&n.type==='checkbox')n.checked=false;else if(n instanceof HTMLSelectElement)n.selectedIndex=0;else n.value='';}
 el<HTMLInputElement>('document-search').value='';archiveGroups.resetPage();scopedGroups.resetPage();archiveTarget=null;annualScope=null;saveFields(archiveFields);
}

let overviewTarget:Extract<NoticeTarget,{page:'overview'}>|null=null;
let archiveTarget:Extract<NoticeTarget,{page:'documents'}>|null=null;
let modelRevision=0,lastOverview='',renderedBusy=false;
const openedRows=new Set<string>();
const rowKey=(row:HTMLElement,id:string)=>{row.dataset.rowKey=id;row.tabIndex=-1;return row;};
function preserveRows(root:HTMLElement,fn:()=>void){
 const rows=()=>Array.from(root.querySelectorAll<HTMLElement>('[data-row-key]'));
 const focused=document.activeElement instanceof HTMLElement&&root.contains(document.activeElement)?document.activeElement:null;
 const focusRow=focused?.closest<HTMLElement>('[data-row-key]')?.dataset.rowKey;
 const focusLabel=focused?.matches('button,summary')?(focused.textContent?.trim()||focused.getAttribute('title')||''):null;
 for(const r of rows()){
  const details=r.querySelector('details');
  if(details){if(details.open)openedRows.add(r.dataset.rowKey!);else openedRows.delete(r.dataset.rowKey!);}
 }
 fn();
 for(const r of rows()){
  const details=r.querySelector('details');if(details)details.open=openedRows.has(r.dataset.rowKey!);
 }
 if(focusRow){
  const row=rows().find(r=>r.dataset.rowKey===focusRow);
  const target=row&&Array.from(row.querySelectorAll<HTMLElement>('button:not(:disabled),summary')).find(b=>(b.textContent?.trim()||b.getAttribute('title')||'')===focusLabel&&b.getClientRects().length);
  (target??row??root).focus({preventScroll:true});
 }
}
export function clearOverviewTarget(){overviewTarget=null;lastOverview='';}
export function setNoticeTarget(target:NoticeTarget){
 if(target.page==='overview'){overviewTarget=target;lastOverview='';renderOverview();}
 else{annualScope=null;archiveTarget=target;scopedGroups.reset();renderArchive();}
}
const docsByID=new Map<number,DocumentRow>();
const docsByKey=new Map<string,DocumentRow[]>();
const paidByKey=new Map<string,number>();
const propsByID=new Map<number,Catalog['properties'][number]>();
const accountsByID=new Map<number,Catalog['accounts'][number]>();
const providersByID=new Map<number,Catalog['providers'][number]>();
const providersByCode=new Map<string,Catalog['providers'][number]>();
const key=(id:number|null,period:string)=>id+':'+period;
function reindex(){
 for(const m of [docsByID,docsByKey,paidByKey,propsByID,accountsByID,providersByID,providersByCode])m.clear();
 for(const p of catalog.properties)propsByID.set(p.id,p);
 for(const a of catalog.accounts)accountsByID.set(a.id,a);
 for(const v of catalog.providers){providersByID.set(v.id,v);providersByCode.set(v.code,v);}
 for(const d of documents){docsByID.set(d.id,d);if(d.active&&d.accountId!==null&&d.period){const k=key(d.accountId,d.period);let items=docsByKey.get(k);if(!items){items=[];docsByKey.set(k,items);}items.push(d);}}
 for(const p of payments)if(!p.voidedAt){const k=key(p.accountId,p.period);paidByKey.set(k,(paidByKey.get(k)??0)+p.amount);}
 archiveEntries=documents.map(d=>{
  const a=account(d.accountId),p=prop(d.propertyId),v=provider(effectiveProvider(d)),r=draft(d);
  const period=d.period||r.period||'';
  return {id:d.id,accountId:d.accountId,propertyId:d.propertyId,providerId:v?.id??null,period:validPeriod(period)?period:'',linkedPeriod:d.period,active:d.active,chosen:chosenDocument(d),confirmed:d.confirmed,amount:d.amount,accrued:d.confirmed?d.accrued:r.accrued,paid:paidFor(d.accountId,d.period),importedAt:d.importedAt,provider:v?.name??'',search:normalize([d.originalName,p?.name,p?.address,...(p?.aliases??[]),d.detectedAddress,a?.number,a?.label,a?.namespace,r.account,r.provider,v?.name,period].filter(Boolean).join(' '))};
 });

}

let current:DocumentRow|undefined;
let generation=0, loading:PDFDocumentLoadingTask|undefined, pdf:PDFDocumentProxy|undefined, rendering:RenderTask|undefined;
let pageNumber=1, zoom=false;
let previewBusy=false;
let library:typeof import('pdfjs-dist')|undefined;

function action(label:string,fn:()=>void,primary=false){
 const b=node('button',label,primary?'action':'secondary');b.type='button';b.disabled=busy||!ready;b.addEventListener('click',fn);return b;
}
const prop=(id:number|null)=>id===null?undefined:propsByID.get(id);
const account=(id:number|null)=>id===null?undefined:accountsByID.get(id);
const provider=(id:number|null)=>id===null?undefined:providersByID.get(id);
const draft=(d:DocumentRow)=>d.qr?.status==='pending'?d.recognition:(d.qr?.suggestion??d.recognition);
const qrStatus=(d:DocumentRow)=>d.confirmationSource==='automatic_zero'&&d.qr?.status==='not_found'?'QR для нулевого итога не найден; баланс сверен по тексту':({pending:'QR ещё не проверен',found:'QR найдено: '+(d.qr?.codes?.length??0),not_found:'QR не найден',partial:'QR: неполное сканирование',error:'QR: ошибка сканирования'}[d.qr?.status]??'QR неизвестен');
function qrWarnings(d:DocumentRow):string[]{
 const warnings=[...(d.qr?.warnings??[])];if(!d.confirmed)return warnings;
 const a=account(d.accountId);
 for(const q of d.qr?.codes??[]){if(q.format!=='ST00012')continue;
  if((q.account&&a&&q.account!==a.number)||(q.provider&&a&&q.provider!==provider(a.providerId)?.code)||(q.period&&d.period!==q.period)||(q.amount!==null&&d.amount!==q.amount)){
   warnings.push('QR отличается от подтверждённых полей — проверьте оригинал');break;
  }
 }
 return warnings;
}
const fmt=(n:number|null)=>n===null?'—':(n/100).toLocaleString('ru-RU',{style:'currency',currency:'RUB'});
const paidFor=(accountId:number|null,period:string)=>paidByKey.get(key(accountId,period))??0;
const remainingFor=(d:DocumentRow)=>Math.max(0,(d.amount??0)-paidFor(d.accountId,d.period));
const excessFor=(d:DocumentRow)=>Math.max(0,paidFor(d.accountId,d.period)-Math.max(0,d.amount??0));
function statusFor(d:DocumentRow){
 const paid=paidFor(d.accountId,d.period),due=d.amount??0,remaining=remainingFor(d);
 const text=due<=0?(paid?'Нет суммы к оплате · внесено '+fmt(paid):'Нет суммы к оплате'):paid===0?'Не отмечено':remaining?'Частично отмечено':paid>due?'Отмечено с переплатой':'Отмечено как оплачено';
 const cls=due<=0||paid===0?'unpaid':remaining?'partial':paid>due?'excess':'';
 return {text,cls,paid,remaining};
}
const chosenDocument=(d:DocumentRow)=>{
 if(!d.active||!d.confirmed||d.accountId===null||!d.period||d.amount===null)return false;
 const group=docsByKey.get(key(d.accountId,d.period))??[];
 return group.length===1||d.preferred;
};
const moneyInput=(n:number|null)=>n===null?'':(n/100).toFixed(2).replace('.',',');
function readMoney(id:string):number|null{
 const raw=el<HTMLInputElement>(id).value.trim().replace(/[ \u00a0\u202f]/g,'').replace(',','.');
 if(!raw)return null;if(!/^-?\d{1,10}(?:\.\d{1,2})?$/.test(raw))throw new Error('Введите сумму в рублях, не более двух знаков после запятой.');
 const neg=raw.startsWith('-'),[whole,frac='']=raw.replace('-','').split('.');return (neg?-1:1)*(Number(whole)*100+Number(frac.padEnd(2,'0')));
}
const effectiveProvider=(d:DocumentRow)=>account(d.accountId)?.providerId??providersByCode.get(draft(d).provider)?.id??null;
function options(id:string,items:{id:number;name:string}[],all:string){
 const s=el<HTMLSelectElement>(id),old=s.value;s.replaceChildren(new Option(all,''));for(const x of items)s.add(new Option(x.name,String(x.id)));if([...s.options].some(o=>o.value===old))s.value=old;else if(old)writeUI(id,'');
}
const needsScan=(d:DocumentRow)=>d.recognition.status==='pending'||d.qr?.status==='pending'||(d.qr?.codes??[]).some(c=>c.format==='ST00012'&&!c.raw&&!c.hasRaw)||(!d.accountId&&!d.autoStatus);
function renderPaymentQR(d:DocumentRow,slot:HTMLElement){
 if(!chosenDocument(d)||!d.amount||d.amount<=0||qrWarnings(d).length)return;
 const st=statusFor(d);
 if(st.paid>0){slot.append(node('small',st.remaining?'QR скрыт: он содержит полную сумму, не остаток.':'QR скрыт: оплата уже отмечена.','muted'));return;}
 if((d.qr?.codes??[]).some(c=>c.format==='ST00012'&&!c.raw&&!c.hasRaw)){slot.append(node('small','Повторно распознайте PDF для показа QR.','muted'));return;}
 slot.textContent='Готовим QR…';
 void getService()!.PaymentQRImage(d.id).then(raw=>{
  if(!slot.isConnected)return;slot.replaceChildren();
  if(!raw){slot.append(node('small','QR недоступен — проверьте оригинал.','muted'));return;}
  const img=node('img');img.src='data:image/png;base64,'+raw;img.alt='QR из PDF, полная сумма '+fmt(d.amount);img.className='payment-qr-image';
  const button=node('button','','qr-open');button.type='button';button.title='Увеличить QR';button.append(img);button.addEventListener('click',()=>{el<HTMLImageElement>('large-qr').src=img.src;el('large-qr-details').textContent=(prop(d.propertyId)?.name??'Объект')+' · '+fmt(d.amount);el<HTMLDialogElement>('qr-dialog').showModal();});slot.append(button,node('small','QR из PDF · '+fmt(d.amount),'muted'));
 }).catch(()=>{if(slot.isConnected)slot.textContent='Не удалось отобразить QR. Откройте PDF.';});
}
const billMoney=(n:number)=> (n/100).toLocaleString('ru-RU',{style:'currency',currency:'RUB',minimumFractionDigits:n%100?2:0});
let processing=false;
function setKitten(mood:KitMood,text:string){
 const cat=el('kitten'),caption=el('kit-message');
 if(cat.dataset.mood!==mood)cat.dataset.mood=mood;
 if(caption.textContent!==text)caption.textContent=text;
}
function showProcessing(done:number,total:number){
 processing=true;
 const box=el('import-progress'),bar=el<HTMLProgressElement>('import-progress-bar');
 box.hidden=false;bar.max=total;bar.value=done;
 el('import-progress-count').textContent=done+' / '+total;
 setKitten('working','Обрабатываю PDF. Результаты появятся после проверки.');
}
function endProcessing(){processing=false;el('import-progress').hidden=true;lastOverview='';}
function renderOverview(){
 const signature=JSON.stringify([modelRevision,ready,busy,el<HTMLInputElement>('period').value,el<HTMLSelectElement>('overview-property').value,el<HTMLSelectElement>('overview-provider').value,overviewTarget]);
 if(signature===lastOverview)return;lastOverview=signature;
 preserveRows(el('overview'),renderOverviewRows);
}
function renderOverviewRows(){
 for(const id of ['review','paid','zero']){el(id+'-rows').replaceChildren();el(id+'-ticket').hidden=true;}
 el('bill-progress').hidden=true;el('bill-progress-text').hidden=true;el('overview-review-all').hidden=true;

 if(!ready){el('overview-remaining-note').textContent='';el('overview-scope').textContent=overviewTarget?'Из уведомления · Не удалось загрузить целевой счёт':'Выборка недоступна';el('overview-clear').hidden=!overviewTarget;el('overview-paid').textContent='—';el('overview-remaining').textContent='—';el('overview-sum').textContent='—';el('overview-missing').textContent='—';el('document-total').textContent='—';el('overview-pending').textContent='Архив недоступен';el('overview-sum-note').textContent='Нет данных';el('overview-rows').replaceChildren();el('overview-warning').textContent='Не удалось загрузить локальную базу.';setKitten('unavailable','Не удалось получить данные. Проверьте локальный архив.');return;}
 const month=el<HTMLInputElement>('period').value,p=el<HTMLSelectElement>('overview-property').value,v=el<HTMLSelectElement>('overview-provider').value;
 const target=overviewTarget;
 const targetAccount=target?account(target.accountId):undefined;
 const scoped=Boolean(p||v||target);
 el('overview-scope').textContent=target
  ? 'Из уведомления: '+(targetAccount?[prop(targetAccount.propertyId)?.name,provider(targetAccount.providerId)?.name,'ЛС '+targetAccount.number,target.period].filter(Boolean).join(' · '):'Счёт недоступен · '+target.period)
  : [p?prop(Number(p))?.name??'Объект не найден':'Все объекты',v?provider(Number(v))?.name??'Поставщик не найден':'Все поставщики'].join(' · ');
 el('overview-clear').hidden=!scoped;
 for(const id of ['overview-property','overview-provider'])el<HTMLSelectElement>(id).disabled=Boolean(target);
 const matches=(propertyId:number|null,providerId:number|null,accountId:number|null)=>target?target.period===month&&accountId===target.accountId:(!p||String(propertyId)===p)&&(!v||String(providerId)===v);
 const active=documents.filter(d=>d.active&&matches(d.propertyId,effectiveProvider(d),d.accountId));
 const docs=active.filter(d=>d.period===month);
 const unresolved=active.filter(d=>!d.period||(!d.accountId&&d.period===month));
 const rows=el('overview-rows');rows.replaceChildren();
 let total=0,known=0,missing=0,pending=0,paidTotal=0,remainingTotal=0,excessTotal=0,unmatchedPaid=0;
 const accounts=catalog.accounts.filter(a=>matches(a.propertyId,a.providerId,a.id)&&(a.active&&prop(a.propertyId)?.active&&provider(a.providerId)?.active||(docsByKey.get(key(a.id,month))?.length??0)>0||paidFor(a.id,month)>0));
 el('bill-filters').querySelector('summary')!.textContent=target?'Фильтры (из уведомления)':p||v?'Фильтры · выбраны':'Фильтры';
 for(const a of accounts.sort((x,y)=>x.providerId-y.providerId)){
  const ds=docsByKey.get(key(a.id,month))??[];
  const chosen=ds.length===1?ds[0]:ds.find(d=>d.preferred);
  const valid=chosen?.confirmed&&chosen.amount!==null;
  if(valid){total+=Math.max(0,chosen!.amount!);known++;remainingTotal+=remainingFor(chosen!);excessTotal+=excessFor(chosen!);}
  else if(ds.length)pending++;else missing++;
  const due=valid?chosen!.amount!:0,paid=paidFor(a.id,month),left=valid?remainingFor(chosen!):0;
  paidTotal+=paid;if(!valid)unmatchedPaid+=paid;
  const group=!valid?'review':due<=0?'zero':left?'overview':'paid';
  const r=rowKey(node('article','','bill '+group),'bill:'+key(a.id,month)),info=node('div','','bill-info'),buttons=node('div','','bill-actions'),qr=node('div','','payment-qr');
  info.append(node('strong',provider(a.providerId)?.name??'Поставщик'),node('div',prop(a.propertyId)?.name??'Объект'),node('small','ЛС '+a.number+(a.label?' · '+a.label:'')));
  if(!valid){info.append(node('div',!ds.length?'Нет квитанции':ds.length>1&&!chosen?'Выберите актуальную версию':'Требуется проверка','attention'));if(ds.length===1&&ds[0].autoStatus)info.append(node('small',ds[0].autoStatus,'qr-warning'));}
  if(paid&&(!valid||paid!==due))info.append(node('div','Внесено '+fmt(paid)+(valid&&excessFor(chosen!)?' · сверх суммы '+fmt(excessFor(chosen!)):'')));
  if(ds.some(d=>qrWarnings(d).length))info.append(node('div','Есть расхождения QR','qr-warning'));
  if(group==='overview')renderPaymentQR(chosen!,qr);
  if(qr.childNodes.length)r.append(qr);
  if(group==='paid')r.append(node('span','✓','paid-check'));
  r.append(info);
  if(valid)r.append(node('strong',billMoney(left||due),'bill-price'));
  if(left)buttons.append(action('Отметить оплату',()=>openPayment(chosen!)));
  if(!valid&&ds.length===1)buttons.append(action('Проверить поля',()=>void openLink(ds[0]),true));
  if(!valid&&ds.length>1)buttons.append(action('Выбрать версию',()=>{archiveTarget=null;annualScope={accountId:a.id,period:month};scopedGroups.reset();document.dispatchEvent(new Event('overview-review'));},true));
  if(ds.length){
   const details=node('details','','bill-more'),body=node('div','','bill-detail');
   details.append(node('summary','Подробнее'));
   if(prop(a.propertyId)?.address)body.append(node('div',prop(a.propertyId)!.address));
   if(valid){
    body.append(node('div','К оплате по PDF '+fmt(due)+' · начислено '+fmt(chosen!.accrued)+' · остаток '+fmt(left)),
     node('div',chosen!.confirmationSource==='automatic'?'Автосверено по тексту и QR':chosen!.confirmationSource==='automatic_zero'?'Автосверено по тексту и балансу (без QR)':'Подтверждено вручную'));
    if(!left)body.append(action('Записать платёж',()=>openPayment(chosen!)));
   }
   body.append(node('div','Автопроверка оплаты не подключена'));
   for(const d of ds)body.append(action(ds.length>1?'PDF №'+d.id:'PDF',()=>void openPreview(d)),...(valid||ds.length>1?[action(ds.length>1?'Проверить №'+d.id:'Проверить',()=>openLink(d))]:[]));
   details.append(body);r.append(details);
  }
  if(buttons.childNodes.length)r.append(buttons);
  const context=[provider(a.providerId)?.name,prop(a.propertyId)?.name,'ЛС '+a.number,month].filter(Boolean).join(' · ');
  for(const b of r.querySelectorAll('button:not(.qr-open),summary'))b.setAttribute('aria-label',(b.textContent??'')+' · '+context);
  if(group!=='overview')el(group+'-ticket').hidden=false;
  el(group+'-rows').append(r);
 }
 if(!rows.childNodes.length){
  const empty=node('div','','list-empty overview-empty');
  empty.append(node('p',target&&!accounts.length?'Целевой счёт недоступен в этом месяце. Снимите выборку, чтобы увидеть остальные счета.':!accounts.length?(scoped?'Нет счетов по выбранным условиям.':'Добавьте PDF, чтобы увидеть счета за месяц. Можно выбрать сразу целую папку.'):'Нет подтверждённых сумм к оплате.'));
  if(!accounts.length&&!scoped&&getDesktop()){empty.append(action('Добавить PDF',()=>document.dispatchEvent(new CustomEvent('overview-import',{detail:false})),true),action('Выбрать папку',()=>document.dispatchEvent(new CustomEvent('overview-import',{detail:true}))));}
  rows.append(empty);
 }
 const globalUnknown=documents.filter(d=>d.active&&(!d.period||(!d.accountId&&d.period===month))).length;
 const incomplete=missing+pending+Math.max(unresolved.length,globalUnknown);
 el('overview-sum').textContent=known?billMoney(total):'—';
 el('overview-paid').textContent=known||paidTotal>0?billMoney(paidTotal):'—';
 el('overview-remaining').textContent=known?billMoney(remainingTotal):'—';
 el('overview-remaining').classList.toggle('long-sum',billMoney(remainingTotal).length>9);
 const progress=el<HTMLProgressElement>('bill-progress');
 if(total>0){progress.hidden=false;progress.value=100*(total-remainingTotal)/total;const label=el('bill-progress-text');label.hidden=false;label.textContent='Отмечено '+Math.round(progress.value)+'% известной суммы';}
 const kit=kittenState({ready,known,missing,pending,unknown:Math.max(unresolved.length,globalUnknown),remaining:remainingTotal,total,scoped});
 if(processing)setKitten('working','Обрабатываю PDF. Результаты появятся после проверки.');else setKitten(kit.mood,kit.text);
 el('overview-review-all').hidden=!documents.some(d=>d.active&&!d.confirmed);
 el<HTMLButtonElement>('overview-review-all').disabled=busy;
 el('overview-remaining-note').textContent=[incomplete?'Неполные данные':'',excessTotal?'Сверх сумм PDF '+fmt(excessTotal):'',unmatchedPaid?'Оплаты без подтверждённой суммы '+fmt(unmatchedPaid):''].filter(Boolean).join(' · ');
 el('overview-sum-note').textContent=(incomplete?'Неполная сумма · ':'')+'Подтверждённых ЛС: '+known;
 el('overview-missing').textContent=String(missing);
 el('document-total').textContent=String(docs.length);
 el('overview-pending').textContent='ЛС требуют проверки: '+pending;
 // Unclassified files can matter to any filtered selection; report global unknowns separately.
 el('overview-warning').textContent=(globalUnknown?'В архиве есть PDF без ЛС или периода: '+globalUnknown+'. Они не включены в итог. ':'')+'Учёт только выбранного месяца. Сумма к оплате по PDF может включать прошлый долг и перерасчёт. Остаток после ручных записей не подтверждён поставщиком.';
}
function years(){
 const current=Number(currentMonth().slice(0,4));const ys=[...new Set([...Array.from({length:5},(_,i)=>String(current-i)),...archiveEntries.map(d=>d.period.slice(0,4)).filter(Boolean)])].sort().reverse();
 for(const id of ['document-year','annual-year']){const n=el<HTMLSelectElement>(id),old=n.value;n.replaceChildren();if(id==='document-year')n.add(new Option('Все годы',''));for(const y of ys)n.add(new Option(y,y));if([...n.options].some(o=>o.value===old))n.value=old;else if(id==='annual-year'){const actual=archiveEntries.map(d=>d.period.slice(0,4)).filter(Boolean).sort().pop();n.value=actual||currentMonth().slice(0,4);}}
}
function renderAnnual(){
 if(!el<HTMLDetailsElement>('annual-panel').open)return;
 if(!ready){el('annual-head').replaceChildren();el('annual-rows').replaceChildren();el('annual-pager').hidden=true;el('annual-note').textContent='Архив недоступен. Повторите открытие раздела.';return;}
 const focusKey=(document.activeElement as HTMLElement|null)?.dataset?.annualKey;
 const year=val('annual-year'),p=val('annual-property'),v=val('annual-provider');
 const historic=new Set(archiveEntries.filter(d=>d.active&&d.linkedPeriod.slice(0,4)===year).map(d=>d.accountId));
 const accounts=catalog.accounts.filter(a=>(!p||String(a.propertyId)===p)&&(!v||String(a.providerId)===v)&&(check('annual-archived')||historic.has(a.id)||a.active&&prop(a.propertyId)?.active&&provider(a.providerId)?.active));
 const limit=25;annualPage=Math.min(annualPage,Math.max(0,Math.ceil(accounts.length/limit)-1));
 const selected=accounts.slice(annualPage*limit,(annualPage+1)*limit);
 const result=coverage(archiveEntries,selected.map(a=>a.id),year,currentMonth());
 const head=node('tr');const heading=node('th','Объект / поставщик / ЛС');heading.scope='col';head.append(heading);for(const m of months){const th=node('th',m);th.scope='col';head.append(th);}el('annual-head').replaceChildren(head);
 const body=el('annual-rows');body.replaceChildren();
 for(const entry of result){
  const a=account(entry.id)!;const row=node('tr'),label=node('th',prop(a.propertyId)?.name??'Объект');label.scope='row';label.append(node('small',[(provider(a.providerId)?.name??'Поставщик'),'ЛС '+a.number,a.namespace,a.label].filter(Boolean).join(' · ')));row.append(label);
  for(const c of entry.cells){const td=node('td'),names={present:'Есть PDF',review:'На проверку',absent:'Нет PDF',future:'Будущий период'},symbols={present:'✓',review:'!',absent:'○',future:'—'};const b=node('button',symbols[c.status]+(c.count>1?' '+c.count:''),c.status);b.type='button';b.dataset.annualKey=entry.id+':'+c.period;b.title=names[c.status]+' · '+c.period+' · '+c.count+' PDF';b.setAttribute('aria-label',label.textContent+' · '+b.title);b.onclick=()=>{archiveTarget=null;annualScope={accountId:entry.id,period:c.period};scopedGroups.reset();renderArchive();el('archive-heading').scrollIntoView({block:'start'});el('archive-heading').focus({preventScroll:true});};td.append(b);row.append(td);}
  body.append(row);
 }
 if(focusKey)Array.from(body.querySelectorAll<HTMLButtonElement>('button')).find(b=>b.dataset.annualKey===focusKey)?.focus({preventScroll:true});
 el('annual-pager').hidden=accounts.length<=limit;
 el('annual-page-label').textContent=accounts.length?String(annualPage*limit+1)+'–'+Math.min((annualPage+1)*limit,accounts.length)+' из '+accounts.length:'';
 el<HTMLButtonElement>('annual-prev').disabled=annualPage===0;
 el<HTMLButtonElement>('annual-next').disabled=(annualPage+1)*limit>=accounts.length;
 el('annual-note').textContent=accounts.length?'Скрытые PDF не учитываются. Архивные ЛС с PDF за этот год включены. Черновики без точно привязанного ЛС и периода видны только в архиве.':'Нет лицевых счетов по выбранным условиям.';
}
function render(){
 renderedBusy=busy;
 el<HTMLButtonElement>('import-files').disabled=!ready||busy||!getDesktop();
 el<HTMLButtonElement>('import-folder').disabled=!ready||busy||!getDesktop();
 const sel=el<HTMLSelectElement>('document-filter'),saved=sel.value;
 sel.replaceChildren(new Option('Все объекты',''));
 for(const p of catalog.properties)sel.add(new Option(p.name+(p.active?'':' (архив)'),String(p.id)));
 if([...sel.options].some(o=>o.value===saved))sel.value=saved;else if(saved)writeUI('document-filter','');
 const active=documents.filter(d=>d.active);
 options('overview-property',catalog.properties,'Все объекты');
 options('overview-provider',catalog.providers,'Все поставщики');
 options('document-provider',catalog.providers,'Все поставщики');
 options('document-account',catalog.accounts.map(a=>({id:a.id,name:[prop(a.propertyId)?.name,provider(a.providerId)?.name,a.number,a.namespace,a.label].filter(Boolean).join(' · ')})),'Все счета');
 options('annual-property',catalog.properties,'Все объекты');options('annual-provider',catalog.providers,'Все поставщики');
 options('payment-property',catalog.properties,'Все объекты');options('payment-provider',catalog.providers,'Все поставщики');
 years();
 if(restorePending&&ready){restoreFields(savedFields);el<HTMLDetailsElement>('annual-panel').open=readUI('annual-open')==='1';restorePending=false;}

 el<HTMLButtonElement>('recognize-all').disabled=!ready||busy||!active.some(needsScan);
 el<HTMLButtonElement>('retry-drafts').disabled=!ready||busy||!active.some(d=>!d.confirmed);
 if(!el('overview').hidden)renderOverview();
 if(!el('payments').hidden)renderPayments();
 if(!el('documents').hidden){renderAnnual();renderArchive();}
}
function renderArchive(){
 preserveRows(el('document-list'),renderArchiveRows);
}
function renderArchiveRows(){
 const target=archiveTarget,scope=annualScope;
 for(const id of [...archiveFields,'document-search'])el<HTMLInputElement|HTMLSelectElement>(id).disabled=Boolean(target||scope);
 el('archive-target').hidden=!(target||scope);
 if(target){const doc=documents.find(d=>d.sha256===target.hash);el('archive-target-text').textContent=doc?'Из уведомления: '+doc.originalName+' · '+(doc.period||draft(doc).period||'Период не указан')+(!doc.active?' · В архиве':''):'Квитанция из уведомления недоступна.';}
 else if(scope){const a=account(scope.accountId);el('archive-target-text').textContent='За '+scope.period+' · '+(a?[(prop(a.propertyId)?.name),provider(a.providerId)?.name,'ЛС '+a.number].filter(Boolean).join(' · '):'Счёт недоступен');}
 const active=documents.filter(d=>d.active);
 const entries=scope?archiveEntries.filter(d=>d.active&&d.accountId===scope.accountId&&d.linkedPeriod===scope.period):target?[]:archiveFilter(archiveEntries,{query:val('document-search'),year:val('document-year'),month:val('document-month'),property:val('document-filter'),provider:val('document-provider'),account:val('document-account'),status:val('document-status'),sort:val('document-sort'),hidden:check('hidden-docs'),unlinked:check('unlinked-only')});
 const rows=target?documents.filter(d=>d.sha256===target.hash):entries.map(d=>docsByID.get(d.id)!);
 el('archive-count').textContent='Найдено: '+rows.length+' · Активных: '+active.length+' · Без ЛС: '+active.filter(d=>d.accountId===null).length;
 const list=el('document-list');
 const groups=groupRows(ready?rows:[],d=>target||scope?{key:'target',label:'Выбранные документы',section:''}:!d.confirmed&&d.active?{key:'review',label:'На проверку',section:''}:monthGroup(d.period), (a,b)=>orderMonths(a,b,val('document-sort')==='period-asc'));
 const widget=target||scope?scopedGroups:archiveGroups;
 widget.render(list,{groups,defaultKey:groups.find(g=>g.key!=='review'&&g.key!=='unknown')?.key,empty:!ready?'Архив недоступен.':target?'Целевая квитанция не найдена. Снимите выборку, чтобы увидеть архив.':scope?'За этот месяц по выбранному ЛС нет активных PDF. Это не означает наличие долга.':'Нет документов по выбранным условиям.',disabled:busy,
 summary:g=>{const chosen=g.rows.filter(chosenDocument),known=chosen.filter(d=>d.accrued!==null);return g.rows.length+' PDF'+(known.length?' · Начислено (известно): '+fmt(known.reduce((n,d)=>n+d.accrued!,0)):'')+(chosen.length>known.length?' · Неизвестно: '+(chosen.length-known.length):'');},
 render:(items,container)=>{for(const d of items)renderArchiveRow(d,container)}});
}
function renderArchiveRow(d:DocumentRow,list:HTMLElement){
  const r=rowKey(node('div','','catalog-row doc-row'),'document:'+d.sha256),info=node('div','','row-info'),buttons=node('div','','row-actions');
  info.append(node('div',d.originalName,'row-title'));
  const a=account(d.accountId),p=prop(d.propertyId),v=provider(a?.providerId??null);
  info.append(node('div',[p?.name??'Объект не выбран',a?((v?.name??'')+' · ЛС '+a.number):'ЛС не выбран',d.period||'Период не указан'].join(' · '),'muted row-detail'));
  if(!d.confirmed){const r=draft(d),suggested=[!a&&r.account?'ЛС '+r.account:'',!a&&effectiveProvider(d)?provider(effectiveProvider(d))?.name:'',!d.period&&r.period?r.period:''].filter(Boolean);if(suggested.length)info.append(node('div','Распознано (не подтверждено): '+suggested.join(' · '),'muted row-detail'));}
  info.append(node('div',d.confirmed?(d.confirmationSource==='automatic'?'Автосверено · ':d.confirmationSource==='automatic_zero'?'Автосверено по балансу · ':'Подтверждено · ')+'К оплате по PDF: '+fmt(d.amount):(d.recognition.status==='pending'||d.qr?.status==='pending')?'Ожидает распознавания':draft(d).status==='manual'?'Ручной ввод':('Черновик · к оплате: '+fmt(draft(d).amount)), 'row-detail'));
  info.append(node('div',(d.confirmed?'Начислено: ':'Начислено (черновик): ')+fmt(d.confirmed?d.accrued:draft(d).accrued),'muted row-detail'));
  if(d.autoStatus)info.append(node('div',d.autoStatus,'muted row-detail'));
  info.append(node('small',qrStatus(d),'muted'));
  if(qrWarnings(d).length)info.append(node('div','⚠ QR: '+qrWarnings(d).join(' · '),'qr-warning review-reason'));
  if(!d.confirmed){const missing=[!d.accountId&&!draft(d).account?'лицевой счёт':!d.accountId?'привязка ЛС':'',!d.period&&!draft(d).period?'период':'',draft(d).amount===null?'сумма к оплате':''].filter(Boolean);info.append(node('div',missing.length?'На проверку: отсутствует '+missing.join(', '):'На проверку: поля не подтверждены. Сверьте с PDF.','review-reason qr-warning'));}
  else if(d.active&&!chosenDocument(d))info.append(node('div','Не выбрана действующая версия для сводки','review-reason'));

  if(chosenDocument(d)){const st=statusFor(d);info.append(node('div',st.text+' · осталось '+fmt(st.remaining),'payment-state '+st.cls));buttons.append(action('Записать платёж',()=>openPayment(d)));}
  if(d.preferred)info.append(node('small','Выбрана для сводки','muted'));
  const date=new Date(d.importedAt);
  info.append(node('div',(Number.isNaN(date.valueOf())?'':date.toLocaleDateString('ru-RU')+' · ')+Math.max(1,Math.round(d.size/1024))+' КБ','muted row-detail'));
  if(!d.active)buttons.append(node('span','Скрыт','archive-badge'));
  if(d.accountId!==null&&d.period&&(docsByKey.get(key(d.accountId,d.period))?.length??0)>1)buttons.append(node('span','Несколько PDF за период','archive-badge'));
  if(d.accountId!==null&&(!a?.active||!p?.active||!v?.active))buttons.append(node('span','ЛС в архиве','archive-badge'));
  buttons.prepend(action('Просмотр',()=>void openPreview(d),true),action('Проверить',()=>openLink(d)));
  const more=node('details','','row-more'),moreActions=node('div','','more-actions');more.append(node('summary','Ещё'));
  if(d.active)moreActions.append(action(d.confirmed?'Распознать':'Распознать заново',()=>void (d.confirmed?recognizeBatch([d.id]):retryDrafts([d.id]))));
  moreActions.append(action('Сохранить PDF',()=>void exportDocument(d.id)),action(d.active?'Скрыть':'Вернуть',()=>void toggle(d)));
  if(!d.active){const del=action('Удалить навсегда',()=>void deleteDocument(d));del.className='danger-button';moreActions.append(del);}
  more.append(moreActions);buttons.append(more);
  const context=d.originalName+' · '+(d.period||'Период не указан')+(a?' · ЛС '+a.number:'');
  for(const b of buttons.querySelectorAll('button,summary'))b.setAttribute('aria-label',(b.textContent??'')+' · '+context);
  r.append(info,buttons);list.append(r);
}
export async function showDocumentPage(){
 if(dirty||!ready){await refreshDocuments();return;}
 render();
}
export async function refreshDocuments(){
 const svc=getService?.(); if(!svc)return;
 const token=++refreshID,epoch=catalogEpoch;
 try{const snapshot=await svc.GetBillingSnapshot();if(token!==refreshID)return;documents=snapshot.documents;catalog=snapshot.catalog;payments=snapshot.payments;reindex();modelRevision++;dirty=epoch!==catalogEpoch;ready=true;render();document.dispatchEvent(new Event("bills-changed"));}
 catch(err){if(token!==refreshID)return;ready=false;render();throw err;}
}
function showReport(r:Report){
 const panel=el('import-report');panel.replaceChildren();panel.hidden=false;
 panel.append(node('strong','Добавлено: '+r.added+' · Дубли: '+r.duplicates+' · Ошибки: '+r.failed));
 if(r.truncated)panel.append(node('p','Пакет ограничен 200 файлами (не более 10 000 элементов папки). Оставшиеся файлы выберите отдельно.','muted'));
 const details=node('details');details.open=r.failed>0;details.append(node('summary','Результаты по файлам'));
 const ul=node('ul','','report-items');
 for(const item of r.items){const li=node('li');li.append(node('span',item.name),node('small',item.message,item.status==='error'?'report-error':'muted'));ul.append(li);}
 details.append(ul);panel.append(details);
}
async function runImport(fn:()=>Promise<Report>){
 if(!ready||busy)return;
 archiveTarget=null;annualScope=null;scopedGroups.reset();busy=true;render();reportStatus('Импортируем PDF…');
 try{const r=await fn();if(r.items?.length||r.truncated){showReport(r);reportStatus('PDF сохранены. Проверяем новые документы…');}else reportStatus('Файлы не выбраны или папка не содержит PDF.');
 await refreshDocuments();const ids=r.items.filter(i=>i.status==='added').map(i=>i.documentId);if(ids.length)await recognizeIDs(ids);else if(r.items?.length||r.truncated)reportStatus('Импорт завершён. Новых PDF нет.','success');}
 catch(err){reportStatus(message(err),'error');}
 finally{busy=false;render();}
}
async function recognizeIDs(ids:number[],retry=false,selectPeriod=true){
 let failed=0;
 showProcessing(0,ids.length);
 try{
 for(let i=0;i<ids.length;i++){
  reportStatus('Распознаём PDF '+(i+1)+' / '+ids.length+'…');
  let result:{text:string;meterText:string;status:string;codes:QRInput[]}={text:'',meterText:'',status:'error',codes:[]};
  try{result=await extractPDF(await getService()!.PreviewDocument(ids[i]),png=>getService()!.DecodeQRImage(png));}catch{/* manual fallback */}
  try{const svc=getService()!;await svc.RecognizeDocumentBundle(ids[i],result.text,result.meterText||result.text,result.status,result.codes,retry);}catch{failed++;}
  showProcessing(i+1,ids.length);
 }
 await refreshDocuments();await refreshCatalog();
 const idSet=new Set(ids);const months=[...new Set(documents.filter(d=>idSet.has(d.id)&&d.period).map(d=>d.period))];
 if(selectPeriod&&!archiveTarget&&!annualScope&&!overviewTarget&&months.length===1&&el<HTMLInputElement>('period').value!==months[0]){const p=el<HTMLInputElement>('period');p.value=months[0];p.dispatchEvent(new Event('change'));}
 const routed=documents.filter(d=>idSet.has(d.id)&&d.accountId!==null).length;
 const unconfirmed=documents.filter(d=>idSet.has(d.id)&&!d.confirmed).length;
 reportStatus(completedImport(ids.length,failed,unconfirmed,routed),failed?'error':'success');
 return {failed,routed};
 }finally{endProcessing();}
}
async function recognizeBatch(ids:number[],retry=false){
 if(busy||!ready||!ids.length)return;busy=true;render();
 try{await recognizeIDs(ids,retry);}catch(err){reportStatus(message(err),'error');}finally{busy=false;render();}
}
export const documentsBusy=()=>busy;
export const welcomeState=()=>({loaded:ready,hasHistory:documents.length>0||payments.length>0||catalog.properties.length>0||catalog.accounts.length>0});
export function clearImportReport(){resetUI();resetArchiveFilters();ready=false;dirty=true;documents=[];payments=[];catalog={properties:[],providers:[],accounts:[]};reindex();modelRevision++;el('annual-head').replaceChildren();el('annual-rows').replaceChildren();annualPage=0;restorePending=true;archiveGroups.resetPage();scopedGroups.resetPage();paymentGroups.resetPage();clearOverviewTarget();archiveTarget=null;annualScope=null;el<HTMLDetailsElement>('annual-panel').open=false;for(const id of annualFields){const n=el<HTMLInputElement|HTMLSelectElement>(id);if(n instanceof HTMLInputElement)n.checked=false;else n.selectedIndex=0;} openedRows.clear();for(const id of ['overview-rows','review-rows','paid-rows','zero-rows','document-list','payments-list'])el(id).replaceChildren();const p=el('import-report');p.replaceChildren();p.hidden=true;el<HTMLSelectElement>('payment-group-by').selectedIndex=0;for(const id of ['payment-period-filter'])el<HTMLInputElement>(id).value='';for(const id of ['hidden-docs','unlinked-only','payment-show-void','show-archived'])el<HTMLInputElement>(id).checked=false;for(const id of ['document-filter','document-provider','overview-property','overview-provider','payment-property','payment-provider','account-filter'])el<HTMLSelectElement>(id).value='';current=undefined;paymentTarget=undefined;voidTarget=undefined;}
function confirmDocAction(title:string,description:string,button:string):Promise<boolean>{
 el('doc-archive-title').textContent=title;el('doc-archive-message').textContent=description;el('doc-archive-confirm').textContent=button;
 const d=el<HTMLDialogElement>('doc-archive-dialog');d.returnValue='cancel';
 return new Promise(resolve=>{d.addEventListener('close',()=>resolve(d.returnValue==='ok'),{once:true});d.showModal();});
}
async function retryDrafts(selected?:number[]){
 if(busy||!ready)return;
 const ids=documents.filter(d=>d.active&&!d.confirmed&&(!selected||selected.includes(d.id))).map(d=>d.id);if(!ids.length)return;
 if(!await confirmDocAction(selected?'Распознать квитанцию заново?':'Распределить черновики заново?','Программа повторно распознает выбранные неподтверждённые PDF, дополнит недостающие связи и запомнит адрес ранее выбранного объекта. При расхождениях оставит документ на проверку. Подтверждённые документы и платежи не изменятся.','Распределить'))return;
 busy=true;render();
 try{
  const result=await recognizeIDs(ids,true);
  try{const note=await getService()!.FinishWatchNames();if(note)reportStatus('Распознано: '+(ids.length-result.failed)+' · привязано: '+result.routed+note+(result.failed?' · ошибки сохранения: '+result.failed:''),result.failed?'error':'success');}catch{/* Next normal folder scan retries renaming. */}
 }catch(err){reportStatus(message(err),'error');}finally{busy=false;render();}
}
async function deleteDocument(d:DocumentRow){
 if(busy||!ready||d.active)return;
 if(!await confirmDocAction('Удалить PDF навсегда?','PDF, его распознавание и привязка исчезнут из локальной базы. Исходный файл на диске не изменится. При наличии платежной истории удаление будет заблокировано.','Удалить навсегда'))return;
 busy=true;render();
 try{await getService()!.DeleteArchived('document',d.id);await refreshDocuments();reportStatus('Архивная квитанция удалена.','success');}catch(err){reportStatus(message(err),'error');}finally{busy=false;render();}
}
function confirmHide():Promise<boolean>{
 return confirmDocAction('Скрыть квитанцию?','Квитанция и исходный PDF останутся в архиве. Её можно восстановить.','Скрыть');
}
async function toggle(d:DocumentRow){
 if(busy||!ready)return;
 if(d.active&&!await confirmHide())return;
 busy=true;render();
 try{await getService()!.SetDocumentActive(d.id,!d.active);await refreshDocuments();reportStatus('Состояние документа обновлено.','success');}
 catch(err){reportStatus(message(err),'error');}finally{busy=false;render();}
}
function accountChoices(selected:number|null){
 const s=el<HTMLSelectElement>('link-account'),p=Number(el<HTMLSelectElement>('link-property').value);
 s.replaceChildren(new Option('Без лицевого счёта',''));
 for(const a of catalog.accounts.filter(a=>a.propertyId===p&&((a.active&&prop(p)?.active&&provider(a.providerId)?.active)||a.id===selected))){
  s.add(new Option((provider(a.providerId)?.name??'Поставщик')+' · '+a.number+(a.label?' · '+a.label:'')+(!a.active?' (архив)':''),String(a.id)));
 }
 s.value=selected===null?'':String(selected);s.disabled=!p;el<HTMLButtonElement>('link-add-account').disabled=!p||!prop(p)?.active;
}
let linkRequest=0;
async function openLink(d:DocumentRow){
 const token=++linkRequest,revision=refreshID;
 const visible=['overview','documents','payments'].find(id=>!el(id).hidden);
 try{
  const qr=await getService()!.GetDocumentQR(d.id);
  if(token!==linkRequest||revision!==refreshID||(visible&&el(visible).hidden)||busy)return;
  d={...d,qr};
 }catch(err){if(token===linkRequest)reportStatus(message(err),'error');return;}
 current=d;
 const s=el<HTMLSelectElement>('link-property');s.replaceChildren(new Option('Без объекта',''));
 for(const p of catalog.properties.filter(p=>p.active||p.id===d.propertyId))s.add(new Option(p.name+(p.active?'':' (архив)'),String(p.id)));
 const r=draft(d);
 const matches=catalog.accounts.filter(a=>a.active&&prop(a.propertyId)?.active&&provider(a.providerId)?.active&&provider(a.providerId)?.code===r.provider&&a.number===r.account&&(!d.propertyId||a.propertyId===d.propertyId));
 const suggestion=!d.accountId&&!qrWarnings(d).length&&matches.length===1?matches[0]:undefined;
 const property=d.propertyId??suggestion?.propertyId??null;
 s.value=property===null?'':String(property);
 accountChoices(d.accountId??suggestion?.id??null);el<HTMLInputElement>('link-period').value=d.period||r.period;
 el<HTMLInputElement>('review-amount').value=moneyInput(d.confirmed?d.amount:d.amount??r.amount);
 el<HTMLInputElement>('review-accrued').value=moneyInput(d.confirmed?d.accrued:d.accrued??r.accrued);
 el<HTMLInputElement>('review-confirm').checked=d.confirmed;
 el<HTMLInputElement>('review-preferred').checked=d.preferred;
 el<HTMLInputElement>('review-preferred').disabled=!d.active;
 const detected=catalog.providers.find(v=>v.code===r.provider)?.name;
 el('recognition-info').textContent=(detected?'Распознано: '+detected+' · ЛС '+(r.account||'неизвестен')+' · '+(r.period||'месяц неизвестен')+' · '+fmt(r.amount):'Нет распознанных данных. Введите значения с PDF вручную.')+(suggestion?' · Найдено точное совпадение ЛС.':'');
 if(d.autoStatus)el('recognition-info').append(node('div',d.autoStatus,d.confirmed?'muted':'qr-warning'));
 if(d.detectedAddress)el('recognition-info').append(node('div','Адрес из квитанции: '+d.detectedAddress));
 const qrArea=el('qr-details');qrArea.replaceChildren();
 const summary=node('summary',qrStatus(d)+(qrWarnings(d).length?' · есть расхождения':''));
 qrArea.append(summary);
 (qrArea as HTMLDetailsElement).open=qrWarnings(d).length>0||!d.confirmed;
 const source=d.recognition;
 qrArea.append(node('p','Текст PDF: ЛС '+(source.account||'—')+' · '+(source.period||'—')+' · '+fmt(source.amount),'muted'));
 for(const warning of qrWarnings(d))qrArea.append(node('p',warning,'qr-warning'));
 for(const [i,q] of (d.qr?.codes??[]).entries()){
  qrArea.append(node('h3','Код '+(i+1)+' · стр. '+q.page+' · '+q.format));
  if(q.format==='ST00012'){
   qrArea.append(node('p','ЛС '+(q.account||'—')+' · '+(q.period||'—')+' · '+fmt(q.amount)));
   const labels:Record<string,string>={name:'Получатель',payeeinn:'ИНН',kpp:'КПП',personalacc:'Расчётный счёт',bankname:'Банк',bic:'БИК',correspacc:'Корр. счёт',persacc:'Лицевой счёт',paymperiod:'Период (как в QR)',sum:'Сумма в копейках',addamount:'Дополнительная сумма (как в QR)',purpose:'Назначение',payeraddress:'Адрес',lastname:'Фамилия',firstname:'Имя',middlename:'Отчество'};
   const dl=node('dl','','qr-fields');
   for(const [key,value] of Object.entries(q.fields)){dl.append(node('dt',labels[key]??key),node('dd',value||'—'));}
   qrArea.append(dl);
  }else if(q.raw){qrArea.append(node('p',q.format==='url'?'Ссылка (не открывается автоматически):':'Неподдерживаемый формат:','muted'),node('p',q.raw,'qr-raw'));}
 }
 if(d.qr?.codes?.some(c=>c.format==='ST00012'))qrArea.append(node('p','Реквизиты из QR не проверены банком. Дополнительные суммы и страховка не прибавляются автоматически.','muted'));
 el('link-name').textContent=d.originalName;el('link-error').hidden=true;linkDialog.showModal();
}
async function addReviewEntry(kind:'property'|'account'){
 if(!current||busy||!linkDialog.open)return;
 const property=Number(el<HTMLSelectElement>('link-property').value)||0;
 busy=true;el('link-error').hidden=true;
 for(const id of ['link-save','link-cancel','link-add-property','link-add-account'])el<HTMLButtonElement>(id).disabled=true;
 try{
  const id=await createFromReview(kind,property);if(id===null)return;
  catalog=await getService()!.GetCatalog();reindex();dirty=true;
  const sel=el<HTMLSelectElement>('link-property');sel.replaceChildren(new Option('Без объекта',''));
  for(const p of catalog.properties.filter(p=>p.active||p.id===current?.propertyId))sel.add(new Option(p.name+(p.active?'':' (архив)'),String(p.id)));
  const next=kind==='property'?id:property;sel.value=String(next);accountChoices(kind==='account'?id:null);
  el<HTMLInputElement>('review-confirm').checked=false;el<HTMLInputElement>('review-preferred').checked=false;
  el(kind==='property'?'link-account':'review-confirm').focus();
 }catch(err){el('link-error').textContent=message(err);el('link-error').hidden=false;}
 finally{busy=false;for(const id of ['link-save','link-cancel','link-add-property'])el<HTMLButtonElement>(id).disabled=false;el<HTMLButtonElement>('link-add-account').disabled=!prop(Number(el<HTMLSelectElement>('link-property').value))?.active;}
}
async function saveLink(event:Event){
 event.preventDefault();if(!current||busy)return;
 const d=current,p=Number(el<HTMLSelectElement>('link-property').value)||null,a=Number(el<HTMLSelectElement>('link-account').value)||null;
 busy=true;el<HTMLButtonElement>('link-save').disabled=true;el<HTMLButtonElement>('link-cancel').disabled=true;
 try{await getService()!.LinkDocument({id:d.id,propertyId:p,accountId:a,period:el<HTMLInputElement>('link-period').value,amount:readMoney('review-amount'),accrued:readMoney('review-accrued'),confirmed:el<HTMLInputElement>('review-confirm').checked,preferred:el<HTMLInputElement>('review-preferred').checked});linkDialog.close();await refreshDocuments();reportStatus('Привязка сохранена.','success');}
 catch(err){if(linkDialog.open){el('link-error').hidden=false;el('link-error').textContent=message(err);}else reportStatus(message(err),'error');}
 finally{busy=false;el<HTMLButtonElement>('link-save').disabled=false;el<HTMLButtonElement>('link-cancel').disabled=false;render();}
}
function renderPayments(){preserveRows(el('payments-list'),renderPaymentsRows);}
function filteredPayments(){
 const p=el<HTMLSelectElement>('payment-property').value,v=el<HTMLSelectElement>('payment-provider').value,period=el<HTMLInputElement>('payment-period-filter').value,showVoid=el<HTMLInputElement>('payment-show-void').checked;
 return payments.filter(x=>{const a=account(x.accountId);return (showVoid||!x.voidedAt)&&(!p||String(a?.propertyId)===p)&&(!v||String(a?.providerId)===v)&&(!period||x.period===period);});
}
function renderPaymentsRows(){
 options('payment-property',catalog.properties,'Все объекты');options('payment-provider',catalog.providers,'Все поставщики');
 const rows=filteredPayments();
 const list=el('payments-list');
 el('payments-count').textContent=ready?'Записей: '+rows.length+' · Учтено: '+fmt(rows.filter(x=>!x.voidedAt).reduce((n,x)=>n+x.amount,0)):'—';
 paymentGroups.render(list,{groups:paymentBuckets(ready?rows:[]),empty:ready?'Нет платежей по выбранным условиям. Запишите совершённый платёж из обзора или квитанции.':'История недоступна.',disabled:busy,summary:g=>g.rows.length+' операций · Учтено: '+fmt(g.rows.filter(x=>!x.voidedAt).reduce((n,x)=>n+x.amount,0)),render:(items,target)=>{for(const x of items)renderPaymentRow(x,target)}});
}
function paymentBuckets(rows:Payment[]){return groupRows(rows,x=>monthGroup(val('payment-group-by')==='date'?x.paidOn.slice(0,7):x.period),orderMonths);}
function renderPaymentRow(x:Payment,list:HTMLElement){
  const a=account(x.accountId),r=rowKey(node('div','','catalog-row doc-row'),'payment:'+x.id),info=node('div','','row-info'),buttons=node('div','','row-actions');
  info.append(node('div',fmt(x.amount)+' · '+x.paidOn,'row-title'),node('div',(prop(a?.propertyId??null)?.name??'Объект')+' · '+(provider(a?.providerId??null)?.name??'Поставщик')+' · ЛС '+(a?.number??'—')+' · '+x.period,'muted row-detail'));
  info.append(node('div',x.voidedAt?'Отменена: '+x.voidReason:'Отмечено пользователем · не подтверждено поставщиком',x.voidedAt?'qr-warning':'payment-state'));
  if(x.reference)info.append(node('div','Операция: '+x.reference,'row-detail'));
  if(x.note)info.append(node('div',x.note,'muted row-detail'));
  if(x.receiptName){info.append(node('div','Чек: '+x.receiptName,'muted row-detail'));buttons.append(action('Просмотр чека',()=>void openReceipt(x)),action('Сохранить чек',()=>void exportReceipt(x.id)));}
  else if(!x.voidedAt&&getDesktop()){buttons.append(action('Прикрепить чек',()=>void attachReceipt(x.id)));}
  const d=docsByID.get(x.documentId);if(d)buttons.append(action('PDF',()=>void openPreview(d)));
  if(!x.voidedAt)buttons.append(action('Отменить запись',()=>openVoid(x)));
  r.append(info,buttons);list.append(r);
}
function localDate(){const d=new Date();return [d.getFullYear(),String(d.getMonth()+1).padStart(2,'0'),String(d.getDate()).padStart(2,'0')].join('-');}
function updateExcess(){
 let amount=0;try{amount=readMoney('payment-amount')??0;}catch{}
 const excess=paymentTarget!==undefined&&amount>remainingFor(paymentTarget);
 el('payment-excess-label').hidden=!excess;if(!excess)el<HTMLInputElement>('payment-excess').checked=false;
}
function openPayment(d:DocumentRow){
 if(!chosenDocument(d)||busy)return;paymentTarget=d;
 const a=account(d.accountId);
 el('payment-target').textContent=(prop(d.propertyId)?.name??'Объект')+' · '+(provider(a?.providerId??null)?.name??'Поставщик')+' · ЛС '+(a?.number??'—')+' · '+d.period;
 el('payment-balance').textContent='К оплате по PDF: '+fmt(d.amount)+' · учтено: '+fmt(paidFor(d.accountId,d.period))+' · осталось: '+fmt(remainingFor(d));
 el<HTMLInputElement>('payment-amount').value=remainingFor(d)>0?moneyInput(remainingFor(d)):'';
 const date=el<HTMLInputElement>('payment-date');date.value=localDate();date.max=localDate();
 for(const id of ['payment-reference','payment-note'])el<HTMLInputElement>(id).value='';
 for(const id of ['payment-excess','payment-duplicate','payment-actual'])el<HTMLInputElement>(id).checked=false;
 el('payment-duplicate-label').hidden=true;el('payment-error').hidden=true;updateExcess();paymentDialog.showModal();
}
async function savePayment(e:Event){
 e.preventDefault();if(!paymentTarget||busy)return;
 const error=el('payment-error');error.hidden=true;
 try{
  const amount=readMoney('payment-amount');if(amount===null||amount<=0)throw new Error('Введите положительную сумму.');
  if(!el<HTMLInputElement>('payment-actual').checked)throw new Error('Подтвердите уже совершённый платёж.');
  busy=true;el<HTMLButtonElement>('payment-save').disabled=true;el<HTMLButtonElement>('payment-cancel').disabled=true;
  await getService()!.AddPayment({documentId:paymentTarget.id,amount,paidOn:el<HTMLInputElement>('payment-date').value,reference:el<HTMLInputElement>('payment-reference').value,note:el<HTMLInputElement>('payment-note').value,allowDuplicate:el<HTMLInputElement>('payment-duplicate').checked,allowExcess:el<HTMLInputElement>('payment-excess').checked});
  paymentDialog.close();await refreshDocuments();reportStatus('Платёж записан вручную. Чек можно прикрепить в разделе «Платежи».','success');
 }catch(err){const m=message(err);if(m.includes('Возможный повтор'))el('payment-duplicate-label').hidden=false;if(m.includes('превышает остаток'))el('payment-excess-label').hidden=false;if(paymentDialog.open){error.textContent=m;error.hidden=false;}else reportStatus(m,'error');}
 finally{busy=false;el<HTMLButtonElement>('payment-save').disabled=false;el<HTMLButtonElement>('payment-cancel').disabled=false;render();}
}
function openVoid(p:Payment){if(busy)return;voidTarget=p;el('void-payment-info').textContent=fmt(p.amount)+' · '+p.paidOn;el<HTMLInputElement>('void-payment-reason').value='';el('void-payment-error').hidden=true;voidDialog.showModal();}
async function saveVoid(e:Event){
 e.preventDefault();if(!voidTarget||busy)return;busy=true;el<HTMLButtonElement>('void-payment-save').disabled=true;el<HTMLButtonElement>('void-payment-cancel').disabled=true;
 try{const id=voidTarget.id;await getService()!.VoidPayment(id,el<HTMLInputElement>('void-payment-reason').value);voidDialog.close();
  el<HTMLInputElement>('payment-show-void').checked=true;await refreshDocuments();
  const groups=paymentBuckets(filteredPayments());const g=groups.find(g=>g.rows.some(p=>p.id===id));if(g)paymentGroups.reveal(groups,g.key,g.rows.findIndex(p=>p.id===id));
  reportStatus('Запись отменена. Она видна в истории с включённым фильтром «Показать отменённые». Списание в банке не изменилось.','success');
 }
 catch(err){if(voidDialog.open){el('void-payment-error').textContent=message(err);el('void-payment-error').hidden=false;}else reportStatus(message(err),'error');}
 finally{busy=false;el<HTMLButtonElement>('void-payment-save').disabled=false;el<HTMLButtonElement>('void-payment-cancel').disabled=false;render();}
}
async function attachReceipt(id:number){
 if(busy||!getDesktop())return;busy=true;render();
 try{if(await getDesktop()!.ChooseReceipt(id)){await refreshDocuments();reportStatus('Оригинал чека прикреплён.','success');}}
 catch(err){reportStatus(message(err),'error');}finally{busy=false;render();}
}
async function exportDocument(id:number){if(!getDesktop())return;try{if(await getDesktop()!.ExportPDF(id))reportStatus('Оригинал PDF сохранён.','success');}catch(err){reportStatus(message(err),'error');}}
async function exportReceipt(id:number){if(!getDesktop())return;try{if(await getDesktop()!.ExportReceipt(id))reportStatus('Оригинал чека сохранён.','success');}catch(err){reportStatus(message(err),'error');}}
function previewControls(){
 el<HTMLButtonElement>('pdf-prev').disabled=!pdf||previewBusy||pageNumber<=1;
 el<HTMLButtonElement>('pdf-next').disabled=!pdf||previewBusy||pageNumber>=pdf.numPages;
 el<HTMLButtonElement>('pdf-zoom').disabled=!pdf||previewBusy;
 el<HTMLButtonElement>('pdf-export').disabled=(!current&&receiptPreview===null)||!getDesktop()||previewBusy;
 el<HTMLButtonElement>('pdf-review').disabled=receiptPreview!==null||!current;
 el('pdf-export').textContent=receiptPreview!==null?'Сохранить чек':'Сохранить PDF';
 el('pdf-page').textContent=pdf?pageNumber+' / '+pdf.numPages:'—';
 el('pdf-zoom').textContent=zoom?'По ширине':'Увеличить';
}
async function closePreview(){
 generation++;previewBusy=false;const task=loading;loading=undefined;pdf=undefined;
 rendering?.cancel();rendering=undefined;receiptImage.hidden=true;receiptImage.removeAttribute('src');canvas.hidden=true;canvas.width=0;canvas.height=0;
 if(task)try{await task.destroy();}catch{/* preview closed */}
}
async function openPreview(d:DocumentRow){await openFilePreview(d,null,d.originalName,async()=>({data:await getService()!.PreviewDocument(d.id),mime:'application/pdf'}));}
async function openReceipt(p:Payment){await openFilePreview(undefined,p.id,p.receiptName,()=>getService()!.ReadReceipt(p.id));}
async function openFilePreview(d:DocumentRow|undefined,receiptID:number|null,name:string,getData:()=>Promise<{data:string;mime:string}>){
 if(pdfDialog.open)return;
 await closePreview();
 current=d;receiptPreview=receiptID;const token=++generation;pageNumber=1;zoom=false;previewBusy=true;previewControls();
 el('pdf-title').textContent=receiptID===null?'Просмотр PDF':'Просмотр чека';
 el('pdf-status').hidden=false;el('pdf-status').textContent='Загружаем оригинал…';el('pdf-name').textContent=name;
 pdfDialog.showModal();
 try{
  const file=await getData();if(token!==generation)return;
  if(file.mime==='image/png'||file.mime==='image/jpeg'){
   receiptImage.src='data:'+file.mime+';base64,'+file.data;await receiptImage.decode();if(token!==generation)return;receiptImage.hidden=false;el('pdf-status').hidden=true;previewBusy=false;previewControls();return;
  }
  if(file.mime!=='application/pdf')throw new Error('format');
  const raw=file.data;
  const path='./pdfjs/pdf.min.mjs';
  library??=await import(path) as typeof import('pdfjs-dist');
  if(token!==generation)return;
  library.GlobalWorkerOptions.workerSrc=new URL('./pdfjs/pdf.worker.min.mjs',location.href).href;
  const binary=atob(raw),bytes=new Uint8Array(binary.length);for(let i=0;i<binary.length;i++)bytes[i]=binary.charCodeAt(i);
  loading=library.getDocument({data:bytes,cMapUrl:new URL('./pdfjs/cmaps/',location.href).href,cMapPacked:true,standardFontDataUrl:new URL('./pdfjs/standard_fonts/',location.href).href,isEvalSupported:false,enableXfa:false,stopAtErrors:true,maxImageSize:12000000,canvasMaxAreaInBytes:48000000});
  loading.onPassword=()=>{if(token===generation){el('pdf-status').textContent='PDF защищён паролем. Оригинал сохранён; предпросмотр недоступен.';previewBusy=false;previewControls();void loading?.destroy().catch(()=>{});}};
  const task=loading;
  const timer=window.setTimeout(()=>{if(token===generation){void task.destroy().catch(()=>{});}},20000);
  let doc:PDFDocumentProxy;
  try{doc=await task.promise;}finally{clearTimeout(timer);}
  if(token!==generation)return;
  pdf=doc;
  await renderPage(token);
 }catch{if(token===generation){if(!el('pdf-status').textContent?.includes('паролем'))el('pdf-status').textContent='Не удалось отобразить PDF. Возможны повреждение или неподдерживаемый формат. Оригинал сохранён.';el('pdf-status').hidden=false;previewBusy=false;previewControls();}}
}
async function renderPage(token=generation){
 if(!pdf||!library||token!==generation)return;
 previewBusy=true;previewControls();canvas.hidden=true;el('pdf-status').hidden=false;el('pdf-status').textContent='Отображаем страницу…';
 let timer:number|undefined;
 try{
  const page=await pdf.getPage(pageNumber);if(token!==generation)return;
  const base=page.getViewport({scale:1}),available=Math.max(200,el('pdf-view').clientWidth-24);
  if(!Number.isFinite(base.width)||!Number.isFinite(base.height)||base.width<=0||base.height<=0)throw new Error('invalid page');
  const scale=Math.min(zoom?available/base.width*1.6:available/base.width,3000/Math.max(base.width,base.height),Math.sqrt(6000000/(base.width*base.height)));
  const viewport=page.getViewport({scale});
  canvas.width=Math.max(1,Math.floor(viewport.width));canvas.height=Math.max(1,Math.floor(viewport.height));
  const ctx=canvas.getContext('2d');if(!ctx)throw new Error('canvas');
  rendering=page.render({canvasContext:ctx,viewport,annotationMode:library.AnnotationMode.DISABLE});
  const task=rendering;
  timer=window.setTimeout(()=>task.cancel(),20000);
  await task.promise;if(token!==generation)return;
  canvas.hidden=false;el('pdf-status').hidden=true;
 }catch{if(token===generation){el('pdf-status').textContent='Не удалось отобразить страницу. Оригинал сохранён.';el('pdf-status').hidden=false;}}
 finally{if(timer!==undefined)clearTimeout(timer);if(token===generation){rendering=undefined;previewBusy=false;previewControls();}}
}
export async function initDocuments(svc:typeof getService,desktop:typeof getDesktop,report:typeof reportStatus){
 getService=svc;getDesktop=desktop;reportStatus=report;
 document.addEventListener('catalog-changed',()=>{catalogEpoch++;dirty=true;});


 window.addEventListener('dragover',e=>e.preventDefault());window.addEventListener('drop',e=>e.preventDefault());
 el('large-qr-close').addEventListener('click',()=>el<HTMLDialogElement>('qr-dialog').close());
 el('qr-dialog').addEventListener('close',()=>el<HTMLImageElement>('large-qr').removeAttribute('src'));
 el('import-files').addEventListener('click',()=>void runImport(()=>getDesktop()!.ChoosePDFs()));
 el('import-folder').addEventListener('click',()=>void runImport(()=>getDesktop()!.ChooseFolder()));
 el('overview-clear').onclick=()=>{clearOverviewTarget();el<HTMLSelectElement>('overview-property').value='';el<HTMLSelectElement>('overview-provider').value='';saveFields(['overview-property','overview-provider']);renderOverview();el('overview-scope').focus({preventScroll:true});};
 el('overview-review-all').onclick=()=>{if(busy)return;resetArchiveFilters();el<HTMLSelectElement>('document-status').value='review';saveFields(archiveFields);document.dispatchEvent(new Event('overview-review'));};
 el('archive-clear').onclick=()=>{archiveTarget=null;annualScope=null;scopedGroups.reset();renderArchive();el('archive-heading').focus({preventScroll:true});};
 for(const [i,m] of months.entries())el<HTMLSelectElement>('document-month').add(new Option(m,String(i+1).padStart(2,'0')));
 el('archive-reset').onclick=()=>{resetArchiveFilters();renderArchive();};
 for(const id of archiveFields)el(id).addEventListener('change',()=>{archiveGroups.resetPage();scopedGroups.resetPage();saveFields([id]);renderArchive();});
 el('document-search').addEventListener('input',()=>{archiveGroups.resetPage();scopedGroups.resetPage();renderArchive();});
 for(const id of ['overview-property','overview-provider'])el(id).addEventListener('change',()=>{saveFields([id]);renderOverview();});
 for(const id of annualFields)el(id).addEventListener('change',()=>{annualPage=0;saveFields([id]);renderAnnual();});
 el('annual-panel').addEventListener('toggle',()=>{writeUI('annual-open',el<HTMLDetailsElement>('annual-panel').open?'1':'');renderAnnual();});
 el('annual-prev').onclick=()=>{annualPage=Math.max(0,annualPage-1);renderAnnual();};
 el('annual-next').onclick=()=>{annualPage++;renderAnnual();};

 el('doc-archive-cancel').addEventListener('click',()=>el<HTMLDialogElement>('doc-archive-dialog').close('cancel'));
 el('doc-archive-confirm').addEventListener('click',()=>el<HTMLDialogElement>('doc-archive-dialog').close('ok'));
 el('retry-drafts').addEventListener('click',()=>void retryDrafts());
 el('recognize-all').addEventListener('click',()=>void recognizeBatch(documents.filter(d=>d.active&&needsScan(d)).map(d=>d.id)));
 el('period').addEventListener('change',()=>{if(!el('overview').hidden)renderOverview();});
 for(const id of ['link-property','link-account','link-period','review-amount','review-accrued'])el(id).addEventListener('input',()=>{el<HTMLInputElement>('review-confirm').checked=false;el<HTMLInputElement>('review-preferred').checked=false;});
 el('review-confirm').addEventListener('change',()=>{if(!el<HTMLInputElement>('review-confirm').checked)el<HTMLInputElement>('review-preferred').checked=false;});
 el('link-property').addEventListener('change',()=>accountChoices(null));
 el('link-add-property').onclick=()=>void addReviewEntry('property');
 el('link-add-account').onclick=()=>void addReviewEntry('account');
 el('link-form').addEventListener('submit',e=>void saveLink(e));
 el('link-cancel').addEventListener('click',()=>{if(!busy)linkDialog.close();});
 linkDialog.addEventListener('cancel',e=>{if(busy)e.preventDefault();});
 el('pdf-review').addEventListener('click',()=>{if(current&&!busy){const d=current;pdfDialog.close();openLink(d);}});
 for(const id of ['payment-property','payment-provider','payment-period-filter','payment-show-void','payment-group-by'])el(id).addEventListener('change',()=>{paymentGroups.resetPage();saveFields([id]);renderPayments();});
 el('payment-reset').onclick=()=>{for(const id of ['payment-property','payment-provider','payment-period-filter'])el<HTMLInputElement|HTMLSelectElement>(id).value='';el<HTMLSelectElement>('payment-group-by').selectedIndex=0;el<HTMLInputElement>('payment-show-void').checked=false;saveFields(['payment-property','payment-provider','payment-period-filter','payment-group-by','payment-show-void']);paymentGroups.resetPage();renderPayments();};
 el('payment-amount').addEventListener('input',()=>{el<HTMLInputElement>('payment-excess').checked=false;updateExcess();});
 for(const id of ['payment-amount','payment-date','payment-reference'])el(id).addEventListener('input',()=>{el<HTMLInputElement>('payment-duplicate').checked=false;el('payment-duplicate-label').hidden=true;el<HTMLInputElement>('payment-actual').checked=false;});
 el('payment-form').addEventListener('submit',e=>void savePayment(e));
 el('payment-cancel').addEventListener('click',()=>{if(!busy)paymentDialog.close();});
 paymentDialog.addEventListener('cancel',e=>{if(busy)e.preventDefault();});
 el('void-payment-form').addEventListener('submit',e=>void saveVoid(e));
 el('void-payment-cancel').addEventListener('click',()=>{if(!busy)voidDialog.close();});
 voidDialog.addEventListener('cancel',e=>{if(busy)e.preventDefault();});
 el('pdf-close').addEventListener('click',()=>pdfDialog.close());
 pdfDialog.addEventListener('close',()=>void closePreview());
 el('pdf-prev').addEventListener('click',()=>{if(pdf&&!previewBusy&&pageNumber>1){pageNumber--;void renderPage();}});
 el('pdf-next').addEventListener('click',()=>{if(pdf&&!previewBusy&&pageNumber<pdf.numPages){pageNumber++;void renderPage();}});
 el('pdf-zoom').addEventListener('click',()=>{if(pdf&&!previewBusy){zoom=!zoom;void renderPage();}});
 el('pdf-export').addEventListener('click',async()=>{if(previewBusy)return;if(receiptPreview!==null){await exportReceipt(receiptPreview);return;}if(!current)return;try{if(await getDesktop()!.ExportPDF(current.id))reportStatus('Оригинал сохранён.','success');}catch(err){el('pdf-status').textContent=message(err);el('pdf-status').hidden=false;}});
 await refreshDocuments();
}
export function refreshOverview(){if(ready&&!el("overview").hidden)renderOverview();}
export function importDropped(paths:string[]){if(paths.length)void runImport(()=>getService()!.ImportPaths(paths));}


// Called only by the single folder polling loop. The same PDF.js/QR pipeline
// handles manual and watched imports; background processing never changes period.
export async function processWatched(scan:()=>Promise<{report:Report;pending:number[];waiting:number;message:string}>, update:(s:string)=>void){
 if(!ready||busy||document.querySelector('dialog[open]'))return;
 busy=true;let changed=false;
 try{
  const result=await scan();
  update(result.message+' · ожидают обработки: '+result.waiting);
  if(result.report.items?.length){changed=true;showReport(result.report);await refreshDocuments();}
  if(result.pending.length){changed=true;const recognized=await recognizeIDs(result.pending,false,false);const renamed=await getService()!.FinishWatchNames();update('Обработано PDF: '+(result.pending.length-recognized.failed)+' · привязано: '+recognized.routed+(recognized.failed?' · ошибки сохранения: '+recognized.failed:'')+' · '+result.message+renamed);}
 }catch(err){update(message(err));}
 finally{busy=false;if(changed||renderedBusy)render();}
}
