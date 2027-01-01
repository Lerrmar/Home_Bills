export type Property = {id:number; name:string; address:string; area:number|null; active:boolean; mergedInto?:number|null; aliases?:string[]};
export type Provider = {id:number; code:string; name:string; website:string; active:boolean};
export type Account = {id:number; propertyId:number; providerId:number; number:string; namespace:string; label:string; active:boolean};
export type Catalog = {properties:Property[]; providers:Provider[]; accounts:Account[]};
export type CatalogService = {
 GetCatalog():Promise<Catalog>;
 DeleteArchived(kind:Kind|'document',id:number):Promise<void>;
 SaveProperty(p:Property):Promise<number>;
 MergeProperties(source:number,target:number):Promise<void>;
 SaveProvider(p:Provider):Promise<number>;
 SaveAccount(a:Account):Promise<number>;
};
type Kind = 'property'|'provider'|'account';
type Entry = Property|Provider|Account;

const el = <T extends HTMLElement>(id:string) => document.getElementById(id) as T;
const node = <K extends keyof HTMLElementTagNameMap>(tag:K, text='', cls='') => {
 const e=document.createElement(tag); e.textContent=text; if(cls)e.className=cls; return e;
};
const errorText = (err:unknown) => typeof err==='string'?err:err instanceof Error?err.message:'Не удалось выполнить операцию';
const dialog=el<HTMLDialogElement>('editor');
const form=el<HTMLFormElement>('edit-form');
const fields=el('edit-fields');
let data:Catalog|undefined;
let saving=false;
let editing: {kind:Kind; entry:Entry}|undefined;
let bridge:()=>CatalogService|undefined;
let report:(message:string,type?:string)=>void;

const propertyBy=(id:number)=>data?.properties.find(p=>p.id===id);
const providerBy=(id:number)=>data?.providers.find(p=>p.id===id);
const effective=(a:Account)=>a.active && !!propertyBy(a.propertyId)?.active && !!providerBy(a.providerId)?.active;
const archiveVisible=()=>el<HTMLInputElement>('show-archived').checked;
function button(label:string, action:()=>void, cls='secondary') {
 const b=node('button',label,cls); b.type='button'; b.disabled=saving||!data; b.addEventListener('click',action); return b;
}
function row(title:string, details:string[], active:boolean, kind:Kind, item:Entry, state?:string) {
 const r=node('div','','catalog-row');
 const info=node('div','','row-info');
 const heading=node('div',title,'row-title'); info.append(heading);
 for (const detail of details.filter(Boolean)) info.append(node('div',detail,'muted row-detail'));
 const actions=node('div','','row-actions');
 if(!active) actions.append(node('span',state??'В архиве','archive-badge'));
 const edit=button('Изменить',()=>openEditor(kind,item));
 const archive=button(item.active?'В архив':'Восстановить',()=>void toggle(kind,item));
 if(kind==='account' && !item.active && (!propertyBy((item as Account).propertyId)?.active || !providerBy((item as Account).providerId)?.active)){
  archive.disabled=true; archive.title='Сначала восстановите объект и поставщика';
 }
 if(kind==='property'){
  const p=item as Property;
  if(p.mergedInto){actions.replaceChildren(node('span','Объединён с: '+(propertyBy(p.mergedInto)?.name??'объектом'),'archive-badge'));}
  else if(p.active){
   actions.append(edit,archive);
   const targets=data?.properties.filter(x=>x.active&&x.id!==p.id)??[];
   if(targets.length){
    r.draggable=true;r.classList.add('merge-source');
    r.title='Перетащите на другой объект, чтобы объединить';
    r.addEventListener('dragstart',e=>{if(saving){e.preventDefault();return;}e.dataTransfer?.setData('application/x-homebills-property',String(p.id));if(e.dataTransfer)e.dataTransfer.effectAllowed='move';});
    r.addEventListener('dragover',e=>{if(e.dataTransfer?.types.includes('application/x-homebills-property')){e.preventDefault();e.stopPropagation();r.classList.add('merge-target');e.dataTransfer.dropEffect='move';}});
    r.addEventListener('dragleave',()=>r.classList.remove('merge-target'));
    r.addEventListener('drop',e=>{r.classList.remove('merge-target');const id=Number(e.dataTransfer?.getData('application/x-homebills-property'));if(id){e.preventDefault();e.stopPropagation();if(id!==p.id)void merge(id,p.id);}});
    const select=node('select');select.setAttribute('aria-label','Объединить '+p.name+' с объектом');select.add(new Option('Объединить с…',''));for(const x of targets)select.add(new Option(x.name,String(x.id)));
    select.disabled=saving;select.addEventListener('change',()=>{const id=Number(select.value);select.value='';if(id)void merge(p.id,id);});actions.append(select);
   }
  }else actions.append(edit,archive);
 }else actions.append(edit,archive);
 if(!item.active){
  const del=button('Удалить навсегда',()=>void removeArchived(kind,item),'danger-button');
  if(kind==='provider'&&(item as Provider).code){del.disabled=true;del.title='Встроенный поставщик нужен для распознавания';}
  actions.append(del);
 }
 r.append(info,actions);return r;
}
function empty(target:HTMLElement,message:string){target.append(node('p',message,'list-empty'));}
function count(id:string, active:number,total:number){el(id).textContent=active+' действующих'+(total>active?' · '+(total-active)+' в архиве':'');}

