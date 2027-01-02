import {readUI,writeUI} from './ui-state.js';

const key='welcome-dismissed';
export const shouldShowWelcome=(loaded:boolean,hasHistory:boolean,dismissed:boolean)=>loaded&&!hasHistory&&!dismissed;
export const pageHelp:Record<string,string>={
 overview:'Выберите расчётный месяц. Проверьте сумму и реквизиты PDF перед оплатой QR в банковском приложении. «Отметить оплату» записывает только уже совершённый платёж, который нужно подтвердить; банк не проверяется. Остаток по PDF может включать прошлый долг.',
 documents:'Добавьте PDF вручную или через папку автоимпорта. Дубли обнаруживаются по содержимому. В разделе «На проверку» сравните данные с оригиналом, выберите объект, счёт и период. Подтверждайте только проверенные сведения.',
 payments:'Записывайте только состоявшиеся оплаты. Платёж относится к расчётному периоду квитанции, а не обязательно к дате перевода. Раскройте группу по периоду или дате для просмотра истории.',
 catalog:'Объекты и лицевые счета создаются из распознанных PDF. Если адреса одного объекта написаны по-разному, объедините их после проверки. Разные помещения и разные лицевые счета не объединяйте по одному похожему адресу.',
 meters:'Показания берутся только из PDF. Выберите конкретный прибор и год. Пропущенные или неизвестные показания не считаются нулём; потребление не вычисляется без надёжных данных.',
 analytics:'Выберите период и фильтры. Оплаты учитываются за расчётный месяц квитанции, а не за календарный месяц перевода. График и итоги учитывают весь выбранный набор, а не только раскрытые группы. Исторический остаток в PDF не равен новому начислению.',
 notifications:'Уведомления локальные. Отсутствие PDF не доказывает задолженность, а неизвестный срок оплаты не угадывается. Откройте уведомление, чтобы перейти к нужным данным.',
 settings:'Настройте папку PDF и интервал проверки. Создавайте резервные копии перед переносом или сбросом. База и копии не зашифрованы. Проверка обновлений обращается к GitHub только по вашему запросу.'
};
const el=<T extends HTMLElement>(id:string)=>document.getElementById(id) as T;
let manuallyOpened=false;
export function updateWelcome(loaded:boolean,hasHistory:boolean){
 el('welcome-panel').hidden=!manuallyOpened&&!shouldShowWelcome(loaded,hasHistory,readUI(key)==='1');
}
export function showPageHelp(page:string){
 const details=el<HTMLDetailsElement>('context-help');
 if(details.dataset.page!==page)details.open=false;
 details.dataset.page=page;
 el('context-help-text').textContent=pageHelp[page]??'';
}
export function initHelp(navigate:(page:string)=>void,canAct:()=>boolean){
 const panel=el('welcome-panel');
 el('welcome-dismiss').onclick=()=>{manuallyOpened=false;writeUI(key,'1');panel.hidden=true;el('page-title').focus();};
 el('welcome-open').onclick=()=>{
  manuallyOpened=true;panel.hidden=false;navigate('overview');el('welcome-title').focus();
 };
 el('welcome-import').onclick=()=>{if(canAct()){navigate('documents');el('import-files').click();}};
 for(const [id,target] of [['welcome-folder','settings-watch'],['welcome-restore','settings-backup']]){
  el(id).onclick=()=>{if(canAct()){navigate('settings');const section=el(target);section.scrollIntoView({block:'start'});section.querySelector<HTMLElement>('h2')?.focus({preventScroll:true});}};
 }
 document.addEventListener('ui-reset',()=>{manuallyOpened=false;panel.hidden=true;});
}

/** Only an explicit Settings click delegates the fixed destination to the native bridge. */
export function initDeveloperSupport(getDesktop:()=>{OpenDeveloperSupport():Promise<void>}|undefined){
 const button=el<HTMLButtonElement>('developer-support'),status=el('developer-support-status');
 let opening=false;
 button.onclick=async()=>{
  if(opening)return;
  opening=true;status.textContent='';
  try{
   const desktop=getDesktop();
   if(!desktop)throw new Error('Внешний браузер недоступен');
   await desktop.OpenDeveloperSupport();
  }catch{status.textContent='Не удалось открыть Boosty во внешнем браузере. Повторите попытку.';}
  finally{opening=false;}
 };
}
