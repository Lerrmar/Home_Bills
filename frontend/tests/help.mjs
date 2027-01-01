import test from 'node:test';
import assert from 'node:assert/strict';
import {shouldShowWelcome,pageHelp} from '../dist/help.js';
import {readFileSync} from 'node:fs';
test('welcome is offered only for a loaded empty store, not existing history or dismissed guide',()=>{
 for(const loaded of [false,true])for(const history of [false,true])for(const dismissed of [false,true])
  assert.equal(shouldShowWelcome(loaded,history,dismissed),loaded&&!history&&!dismissed);
});
test('all pages have local help and first-run controls are present',()=>{
 const html=readFileSync(new URL('../src/index.html',import.meta.url),'utf8');
 for(const match of html.matchAll(/data-page="([^"]+)"/g))assert.ok(pageHelp[match[1]]);
 for(const id of ['welcome-panel','welcome-open','welcome-dismiss','welcome-import','welcome-folder','welcome-restore','context-help-text'])assert.ok(html.includes('id="'+id+'"'));
});
