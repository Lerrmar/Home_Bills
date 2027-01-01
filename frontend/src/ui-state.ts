// Device-local interface preferences only; financial and PDF records live in SQLite.
const prefix='homebills.ui.0910.';
export function readUI(key:string):string{try{return localStorage.getItem(prefix+key)??'';}catch{return '';}}
export function writeUI(key:string,value:string){try{if(value)localStorage.setItem(prefix+key,value);else localStorage.removeItem(prefix+key);}catch{/* optional preferences */}}
export function resetUI(){try{for(const key of Object.keys(localStorage))if(key.startsWith(prefix))localStorage.removeItem(key);}catch{/* optional preferences */}if(typeof document!=='undefined')document.dispatchEvent(new Event('ui-reset'));}
export function restoreFields(ids:readonly string[]){
 for(const id of ids){const n=document.getElementById(id) as HTMLInputElement|HTMLSelectElement|null;if(!n)continue;const v=readUI(id);if(n instanceof HTMLInputElement&&n.type==='checkbox')n.checked=v==='1';else if(v&&(n instanceof HTMLInputElement||Array.from(n.options).some(o=>o.value===v)))n.value=v;else if(v)writeUI(id,'');}
}
export function saveFields(ids:readonly string[]){
 for(const id of ids){const n=document.getElementById(id) as HTMLInputElement|HTMLSelectElement|null;if(n)writeUI(id,n instanceof HTMLInputElement&&n.type==='checkbox'?(n.checked?'1':''):n.value);}
}
