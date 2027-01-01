// Display-only: no financial calculation or information stored by the mascot.
export type KitMood='mail'|'sleep'|'review'|'paid'|'zero'|'missing'|'unavailable'|'working';
export type KitSummary={ready:boolean;known:number;missing:number;pending:number;unknown:number;remaining:number;total:number;scoped:boolean};
export function kittenState(s:KitSummary):{mood:KitMood;text:string}{
 const scope=s.scoped?'в этой выборке':'за выбранный месяц';
 if(!s.ready)return {mood:'unavailable',text:'Не удалось получить данные. Проверьте локальный архив.'};
 if(s.pending||s.unknown)return {mood:'review',text:'Есть квитанции, которые нужно проверить. Итог может быть неполным.'};
 if(s.missing)return {mood:'missing',text:'Не все квитанции получены '+scope+'. Отсутствие PDF не означает долг.'};
 if(s.remaining>0)return {mood:'mail',text:'Есть суммы к оплате '+scope+'. Сверьте PDF перед оплатой.'};
 if(s.known>0&&s.total>0)return {mood:'paid',text:'Оплата всех известных сумм '+scope+' отмечена вручную.'};
 if(s.known>0)return {mood:'zero',text:'По подтверждённым PDF '+scope+' платить не требуется.'};
 return {mood:'sleep',text:'Нет подтверждённых квитанций '+scope+'. Можно добавить PDF.'};
}
export function completedImport(total:number,failed:number,unconfirmed:number,linked:number):string{
 return 'Обработано PDF: '+(total-failed)+' из '+total+' · привязано: '+linked+
 (unconfirmed?' · требуют проверки: '+unconfirmed:'')+(failed?' · ошибки сохранения: '+failed:'')+'.';
}
const motionKey='homebills.appearance.motion';
export function readMotion():boolean{try{return localStorage.getItem(motionKey)!=='off';}catch{return true;}}
export function saveMotion(enabled:boolean):boolean{try{localStorage.setItem(motionKey,enabled?'on':'off');return true;}catch{return false;}}
