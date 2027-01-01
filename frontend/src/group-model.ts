// Pure grouping and bounded paging; callers filter the complete snapshot first.
export type Group<T>={key:string;label:string;section:string;rows:T[]};
export const pageSizes=[10,25,50] as const;
export type PageSize=typeof pageSizes[number];
export function pageSize(value:string):PageSize{const n=Number(value);return n===10||n===50?n:25;}
export function pageSlice<T>(rows:readonly T[],page:number,size:number){
 const last=Math.max(0,Math.ceil(rows.length/size)-1),index=Math.max(0,Math.min(last,Math.trunc(page)||0)),start=index*size;
 return {index,last,start,end:Math.min(start+size,rows.length),rows:rows.slice(start,start+size)};
}
export function groupRows<T>(rows:readonly T[],describe:(row:T)=>Omit<Group<T>,'rows'>,compare?:(a:Group<T>,b:Group<T>)=>number):Group<T>[]{
 const map=new Map<string,Group<T>>();
 for(const row of rows){const info=describe(row);let g=map.get(info.key);if(!g){g={...info,rows:[]};map.set(g.key,g)}g.rows.push(row)}
 const groups=[...map.values()];return compare?groups.sort(compare):groups;
}
const months=['Январь','Февраль','Март','Апрель','Май','Июнь','Июль','Август','Сентябрь','Октябрь','Ноябрь','Декабрь'];
export function monthGroup(period:string){
 if(!/^\d{4}-(0[1-9]|1[0-2])$/.test(period)||period.startsWith('0000'))return {key:'unknown',label:'Период неизвестен',section:''};
 return {key:period,label:months[Number(period.slice(5))-1]+' '+period.slice(0,4),section:period.slice(0,4)};
}
export function orderMonths<T>(a:Group<T>,b:Group<T>,ascending=false){
 if(a.key===b.key)return 0;
 if(a.key==='review'||b.key==='unknown')return -1;
 if(b.key==='review'||a.key==='unknown')return 1;
 return (ascending?1:-1)*a.key.localeCompare(b.key);
}
