// Isolated top-frame observer. Only structural geometry and closed enums leave the world.
(() => {
  if (self !== top || location.protocol !== 'https:' || !HOSTS.includes(location.hostname) || location.port) return;
  if (globalThis.__hbResearchInstalled) return;
  globalThis.__hbResearchInstalled = true;
  const tags=new Set('html body main nav header footer section article aside div span ul ol li table caption thead tbody tfoot tr td th h1 h2 h3 h4 h5 h6 a button select option label form details summary p dialog input textarea img svg iframe fieldset legend dl dt dd strong small em'.split(' '));
  const roles=new Set('button link tab tablist tabpanel menu menuitem combobox listbox option heading navigation main table row cell columnheader rowheader dialog region list listitem none checkbox radio group tree treeitem grid gridcell alert status textbox'.split(' '));
  const classSet=new Set('btn button btn-primary btn-secondary btn-link nav navbar nav-link nav-item menu menu-item dropdown dropdown-menu dropdown-item table table-row table-cell card panel modal dialog active selected disabled hidden tabs tab tab-pane accordion accordion-item accordion-button collapse expanded container row col list-group list-group-item form-control form-select pagination page-item page-link mat-button mat-tab mat-select mat-option ant-btn ant-table ant-select ant-menu-item v-btn v-list-item'.split(' '));
  const dictionary={
    'квитанции':'receipts','квитанция':'receipts','мои квитанции':'receipts','платёжные документы':'receipts','платежные документы':'receipts','начисления':'charges','расчёты':'charges','расчеты':'charges','мои начисления':'charges','лицевые счета':'accounts','мои счета':'accounts','лицевой счёт':'account','лицевой счет':'account','объекты':'properties','объекты недвижимости':'properties','мои объекты':'properties','объект':'property','период':'period','расчётный период':'period','расчетный период':'period','месяц':'month','год':'year','дата':'date','сумма':'amount','итого':'total','статус':'status','адрес':'address','услуга':'service','тариф':'tariff','расход':'consumption','счётчики':'meter','счетчики':'meter','скачать':'download','скачать квитанцию':'download','скачать pdf':'pdf','скачать все':'download_all','pdf':'pdf','история':'history','история начислений':'history','документы':'documents','далее':'next','назад':'back','выбрать':'select','открыть':'open','показать':'show','закрыть':'close','меню':'menu','подробнее':'details','архив':'archive','услуги':'services','печать':'print','распечатать':'print','главная':'home','личный кабинет':'dashboard','история оплат':'payments','оплаты':'payments','профиль':'profile','выписка':'statement','баланс':'balance','фильтр':'filter','поиск':'search','развернуть':'expand','свернуть':'collapse','обновить':'refresh','все':'all','настройки':'settings','выйти':'logout','оплатить':'payment','помощь':'help','уведомления':'notifications','previous':'previous','next':'next','download':'download','invoices':'receipts','accounts':'accounts','documents':'documents','home':'home','charges':'charges'
  };
  const pathNames=new Set('home dashboard accounts properties receipts charges documents history payments profile services meters archive statements'.split(' '));
  const pathParts=new Set('home dashboard accounts account properties property receipts receipt charges charge documents document history payments profile services meters archive statements billing bills invoice invoices list details lk cabinet personal other'.split(' '));
  const guideLabels=new Set('receipts charges accounts properties documents history archive services home dashboard statement'.split(' '));
  const sensitivePath=/(^|[\/#])(login|log-in|signin|sign-in|auth|oauth|sso|register|registration|password|otp|captcha|payment|pay)([\/#]|$)/i;
  const blocked=()=>sensitivePath.test(location.pathname+location.hash)||!!document.querySelector('input[type="password"],input[autocomplete="one-time-code"],input[autocomplete="current-password"],input[autocomplete="new-password"],input[autocomplete="username"],input[type="email"],input[type="tel"],input[name*="captcha" i],iframe[src*="captcha" i]');
  const route=()=>{const p=location.pathname.split('/').filter(Boolean);const q=location.hash.startsWith('#/')?location.hash.slice(2).split('?')[0].split('/').filter(Boolean):[];const a=q.length?q:p;return a.length===0?'home':pathNames.has(a[0])?a[0]:'other';};
  const template=()=>{const p=location.pathname.split('/').filter(Boolean);const q=location.hash.startsWith('#/')?location.hash.slice(2).split('?')[0].split('/').filter(Boolean):[];return '/'+(q.length?q:p).slice(0,12).map(v=>pathParts.has(v)?v:'*').join('/');};
  const selector=el=>{
    const parts=[];
    for(let n=el;n&&n.nodeType===1;n=n.parentElement){
      const tag=n.localName,known=tags.has(tag);if(parts.length>=32)return '';
      let i=1;for(let p=n.previousElementSibling;p;p=p.previousElementSibling)if((!known||p.localName===tag)&&++i>9999)return '';
      parts.unshift(known?tag+':nth-of-type('+i+')':'*:nth-child('+i+')');
    }
    const s=parts.join(' > ');return s.length<=1024?s:'';
  };
  const label=el=>{
    // Exact dictionary only. No raw text, even partial matches, leaves isolated world.
    if(!el.matches('a,button,summary,h1,h2,h3,h4,h5,h6,th,caption,label,[role],[aria-label],[title]'))return 'unknown';
    if(el.matches('input,textarea,select,option,[contenteditable]')||el.querySelector('input,textarea,select,[contenteditable]'))return 'unknown';
    for(const text of [el.getAttribute('aria-label'),el.getAttribute('title'),el.textContent]){
      if(typeof text!=='string'||text.length>100)continue;
      const t=text.trim().toLowerCase().replace(/\s+/g,' ');if(Object.hasOwn(dictionary,t))return dictionary[t];
    }
    return 'unknown';
  };
  const linkKind=el=>{
    if(el.localName!=='a')return '';
    try {const raw=el.getAttribute('href');if(!raw)return 'other';if(raw.startsWith('#'))return 'fragment';
      const u=new URL(raw,location.href);if(u.protocol==='blob:')return 'blob';if(u.protocol!=='https:')return 'other';
      if(u.origin!==location.origin)return 'external';return /\.pdf$/i.test(u.pathname)?'pdf':'internal';
    }catch{return 'other';}
  };
  const state=(el,key)=>{const a=el.getAttribute(key);return a==='true'||a==='false'?a:'';};
  const describe=(el,parent=0)=>{
    const tag=tags.has(el.localName)?el.localName:'custom',s=selector(el);if(!s)return null;
    const role=el.getAttribute('role')||'';
    const masked=el.matches('input,textarea,option,img,svg,iframe,[contenteditable]')||!!el.closest('[contenteditable]');
    const l=masked?'unknown':label(el), link=linkKind(el);
    const rect=el.getBoundingClientRect(),vw=Math.max(1,innerWidth),vh=Math.max(1,innerHeight);
    const visible=!!el.getClientRects().length&&getComputedStyle(el).visibility!=='hidden'&&getComputedStyle(el).display!=='none';
    const x=Math.max(0,Math.min(1000,Math.floor(rect.left/vw*1000))),y=Math.max(0,Math.min(1000,Math.floor(rect.top/vh*1000)));
    const right=Math.max(x,Math.min(1000,Math.ceil(rect.right/vw*1000))),bottom=Math.max(y,Math.min(1000,Math.ceil(rect.bottom/vh*1000)));
    const r=visible&&right>x&&bottom>y?{x,y,w:right-x,h:bottom-y}:undefined;
    const type=el.localName==='input'?'masked':el.localName==='textarea'?'masked':el.localName==='select'?'select':el.localName==='button'?(el.type==='submit'?'submit':el.type==='reset'?'reset':'button'):'';
    const disabled=el.matches(':disabled')||el.getAttribute('aria-disabled')==='true';
    const guide=visible&&!masked&&!disabled&&guideLabels.has(l)&&(tag==='a'||tag==='button'||role==='tab'||role==='menuitem')&&!el.closest('form')&&link!=='external'&&link!=='pdf'&&link!=='blob'&&type!=='submit'&&type!=='reset';
    return {selector:s,tag,parent,role:roles.has(role)?role:'',label:l,classes:Array.from(el.classList).filter(c=>classSet.has(c)).slice(0,8),control:type,link,expanded:state(el,'aria-expanded'),selected:state(el,'aria-selected'),disabled,visible,masked,guide,rect:r};
  };
  const send=(kind,data={})=>{if(!blocked())globalThis.hbResearchEmit(JSON.stringify({kind,route:route(),template:template(),...data}));};
  let lastSnapshot='',lastLocation='';
  const snapshot=()=>{
    if(blocked()){if(lastSnapshot||lastLocation)globalThis.hbResearchEmit(JSON.stringify({kind:'blocked'}));lastSnapshot='';lastLocation='';return;}
    // Raw route used only transiently to detect transitions (never exported).
    const loc=location.pathname+location.hash;if(loc!==lastLocation){lastLocation=loc;lastSnapshot='';send('navigation');}
    const nodes=[],indices=new WeakMap();let clipped=false;
    const walker=document.createTreeWalker(document.documentElement,NodeFilter.SHOW_ELEMENT,{acceptNode(el){
      if(el.matches('script,style,noscript,template,head,meta,link,object,embed')||el.closest('svg,[contenteditable]')&&el.localName!=='svg'&&!el.hasAttribute('contenteditable'))return NodeFilter.FILTER_REJECT;
      return NodeFilter.FILTER_ACCEPT;
    }});
    let el=walker.currentNode;
    for(;el;el=walker.nextNode()){
      if(nodes.length>=600){clipped=true;break;}
      const n=describe(el,indices.get(el.parentElement)||0);if(n){nodes.push(n);indices.set(el,nodes.length);}
    }
    const current=JSON.stringify(nodes);if(current!==lastSnapshot){lastSnapshot=current;send('snapshot',{nodes,clipped});}
  };
  document.addEventListener('click',e=>{
    if(!e.isTrusted||blocked()||!(e.target instanceof Element)||e.target.closest('input,textarea,[contenteditable]'))return;
    const el=e.target.closest('a,button,summary,[role="button"],[role="tab"],[role="menuitem"],[role="option"],[role="combobox"]');
    if(el){const n=describe(el);if(n)send('click',{node:n});}
  },true);
  document.addEventListener('change',e=>{
    if(!e.isTrusted||blocked()||!(e.target instanceof HTMLSelectElement))return;
    const n=describe(e.target);if(n)send('change',{node:n});
  },true);
  // Only guides the user to a revalidated element; never clicks, submits or navigates.
  globalThis.__hbGuide=(sel,expected)=>{
    if(blocked()||!guideLabels.has(expected))return false;
    const el=document.querySelector(sel);if(!el)return false;
    const n=describe(el);if(!n||!n.guide||n.label!==expected)return false;
    el.scrollIntoView({block:'center',inline:'nearest'});
    // Highlight via non-interactive outline, restored after 3s; no site events.
    const old=el.style.outline,offset=el.style.outlineOffset;
    el.style.outline='3px solid #0d9488';el.style.outlineOffset='3px';
    const applied=el.style.outline,appliedOffset=el.style.outlineOffset;
    setTimeout(()=>{if(el.style.outline===applied&&el.style.outlineOffset===appliedOffset){el.style.outline=old;el.style.outlineOffset=offset;}},3000);
    return true;
  };
  const start=()=>{snapshot();setInterval(snapshot,1100);};
  if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',start,{once:true});else start();
})();
