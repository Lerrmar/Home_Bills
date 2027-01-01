import {extractMeterText} from './extract.js';
type Reading={resource:string;meter:string;unit:string;previous:string;previousDate:string;current:string;currentDate:string;usage:string};
type Doc={id:number;accountId:number|null;period:string;property:string;account:string;provider:string;name:string;scanned:boolean;selected:boolean;readings:Reading[]};
export type MeterService={GetMeters():Promise<Doc[]>;PreviewDocument(id:number):Promise<string>;RecognizeMeters(id:number,text:string):Promise<void>};
const el=<T extends HTMLElement=HTMLElement>(id:string)=>document.getElementById(id) as T;
let svc:()=>MeterService|undefined,blocked:()=>boolean,docs:Doc[]=[],busy=false,loading=false;
export const metersBusy=()=>busy;
const node=<K extends keyof HTMLElementTagNameMap>(tag:K,text='',cls='')=>{const n=document.createElement(tag);n.textContent=text;n.className=cls;return n};
function records(){return docs.flatMap(d=>d.readings.map(r=>({d,r,key:JSON.stringify([d.accountId,r.resource,r.meter,r.unit])})))}
function render(){
 const old=el<HTMLSelectElement>('meter-select').value,sel=el<HTMLSelectElement>('meter-select');sel.replaceChildren(new Option('Все приборы',''));
 const items=records(), keys=new Set<string>();
 for(const {d,r,key} of items){if(!d.selected||keys.has(key))continue;keys.add(key);sel.add(new Option([d.property,d.provider,'ЛС '+d.account,r.resource,'№ '+r.meter].join(' · '),key));}
 if(keys.has(old))sel.value=old;
 const unscanned=docs.filter(d=>!d.scanned).length;
 el('meter-summary').textContent=docs.length+' PDF · не проверено: '+unscanned+' · с показаниями: '+docs.filter(d=>d.readings.length).length;
 const button=el<HTMLButtonElement>('meter-scan');button.disabled=busy||loading||!docs.length;button.textContent=unscanned?'Проверить непроверенные PDF':'Перепроверить до 200 PDF';
 const list=el('meter-table');list.replaceChildren();
 const table=node('table','','stats-table'),head=node('thead'),hr=node('tr');
 for(const h of ['Период / источник','Прибор','Предыдущее','Текущее','Расход из PDF'])hr.append(node('th',h));head.append(hr);table.append(head);
 const body=node('tbody');
 const filtered=items.filter(x=>!sel.value||x.key===sel.value);
 for(const {d,r} of filtered.slice(0,500)){
  const tr=node('tr');
  for(const s of [[d.period||'Период неизвестен',d.property,d.provider,d.name,!d.selected?'Не выбрана актуальной':''].filter(Boolean).join(' · '),r.resource+' · № '+r.meter+(r.unit?' · '+r.unit:''),[r.previous||'—',r.previousDate].filter(Boolean).join(' · '),[r.current||'—',r.currentDate].filter(Boolean).join(' · '),r.usage||'—'])tr.append(node('td',s));body.append(tr);
 }
 table.append(body);if(filtered.length){list.append(table);if(filtered.length>500)list.append(node('p','Первые 500 записей. Выберите прибор для уточнения.','muted'));}else list.append(node('p','Явные индивидуальные показания не найдены.','list-empty'));
 const chart=el('meter-bars');chart.replaceChildren();
 if(!sel.value){chart.append(node('p','Выберите конкретный прибор для графика расхода.','muted'));return}
 const vals=filtered.filter(x=>x.d.selected&&x.r.usage!==''&&x.r.unit).sort((a,b)=>a.d.period.localeCompare(b.d.period));
 if(!vals.length){chart.append(node('p','В выбранных PDF нет явно указанного расхода для этого прибора.','muted'));return}
 const max=Math.max(1,...vals.map(x=>Number(x.r.usage)));
 for(const {d,r} of vals.slice(-36)){const line=node('div','','meter-bar-row'),label=node('span',d.period),track=node('div','','meter-track'),fill=node('div','','meter-fill');fill.style.width=(100*Number(r.usage)/max)+'%';track.append(fill);line.append(label,track,node('span',r.usage+' '+r.unit));chart.append(line)}
}
export async function refreshMeters(){if(loading||busy||!svc())return;loading=true;try{docs=await svc()!.GetMeters();render()}catch{el('meter-status').textContent='Не удалось прочитать показания.'}finally{loading=false;render()}}
export function initMeters(get:()=>MeterService|undefined,isBlocked:()=>boolean){svc=get;blocked=isBlocked;el('meter-select').onchange=render;
 el('meter-scan').onclick=async()=>{if(busy||loading||blocked()||!svc())return;busy=true;render();let failed=0;try {
  const pending=docs.filter(d=>!d.scanned), batch=pending.length?pending.slice(0,200):docs.slice(0,200);
  for(let i=0;i<batch.length;i++){el('meter-status').textContent='Читаем PDF '+(i+1)+' / '+batch.length+'…';try{const text=await extractMeterText(await svc()!.PreviewDocument(batch[i].id));if(!text.trim())throw Error('empty');await svc()!.RecognizeMeters(batch[i].id,text)}catch{failed++}}
  el('meter-status').textContent='Проверено '+(batch.length-failed)+' · без текста / ошибки: '+failed+'.';
 }finally{busy=false;await refreshMeters()}};
 document.addEventListener('bills-changed',()=>{if(!el('meters').hidden)void refreshMeters()});
}
