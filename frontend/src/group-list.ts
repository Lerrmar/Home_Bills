import {pageSlice,pageSize,pageSizes,type Group,type PageSize} from './group-model.js';
import {readUI,writeUI} from './ui-state.js';
const node=<K extends keyof HTMLElementTagNameMap>(tag:K,text='',cls='')=>{const n=document.createElement(tag);n.textContent=text;n.className=cls;return n};
const groupLimit=12;
type Options<T>={groups:Group<T>[];summary?:(group:Group<T>)=>string;render:(rows:T[],target:HTMLElement)=>void;defaultKey?:string;empty:string;disabled?:boolean};
// One expanded group, max 12 group headers and 50 rows in the DOM. Deliberate
// collapse is saved; changing filters never hides matching rows behind stale IDs.
export class GroupList<T>{
 private selected:string|null=null;
 private groupPage=0;
 private rowPage=0;
 private size:PageSize=25;
 private initial=true;
 private signature='';
 constructor(private id:string,private persistent=true){
  document.addEventListener('ui-reset',()=>this.reset());
 }
 reset(){this.selected=null;this.groupPage=0;this.rowPage=0;this.initial=true;this.signature='';this.size=25;}
 resetPage(){this.rowPage=0;this.groupPage=0;this.signature='';this.selected=null;}
 reveal(groups:Group<T>[],key:string,rowIndex:number){this.initial=false;this.signature=JSON.stringify(groups.map(g=>g.key));this.selected=key;this.groupPage=Math.max(0,Math.floor(groups.findIndex(g=>g.key===key)/groupLimit));this.rowPage=Math.floor(Math.max(0,rowIndex)/this.size);}
 render(root:HTMLElement,options:Options<T>){
  const {groups,summary,render,defaultKey,empty,disabled}=options;
  if(this.initial){this.initial=false;this.selected=this.persistent?(readUI(this.id+'-group')||null):null;this.size=this.persistent?pageSize(readUI(this.id+'-size')):25;}
  const focus=document.activeElement instanceof HTMLElement&&root.contains(document.activeElement)?document.activeElement.dataset.groupControl:undefined;
  const signature=JSON.stringify(groups.map(g=>g.key));
  if(signature!==this.signature){
   this.signature=signature;this.rowPage=0;
   if(this.selected!=='!'&&!groups.some(g=>g.key===this.selected))this.selected=groups.find(g=>g.key===defaultKey)?.key??groups[0]?.key??null;
   const index=groups.findIndex(g=>g.key===this.selected);this.groupPage=index<0?0:Math.floor(index/groupLimit);
  }
  root.replaceChildren();
  if(!groups.length){root.append(node('p',empty,'list-empty'));return;}
  const refresh=()=>this.render(root,options);
  const control=(text:string,id:string,fn:()=>void,off=false)=>{const b=node('button',text,'secondary');b.type='button';b.dataset.groupControl=id;b.disabled=off||!!disabled;b.onclick=fn;return b};
  const pageBar=(page:{index:number;last:number;start:number;end:number},count:number,kind:string,change:(n:number)=>void)=>{
   const bar=node('div','','group-pager');bar.append(control(kind==='groups'?'Предыдущие группы':'Предыдущие строки',kind+'-prev',()=>change(page.index-1),page.index===0));
   const label=node('span',(page.start+1)+'–'+page.end+' из '+count,'muted');label.setAttribute('aria-live','polite');bar.append(label,control(kind==='groups'?'Следующие группы':'Следующие строки',kind+'-next',()=>change(page.index+1),page.index===page.last));return bar;
  };
  const page=pageSlice(groups,this.groupPage,groupLimit);this.groupPage=page.index;
  const toolbar=node('div','','group-toolbar'),count=node('span','Групп: '+groups.length,'muted'),label=node('label','Строк в группе '),size=node('select');
  size.setAttribute('aria-label','Строк в группе');size.dataset.groupControl='size';size.disabled=!!disabled;
  for(const n of pageSizes)size.add(new Option(String(n),String(n)));size.value=String(this.size);
  size.onchange=()=>{this.size=pageSize(size.value);this.rowPage=0;if(this.persistent)writeUI(this.id+'-size',size.value);refresh()};
  label.append(size);toolbar.append(count,label);if(page.last)toolbar.append(pageBar(page,groups.length,'groups',n=>{this.groupPage=n;const next=pageSlice(groups,n,groupLimit).rows[0];this.selected=next?.key??null;this.rowPage=0;if(this.persistent&&this.selected)writeUI(this.id+'-group',this.selected);refresh()}));root.append(toolbar);
  let section:string|undefined;
  for(const g of page.rows){
   if(g.section!==section){section=g.section;if(section)root.append(node('h3',section,'group-section'));}
   const item=node('section','','group-item'),open=g.key===this.selected;
   const b=control('', 'group:'+g.key,()=>{this.selected=open?'!':g.key;this.rowPage=0;if(this.persistent)writeUI(this.id+'-group',this.selected);refresh()});
   b.className='group-heading';b.setAttribute('aria-expanded',String(open));
   const arrow=node('span',open?'▾':'▸','group-arrow');arrow.setAttribute('aria-hidden','true');
   b.append(arrow,node('strong',g.label),node('span',summary?.(g)??g.rows.length+' записей','group-summary'));item.append(b);
   if(open){
    const body=node('div','','group-body'),rows=pageSlice(g.rows,this.rowPage,this.size);this.rowPage=rows.index;render(rows.rows,body);item.append(body);
    if(rows.last)item.append(pageBar(rows,g.rows.length,'rows',n=>{this.rowPage=n;refresh()}));
   }
   root.append(item);
  }
  if(focus){const enabled=Array.from(root.querySelectorAll<HTMLElement>('[data-group-control]:not(:disabled)'));const target=enabled.find(n=>n.dataset.groupControl===focus);const opposite=focus==='rows-next'?'rows-prev':focus==='rows-prev'?'rows-next':focus==='groups-next'?'groups-prev':focus==='groups-prev'?'groups-next':'';const fallback=enabled.find(n=>opposite&&n.dataset.groupControl===opposite)??root.querySelector<HTMLElement>('.group-heading[aria-expanded=true]:not(:disabled)')??root.querySelector<HTMLElement>('.group-heading:not(:disabled)');(target??fallback)?.focus({preventScroll:true});}
 }
}
