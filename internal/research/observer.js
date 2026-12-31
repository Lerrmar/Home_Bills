// Runs only in the dedicated top-frame isolated world. No input values, raw text,
// attributes, URLs, network, cookies, storage, screenshots or HTML leave that world.
(() => {
  if (self !== top || location.protocol !== 'https:' || !HOSTS.includes(location.hostname) || location.port) return;
  if (globalThis.__hbResearchInstalled) return;
  globalThis.__hbResearchInstalled = true;
  const tags = new Set('html body main nav header footer section article aside div span ul ol li table thead tbody tr td th h1 h2 h3 h4 a button select label form details summary p dialog'.split(' '));
  const roles = new Set('button link tab menuitem combobox listbox option heading navigation main table row cell dialog region list listitem none'.split(' '));
  const dictionary = {
    'квитанции':'receipts','квитанция':'receipts','платёжные документы':'receipts','платежные документы':'receipts','начисления':'charges','лицевые счета':'accounts','лицевой счёт':'accounts','лицевой счет':'accounts','объекты':'properties','объекты недвижимости':'properties','период':'period','расчётный период':'period','расчетный период':'period','скачать':'download','скачать квитанцию':'download','скачать pdf':'pdf','pdf':'pdf','история':'history','документы':'documents','далее':'next','назад':'back','выбрать':'select','открыть':'open','показать':'show','закрыть':'close','меню':'menu','подробнее':'details','архив':'archive','услуги':'services','печать':'print','распечатать':'print','previous':'previous','next':'next','download':'download','invoices':'receipts','accounts':'accounts','documents':'documents'
  };
  const pathNames = new Set('home dashboard accounts properties receipts charges documents history payments profile'.split(' '));
  const route=()=>{const p=location.pathname.split('/').filter(Boolean);return p.length===0?'home':pathNames.has(p[0])?p[0]:'other';};
  const blocked=()=>{
    if (/(^|\/)(login|log-in|signin|sign-in|auth|oauth|sso|register|registration|password|otp|captcha|payment|pay)(\/|$)/i.test(location.pathname)) return true;
    if(document.querySelector('input[type="password"],input[autocomplete="one-time-code"],input[autocomplete="current-password"],input[autocomplete="new-password"],input[autocomplete="username"],input[type="email"],input[type="tel"],input[name*="captcha" i],iframe[src*="captcha" i]')) return true;
    return false;
  };
  const selector=el=>{
    const parts=[];
    for(let n=el;n&&n.nodeType===1;n=n.parentElement){
      const tag=n.localName,known=tags.has(tag);if(parts.length>=24)return '';
      let i=1;for(let p=n.previousElementSibling;p;p=p.previousElementSibling)if((!known||p.localName===tag)&&++i>9999)return '';
      parts.unshift(known?tag+':nth-of-type('+i+')':'*:nth-child('+i+')');
    }
    const s=parts.join(' > ');return s.length<=768?s:'';
  };
  const describe=el=>{
    const tag=tags.has(el.localName)?el.localName:'custom',s=selector(el);if(!s)return null;
    const role=el.getAttribute('role')||'';
    // Match exact text against a closed dictionary; never return the source text.
    let label='unknown';
    if(['a','button','summary','h1','h2','h3','custom'].includes(tag) && !el.querySelector('input,textarea,select,[contenteditable]')){
      const text=(el.getAttribute('aria-label')||el.textContent||'').trim().toLowerCase().replace(/\s+/g,' ');
      if(Object.hasOwn(dictionary,text))label=dictionary[text];
    }
    return {selector:s,tag,role:roles.has(role)?role:'',label};
  };
  const send=(kind,data={})=>{if(!blocked())globalThis.hbResearchEmit(JSON.stringify({kind,route:route(),...data}));};
  let lastSnapshot='', lastRoute='', timer;
  const snapshot=()=>{
    if(blocked()){lastSnapshot='';lastRoute='';return;}
    const r=route();if(r!==lastRoute){lastRoute=r;send('navigation');}
    const nodes=[];
    for(const el of document.querySelectorAll('main,nav,section,article,h1,h2,h3,a,button,select,summary,[role="button"],[role="tab"],[role="menuitem"],[role="combobox"]')){
      if(nodes.length>=100)break;
      if(el.closest('[contenteditable],textarea,input')||!el.getClientRects().length)continue;
      const n=describe(el);if(n)nodes.push(n);
    }
    const current=JSON.stringify(nodes);if(current!==lastSnapshot){lastSnapshot=current;send('snapshot',{nodes});}
  };
  document.addEventListener('click',e=>{
    if(!e.isTrusted||blocked()||!(e.target instanceof Element)||e.target.closest('input,textarea,[contenteditable]'))return;
    const el=e.target.closest('a,button,summary,[role="button"],[role="tab"],[role="menuitem"],[role="option"]');
    if(el){const n=describe(el);if(n)send('click',{node:n});}
  },true);
  document.addEventListener('change',e=>{
    if(!e.isTrusted||blocked()||!(e.target instanceof HTMLSelectElement))return;
    const n=describe(e.target);if(n)send('change',{node:n});
  },true);
  const start=()=>{snapshot();timer=setInterval(snapshot,1000);};
  if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',start,{once:true});else start();
})();
