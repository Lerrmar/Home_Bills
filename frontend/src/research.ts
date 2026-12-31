import type {Connection,ConnectionService} from './connections.js';
type State={phase:string;provider:string;count:number;message:string};
export type ResearchService={
 StartResearch(code:string):Promise<void>;
 BeginResearchCapture():Promise<void>;
 StopResearch():Promise<void>;
 ResearchStatus():Promise<State>;
 PreviewResearch():Promise<string>;
};
const el=<T extends HTMLElement>(id:string)=>document.getElementById(id) as T;
let service:()=>ConnectionService|undefined;
let exportFile:()=>Promise<boolean>;
let onChange:()=>void;
let selected:Connection|undefined;
let state:State={phase:'idle',provider:'',count:0,message:''};
let busy=false,previewed=false;
let interval:ReturnType<typeof setInterval>|undefined;
export function researchBusy(){return busy||state.phase==='ready'||state.phase==='recording';}
function status(text:string,error=false){const node=el('research-status');node.textContent=text;node.className='status'+(error?' error':'');}
function render(){
 const active=state.phase==='ready'||state.phase==='recording';
 el<HTMLButtonElement>('research-launch').disabled=busy||active||!selected;
 el<HTMLButtonElement>('research-record').disabled=busy||state.phase!=='ready';
 el<HTMLButtonElement>('research-stop').disabled=busy||!active;
 const finished=(state.phase==='stopped'||state.phase==='error')&&state.provider===selected?.code;
 el<HTMLButtonElement>('research-preview').disabled=busy||!finished;
 el<HTMLButtonElement>('research-export').disabled=busy||!finished||!previewed;
 el<HTMLButtonElement>('research-close').disabled=busy||active;
 el('research-count').textContent=String(state.count);
 el('research-phase').textContent=({idle:'Ожидание запуска',ready:'Браузер открыт, запись выключена',recording:'Идёт запись',stopped:'Запись остановлена',error:'Запись прервана'} as Record<string,string>)[state.phase]||'Неизвестно';
 onChange?.();
}
function errorText(e:unknown){return typeof e==='string'?e:e instanceof Error?e.message:'Операция недоступна.';}
async function refresh(){
 if(busy)return;
 try{
  const s=service?.();if(!s)return;
  const previous=state.phase;state=await s.ResearchStatus();
  if(previous!==state.phase&&state.message)status(state.message,state.phase==='error');
  render();
 }catch(e){status(errorText(e),true);}
}
async function run(fn:(s:ResearchService)=>Promise<void>,success:string){
 if(busy)return;
 const s=service?.();if(!s){status('Исследование доступно только в Windows-приложении.',true);return;}
 busy=true;render();
 try{await fn(s);state=await s.ResearchStatus();status(success);}
 catch(e){status(errorText(e),true);try{state=await s.ResearchStatus();}catch{}}
 finally{busy=false;render();}
}
export function openResearch(c:Connection){
 if(researchBusy())return;
 selected=c;previewed=false;el<HTMLTextAreaElement>('research-json').value='';el('research-json-wrap').hidden=true;
 el('research-provider').textContent=c.name;
 status('Перед запуском закройте все окна и фоновые процессы Edge. Предыдущий несохранённый отчёт будет заменён при новом запуске.');
 el<HTMLDialogElement>('research-dialog').showModal();render();void refresh();
 if(interval)clearInterval(interval);interval=setInterval(()=>void refresh(),1000);
}
export function initResearch(getService:()=>ConnectionService|undefined,save:()=>Promise<boolean>,change:()=>void){
 service=getService;exportFile=save;onChange=change;
 const dialog=el<HTMLDialogElement>('research-dialog');
 el('research-launch').addEventListener('click',()=>{if(!selected||researchBusy())return;const code=selected.code;previewed=false;el('research-json-wrap').hidden=true;el<HTMLTextAreaElement>('research-json').value='';void run(s=>s.StartResearch(code),'Проверьте путь edge://version и убедитесь, что кабинет уже авторизован. Затем нажмите «Начать запись».');});
 el('research-record').addEventListener('click',()=>void run(s=>s.BeginResearchCapture(),'Запись включена. Переключите объекты, периоды и скачайте квитанцию вручную. Не вводите данные входа и не совершайте платежи.'));
 el('research-stop').addEventListener('click',()=>void run(s=>s.StopResearch(),'Запись завершена, исследовательский Edge закрыт. Просмотрите отчёт.'));
 el('research-preview').addEventListener('click',()=>void run(async s=>{const json=await s.PreviewResearch();el<HTMLTextAreaElement>('research-json').value=json;el('research-json-wrap').hidden=false;previewed=true;},'Отчёт не содержит исходного текста страниц. Проверьте его перед экспортом.'));
 el('research-export').addEventListener('click',()=>void run(async()=>{if(await exportFile())status('Отчёт сохранён.');},'Диалог экспорта завершён.'));
 el('research-close').addEventListener('click',()=>{if(!researchBusy())dialog.close();});
 dialog.addEventListener('cancel',e=>{if(researchBusy())e.preventDefault();});
 dialog.addEventListener('close',()=>{if(interval)clearInterval(interval);interval=undefined;selected=undefined;});
}
