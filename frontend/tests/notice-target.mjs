import {test} from 'node:test';
import assert from 'node:assert/strict';
import {noticeTarget} from '../dist/notifications.js';
const n=(kind,key,period='',resolvedAt='')=>({kind,key,period,resolvedAt,detail:'untrusted label',createdAt:'',readAt:''});
const hash='a'.repeat(64);
test('uses exact account and billing period, never the description',()=>{
 assert.deepEqual(noticeTarget(n('due','due:42:2026-03','2026-03')),{page:'overview',accountId:42,period:'2026-03'});
 assert.deepEqual(noticeTarget(n('missing','missing:3:2026-02','2026-02')),{page:'overview',accountId:3,period:'2026-02'});
});
test('new and review use the exact PDF hash even without a period',()=>{
 for(const kind of ['new','review'])assert.deepEqual(noticeTarget(n(kind,kind+':'+hash)),{page:'documents',hash,period:''});
});
test('malformed, mismatched and resolved notifications do not navigate',()=>{
 for(const row of [
 n('due','due:42:2026-03','2026-02'),n('due','due:42:2026-13','2026-13'),
 n('due','due:42:0000-03','0000-03'),n('due','missing:42:2026-03','2026-03'),
 n('due','due:0:2026-03','2026-03'),n('due','due:9007199254740992:2026-03','2026-03'),
 n('review','new:'+hash),n('new','new:bad'),n('new','new:'+hash,'','resolved')
 ])assert.equal(noticeTarget(row),null,JSON.stringify(row));
});
