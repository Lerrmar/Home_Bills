import test from 'node:test';
import assert from 'node:assert/strict';
import {kittenState,completedImport,readMotion,saveMotion} from '../dist/appearance.js';
const base={ready:true,known:1,missing:0,pending:0,unknown:0,remaining:0,total:100,scoped:false};
test('mascot never equates missing, unknown, zero or unavailable with payment',()=>{
 const mood=(changes)=>kittenState({...base,...changes}).mood;
 assert.equal(mood({}),'paid');
 assert.equal(mood({missing:1}),'missing');
 assert.equal(mood({pending:1}),'review');
 assert.equal(mood({unknown:1}),'review');
 assert.equal(mood({ready:false}),'unavailable');
 assert.equal(mood({total:0}),'zero');
 assert.equal(mood({known:0,total:0}),'sleep');
 assert.equal(mood({remaining:1}),'mail');
 assert.match(kittenState({...base,scoped:true}).text,/в этой выборке.*вручную/);
});
test('import completion reports processed and unresolved separately',()=>{
 assert.match(completedImport(5,1,2,3),/4 из 5.*привязано: 3.*требуют проверки: 2.*ошибки сохранения: 1/);
 assert.doesNotMatch(completedImport(1,0,0,1),/проверки|ошибки/);
});
test('motion preference is optional and separate from archive filter reset',()=>{
 const store=new Map();
 globalThis.localStorage={getItem:k=>store.get(k),setItem:(k,v)=>store.set(k,v)};
 assert.equal(readMotion(),true);assert.equal(saveMotion(false),true);assert.equal(readMotion(),false);
 assert.deepEqual([...store.keys()],['homebills.appearance.motion']);assert.equal(saveMotion(true),true);assert.equal(readMotion(),true);
 globalThis.localStorage={getItem(){throw Error()},setItem(){throw Error()}};
 assert.equal(readMotion(),true);assert.equal(saveMotion(false),false);
});
