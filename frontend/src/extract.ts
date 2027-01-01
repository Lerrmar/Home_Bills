import type {PDFDocumentLoadingTask} from 'pdfjs-dist';
let library:typeof import('pdfjs-dist')|undefined;
export type QRInput={page:number;text:string};
export type Extraction={text:string;meterText:string;status:'scanned'|'partial'|'error';codes:QRInput[]};
// Sort once rather than searching every accumulated row for every text item.
async function pageText(page:import('pdfjs-dist').PDFPageProxy):Promise<string>{
 const content=await page.getTextContent();
 if(content.items.length>30000)throw new Error('text limit');
 const items=content.items.flatMap(a=>('str' in a&&a.str.trim()&&Number.isFinite(a.transform[4])&&Number.isFinite(a.transform[5]))?[{x:a.transform[4],y:a.transform[5],s:a.str}]:[]);
 items.sort((a,b)=>b.y-a.y||a.x-b.x);
 const rows:{y:number;items:typeof items}[]=[];
 for(const a of items){let r=rows[rows.length-1];if(!r||Math.abs(r.y-a.y)>2){r={y:a.y,items:[]};rows.push(r);}r.items.push(a);}
 const text=rows.map(r=>r.items.sort((a,b)=>a.x-b.x).map(a=>a.s).join(' ')).join('\n');if(text.length>200000)throw new Error('text limit');return text;
}
// The text summary is on page one. Scan up to three pages for all QR codes.
// Only an in-memory PNG crosses the local Wails bridge; no URLs are followed.
export async function extractPDF(raw:string,decode:(png:string)=>Promise<string[]>):Promise<Extraction>{
 const out:Extraction={text:'',meterText:'',status:'error',codes:[]};
 const path='./pdfjs/pdf.min.mjs';
 library??=await import(path) as typeof import('pdfjs-dist');
 library.GlobalWorkerOptions.workerSrc=new URL('./pdfjs/pdf.worker.min.mjs',location.href).href;
 const binary=atob(raw),bytes=new Uint8Array(binary.length);
 for(let i=0;i<binary.length;i++)bytes[i]=binary.charCodeAt(i);
 const task:PDFDocumentLoadingTask=library.getDocument({data:bytes,cMapUrl:new URL('./pdfjs/cmaps/',location.href).href,cMapPacked:true,standardFontDataUrl:new URL('./pdfjs/standard_fonts/',location.href).href,isEvalSupported:false,enableXfa:false,stopAtErrors:true,maxImageSize:12000000,canvasMaxAreaInBytes:48000000});
 task.onPassword=()=>void task.destroy().catch(()=>{});
 let timer:number|undefined,expired=false;
 const canvas=document.createElement('canvas');
 try{
  await Promise.race([(async()=>{
   const doc=await task.promise;out.status=doc.numPages>3?'partial':'scanned';
   for(let p=1;p<=Math.min(3,doc.numPages)&&!expired;p++){
    try{
     const page=await doc.getPage(p);
     try{
      const text=await pageText(page);if(!text.trim())out.status='partial';
      if(p===1)out.text=text;out.meterText+=(out.meterText?"\n":"")+text;

     }catch{out.status='partial'; /* QR can still be read for manual review */}
     if(expired)break;
     const base=page.getViewport({scale:1});
     if(!Number.isFinite(base.width)||!Number.isFinite(base.height)||base.width<=0||base.height<=0)throw new Error('page');
     const scan=async(target:number)=>{
      const scale=Math.min(target,5500/Math.max(base.width,base.height),Math.sqrt(15000000/(base.width*base.height)));
      const viewport=page.getViewport({scale});
      canvas.width=Math.ceil(viewport.width);canvas.height=Math.ceil(viewport.height);
      const ctx=canvas.getContext('2d');if(!ctx)throw new Error('canvas');
      await page.render({canvasContext:ctx,viewport,annotationMode:library!.AnnotationMode.DISABLE,background:'white'}).promise;
      if(expired)return [];
      return decode(canvas.toDataURL('image/png').split(',',2)[1]);
     };
     const images=await scan(3);
     // Dense payment codes can disappear at one raster scale. Retry once
     // at a higher resolution when no payment payload has been recovered.
     if(!expired&&!images.some(s=>s.startsWith('ST00012|'))) {
      try{images.push(...await scan(4));}catch{out.status='partial';}
     }
     if(expired)break;
     for(const text of new Set(images)){if(out.codes.length>=32){out.status='partial';break;}out.codes.push({page:p,text});if(out.codes.length>=32)out.status='partial';}
     page.cleanup();
    }catch{out.status='partial';}
    finally{canvas.width=0;canvas.height=0;}
   }
   if(doc.numPages>1&&!out.codes.some(c=>c.text.startsWith('ST00012|')))out.status='partial';
  })(),new Promise<void>((_,reject)=>{timer=window.setTimeout(()=>{expired=true;reject(new Error('timeout'));},60000);})]);
 }catch{out.status=out.codes.length||out.text?'partial':'error';}
 finally{expired=true;if(timer!==undefined)clearTimeout(timer);await task.destroy().catch(()=>{});canvas.width=0;canvas.height=0;}
 return out;
}

export async function extractMeterText(raw:string):Promise<string>{
 const path='./pdfjs/pdf.min.mjs';
 library??=await import(path) as typeof import('pdfjs-dist');
 library.GlobalWorkerOptions.workerSrc=new URL('./pdfjs/pdf.worker.min.mjs',location.href).href;
 const binary=atob(raw),bytes=new Uint8Array(binary.length);
 for(let i=0;i<binary.length;i++)bytes[i]=binary.charCodeAt(i);
 const task=library.getDocument({data:bytes,cMapUrl:new URL('./pdfjs/cmaps/',location.href).href,cMapPacked:true,standardFontDataUrl:new URL('./pdfjs/standard_fonts/',location.href).href,isEvalSupported:false,enableXfa:false,stopAtErrors:true,maxImageSize:12000000});
 task.onPassword=()=>void task.destroy().catch(()=>{});
 let timer=0,stopped=false;
 try{
  return await Promise.race([(async()=>{
   const doc=await task.promise;const pages:string[]=[];
   for(let i=1;i<=Math.min(3,doc.numPages)&&!stopped;i++){const p=await doc.getPage(i);pages.push(await pageText(p));p.cleanup();}
   return pages.join('\n');
  })(),new Promise<string>((_,reject)=>{timer=window.setTimeout(()=>{stopped=true;reject(new Error('timeout'))},30000)})]);
 }finally{stopped=true;clearTimeout(timer);await task.destroy().catch(()=>{});}
}
