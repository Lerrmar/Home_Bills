import {pageSlice} from './group-model.js';
import {GroupList} from './group-list.js';
import {groupRows} from './group-model.js';
import {restoreFields,saveFields} from './ui-state.js';
import type {CatalogService,Catalog} from './catalog.js';
export type Filter={from:string;to:string;property:number;provider:number;account:number};
type Totals={accrued:number|null;paid:number;positiveAccrued:number;negativeAccrued:number;coveredPaid:number;known:number;unknown:number};
type Group=Totals&{name:string};
type Row={period:string;account:number;property:string;provider:string;number:string;service:string;status:string;accrued:number|null;payable:number|null;paidFor:number};
type Comparison={label:string;previous:string;current:string;old:number;new:number;matched:number;total:number};
type Anomaly={account:string;period:string;baseline:number;actual:number;percent:number};
type Report={filter:Filter;unassigned:number;total:Totals;months:Group[];years:Group[];properties:Group[];providers:Group[];services:Group[];rows:Row[];comparisons:Comparison[];anomalies:Anomaly[];forecast:{period:string;amount:number|null;covered:number;total:number}};
export type AnalyticsService=CatalogService&{GetAnalytics(f:Filter):Promise<Report>};
const el=<T extends HTMLElement=HTMLElement>(id:string)=>document.getElementById(id) as T;
const node=<K extends keyof HTMLElementTagNameMap>(tag:K,text='',cls='')=>{const n=document.createElement(tag);n.textContent=text;n.className=cls;return n;};
const money=(n:number|null)=>n===null?'—':(n/100).toLocaleString('ru-RU',{style:'currency',currency:'RUB',minimumFractionDigits:2});
const month=(d:Date)=>d.getFullYear().toString().padStart(4,'0')+'-'+String(d.getMonth()+1).padStart(2,'0');
let get:()=>AnalyticsService|undefined,exporter:(f:Filter)=>Promise<boolean>,report:Report|undefined,cat:Catalog|undefined,loading=false,dirty=true,serial=0,exporting=false;
const detailGroups=new GroupList<Row>('stats-detail');
const statsFields=['stats-from','stats-to','stats-property','stats-provider','stats-account','stats-group'] as const;
let restoreStats=true;
export const analyticsBusy=()=>exporting;
function filter():Filter{return {from:el<HTMLInputElement>('stats-from').value,to:el<HTMLInputElement>('stats-to').value,property:Number(el<HTMLSelectElement>('stats-property').value),provider:Number(el<HTMLSelectElement>('stats-provider').value),account:Number(el<HTMLSelectElement>('stats-account').value)}}
function options(id:string,items:{id:number;label:string}[]){const sel=el<HTMLSelectElement>(id),old=sel.value;const opt=node('option','Все');opt.value='0';sel.replaceChildren(opt);for(const item of items){const o=node('option',item.label);o.value=String(item.id);sel.append(o)}if([...sel.options].some(o=>o.value===old))sel.value=old;}
function renderAccounts(){if(!cat)return;const f=filter();options('stats-account',cat.accounts.filter(a=>(!f.property||a.propertyId===f.property)&&(!f.provider||a.providerId===f.provider)).map(a=>({id:a.id,label:[cat?.properties.find(p=>p.id===a.propertyId)?.name,cat?.providers.find(p=>p.id===a.providerId)?.name,'ЛС '+a.number,a.label,!a.active?'(архив)':''].filter(Boolean).join(' · ')})))}
function table(container:string|HTMLElement,headers:string[],rows:string[][]){const wrap=typeof container==='string'?el(container):container;wrap.replaceChildren();if(!rows.length){wrap.append(node('p','Нет данных по выборке.','list-empty'));return}const t=node('table','','stats-table'),head=node('thead'),hr=node('tr');for(const h of headers){const th=node('th',h);th.scope='col';hr.append(th)}head.append(hr);t.append(head);const body=node('tbody');for(const r of rows){const tr=node('tr');for(const v of r)tr.append(node('td',v));body.append(tr)}t.append(body);wrap.append(t)}
const summaryPages=new Map<string,number>();
function groups(id:string,gs:Group[]){
 const wrap=el(id),focus=(document.activeElement as HTMLElement|null)?.dataset.summaryPage;
 const page=pageSlice(gs,summaryPages.get(id)??0,25);summaryPages.set(id,page.index);
 table(wrap,['Группа','Начислено','Оплачено за период','Оплаты вне столбика','Известно / неизвестно'],page.rows.map(g=>[g.name,money(g.accrued),money(g.paid),money(g.paid-g.coveredPaid),g.known+' / '+g.unknown]));
 if(gs.length>25){const bar=node('div','','group-pager');for(const [label,step,disabled] of [['Предыдущие строки',-1,page.index===0],['Следующие строки',1,page.index===page.last]] as const){const b=node('button',label,'secondary');b.type='button';b.dataset.summaryPage=id+step;b.disabled=disabled;b.onclick=()=>{summaryPages.set(id,page.index+step);groups(id,gs);};bar.append(b);}const caption=node('span',(page.start+1)+'–'+page.end+' из '+gs.length,'muted');caption.setAttribute('aria-live','polite');bar.insertBefore(caption,bar.lastChild);wrap.append(bar);if(focus){const buttons=[...bar.querySelectorAll('button')];(buttons.find(b=>b.dataset.summaryPage===focus&&!b.disabled)??buttons.find(b=>!b.disabled))?.focus({preventScroll:true});}}
 if(id==='stats-groups'&&gs.length>20)wrap.append(node('p','На графике первые 20 групп; таблица и Excel содержат все группы.','muted'));
}
// A single bar shows known positive charges; filling is capped per LS/period
// by the backend. Negative adjustments and payments outside the fill are separate.
function chartColors(){
 const style=getComputedStyle(document.documentElement);
 return {text:style.getPropertyValue('--text').trim(),line:style.getPropertyValue('--line').trim(),charge:style.getPropertyValue('--stats-unpaid').trim(),paid:style.getPropertyValue('--stats-paid').trim(),extra:style.getPropertyValue('--stats-extra').trim(),negative:style.getPropertyValue('--stats-negative').trim()};
}
function diamond(ctx:CanvasRenderingContext2D,x:number,y:number,color:string,size=4){
 ctx.fillStyle=color;ctx.beginPath();ctx.moveTo(x,y-size);ctx.lineTo(x+size,y);ctx.lineTo(x,y+size);ctx.lineTo(x-size,y);ctx.closePath();ctx.fill();
}
function draw(){
 if(!report||el('analytics').hidden)return;
 const c=el<HTMLCanvasElement>('stats-chart'),w=Math.max(300,c.parentElement!.clientWidth-24),h=268,dpr=window.devicePixelRatio||1;
 c.width=Math.floor(w*dpr);c.height=Math.floor(h*dpr);const ctx=c.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);
 const colors=chartColors(),ms=report.months;
 const min=Math.min(0,...ms.map(x=>x.negativeAccrued)),max=Math.max(1,...ms.flatMap(x=>[x.paid,x.positiveAccrued]));
 const left=76,right=w-12,top=18,bottom=h-42,range=max-min,y=(v:number)=>bottom-(v-min)/range*(bottom-top),base=y(0);
 ctx.font='11px Segoe UI';ctx.textAlign='right';ctx.fillStyle=colors.text;ctx.strokeStyle=colors.line;
 for(let i=0;i<=4;i++){const value=min+range*i/4,yy=y(value);ctx.beginPath();ctx.moveTo(left,yy);ctx.lineTo(right,yy);ctx.stroke();ctx.fillText(Math.round(value/100).toLocaleString('ru-RU'),left-6,yy+4)}
 ctx.beginPath();ctx.moveTo(left,base);ctx.lineTo(right,base);ctx.stroke();
 ctx.textAlign='center';const step=(right-left)/Math.max(1,ms.length),bar=Math.max(1,Math.min(32,step*.55)),every=Math.max(1,Math.ceil(ms.length/Math.max(1,Math.floor((right-left)/52))));
 for(let i=0;i<ms.length;i++){
  const m=ms[i],x=left+step*(i+.5);
  if(m.positiveAccrued>0){
   const yy=y(m.positiveAccrued),paidY=y(m.coveredPaid);
   ctx.fillStyle=colors.charge;ctx.fillRect(x-bar/2,yy,bar,base-yy);
   if(m.coveredPaid>0){ctx.fillStyle=colors.paid;ctx.fillRect(x-bar/2,paidY,bar,base-paidY);}
   ctx.strokeStyle=colors.text;ctx.strokeRect(x-bar/2,yy,bar,base-yy);
   if(m.coveredPaid>0&&m.coveredPaid<m.positiveAccrued){ctx.beginPath();ctx.moveTo(x-bar/2,paidY);ctx.lineTo(x+bar/2,paidY);ctx.stroke();}
  }
  if(m.negativeAccrued<0){ctx.fillStyle=colors.negative;ctx.fillRect(x-bar/2,base,bar,y(m.negativeAccrued)-base);}
  if(m.paid>m.coveredPaid)diamond(ctx,x,y(m.paid),colors.extra,Math.min(4,step*.35));
  if(i%every===0||i===ms.length-1){ctx.fillStyle=colors.text;ctx.fillText(m.name.slice(2),x,h-17)}
 }
}
function drawGroup(){
 if(!report||el('analytics').hidden)return;
 const gs=report[el<HTMLSelectElement>('stats-group').value as 'properties'|'providers'|'services'].slice(0,20);
 const c=el<HTMLCanvasElement>('stats-group-chart'),w=Math.max(300,c.parentElement!.clientWidth-24),h=Math.max(70,gs.length*38+18),dpr=window.devicePixelRatio||1;
 c.width=Math.floor(w*dpr);c.height=Math.floor(h*dpr);c.style.height=h+'px';
 const ctx=c.getContext('2d');if(!ctx)return;ctx.scale(dpr,dpr);
 const colors=chartColors(),left=Math.min(180,w*.40),right=w-10,min=Math.min(0,...gs.map(x=>x.negativeAccrued)),max=Math.max(1,...gs.flatMap(g=>[g.positiveAccrued,g.paid])),x=(v:number)=>left+(v-min)/(max-min)*(right-left),base=x(0);
 ctx.font='12px Segoe UI';ctx.textAlign='left';ctx.strokeStyle=colors.line;ctx.beginPath();ctx.moveTo(base,0);ctx.lineTo(base,h);ctx.stroke();
 for(let i=0;i<gs.length;i++){const g=gs[i],y=8+i*38;ctx.fillStyle=colors.text;let name=g.name;while(ctx.measureText(name).width>left-8&&name.length>1)name=name.slice(0,-2)+'…';ctx.fillText(name,2,y+15);
  if(g.positiveAccrued>0){
   const end=x(g.positiveAccrued),paidEnd=x(g.coveredPaid);
   ctx.fillStyle=colors.charge;ctx.fillRect(base,y,end-base,20);
   if(g.coveredPaid>0){ctx.fillStyle=colors.paid;ctx.fillRect(base,y,paidEnd-base,20);}
   ctx.strokeStyle=colors.text;ctx.strokeRect(base,y,end-base,20);
   if(g.coveredPaid>0&&g.coveredPaid<g.positiveAccrued){ctx.beginPath();ctx.moveTo(paidEnd,y);ctx.lineTo(paidEnd,y+20);ctx.stroke();}
  }
  if(g.negativeAccrued<0){ctx.fillStyle=colors.negative;ctx.fillRect(x(g.negativeAccrued),y,base-x(g.negativeAccrued),20);}
  if(g.paid>g.coveredPaid)diamond(ctx,x(g.paid),y+10,colors.extra);
 }
}
function rows(){
 if(!report)return;
 const accounts=new Map(cat?.accounts.map(a=>[a.id,a])),properties=new Map(cat?.properties.map(p=>[p.id,p]));
 const groups=groupRows(report.rows,r=>{const a=accounts.get(r.account),p=a&&properties.get(a.propertyId);return {key:String(r.account),section:p?.name||r.property||'Объект не указан',label:[r.provider,'ЛС '+r.number,r.service].filter(Boolean).join(' · ')}},(a,b)=>a.section.localeCompare(b.section,'ru')||a.label.localeCompare(b.label,'ru')||a.key.localeCompare(b.key));
 detailGroups.render(el('stats-detail'),{groups,empty:'Нет данных по выборке.',summary:g=>g.rows.length+' периодов · Начислено (известно): '+money(g.rows.some(r=>r.accrued!==null)?g.rows.reduce((n,r)=>n+(r.accrued??0),0):null)+' · Оплачено: '+money(g.rows.reduce((n,r)=>n+r.paidFor,0)),render:(items,target)=>{target.classList.add('stats-table-wrap');table(target,['Месяц','Статус','Начислено','К оплате по PDF','Оплачено за период'],items.map(r=>[r.period,r.status,money(r.accrued),money(r.payable),money(r.paidFor)]))}});
}
function render(){
 if(!report)return;el('stats-note').textContent='Оплаченная часть ограничена начислением каждого ЛС за период. Ромб — общая сумма оплат, если часть не помещается в начисления или начисление неизвестно. Это не подтверждённая переплата или долг поставщика. Не складывайте суммы к оплате разных месяцев: они могут включать один перенесённый долг. Отрицательные перерасчёты показаны отдельно.'+(report.unassigned?' · В архиве без ЛС/периода: '+report.unassigned+' PDF (по всем объектам).':'');el('stats-accrued').textContent=money(report.total.accrued);el('stats-paid').textContent=money(report.total.paid);el('stats-coverage').textContent=report.total.known+' известных · '+report.total.unknown+' неизвестных ЛС-месяцев';
 el('stats-forecast').textContent=money(report.forecast.amount);el('stats-forecast-note').textContent=report.forecast.period+' · '+report.forecast.covered+' из '+report.forecast.total+' действующих ЛС'+(report.forecast.covered<report.forecast.total?' · неполная оценка':'');
 groups('stats-months',report.months);groups('stats-years',report.years);groups('stats-groups',report[el<HTMLSelectElement>('stats-group').value as 'properties'|'providers'|'services']);draw();drawGroup();rows();
 const comp=el('stats-comparisons');comp.replaceChildren();for(const c of report.comparisons){const r=node('div','','catalog-row');const info=node('div','','row-info');info.append(node('strong',c.label),node('p',c.previous+' → '+c.current+' · '+c.matched+' из '+c.total+' сопоставимых ЛС','muted'),node('div',c.matched?money(c.old)+' → '+money(c.new)+' · '+(c.new>c.old?'+':'')+money(c.new-c.old):'Недостаточно сопоставимых данных'));r.append(info);comp.append(r)}
 const an=el('stats-anomalies');an.replaceChildren();if(!report.anomalies.length)an.append(node('p','Рост по заданному правилу не найден или недостаточно истории.','list-empty'));for(const a of report.anomalies.slice(0,100)){const r=node('div','','catalog-row');const info=node('div','','row-info');info.append(node('strong',a.account),node('p',a.period+' · '+money(a.baseline)+' → '+money(a.actual),'muted'));r.append(info,node('strong','+'+a.percent.toFixed(1)+'%','stats-growth'));an.append(r)}if(report.anomalies.length>100)an.append(node('p','Первые 100 событий. Полный список в Excel.','list-empty'));
}
export async function refreshAnalytics(){
 if(!get?.()||el('analytics').hidden)return;
 if(loading){dirty=true;return}
 loading=true;const id=++serial;el('stats-status').textContent='Расчёт…';el<HTMLButtonElement>('stats-export').disabled=true;
 try{const nextCatalog=await get()!.GetCatalog();if(id!==serial)return;cat=nextCatalog;options('stats-property',cat.properties.map(p=>({id:p.id,label:p.name+(!p.active?' (архив)':'')})));options('stats-provider',cat.providers.map(p=>({id:p.id,label:p.name+(!p.active?' (архив)':'')})));if(restoreStats){restoreFields(['stats-property','stats-provider']);renderAccounts();restoreFields(['stats-account','stats-group']);restoreStats=false;}else renderAccounts();const f=filter();dirty=false;const data=await get()!.GetAnalytics(f);if(id!==serial)return;report=data;render();el('stats-status').textContent=dirty?'Данные изменились — обновите отчёт.':'Отчёт обновлён';el<HTMLButtonElement>('stats-export').disabled=dirty||exporting}
 catch(e){if(id!==serial)return;report=undefined;el('stats-status').textContent=typeof e==='string'?e:'Не удалось построить отчёт';for(const id of ['stats-accrued','stats-paid','stats-forecast'])el(id).textContent='—';el('stats-coverage').textContent='Нет данных';el('stats-forecast-note').textContent='Нет данных';for(const id of ['stats-months','stats-years','stats-groups','stats-comparisons','stats-anomalies','stats-detail'])el(id).replaceChildren();for(const id of ['stats-chart','stats-group-chart'])el<HTMLCanvasElement>(id).getContext('2d')?.clearRect(0,0,10000,10000)}
 finally{loading=false;}
}
export function initAnalytics(bridge:()=>AnalyticsService|undefined,write:(f:Filter)=>Promise<boolean>){
 get=bridge;exporter=write;const now=new Date(),end=new Date(now.getFullYear(),now.getMonth(),1),start=new Date(end.getFullYear(),end.getMonth()-11,1);el<HTMLInputElement>('stats-from').value=month(start);el<HTMLInputElement>('stats-to').value=month(end);restoreFields(['stats-from','stats-to']);
 function changed(){dirty=true;el<HTMLButtonElement>('stats-export').disabled=true;el('stats-status').textContent='Нажмите «Построить отчёт» для новых параметров.';}
 el('stats-form').addEventListener('submit',e=>{e.preventDefault();void refreshAnalytics()});
 for(const id of ['stats-from','stats-to','stats-property','stats-provider','stats-account'])el(id).addEventListener('change',()=>{if(id==='stats-property'||id==='stats-provider')renderAccounts();saveFields(statsFields);detailGroups.resetPage();changed()});
 el('stats-group').onchange=()=>{summaryPages.delete('stats-groups');saveFields(['stats-group']);if(report){groups('stats-groups',report[el<HTMLSelectElement>('stats-group').value as 'properties'|'providers'|'services']);drawGroup()}};
 el('stats-export').onclick=async()=>{if(!report||dirty||exporting)return;exporting=true;el<HTMLButtonElement>('stats-export').disabled=true;try{const ok=await exporter(report.filter);if(ok)el('stats-status').textContent='Excel сохранён.'}catch(e){el('stats-status').textContent=typeof e==='string'?e:'Не удалось сохранить Excel'}finally{exporting=false;el<HTMLButtonElement>('stats-export').disabled=dirty}};
 document.addEventListener('ui-reset',()=>{summaryPages.clear();serial++;restoreStats=true;report=undefined;el<HTMLInputElement>('stats-from').value=month(start);el<HTMLInputElement>('stats-to').value=month(end);for(const id of ['stats-property','stats-provider','stats-account','stats-group'])el<HTMLSelectElement>(id).selectedIndex=0;dirty=true;});
 el('stats-reset').onclick=()=>{el<HTMLInputElement>('stats-from').value=month(start);el<HTMLInputElement>('stats-to').value=month(end);for(const id of ['stats-property','stats-provider','stats-account'])el<HTMLSelectElement>(id).selectedIndex=0;renderAccounts();saveFields(statsFields);detailGroups.resetPage();void refreshAnalytics()};
 document.addEventListener('bills-changed',()=>{dirty=true;if(!el('analytics').hidden)void refreshAnalytics();});window.addEventListener('resize',()=>{draw();drawGroup()});
}
