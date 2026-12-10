# Optional icon rebuild: Python + Pillow + clang (COFF target).
from pathlib import Path
from PIL import Image, ImageDraw
import io, re, struct, subprocess, tempfile
root=Path(__file__).resolve().parent.parent
version = re.search(r'const Version = "(\d+\.\d+\.\d+)"', (root/'version.go').read_text()).group(1)
major, minor, patch = map(int, version.split('.'))
sizes=[16,24,32,48,64,128,256]
imgs=[]
for size in sizes:
    im=Image.new('RGBA',(256,256)); d=ImageDraw.Draw(im)
    d.rounded_rectangle((5,5,250,250),radius=53,fill='#145BA8')
    # White mouse, dark center wheel, directional marks.
    d.rounded_rectangle((78,43,178,211),radius=50,fill='#FFFFFF')
    d.rounded_rectangle((117,65,139,115),radius=11,fill='#145BA8')
    d.line((128,43,128,57),fill='#145BA8',width=8)
    d.polygon([(22,128),(55,100),(55,156)],fill='#8FE7FD')
    d.polygon([(234,128),(201,100),(201,156)],fill='#8FE7FD')
    im=im.resize((size,size),Image.Resampling.LANCZOS); b=io.BytesIO(); im.save(b,format='PNG');imgs.append(b.getvalue())
head=struct.pack('<HHH',0,1,len(sizes)); off=6+16*len(sizes); entries=b''; group=head
for i,(s,b) in enumerate(zip(sizes,imgs),1):
    v=s%256; entries+=struct.pack('<BBBBHHII',v,v,0,0,1,32,len(b),off);off+=len(b)
    group+=struct.pack('<BBBBHHIH',v,v,0,0,1,32,len(b),i)
(root/'MouScroll.ico').write_bytes(head+entries+b''.join(imgs))
# Three-level PE resource tree: type, name, language.
lines=['.section .rsrc,"dr"','base:']
def directory(name, children):
    lines.extend([name+':','.long 0,0','.short 0,0,0,'+str(len(children))])
    for id,target,isdir in children:lines.append(f'.long {id}, ({target}-base)'+(' + 0x80000000' if isdir else ''))
directory('root',[(3,'icons',True),(14,'groups',True),(16,'versions',True),(24,'manifests',True)])
directory('icons',[(i,f'lang{i}',True) for i in range(1,len(imgs)+1)])
directory('groups',[(101,'langgroup',True)])
directory('versions',[(1,'langversion',True)])
directory('manifests',[(1,'langmanifest',True)])
for i in range(1,len(imgs)+1):directory(f'lang{i}',[(0,f'entry{i}',False)])
directory('langgroup',[(0,'entrygroup',False)])
directory('langversion',[(0,'entryversion',False)])
directory('langmanifest',[(0,'entrymanifest',False)])
manifest=b'''<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity version="APP_VERSION.0" processorArchitecture="amd64" name="MouScroll.Go" type="win32"/>
  <description>MouScroll</description>
  <dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
</assembly>'''.replace(b'APP_VERSION',version.encode('ascii'))
# VS_VERSION_INFO: fixed version and human-readable Explorer properties.
def align4(b):
    return b + b'\0' * (-len(b) % 4)
def utf16(s):
    return (s + '\0').encode('utf-16le')
def verblock(key, value=b'', typ=0, children=()):
    body = align4(b'\0'*6 + utf16(key)) + value
    for child in children:
        body = align4(body) + child
    return struct.pack('<HHH',len(body),len(value)//2 if typ else len(value),typ) + body[6:]
ms=(major<<16)|minor
ls=patch<<16
fixed=struct.pack('<13I',0xFEEF04BD,0x10000,ms,ls,ms,ls,0x3f,0,0x40004,1,0,0,0)
strings = { 'FileDescription':'MouScroll', 'FileVersion':version, 'ProductName':'MouScroll (Go)', 'ProductVersion':version, 'OriginalFilename':'MouScroll.exe' }
string_table=verblock('040904B0',typ=1,children=[verblock(k,utf16(v),1) for k,v in strings.items()])
string_info=verblock('StringFileInfo',typ=1,children=[string_table])
var_info=verblock('VarFileInfo',typ=1,children=[verblock('Translation',struct.pack('<HH',0x0409,1200))])
version_info=verblock('VS_VERSION_INFO',fixed,children=[string_info,var_info])
resources=[(str(i),b) for i,b in enumerate(imgs,1)]+[('group',group),('version',version_info),('manifest',manifest)]
offset=48+(16+8*len(imgs))+24*3+24*len(resources)+16*len(resources)
for name,b in resources:
    offset=(offset+3)&~3
    lines += [f'entry{name}:',f'.rva base + {offset}',f'.long {len(b)},0,0']
    offset+=len(b)
for name,b in resources:
    lines += ['.balign 4',f'data{name}:']
    for j in range(0,len(b),32):lines += ['.byte '+','.join(map(str,b[j:j+32]))]
with tempfile.TemporaryDirectory() as td:
    asm=Path(td)/'icon.s';asm.write_text('\n'.join(lines)+'\n')
    subprocess.run(['clang','--target=x86_64-w64-windows-gnu','-c',str(asm),'-o',str(root/'icon_windows_amd64.syso')],check=True)
