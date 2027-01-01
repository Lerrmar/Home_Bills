import test from 'node:test';
import assert from 'node:assert/strict';
import {groupRows,monthGroup,orderMonths,pageSlice,pageSize} from '../dist/group-model.js';
import {archiveFilter} from '../dist/archive-model.js';
import {MeterScanQueue,meterRecords,monthlyUsage,usageSummary} from '../dist/meter-model.js';
test('ten years: groups and pages retain every record, search spans the whole archive',()=>{
 const rows=Array.from({length:6000},(_,i)=>{const period=(2017+Math.floor(i/600))+'-'+String(1+Math.floor(i/50)%12).padStart(2,'0');return {id:i,accountId:i%50+1,propertyId:1,providerId:1,period,linkedPeriod:period,active:true,chosen:true,confirmed:true,amount:101,accrued:101,paid:0,importedAt:period+'-01',search:'synthetic '+i,provider:'Test'}});
 const start=performance.now(),groups=groupRows(rows,r=>monthGroup(r.period),orderMonths);
 assert.equal(groups.length,120);assert.equal(groups[0].key,'2026-12');assert.equal(groups.at(-1).key,'2017-01');
 const recovered=[];for(let p=0;p<10;p++)for(const g of pageSlice(groups,p,12).rows)for(let q=0;q<5;q++)recovered.push(...pageSlice(g.rows,q,10).rows);
 assert.equal(recovered.length,6000);assert.equal(new Set(recovered.map(r=>r.id)).size,6000);
 const filtered=archiveFilter(rows,{query:'synthetic 0',year:'2017',month:'01',property:'',provider:'',account:'',status:'',sort:'import',hidden:false,unlinked:false});
 assert.ok(filtered.some(r=>r.id===0));assert.equal(pageSlice([1,2],500,25).index,0);assert.equal(pageSize('1000'),25);
 console.log('6000 rows / 120 months, group+page+search ms:',(performance.now()-start).toFixed(2));
});
test('unknown and review groups are separate; financial totals stay independent of pages',()=>{
 const rows=[{period:'2026-04',paid:100,voided:false},{period:'2025-03',paid:900,voided:true},{period:'2026-04',paid:200,voided:false},{period:'',paid:10,voided:false}];
 const groups=groupRows(rows,r=>monthGroup(r.period),orderMonths);
 assert.equal(groups.at(-1).key,'unknown');assert.equal(groups[0].rows.reduce((n,r)=>n+(r.voided?0:r.paid),0),300);
 assert.equal(rows.reduce((n,r)=>n+(r.voided?0:r.paid),0),310);
});
test('meter history only uses exact confirmed LS / resource / meter / unit; missing is not zero',()=>{
 const record=(id,period,usage,changes={},rChanges={})=>({id,accountId:1,propertyId:1,period,selected:true,readings:[{resource:'ХВС',meter:'synthetic',unit:'м³',usage,...rChanges}],...changes});
 const items=meterRecords([
 record(1,'2026-01','0'),record(2,'2026-02','2.5'),
 record(3,'2026-03','2'),record(4,'2026-03','3'),record(5,'2026-04',''),
 record(6,'2026-05','9',{selected:false}),record(7,'2026-06','99',{accountId:2}),
 record(8,'2026-07','99',{}, {unit:'л'}),record(9,'2025-12','99'),
 record(10,'2026-08','-1'),record(11,'2026-09','1.5'),record(12,'2026-10','2.5')
 ]);
 const months=monthlyUsage(items,items[0].key,'2026');
 assert.equal(months.length,12);assert.equal(months[0].usage,0);assert.equal(months[2].state,'conflict');assert.equal(months[2].usage,null);
 assert.deepEqual(months.slice(3,8).map(x=>x.usage),[null,null,null,null,null]);assert.equal(months[11].usage,null);
 assert.deepEqual(usageSummary(months),{count:4,total:6.5,average:1.625,last:'2026-10',change:1});
 assert.equal(usageSummary(monthlyUsage(items,items[0].key,'2024')).total,null);
 const unlinked=meterRecords([record(13,'2026-01','1',{accountId:null}),record(14,'2026-01','1',{accountId:null})]);assert.notEqual(unlinked[0].key,unlinked[1].key);assert.equal(monthlyUsage(unlinked,unlinked[0].key,'2026')[0].usage,null);
});
test('meter sweep advances past 200 failed PDFs and rechecks old scanned ones',()=>{
 const docs=Array.from({length:401},(_,i)=>({id:i+1,scanned:i>=201,readings:[]}));
 const queue=new MeterScanQueue();
 const first=queue.next(docs);assert.equal(first.length,200);first.forEach(d=>queue.done(d.id));
 const second=queue.next(docs);assert.equal(second[0].id,201);second.forEach(d=>queue.done(d.id));
 const third=queue.next(docs);assert.deepEqual(third.map(d=>d.id),[401]);queue.done(401);
 assert.equal(queue.remaining(docs),0);assert.equal(queue.next(docs)[0].id,1);
});
test('notification and summary pages cover every record with a fixed limit',()=>{
 const records=Array.from({length:6000},(_,i)=>i);
 for(const size of [25,50]){const rows=[];for(let p=0;p<6000/size;p++){const batch=pageSlice(records,p,size);assert.equal(batch.rows.length,size);rows.push(...batch.rows)}assert.deepEqual(rows,records);}
});
