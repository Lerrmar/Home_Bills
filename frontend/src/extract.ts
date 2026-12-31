import type {PDFDocumentLoadingTask} from 'pdfjs-dist';
let library:typeof import('pdfjs-dist')|undefined;
// Read only the first page, where all supported formats carry their summary.
// No raw text is persisted; the worker and all font assets are local.
export async function extractPDF(raw:string):Promise<string>{
 const path='./pdfjs/pdf.min.mjs';
 library??=await import(path) as typeof import('pdfjs-dist');
 library.GlobalWorkerOptions.workerSrc=new URL('./pdfjs/pdf.worker.min.mjs',location.href).href;
 const binary=atob(raw),bytes=new Uint8Array(binary.length);
 for(let i=0;i<binary.length;i++)bytes[i]=binary.charCodeAt(i);
 const task:PDFDocumentLoadingTask=library.getDocument({data:bytes,cMapUrl:new URL('./pdfjs/cmaps/',location.href).href,cMapPacked:true,standardFontDataUrl:new URL('./pdfjs/standard_fonts/',location.href).href,isEvalSupported:false,enableXfa:false,stopAtErrors:true,maxImageSize:12000000,canvasMaxAreaInBytes:48000000});
 task.onPassword=()=>void task.destroy().catch(()=>{});
 let timer:number|undefined;
 try{
  return await Promise.race([ (async()=>{
   const doc=await task.promise,page=await doc.getPage(1),content=await page.getTextContent();
   const rows:{y:number;items:{x:number;s:string}[]}[]=[];
   if(content.items.length>30000)return '';
   for(const a of content.items){if(!('str' in a)||!a.str.trim())continue;const [,,,,x,y]=a.transform;
    let r=rows.find(r=>Math.abs(r.y-y)<=2);if(!r){r={y,items:[]};rows.push(r);}
    r.items.push({x,s:a.str});
   }
   return rows.sort((a,b)=>b.y-a.y).map(r=>r.items.sort((a,b)=>a.x-b.x).map(a=>a.s).join(' ')).join('\n').slice(0,200000);
  })(),new Promise<string>((_,reject)=>{timer=window.setTimeout(()=>reject(new Error('timeout')),20000);})]);
 }finally{if(timer!==undefined)clearTimeout(timer);await task.destroy().catch(()=>{});}
}
