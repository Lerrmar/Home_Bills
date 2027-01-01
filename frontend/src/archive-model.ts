export type ArchiveStatus='paid'|'partial'|'unpaid'|'zero'|'review'|'version';
export type ArchiveEntry={id:number;accountId:number|null;propertyId:number|null;providerId:number|null;period:string;linkedPeriod:string;active:boolean;chosen:boolean;confirmed:boolean;amount:number|null;accrued:number|null;paid:number;importedAt:string;search:string;provider:string};
export type ArchiveFilter={query:string;year:string;month:string;property:string;provider:string;account:string;status:string;sort:string;hidden:boolean;unlinked:boolean};
export const normalize=(s:string)=>s.toLowerCase().replace(/ё/g,'е').replace(/\s+/g,' ').trim();
export const validPeriod=(s:string)=>/^\d{4}-(0[1-9]|1[0-2])$/.test(s)&&s.slice(0,4)!=='0000';
export function archiveStatus(d:ArchiveEntry):ArchiveStatus{
 if(!d.confirmed||d.amount===null||d.accountId===null||!validPeriod(d.linkedPeriod))return 'review';
 if(!d.chosen)return 'version';
 return d.amount<=0?'zero':d.paid>=d.amount?'paid':d.paid>0?'partial':'unpaid';
}
export function archiveFilter(entries:ArchiveEntry[],f:ArchiveFilter){
 const words=normalize(f.query).split(' ').filter(Boolean);
 const result=entries.filter(d=>(d.active||f.hidden)&&(!f.unlinked||d.accountId===null)&&(!f.property||String(d.propertyId)===f.property)&&(!f.provider||String(d.providerId)===f.provider)&&(!f.account||String(d.accountId)===f.account)&&(!f.year||d.period.slice(0,4)===f.year)&&(!f.month||d.period.slice(5,7)===f.month)&&(!f.status||archiveStatus(d)===f.status)&&words.every(w=>d.search.includes(w)));
 return result.sort((a,b)=>{
  const fallback=b.importedAt.localeCompare(a.importedAt)||b.id-a.id;
  switch(f.sort){
   case 'period-asc':return (a.period||'99999').localeCompare(b.period||'99999')||fallback;
   case 'period-desc':return b.period.localeCompare(a.period)||fallback;
   case 'accrued':return a.accrued===null?(b.accrued===null?fallback:1):b.accrued===null?-1:b.accrued-a.accrued||fallback;
   case 'provider':return (a.provider||'яяя').localeCompare(b.provider||'яяя','ru')||fallback;
   default:return fallback;
  }
 });
}
export type CoverageCell={period:string;status:'present'|'review'|'absent'|'future';count:number};
export function coverage(entries:ArchiveEntry[],accountIds:number[],year:string,currentPeriod:string){
 const groups=new Map<string,ArchiveEntry[]>();
 for(const d of entries){if(!d.active||d.accountId===null||!validPeriod(d.linkedPeriod)||d.linkedPeriod.slice(0,4)!==year)continue;const k=d.accountId+':'+d.linkedPeriod;const g=groups.get(k);if(g)g.push(d);else groups.set(k,[d]);}
 return accountIds.map(id=>({id,cells:Array.from({length:12},(_,i):CoverageCell=>{
  const period=year+'-'+String(i+1).padStart(2,'0'),g=groups.get(id+':'+period)??[];
  // A preferred confirmed version resolves the period, without hiding other drafts.
  const status=g.length?(g.some(d=>d.chosen&&d.confirmed&&d.amount!==null)&&g.every(d=>d.confirmed)?'present':'review'):period>currentPeriod?'future':'absent';
  return {period,status,count:g.length};
 })}));
}
