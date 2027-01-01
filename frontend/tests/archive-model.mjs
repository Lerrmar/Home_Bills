import {test} from 'node:test';
import assert from 'node:assert/strict';
import {archiveStatus,archiveFilter,coverage,normalize} from '../dist/archive-model.js';
const doc=(id,change={})=>({id,accountId:1,propertyId:1,providerId:1,period:'2026-03',linkedPeriod:'2026-03',active:true,chosen:true,confirmed:true,amount:100,accrued:100,paid:0,importedAt:'2026-04-01',search:normalize('Счёт 000001 Квитанция.pdf Объект Синтетический'),provider:'Поставщик А',...change});
const filter=(change={})=>({query:'',year:'',month:'',property:'',provider:'',account:'',status:'',sort:'import',hidden:false,unlinked:false,...change});
test('payment status distinguishes unknown, zero, signed accrual, versions and manual payments',()=>{
 assert.equal(archiveStatus(doc(1,{amount:null})),'review');
 assert.equal(archiveStatus(doc(2,{amount:0,accrued:-50})),'zero');
 assert.equal(archiveStatus(doc(3,{paid:50})),'partial');
 assert.equal(archiveStatus(doc(4,{paid:100})),'paid');
 assert.equal(archiveStatus(doc(5,{chosen:false})),'version');
 assert.equal(archiveStatus(doc(6,{confirmed:false,paid:100})),'review');
 assert.equal(archiveStatus(doc(7,{accountId:null})),'review');
});
test('independent year/month, normalized terms, exact account and hidden filters',()=>{
 const rows=[doc(1),doc(2,{accountId:2}),doc(3,{period:'2025-03',linkedPeriod:'2025-03'}),doc(4,{period:'2026-04',linkedPeriod:'2026-04'}),doc(5,{active:false}),doc(6,{period:'',linkedPeriod:'',confirmed:false,accountId:null})];
 assert.deepEqual(archiveFilter(rows,filter({query:'СЧЕТ 000001',year:'2026',month:'03',account:'1'})).map(d=>d.id),[1]);
 assert.equal(archiveFilter(rows,filter({month:'03'})).length,3);
 assert.equal(archiveFilter(rows,filter({hidden:true,month:'03'})).length,4);
 assert.deepEqual(archiveFilter(rows,filter({status:'review',unlinked:true})).map(d=>d.id),[6]);
});
test('sorting signed accruals preserves unknown, no implicit zero',()=>{
 const rows=[doc(1,{accrued:null}),doc(2,{accrued:-50}),doc(3,{accrued:0}),doc(4,{accrued:400})];
 assert.deepEqual(archiveFilter(rows,filter({sort:'accrued'})).map(d=>d.id),[4,3,2,1]);
 assert.deepEqual(rows.map(d=>d.id),[1,2,3,4]);
});
test('matrix keeps distinct accounts, ignores hidden and unlinked, flags conflicting versions',()=>{
 const rows=[doc(1),doc(2,{chosen:false,confirmed:false}),doc(3,{accountId:2}),doc(4,{period:'2026-01',linkedPeriod:'2026-01',active:false}),doc(5,{accountId:null,period:'2026-02',linkedPeriod:''}),doc(6,{period:'2026-05',linkedPeriod:'2026-05',amount:0}),doc(7,{period:'2026-09',linkedPeriod:'2026-09'})];
 const [a,b]=coverage(rows,[1,2],'2026','2026-06');
 assert.equal(a.cells[0].status,'absent');assert.equal(a.cells[1].status,'absent');
 assert.deepEqual(a.cells[2],{period:'2026-03',status:'review',count:2});assert.equal(b.cells[2].status,'present');assert.equal(a.cells[4].status,'present');
 assert.equal(a.cells[6].status,'future');assert.equal(a.cells[8].status,'present');assert.equal(b.cells[0].status,'absent');
});
test('large compact list and matrix return all records without mutating input',()=>{
 for(const size of [100,500,1000,5000]){
  const rows=Array.from({length:size},(_,i)=>doc(i+1,{accountId:i%50+1,search:'synthetic '+i,period:'2026-'+String(i%12+1).padStart(2,'0'),linkedPeriod:'2026-'+String(i%12+1).padStart(2,'0')}));
  const start=performance.now();assert.equal(archiveFilter(rows,filter({year:'2026'})).length,size);assert.equal(coverage(rows,Array.from({length:50},(_,i)=>i+1),'2026','2027-01').length,50);
  console.log('synthetic entries',size,'filter+matrix ms',(performance.now()-start).toFixed(2));
 }
});
