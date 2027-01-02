import {pageSlice} from './group-model.js';
import type {CatalogService} from './catalog.js';
type Rule={accountId:number;expectedDay:number;paymentDay:number;leadDays:number;startPeriod:string};
type Notice={key:string;kind:'new'|'review'|'missing'|'due';detail:string;period:string;createdAt:string;readAt:string;resolvedAt:string};
type State={items:Notice[];rules:Rule[]};
export type NoticeTarget={page:'overview';accountId:number;period:string}|{page:'documents';hash:string;period:string};
// The persisted key is the identity, not human-readable details or a guessed account.
export function noticeTarget(n:Notice):NoticeTarget|null{
 if(n.resolvedAt)return null;
 if(n.kind==='due'||n.kind==='missing'){
  const m=/^(due|missing):([1-9]\d*):(\d{4}-(?:0[1-9]|1[0-2]))$/.exec(n.key);
  if(!m||m[1]!==n.kind||m[3]!==n.period||m[3].startsWith('0000')||!Number.isSafeInteger(Number(m[2])))return null;
  return {page:'overview',accountId:Number(m[2]),period:m[3]};
 }
 const m=/^(new|review):([a-f0-9]{64})$/.exec(n.key);
 return m&&m[1]===n.kind?{page:'documents',hash:m[2],period:n.period}:null;
}
export type NotificationService=CatalogService & {GetNotifications():Promise<State>;SaveReminderRule(r:Rule):Promise<void>;ReadNotification(key:string):Promise<void>};
const el=<T extends HTMLElement=HTMLElement>(id:string)=>document.getElementById(id) as T;
let service:()=>NotificationService|undefined;
let report:(message:string,type?:string)=>void;
let navigate:(target:NoticeTarget)=>void;
let data:State={items:[],rules:[]}, loading=false,again=false,dirty=false,mutating=false,page=0,ready=false;
export const notificationsBusy=()=>mutating;
const labels={new:'Новая квитанция',review:'Требуется проверка',missing:'Нет квитанции',due:'Напоминание об оплате'};
function make<K extends keyof HTMLElementTagNameMap>(tag:K,text='',cls=''){const n=document.createElement(tag);n.textContent=text;n.className=cls;return n;}
function render(){
 const count=data.items.filter(n=>!n.readAt&&!n.resolvedAt).length;
 const badge=el('notice-badge');badge.textContent=String(count);badge.hidden=count===0;
 el('notice-summary').textContent=count+' непрочитанных · '+data.items.filter(n=>!n.resolvedAt).length+' активных';
 const list=el('notice-list'),active=document.activeElement as HTMLElement|null;
 const readAll=el<HTMLButtonElement>('notice-read-all'),refresh=el<HTMLButtonElement>('notice-refresh');
 const visible=!el('notifications').hidden;
 const focus=active&&list.contains(active)?active.dataset.noticeControl:undefined;
 const focusKey=active&&list.contains(active)?active.dataset.noticeKey:undefined;
 const hadFocus=!!active&&list.contains(active);
 const oldRows=[...list.querySelectorAll<HTMLElement>('.catalog-row')];
 const oldIndex=active?oldRows.findIndex(row=>row.contains(active)):-1;
 readAll.disabled=!ready||mutating||count===0;
 // Capture focus before disabling the header action (Chromium may otherwise
 // move it to BODY). Never take focus from another page.
 if(visible&&active===readAll&&readAll.disabled)refresh.focus();
 list.replaceChildren();
 const unread=el<HTMLInputElement>('notice-unread').checked,history=el<HTMLInputElement>('notice-history').checked;
 const shown=data.items.filter(n=>(!n.resolvedAt||history)&&(!unread||(!n.readAt&&!n.resolvedAt)||Boolean(n.resolvedAt&&history)));
 if(!shown.length)list.append(make('p',ready?'Нет уведомлений по выбранному фильтру.':'Загрузка уведомлений…','list-empty'));
 const slice=pageSlice(shown,page,50);page=slice.index;
 for(const n of slice.rows){
  const row=make('div','','catalog-row'),info=make('div','','row-info'),actions=make('div','','row-actions');
  info.append(make('strong',labels[n.kind]+(n.resolvedAt?' · устранено':''),!n.readAt&&!n.resolvedAt?'notice-unread':''),make('div',n.detail,'row-detail'),make('div',[n.period,new Date(n.createdAt).toLocaleDateString('ru-RU'),n.readAt?'Прочитано':''].filter(Boolean).join(' · '),'muted'));
  if(!n.readAt&&!n.resolvedAt){const b=make('button','Прочитано','secondary');b.dataset.noticeKey=n.key;b.dataset.noticeControl='read';b.disabled=mutating;b.onclick=()=>void mark(n.key);actions.append(b);}
  const target=noticeTarget(n);if(target){const b=make('button',target.page==='overview'?'Открыть счёт':'Открыть квитанцию','secondary');b.dataset.noticeKey=n.key;b.dataset.noticeControl='open';b.onclick=()=>navigate(target);actions.append(b);}
  row.append(info,actions);list.append(row);
 }
 if(shown.length>50){const bar=make('div','','group-pager');for(const [label,step,off] of [['Предыдущие уведомления',-1,page===0],['Следующие уведомления',1,page===slice.last]] as const){const b=make('button',label,'secondary');b.type='button';b.disabled=off;b.dataset.noticeControl=String(step);b.onclick=()=>{page+=step;render();};bar.append(b);}const caption=make('span',(slice.start+1)+'–'+slice.end+' из '+shown.length,'muted');caption.setAttribute('aria-live','polite');bar.insertBefore(caption,bar.lastChild);list.append(bar); }
 if(hadFocus&&visible){
  const buttons=[...list.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')];
  const exact=buttons.find(b=>b.dataset.noticeKey===focusKey&&b.dataset.noticeControl===focus);
  const sameRow=focusKey?buttons.find(b=>b.dataset.noticeKey===focusKey):undefined;
  const siblingPager=!focusKey?buttons.find(b=>!b.dataset.noticeKey):undefined;
  // When an unread row disappears, prefer the row now occupying its position,
  // then the closest surviving neighbour. Do not send a user at the bottom of
  // a long page back to an offscreen first row.
  let nearby:HTMLButtonElement|undefined;
  if(focusKey&&oldIndex>=0&&!exact&&!sameRow){
   const rows=[...list.querySelectorAll<HTMLElement>('.catalog-row')];
   const start=Math.min(oldIndex,rows.length-1);
   for(let distance=0;distance<rows.length&&!nearby;distance++){
    for(const index of new Set([start+distance,start-distance])){
     if(index<0||index>=rows.length)continue;
     const actions=[...rows[index].querySelectorAll<HTMLButtonElement>('button:not(:disabled)')];
     nearby=actions.find(b=>b.dataset.noticeControl===focus)??actions[0];
     if(nearby)break;
    }
   }
  }
  const target=exact??sameRow??nearby??siblingPager??buttons[0]??refresh;
  target.focus({preventScroll:true});
  // Stable background refresh preserves the user's scroll. A replacement
  // target, however, must be visible to a keyboard user.
  if(!exact)target.scrollIntoView({block:'nearest',inline:'nearest'});
 }

}
function renderRule(){
 const id=Number(el<HTMLSelectElement>('rule-account').value);
 const r=data.rules.find(r=>r.accountId===id);
 el<HTMLInputElement>('rule-expected').value=String(r?.expectedDay??0);el<HTMLInputElement>('rule-payment').value=String(r?.paymentDay??0);el<HTMLInputElement>('rule-lead').value=String(r?.leadDays??3);
 el('rule-start').textContent=!id?'Добавьте действующий лицевой счёт.':r?.startPeriod&&(r.expectedDay||r.paymentDay)?'Отслеживание начиная с периода '+r.startPeriod:'Начинается с предыдущего расчётного месяца.';
 dirty=false;
 controls();
}
function controls(){
 const disabled=!ready||mutating||!el<HTMLSelectElement>('rule-account').value;
 for(const id of ['rule-expected','rule-payment','rule-lead'])el<HTMLInputElement>(id).disabled=disabled;
 el<HTMLButtonElement>('rule-save').disabled=disabled;
 el<HTMLSelectElement>('rule-account').disabled=!ready||mutating;
}
async function refreshRules(){
 const svc=service();if(!svc)return;
 const cat=await svc.GetCatalog(),select=el<HTMLSelectElement>('rule-account'),chosen=select.value;
 const accounts=cat.accounts.filter(a=>a.active&&cat.providers.some(p=>p.id===a.providerId&&p.active)&&cat.properties.some(p=>p.id===a.propertyId&&p.active));
 select.replaceChildren();
 for(const a of accounts){const opt=make('option',[cat.providers.find(p=>p.id===a.providerId)?.name,cat.properties.find(p=>p.id===a.propertyId)?.name,'ЛС '+a.number,a.namespace,a.label].filter(Boolean).join(' · '));opt.value=String(a.id);select.append(opt);}
 if(accounts.some(a=>String(a.id)===chosen))select.value=chosen;
 if(!dirty||select.value!==chosen)renderRule();else controls();
}
export async function refreshNotifications(){
 if(!service?.())return;
 if(loading||mutating){again=true;return;}
 loading=true;
 try{data=await service()!.GetNotifications();ready=true;render();if(!el('notifications').hidden)await refreshRules();}
 catch{el('notice-summary').textContent='Не удалось обновить уведомления. Повторите проверку.';}
 finally{loading=false;if(again&&!mutating){again=false;void refreshNotifications();}}
}
async function mark(key:string){
 if(mutating||!service())return;
 mutating=true;render();controls();
 try{await service()!.ReadNotification(key);}
 catch{report('Не удалось сохранить отметку','error');}
 finally{mutating=false;controls();await refreshNotifications();}
}
export function initNotifications(get:()=>NotificationService|undefined,notify:(message:string,type?:string)=>void,open:(target:NoticeTarget)=>void){
 service=get;report=notify;navigate=open;
 el('notice-unread').onchange=el('notice-history').onchange=()=>{page=0;render();};
 el('notice-refresh').onclick=()=>void refreshNotifications();el('notice-read-all').onclick=()=>void mark('');
 el('rule-account').onchange=()=>renderRule();
 for(const id of ['rule-expected','rule-payment','rule-lead'])el(id).oninput=()=>{dirty=true;};
 el<HTMLFormElement>('rule-form').onsubmit=async e=>{
  e.preventDefault();if(mutating||!service())return;
  const r={accountId:Number(el<HTMLSelectElement>('rule-account').value),expectedDay:Number(el<HTMLInputElement>('rule-expected').value),paymentDay:Number(el<HTMLInputElement>('rule-payment').value),leadDays:Number(el<HTMLInputElement>('rule-lead').value),startPeriod:''};
  mutating=true;controls();
  try{await service()!.SaveReminderRule(r);dirty=false;report('Сроки сохранены.','success');}
  catch(err){report(typeof err==='string'?err:'Не удалось сохранить сроки','error');}
  finally{mutating=false;controls();await refreshNotifications();}
 };
 document.addEventListener('ui-reset',()=>{page=0;data={items:[],rules:[]};render();});
 document.addEventListener('bills-changed',()=>void refreshNotifications());
 render();controls();
}
