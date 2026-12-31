import {initResearch,openResearch,researchBusy,type ResearchService} from "./research.js";
export type Connection = {code:string;name:string;url:string;profileExists:boolean;status:string;lastOpened:string;markedAt:string};
export type ConnectionService = ResearchService & {List():Promise<Connection[]>;Open(code:string):Promise<void>;Mark(code:string,signedIn:boolean):Promise<void>;Forget(code:string,confirmation:string):Promise<void>};
const el=<T extends HTMLElement>(id:string)=>document.getElementById(id) as T;
let service:()=>ConnectionService|undefined;
let rows:Connection[]=[];
let busy=false;
let selected:Connection|undefined;
const labels:Record<string,string>={not_created:'Профиль не создан',unverified:'Вход не проверен',manual:'Вход отмечен вручную · срок не проверен',reauth:'Требуется повторный вход (ручная отметка)',error:'Профиль недоступен'};
function message(text:string,error=false){const node=el('connection-message');node.textContent=text;node.className='status'+(error?' error':'');node.hidden=!text;}
function date(value:string){if(!value)return '—';const d=new Date(value);return Number.isNaN(d.getTime())?'—':d.toLocaleString('ru-RU');}
function render(){
 const list=el('connection-list');list.replaceChildren();
 el<HTMLButtonElement>('connection-refresh').disabled=busy||researchBusy();
 for(const c of rows){
  const row=document.createElement('article');row.className='catalog-row connection-row';row.dataset.provider=c.code;
  const info=document.createElement('div');info.className='row-info';
  const name=document.createElement('div');name.className='row-title';name.textContent=c.name;
  const url=document.createElement('div');url.className='muted row-detail';url.textContent=c.url;
  const status=document.createElement('div');status.className='connection-state '+c.status;status.textContent=labels[c.status]??'Неизвестный статус';
  const times=document.createElement('div');times.className='muted row-detail';times.textContent='Открытие: '+date(c.lastOpened)+(c.markedAt?' · Отметка: '+date(c.markedAt):'');
  info.append(name,url,status,times);
  const actions=document.createElement('div');actions.className='row-actions connection-actions';
  const button=(label:string,cls:string,disabled:boolean,handler:()=>void)=>{const b=document.createElement('button');b.type='button';b.className=cls;b.textContent=label;b.disabled=busy||researchBusy()||disabled;b.addEventListener('click',handler);actions.append(b);};
  button(c.profileExists?'Открыть кабинет':'Войти','action',c.status==='error',()=>void action(s=>s.Open(c.code),'Браузер запущен. Войдите вручную и проверьте отдельный профиль.'));
  button('Вход выполнен','secondary',!c.lastOpened||c.status==='error',()=>void action(s=>s.Mark(c.code,true),'Ручная отметка сохранена. Срок сессии не проверен.'));
  button('Нужен вход','secondary',!c.lastOpened||c.status==='error',()=>void action(s=>s.Mark(c.code,false),'Отмечена необходимость повторного входа.'));
  button('Исследовать сайт','secondary',!c.profileExists||c.status==='error',()=>openResearch(c));
  button('Удалить профиль','secondary',!c.profileExists&&c.status!=='error',()=>{
   selected=c;el('connection-forget-name').textContent=c.name;el<HTMLInputElement>('connection-confirm').value='';el<HTMLButtonElement>('connection-forget-submit').disabled=true;el<HTMLDialogElement>('connection-forget').showModal();
  });
  row.append(info,actions);list.append(row);
 }
}
function errorText(e:unknown){return typeof e==='string'?e:e instanceof Error?e.message:'Не удалось выполнить операцию.';}
export async function refreshConnections(){
 if(busy||researchBusy())return;busy=true;render();
 try{const s=service?.();if(!s)throw new Error('Подключения доступны в Windows-приложении.');rows=await s.List();message('');}
 catch(e){rows=[];message(errorText(e),true);}
 finally{busy=false;render();}
}
async function action(fn:(s:ConnectionService)=>Promise<void>,success:string){
 if(busy||researchBusy())return;busy=true;render();let error='';
 try{const s=service?.();if(!s)throw new Error('Локальный модуль недоступен.');await fn(s);}
 catch(e){error=errorText(e);}
 try{const s=service?.();if(s)rows=await s.List();}
 catch(e){rows=[];if(!error)error=errorText(e);}
 finally{busy=false;render();message(error||success,!!error);}
}
export function initConnections(getService:()=>ConnectionService|undefined,exportResearch:()=>Promise<boolean>){
 service=getService;
 initResearch(getService,exportResearch,render);
 el('connection-refresh').addEventListener('click',()=>void refreshConnections());
 const d=el<HTMLDialogElement>('connection-forget'), input=el<HTMLInputElement>('connection-confirm'), submit=el<HTMLButtonElement>('connection-forget-submit');
 input.addEventListener('input',()=>{submit.disabled=input.value!=='УДАЛИТЬ';});
 el('connection-forget-cancel').addEventListener('click',()=>d.close());
 el('connection-forget-form').addEventListener('submit',e=>{e.preventDefault();if(!selected||input.value!=='УДАЛИТЬ'||busy)return;const code=selected.code;d.close();void action(s=>s.Forget(code,input.value),'Локальный профиль удалён. Квитанции и платежи сохранены.');});
 d.addEventListener('close',()=>{selected=undefined;});
}
