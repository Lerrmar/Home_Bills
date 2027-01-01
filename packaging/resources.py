"""Deterministic AMD64 COFF .rsrc with ICO and VS_VERSION_INFO. Standard library only."""
import struct as s, pathlib, re
root=pathlib.Path(__file__).resolve().parents[1]
p=lambda f,*v:s.pack('<'+f,*v)
version=re.search(r'const Version = "([0-9.]+)"',(root/'internal/domain/preferences.go').read_text(encoding="utf-8"))[1]
nums=[int(x) for x in version.split('.')]
if len(nums) not in (3,4) or any(not 0 <= n <= 65535 for n in nums): raise ValueError('Invalid Windows version')
nums += [0]*(4-len(nums))
def align(b): return b+b'\0'*(-len(b)%4)
def block(key,value=b'',children=b'',text=False):
    key=(key+'\0').encode('utf-16le')
    b=align(p('HHH',0,len(value)//2 if text else len(value),int(text))+key)+value
    if children:b=align(b)+children
    return p('H',len(b))+b[2:]
def string(k,v):return align(block(k,(v+'\0').encode('utf-16le'),text=True))
strings=b''.join(string(k,v) for k,v in {'CompanyName':'Home Bills / Lerrmar','FileDescription':'Home Bills — локальный кабинет квитанций','FileVersion':version,'InternalName':'HomeBills','OriginalFilename':'HomeBills.exe','ProductName':'Home Bills','ProductVersion':version}.items())
fixed=p('13I',0xFEEF04BD,0x10000,(nums[0]<<16)|nums[1],(nums[2]<<16)|nums[3],(nums[0]<<16)|nums[1],(nums[2]<<16)|nums[3],0x3f,0,0x40004,1,0,0,0)
ver=block('VS_VERSION_INFO',fixed,align(block('StringFileInfo',children=block('040904B0',children=strings,text=True),text=True))+block('VarFileInfo',children=block('Translation',p('HH',0x409,1200)),text=True))
ico=(root/'packaging/HomeBills.ico').read_bytes();_,kind,count=s.unpack_from('<HHH',ico);assert kind==1
icons={};group=p('HHH',0,1,count)
for i in range(count):
    w,h,c,r,planes,bits,n,off=s.unpack_from('<BBBBHHII',ico,6+i*16)
    icons[i+1]={0:ico[off:off+n]};group+=p('BBBBHHIH',w,h,c,r,planes,bits,n,i+1)
tree={3:icons,14:{1:{0:group}},16:{1:{0:ver}}}
buf=bytearray();rel=[]
def alloc(n):off=len(buf);buf.extend(b'\0'*n);return off
def put(off,b):buf[off:off+len(b)]=b
def node(d):
    off=alloc(16+8*len(d));put(off,p('IIHHHH',0,0,0,0,0,len(d)))
    for i,(k,v) in enumerate(sorted(d.items())):
        if isinstance(v,dict):target=node(v)|0x80000000
        else:
            target=alloc(16);data=alloc((len(v)+3)&~3);put(data,v);put(target,p('IIII',data,len(v),0,0));rel.append(target)
        put(off+16+i*8,p('II',k,target))
    return off
node(tree)
raw=bytes(buf);reloc=b''.join(p('IIH',off,0,3) for off in sorted(rel))
header=p('HHIIIHH',0x8664,1,0,60+len(raw)+len(reloc),1,0,0)
section=p('8sIIIIIIHHI',b'.rsrc\0\0\0',0,0,len(raw),60,60+len(raw),0,len(rel),0,0x40300040)
sym=p('8sIhHBB',b'.rsrc\0\0\0',0,1,0,3,0)
(root/'homebills_windows_amd64.syso').write_bytes(header+section+raw+reloc+sym+p('I',4))
