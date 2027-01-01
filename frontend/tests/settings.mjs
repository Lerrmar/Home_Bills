import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const html=readFileSync(new URL('../dist/index.html',import.meta.url),'utf8');

test('settings starts with About, with the update controls preserved',()=>{
 const settings=html.slice(html.indexOf('<section id="settings"'));
 assert.equal(settings.match(/<section class="panel settings-panel" id="([^"]+)"/)?.[1],'settings-about');
 assert.equal(settings.match(/data-settings-target="([^"]+)"/)?.[1],'settings-about');
 assert.ok(settings.indexOf('id="settings-about"')<settings.indexOf('id="settings-watch"'));
 for(const id of ['update-check','update-download','update-cancel','update-install','settings-backup','reset-database']) assert.ok(settings.includes('id="'+id+'"'),id);
});
