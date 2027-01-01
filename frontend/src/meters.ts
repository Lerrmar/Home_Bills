import {extractMeterText} from './extract.js';
import {GroupList} from './group-list.js';
import {groupRows} from './group-model.js';
import {MeterScanQueue,meterRecords,monthlyUsage,usageSummary,type MeterDoc,type MeterRecord} from './meter-model.js';
import {readUI,saveFields} from './ui-state.js';
import {validPeriod} from './archive-model.js';
export type MeterService={GetMeters():Promise<MeterDoc[]>;PreviewDocument(id:number):Promise<string>;RecognizeMeters(id:number,text:string):Promise<void>};
const el=<T extends HTMLElement=HTMLElement>(id:string)=>document.getElementById(id) as T;
let svc:()=>MeterService|undefined,blocked:()=>boolean,docs:MeterDoc[]=[],items:MeterRecord[]=[],busy=false,loading=false,restorePending=true,generation=0,dirty=false;
const queue=new MeterScanQueue();
const history=new GroupList<MeterRecord>('meters-history'),fields=['meter-property','meter-resource','meter-select','meter-year'] as const;
export const metersBusy=()=>busy;
const node=<K extends keyof HTMLElementTagNameMap>(tag:K,text='',cls='')=>{const n=document.createElement(tag);n.textContent=text;n.className=cls;return n};
const value=(id:string)=>el<HTMLSelectElement>(id).value;
const format=(n:number|null)=>n===null?'—':n.toLocaleString('ru-RU',{maximumFractionDigits:6});
function options(id:string,values:Map<string,string>,placeholder:string,defaultValue=''){
 const sel=el<HTMLSelectElement>(id),old=restorePending?readUI(id):sel.value,all=id==='meter-year'?'all':'';
 sel.replaceChildren(new Option(placeholder,all));
 for(const [key,label] of values)sel.add(new Option(label,key));
 sel.value=values.has(old)||old===all?old:defaultValue||all;
}
function identity({d,r}:MeterRecord){return [d.property,d.provider,d.account?'ЛС '+d.account:'ЛС не указан',r.resource,'№ '+r.meter,r.unit].filter(Boolean).join(' · ')}
function filters(){
 const props=new Map<string,string>();
 for(const {d} of items)if(d.propertyId!==null)props.set(String(d.propertyId),d.property||'Объект');
 options('meter-property',props,'Все объекты');
 const scoped=items.filter(x=>!value('meter-property')||String(x.d.propertyId)===value('meter-property'));
 options('meter-resource',new Map(scoped.map(x=>[x.r.resource,x.r.resource])),'Все ресурсы');
 const resource=scoped.filter(x=>!value('meter-resource')||x.r.resource===value('meter-resource'));
 const meters=new Map<string,string>();
 for(const x of resource)if(!meters.has(x.key))meters.set(x.key,identity(x));
 options('meter-select',meters,'Все приборы');
 const filtered=resource.filter(x=>!value('meter-select')||x.key===value('meter-select'));
 const years=[...new Set(filtered.map(x=>x.d.period).filter(validPeriod).map(p=>p.slice(0,4)))].sort().reverse();
 options('meter-year',new Map(years.map(y=>[y,y])),'Все годы',years[0]??'');
 // For a new installation prefer the most recent available year, never the current year by guess.
 if(restorePending&&!readUI('meter-year')&&years.length)el<HTMLSelectElement>('meter-year').value=years[0];
 restorePending=false;
 return filtered;
}
function drawChart(filtered:MeterRecord[]){
 const chart=el('meter-bars');chart.replaceChildren();const key=value('meter-select'),year=value('meter-year');
 const exact=filtered.find(x=>x.key===key&&x.d.selected&&x.r.unit);
 if(!key||!/^\d{4}$/.test(year)||!exact){chart.append(node('p','Выберите год и конкретный прибор для помесячного расхода.','muted'));return}
 const months=monthlyUsage(filtered,key,year),totals=usageSummary(months),unit=exact.r.unit;
 const cards=node('div','','meter-metrics');
 for(const [label,n] of [[totals.count===12?'Расход за год':'Расход за известные месяцы',totals.total],['Среднее за известный месяц',totals.average],['К предыдущему месяцу'+(totals.last?' ('+totals.last+')':''),totals.change]] as const){
  const c=node('article','','metric');c.append(node('span',label),node('strong',format(n)+(n===null?'':' '+unit)));cards.append(c)
 }
 chart.append(cards,node('p','Известно '+totals.count+' из 12 месяцев · расход только из актуальных подтверждённых PDF. «—» — нет данных, «!» — несколько записей; 0 — известный ноль.','muted'));
 const grid=node('div','','meter-month-grid'),max=Math.max(1,...months.map(m=>m.usage??0));
 const labels=['Янв','Фев','Мар','Апр','Май','Июн','Июл','Авг','Сен','Окт','Ноя','Дек'];
 months.forEach((m,i)=>{
  const col=node('div','','meter-month'),amount=node('strong',m.state==='conflict'?'!':format(m.usage)),track=node('div','','meter-month-track');
  if(m.usage!==null){const fill=node('div','','meter-month-fill');fill.style.height=(100*m.usage/max)+'%';if(m.usage===0)fill.classList.add('meter-zero');track.append(fill);}
  else track.classList.add('meter-unknown');
  col.title=m.period+' · '+(m.state==='conflict'?'Несколько записей, расход не суммируется':m.usage===null?'Нет данных':format(m.usage)+' '+unit);
  col.append(amount,track,node('span',labels[i]));grid.append(col)
 });chart.append(grid);
}
function render(){
 const filtered=filters(),year=value('meter-year'),selected=filtered.filter(x=>!year||year==='all'||x.d.period.slice(0,4)===year);
 const unscanned=docs.filter(d=>!d.scanned).length;
 el('meter-summary').textContent=docs.length+' PDF · не проверено: '+unscanned+' · с показаниями: '+docs.filter(d=>d.readings.length).length;
 const button=el<HTMLButtonElement>('meter-scan');button.disabled=busy||loading||!docs.length;const remaining=queue.remaining(docs);button.textContent=remaining&&remaining<docs.length?'Следующая партия · осталось '+remaining:unscanned?'Проверить архив (до 200 PDF)':'Перепроверить архив (до 200 PDF)';
 const groups=groupRows(selected,x=>{const y=validPeriod(x.d.period)?x.d.period.slice(0,4):'Период неизвестен';return {key:JSON.stringify([y,x.key]),label:identity(x),section:y}},(a,b)=>b.section.localeCompare(a.section)||a.label.localeCompare(b.label,'ru')||a.key.localeCompare(b.key));
 history.render(el('meter-table'),{groups,empty:'Явные индивидуальные показания по выбранным условиям не найдены.',disabled:busy||loading,render:(rows,target)=>{
  target.classList.add('stats-table-wrap');
  const table=node('table','','stats-table'),head=node('thead'),hr=node('tr');
  for(const h of ['Период / источник','Предыдущее','Текущее','Расход из PDF']){const th=node('th',h);th.scope='col';hr.append(th)}head.append(hr);table.append(head);
  const body=node('tbody');
  for(const {d,r} of rows){const tr=node('tr');for(const s of [[d.period||'Период неизвестен',d.name,!d.selected?'Не выбрана актуальной':''].filter(Boolean).join(' · '),[r.previous||'—',r.previousDate].filter(Boolean).join(' · '),[r.current||'—',r.currentDate].filter(Boolean).join(' · '),r.usage===''?'—':r.usage+' '+r.unit])tr.append(node('td',s));body.append(tr)}
  table.append(body);target.append(table);
 }});drawChart(filtered);
}
export async function refreshMeters(){if(!svc())return;if(loading||busy){dirty=true;return;}loading=true;dirty=false;const token=generation;try{const next=await svc()!.GetMeters();if(token!==generation)return;docs=next;items=meterRecords(docs)}catch{if(token!==generation)return;el('meter-status').textContent='Не удалось прочитать показания.';docs=[];items=[]}finally{loading=false;if(token===generation)render();if((dirty||token!==generation)&&!el('meters').hidden)void refreshMeters()}}
export function initMeters(get:()=>MeterService|undefined,isBlocked:()=>boolean){svc=get;blocked=isBlocked;
 for(const id of fields)el(id).onchange=()=>{history.resetPage();render();saveFields(fields)};
 el('meter-reset').onclick=()=>{for(const id of fields)el<HTMLSelectElement>(id).value='';history.resetPage();render();saveFields(fields)};
 document.addEventListener('ui-reset',()=>{generation++;dirty=true;queue.reset();restorePending=true;docs=[];items=[];for(const id of fields)el<HTMLSelectElement>(id).value='';});
 el('meter-scan').onclick=async()=>{if(busy||loading||blocked()||!svc())return;busy=true;render();let failed=0;try {
  const batch=queue.next(docs);
  for(let i=0;i<batch.length;i++){el('meter-status').textContent='Читаем PDF '+(i+1)+' / '+batch.length+'…';try{const text=await extractMeterText(await svc()!.PreviewDocument(batch[i].id));if(!text.trim())throw Error('empty');await svc()!.RecognizeMeters(batch[i].id,text)}catch{failed++}finally{queue.done(batch[i].id)}}
  el('meter-status').textContent='Проверено '+(batch.length-failed)+' · без текста / ошибки: '+failed+'. '+(queue.remaining(docs)?'Осталось в проходе: '+queue.remaining(docs)+'.':'Проход завершён. Ошибки можно повторить следующим проходом.');
 }finally{busy=false;await refreshMeters()}};
 document.addEventListener('bills-changed',()=>{if(!el('meters').hidden)void refreshMeters()});
}
