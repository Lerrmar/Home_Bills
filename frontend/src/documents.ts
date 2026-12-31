import type {Catalog, CatalogService} from './catalog.js';
import type {PDFDocumentProxy, PDFDocumentLoadingTask, RenderTask} from 'pdfjs-dist';
type DocumentRow={id:number;sha256:string;originalName:string;size:number;importedAt:string;source:string;propertyId:number|null;accountId:number|null;period:string;active:boolean};
type Report={items:{name:string;status:string;message:string;documentId:number}[];added:number;duplicates:number;failed:number;truncated:boolean};
export type DocumentService={
 GetDocuments():Promise<DocumentRow[]>;
 ImportPaths(paths:string[]):Promise<Report>;
 PreviewDocument(id:number):Promise<string>;
 LinkDocument(link:{id:number;propertyId:number|null;accountId:number|null;period:string}):Promise<void>;
 SetDocumentActive(id:number,active:boolean):Promise<void>;
};
export type DesktopService={ChoosePDFs():Promise<Report>;ChooseFolder():Promise<Report>;ExportPDF(id:number):Promise<boolean>};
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
let catalog:Catalog={properties:[],providers:[],accounts:[]};
let ready=false,busy=false,refreshID=0;
let current:DocumentRow|undefined;
let generation=0, loading:PDFDocumentLoadingTask|undefined, pdf:PDFDocumentProxy|undefined, rendering:RenderTask|undefined;
let pageNumber=1, zoom=false;
let previewBusy=false;
let library:typeof import('pdfjs-dist')|undefined;