function render(){
 const propList=el('property-list'), providerList=el('provider-list'), accountList=el('account-list');
 const filter=el<HTMLSelectElement>('account-filter');
 for(const target of [propList,providerList,accountList,el('overview-providers')])target.replaceChildren();
 const group=data;
 for(const id of ['add-property','add-provider','show-archived','account-filter'])el<HTMLInputElement>(id).disabled=!group||saving;
 el<HTMLButtonElement>('add-account').disabled=!group||saving||!group.properties.some(p=>p.active)||!group.providers.some(p=>p.active);
 if(!group){
  for(const target of [propList,providerList,accountList])empty(target,'Справочник недоступен.');
  el('overview-account-count').textContent='Справочники недоступны';
  return;
 }
 const currentFilter=filter.value;
 filter.replaceChildren(new Option('Все объекты',''));
 for(const p of group.properties.filter(p=>p.active||archiveVisible()))filter.add(new Option(p.name+(p.active?'':' (архив)'),String(p.id)));
 if([...filter.options].some(o=>o.value===currentFilter))filter.value=currentFilter;
 const props=group.properties.filter(p=>p.active||archiveVisible());
 const providers=group.providers.filter(p=>p.active||archiveVisible());
 const accounts=group.accounts.filter(a=>(effective(a)||archiveVisible())&&(!filter.value||String(a.propertyId)===filter.value));
 for(const p of props)propList.append(row(p.name,[p.address,...(p.aliases?.filter(a=>a!==p.address).map(a=>'Другой адрес: '+a)??[]),p.area===null?'':p.area.toLocaleString('ru-RU')+' м²',group.accounts.filter(a=>a.propertyId===p.id&&effective(a)).length+' действующих ЛС'],p.active,'property',p));
 for(const p of providers)providerList.append(row(p.name,[group.accounts.filter(a=>a.providerId===p.id&&effective(a)).length+' действующих ЛС'],p.active,'provider',p));
 for(const a of accounts)accountList.append(row(a.number+(a.label?' · '+a.label:''),[propertyBy(a.propertyId)?.name??'Объект недоступен',providerBy(a.providerId)?.name??'Поставщик недоступен',a.namespace],effective(a),'account',a,a.active?'Родитель в архиве':'В архиве'));
 if(!props.length)empty(propList,'Добавьте первый объект недвижимости.');
 if(!providers.length)empty(providerList,'Нет действующих поставщиков.');
 if(!accounts.length)empty(accountList,!group.properties.some(p=>p.active)?'Сначала добавьте объект недвижимости.':!group.providers.some(p=>p.active)?'Сначала добавьте поставщика.':'Лицевые счета не найдены. Добавьте счёт или измените фильтр.');
 count('property-count',group.properties.filter(p=>p.active).length,group.properties.length);
 count('catalog-provider-count',group.providers.filter(p=>p.active).length,group.providers.length);
 count('account-count',group.accounts.filter(effective).length,group.accounts.length);
 el('overview-account-count').textContent=group.accounts.filter(effective).length+' действующих ЛС · '+group.properties.filter(p=>p.active).length+' объектов';
 const activeProviders=group.providers.filter(p=>p.active);
 el('provider-count').textContent=activeProviders.length+' действующих';
 for(const p of activeProviders){
  const li=node('li');
  li.append(node('span',p.name.slice(0,1),'provider-icon'),node('span',p.name),node('span',group.accounts.filter(a=>a.providerId===p.id&&effective(a)).length+' ЛС','muted'));
  el('overview-providers').append(li);
 }
}
function field(name:string,label:string,value:string,required=false,type='text',max=0,help=''){
 const wrap=node('label',label,'field');
 const i=document.createElement('input');i.name=name;i.type=type;i.value=value;i.required=required;
 if(max)i.maxLength=max;
 if(type==='number'){i.min='0.000001';i.max='1000000000';i.step='any';}
 wrap.append(i);if(help)wrap.append(node('small',help,'muted'));fields.append(wrap);return i;
}
function choice(name:string,label:string,items:(Property|Provider)[],value:number){
 const wrap=node('label',label,'field');const select=document.createElement('select');select.name=name;select.required=true;
 select.add(new Option('Выберите…',''));for(const p of items.filter(p=>p.active||p.id===value))select.add(new Option(p.name+(p.active?'':' (архив)'),String(p.id)));
 select.value=String(value||'');wrap.append(select);fields.append(wrap);
}
function openEditor(kind:Kind,existing?:Entry){
 if(!data||saving)return;
 const entry=existing??(kind==='property'?{id:0,name:'',address:'',area:null,active:true}:kind==='provider'?{id:0,code:'',name:'',website:'',active:true}:{id:0,propertyId:Number(el<HTMLSelectElement>('account-filter').value)||0,providerId:0,number:'',namespace:'',label:'',active:true});
 editing={kind,entry};fields.replaceChildren();el('editor-error').hidden=true;
 el('editor-title').textContent=(entry.id?'Изменить: ':'Добавить: ')+({property:'объект',provider:'поставщик',account:'лицевой счёт'}[kind]);
 if(kind==='property'){
  const p=entry as Property;
  field('name','Название',p.name,true,'text',120);
  field('address','Адрес',p.address,false,'text',500);
  field('area','Площадь, м² (необязательно)',p.area===null?'':String(p.area),false,'number');
 }else if(kind==='provider'){
  const p=entry as Provider;
  field('name','Название',p.name,true,'text',120);
 }else{
  const a=entry as Account;
  choice('propertyId','Объект недвижимости',data.properties,a.propertyId);
  choice('providerId','Поставщик',data.providers,a.providerId);
  field('number','Номер лицевого счёта',a.number,true,'text',100,'Вводится как в квитанции, включая начальные нули.');
  field('label','Услуга или название (необязательно)',a.label,false,'text',120);
  field('namespace','Получатель / раздел счёта (необязательно)',a.namespace,false,'text',200,'Заполняйте, если одинаковые номера у одного поставщика относятся к разным получателям или разделам.');
 }
 dialog.returnValue="";dialog.showModal();
}
// Reuse the normal editor above the open review dialog. Nothing is guessed.
export async function createFromReview(kind:"property"|"account",propertyId=0):Promise<number|null>{
 if(saving||dialog.open||!bridge?.())return null;
 data=await bridge()!.GetCatalog();
 if(kind==="account"&&!data.properties.some(p=>p.id===propertyId&&p.active))throw new Error("Сначала выберите действующий объект");
 return new Promise(resolve=>{dialog.addEventListener("close",()=>{const id=Number(dialog.returnValue);resolve(Number.isSafeInteger(id)&&id>0?id:null)},{once:true});
 openEditor(kind,kind==="account"?{id:0,propertyId,providerId:0,number:"",namespace:"",label:"",active:true}:undefined);
 });
}
async function persist(kind:Kind,entry:Entry){
 const svc=bridge();if(!svc)throw new Error('Локальное приложение недоступно');
 if(kind==='property')return svc.SaveProperty(entry as Property);
 else if(kind==='provider')return svc.SaveProvider(entry as Provider);
 else return svc.SaveAccount(entry as Account);
}
export async function refreshCatalog(){
 const svc=bridge();if(!svc)throw new Error('Локальное приложение недоступно');
 data=await svc.GetCatalog();render();document.dispatchEvent(new Event("catalog-changed"));document.dispatchEvent(new Event("bills-changed"));
}
function confirmArchive(message:string):Promise<boolean>{
 const d=el<HTMLDialogElement>('archive-dialog');
 el('archive-message').textContent=message;
 d.returnValue='cancel';
 return new Promise(resolve=>{
  d.addEventListener('close',()=>resolve(d.returnValue==='confirm'),{once:true});
  d.showModal();
 });
}
el('archive-cancel').addEventListener('click',()=>el<HTMLDialogElement>('archive-dialog').close('cancel'));
el('archive-confirm').addEventListener('click',()=>el<HTMLDialogElement>('archive-dialog').close('confirm'));
async function merge(source:number,target:number){
 if(saving||!data)return;
 const a=propertyBy(source),b=propertyBy(target);if(!a?.active||!b?.active||a.id===b.id)return;
 if(!await confirmArchive('Объединить «'+a.name+'» с «'+b.name+'»? Все ЛС и история перейдут в целевой объект. Старый адрес запомнится. Отмена возможна только из резервной копии.'))return;
 saving=true;render();
 try{await bridge()!.MergeProperties(source,target);await refreshCatalog();report('Объекты объединены. ЛС, документы и платежи сохранены.','success');}
 catch(err){report(errorText(err),'error');}finally{saving=false;render();}
}
async function removeArchived(kind:Kind,entry:Entry){
 if(saving||entry.active)return;
 if(!await confirmArchive('Удалить архивную запись навсегда? Если есть связанные документы, счета или платежи, удаление будет заблокировано.'))return;
 saving=true;render();
 try{await bridge()!.DeleteArchived(kind,entry.id);await refreshCatalog();report('Архивная запись удалена.','success');}
 catch(err){report(errorText(err),'error');}finally{saving=false;render();}
}
export const catalogBusy=()=>saving;
async function toggle(kind:Kind,entry:Entry){
 if(saving||!data)return;
 const childWarning=kind!=='account'&&entry.active?' Связанные счета будут скрыты, но не удалены.':'';
 if(!await confirmArchive((entry.active?'Перенести запись в архив?':'Восстановить запись?')+childWarning))return;
 saving=true;render();
 try{await persist(kind,{...entry,active:!entry.active});}
 catch(err){report(errorText(err),'error');saving=false;render();return;}
 try{await refreshCatalog();report('Справочники обновлены.','success');}
 catch{data=undefined;report('Запись сохранена, но не удалось обновить список. Перезапустите приложение.','error');}
 finally{saving=false;render();}
}
form.addEventListener('submit',async e=>{
 e.preventDefault();if(!editing||saving)return;
 const {kind,entry}=editing;
 const f=new FormData(form);const str=(key:string)=>String(f.get(key)??'');
 let next:Entry;
 if(kind==='property')next={...entry as Property,name:str('name'),address:str('address'),area:str('area')===''?null:Number(str('area'))};
 else if(kind==='provider')next={...entry as Provider,name:str('name'),website:(entry as Provider).website};
 else next={...entry as Account,propertyId:Number(str('propertyId')),providerId:Number(str('providerId')),number:str('number'),namespace:str('namespace'),label:str('label')};
 saving=true;el('editor-error').hidden=true;el<HTMLButtonElement>('save-edit').disabled=true;el<HTMLButtonElement>('cancel-edit').disabled=true;render();
 let savedID:number;
 try{savedID=await persist(kind,next);}
 catch(err){el('editor-error').textContent=errorText(err);el('editor-error').hidden=false;saving=false;el<HTMLButtonElement>('save-edit').disabled=false;el<HTMLButtonElement>('cancel-edit').disabled=false;render();return;}
 dialog.close(String(savedID));
 try{await refreshCatalog();report('Запись сохранена.','success');}
 catch{data=undefined;report('Запись сохранена, но список недоступен. Перезапустите приложение.','error');}
 finally{saving=false;el<HTMLButtonElement>('save-edit').disabled=false;el<HTMLButtonElement>('cancel-edit').disabled=false;render();}
});
dialog.addEventListener('cancel',e=>{if(saving)e.preventDefault();});
el('cancel-edit').addEventListener('click',()=>{if(!saving)dialog.close();});
el('add-property').addEventListener('click',()=>openEditor('property'));
el('add-provider').addEventListener('click',()=>openEditor('provider'));
el('add-account').addEventListener('click',()=>openEditor('account'));
el('show-archived').addEventListener('change',render);
el('account-filter').addEventListener('change',render);

export async function initCatalog(getService:()=>CatalogService|undefined,showReport:typeof report){
 bridge=getService;report=showReport;
 try{await refreshCatalog();}catch(err){data=undefined;render();throw err;}
}
