import {validPeriod} from './archive-model.js';
export type Reading={resource:string;meter:string;unit:string;previous:string;previousDate:string;current:string;currentDate:string;usage:string};
export type MeterDoc={id:number;accountId:number|null;propertyId:number|null;period:string;property:string;account:string;provider:string;name:string;scanned:boolean;selected:boolean;readings:Reading[]};
export type MeterRecord={d:MeterDoc;r:Reading;key:string};
export function meterRecords(docs:readonly MeterDoc[]):MeterRecord[]{
 return docs.flatMap(d=>d.readings.map(r=>({d,r,key:JSON.stringify([d.accountId===null?'doc:'+d.id:d.accountId,r.resource,r.meter,r.unit])})));
}
export type MeterMonth={period:string;usage:number|null;state:'known'|'missing'|'conflict'};
export function monthlyUsage(records:readonly MeterRecord[],key:string,year:string):MeterMonth[]{
 if(!key||!/^\d{4}$/.test(year)||year==='0000')return [];
 const map=new Map<string,MeterRecord[]>();
 for(const x of records){if(!x.d.selected||x.d.accountId===null||x.key!==key||!x.r.unit||!validPeriod(x.d.period)||!x.d.period.startsWith(year+'-'))continue;const a=map.get(x.d.period)??[];a.push(x);map.set(x.d.period,a);}
 return Array.from({length:12},(_,i):MeterMonth=>{
  const period=year+'-'+String(i+1).padStart(2,'0'),rows=map.get(period)??[];
  if(rows.length>1)return {period,usage:null,state:'conflict'};
  const raw=rows[0]?.r.usage??'',n=Number(raw);
  if(!/^\d+(?:\.\d+)?$/.test(raw)||!Number.isFinite(n)||n<0||n>999999999999)return {period,usage:null,state:'missing'};
  return {period,usage:n,state:'known'};
 });
}
export function usageSummary(months:readonly MeterMonth[]){
 const known=months.filter(m=>m.usage!==null),total=known.reduce((n,m)=>n+m.usage!,0);
 const last=known.at(-1),previous=last&&months[months.indexOf(last)-1];
 return {count:known.length,total:known.length?total:null,average:known.length?total/known.length:null,last:last?.period??'',change:last&&previous&&previous.usage!==null?last.usage!-previous.usage:null};
}

// A sweep attempts each document once, prioritizing unscanned PDFs. Errors
// advance the cursor as well; only the next explicit sweep retries them.
export class MeterScanQueue {
 private attempted=new Set<number>();
 reset(){this.attempted.clear();}
 remaining(docs:readonly MeterDoc[]){return docs.filter(d=>!this.attempted.has(d.id)).length;}
 next(docs:readonly MeterDoc[],limit=200){
  if(!this.remaining(docs))this.reset();
  const available=docs.filter(d=>!this.attempted.has(d.id));
  return [...available.filter(d=>!d.scanned),...available.filter(d=>d.scanned)].slice(0,limit);
 }
 done(id:number){this.attempted.add(id);}
}