function action(label:string,fn:()=>void,primary=false){
 const b=node('button',label,primary?'action':'secondary');b.type='button';b.disabled=busy||!ready;b.addEventListener('click',fn);return b;
}
const prop=(id:number|null)=>catalog.properties.find(p=>p.id===id);
const account=(id:number|null)=>catalog.accounts.find(a=>a.id===id);
const provider=(id:number|null)=>catalog.providers.find(p=>p.id===id);
function render(){
 el<HTMLButtonElement>('import-files').disabled=!ready||busy||!getDesktop();
 el<HTMLButtonElement>('import-folder').disabled=!ready||busy||!getDesktop();
 const sel=el<HTMLSelectElement>('document-filter'),saved=sel.value;
 sel.replaceChildren(new Option('Все объекты',''));
 for(const p of catalog.properties)sel.add(new Option(p.name+(p.active?'':' (архив)'),String(p.id)));
 if([...sel.options].some(o=>o.value===saved))sel.value=saved;
 const active=documents.filter(d=>d.active);
 const groups=new Map<string,number>();for(const d of active){if(d.accountId!==null&&d.period){const key=d.accountId+':'+d.period;groups.set(key,(groups.get(key)??0)+1);}}
 el('document-total').textContent=String(active.length);
 el('overview-doc-title').textContent=active.length?'Квитанции в архиве: '+active.length:'Архив квитанций';
 const rows=documents.filter(d=>(d.active||el<HTMLInputElement>('hidden-docs').checked)&&(!sel.value||String(d.propertyId)===sel.value)&&(!el<HTMLInputElement>('unlinked-only').checked||d.accountId===null));
 el('archive-count').textContent='Документов: '+active.length+' · Без ЛС: '+active.filter(d=>d.accountId===null).length;
 const list=el('document-list');list.replaceChildren();
 if(!ready){list.append(node('p','Архив недоступен.','list-empty'));return;}
 if(!rows.length){list.append(node('p','Нет документов по выбранным условиям.','list-empty'));return;}
 for(const d of rows){
  const r=node('div','','catalog-row doc-row'),info=node('div','','row-info'),buttons=node('div','','row-actions');
  info.append(node('div',d.originalName,'row-title'));
  const a=account(d.accountId),p=prop(d.propertyId),v=provider(a?.providerId??null);
  info.append(node('div',[p?.name??'Объект не выбран',a?((v?.name??'')+' · ЛС '+a.number):'ЛС не выбран',d.period||'Период не указан'].join(' · '),'muted row-detail'));
  const date=new Date(d.importedAt);
  info.append(node('div',(Number.isNaN(date.valueOf())?'':date.toLocaleDateString('ru-RU')+' · ')+Math.max(1,Math.round(d.size/1024))+' КБ','muted row-detail'));
  if(!d.active)buttons.append(node('span','Скрыт','archive-badge'));
  if(d.accountId!==null&&d.period&&(groups.get(d.accountId+':'+d.period)??0)>1)buttons.append(node('span','Несколько PDF за период','archive-badge'));
  if(d.accountId!==null&&(!a?.active||!p?.active||!v?.active))buttons.append(node('span','ЛС в архиве','archive-badge'));
  buttons.append(action('Просмотр',()=>void openPreview(d),true),action('Привязка',()=>openLink(d)),action(d.active?'Скрыть':'Вернуть',()=>void toggle(d)));
  r.append(info,buttons);list.append(r);
 }
}
export async function refreshDocuments(){
 const svc=getService?.(); if(!svc)return;
 const token=++refreshID;
 try{const [docs,cat]=await Promise.all([svc.GetDocuments(),svc.GetCatalog()]);if(token!==refreshID)return;documents=docs;catalog=cat;ready=true;render();}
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
 busy=true;render();reportStatus('Импортируем PDF…');
 try{const r=await fn();if(r.items?.length||r.truncated){showReport(r);reportStatus('Импорт завершён. Проверьте и привяжите добавленные документы.','success');}else reportStatus('Файлы не выбраны или папка не содержит PDF.');
 await refreshDocuments();}
 catch(err){reportStatus(message(err),'error');}
 finally{busy=false;render();}
}
function confirmHide():Promise<boolean>{
 const d=el<HTMLDialogElement>('doc-archive-dialog');d.returnValue='cancel';
 return new Promise(resolve=>{d.addEventListener('close',()=>resolve(d.returnValue==='ok'),{once:true});d.showModal();});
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
 s.value=selected===null?'':String(selected);s.disabled=!p;
}
function openLink(d:DocumentRow){
 current=d;
 const s=el<HTMLSelectElement>('link-property');s.replaceChildren(new Option('Без объекта',''));
 for(const p of catalog.properties.filter(p=>p.active||p.id===d.propertyId))s.add(new Option(p.name+(p.active?'':' (архив)'),String(p.id)));
 s.value=d.propertyId===null?'':String(d.propertyId);
 accountChoices(d.accountId);el<HTMLInputElement>('link-period').value=d.period;
 el('link-name').textContent=d.originalName;el('link-error').hidden=true;linkDialog.showModal();
}
async function saveLink(event:Event){
 event.preventDefault();if(!current||busy)return;
 const d=current,p=Number(el<HTMLSelectElement>('link-property').value)||null,a=Number(el<HTMLSelectElement>('link-account').value)||null;
 busy=true;el<HTMLButtonElement>('link-save').disabled=true;el<HTMLButtonElement>('link-cancel').disabled=true;
 try{await getService()!.LinkDocument({id:d.id,propertyId:p,accountId:a,period:el<HTMLInputElement>('link-period').value});linkDialog.close();await refreshDocuments();reportStatus('Привязка сохранена.','success');}
 catch(err){if(linkDialog.open){el('link-error').hidden=false;el('link-error').textContent=message(err);}else reportStatus(message(err),'error');}
 finally{busy=false;el<HTMLButtonElement>('link-save').disabled=false;el<HTMLButtonElement>('link-cancel').disabled=false;render();}
}
function previewControls(){
 el<HTMLButtonElement>('pdf-prev').disabled=!pdf||previewBusy||pageNumber<=1;
 el<HTMLButtonElement>('pdf-next').disabled=!pdf||previewBusy||pageNumber>=pdf.numPages;
 el<HTMLButtonElement>('pdf-zoom').disabled=!pdf||previewBusy;
 el<HTMLButtonElement>('pdf-export').disabled=!current||!getDesktop()||previewBusy;
 el('pdf-page').textContent=pdf?pageNumber+' / '+pdf.numPages:'—';
 el('pdf-zoom').textContent=zoom?'По ширине':'Увеличить';
}
async function closePreview(){
 generation++;previewBusy=false;const task=loading;loading=undefined;pdf=undefined;
 rendering?.cancel();rendering=undefined;canvas.hidden=true;canvas.width=0;canvas.height=0;
 if(task)try{await task.destroy();}catch{/* preview closed */}
}
async function openPreview(d:DocumentRow){
 if(pdfDialog.open)return;
 await closePreview();
 current=d;const token=++generation;pageNumber=1;zoom=false;previewBusy=true;previewControls();
 el('pdf-status').hidden=false;el('pdf-status').textContent='Загружаем оригинал…';el('pdf-name').textContent=d.originalName;
 pdfDialog.showModal();
 try{
  const path='./pdfjs/pdf.min.mjs';
  library??=await import(path) as typeof import('pdfjs-dist');
  if(token!==generation)return;
  library.GlobalWorkerOptions.workerSrc=new URL('./pdfjs/pdf.worker.min.mjs',location.href).href;
  const raw=await getService()!.PreviewDocument(d.id);if(token!==generation)return;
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
 window.addEventListener('dragover',e=>e.preventDefault());window.addEventListener('drop',e=>e.preventDefault());
 el('import-files').addEventListener('click',()=>void runImport(()=>getDesktop()!.ChoosePDFs()));
 el('import-folder').addEventListener('click',()=>void runImport(()=>getDesktop()!.ChooseFolder()));
 for(const id of ['document-filter','unlinked-only','hidden-docs'])el(id).addEventListener('change',render);
 el('doc-archive-cancel').addEventListener('click',()=>el<HTMLDialogElement>('doc-archive-dialog').close('cancel'));
 el('doc-archive-confirm').addEventListener('click',()=>el<HTMLDialogElement>('doc-archive-dialog').close('ok'));
 el('link-property').addEventListener('change',()=>accountChoices(null));
 el('link-form').addEventListener('submit',e=>void saveLink(e));
 el('link-cancel').addEventListener('click',()=>{if(!busy)linkDialog.close();});
 linkDialog.addEventListener('cancel',e=>{if(busy)e.preventDefault();});
 el('pdf-close').addEventListener('click',()=>pdfDialog.close());
 pdfDialog.addEventListener('close',()=>void closePreview());
 el('pdf-prev').addEventListener('click',()=>{if(pdf&&!previewBusy&&pageNumber>1){pageNumber--;void renderPage();}});
 el('pdf-next').addEventListener('click',()=>{if(pdf&&!previewBusy&&pageNumber<pdf.numPages){pageNumber++;void renderPage();}});
 el('pdf-zoom').addEventListener('click',()=>{if(pdf&&!previewBusy){zoom=!zoom;void renderPage();}});
 el('pdf-export').addEventListener('click',async()=>{if(!current||previewBusy)return;try{if(await getDesktop()!.ExportPDF(current.id))reportStatus('Оригинал сохранён.','success');}catch(err){el('pdf-status').textContent=message(err);el('pdf-status').hidden=false;}});
 await refreshDocuments();
}
export function importDropped(paths:string[]){if(paths.length)void runImport(()=>getService()!.ImportPaths(paths));}
