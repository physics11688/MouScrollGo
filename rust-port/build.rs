// Build a Windows resource object without an external resource compiler.
use std::{env,fs,path::PathBuf};
fn w(b:&mut Vec<u8>,v:u16){b.extend(v.to_le_bytes());}
fn d(b:&mut Vec<u8>,v:u32){b.extend(v.to_le_bytes());}
fn put(b:&mut [u8],i:usize,v:u32){b[i..i+4].copy_from_slice(&v.to_le_bytes());}
fn get(b:&[u8],i:usize)->u32{u32::from_le_bytes(b[i..i+4].try_into().unwrap())}
fn align(b:&mut Vec<u8>){while b.len()%4!=0{b.push(0);}}
fn utf(s:&str)->Vec<u8>{s.encode_utf16().chain(Some(0)).flat_map(u16::to_le_bytes).collect()}
fn vb(name:&str,val:&[u8],ty:u16,children:&[Vec<u8>])->Vec<u8>{
    let mut b=vec![0;6];b.extend(utf(name));align(&mut b);b.extend(val);
    for child in children{align(&mut b);b.extend(child);}
    let len=b.len()as u16;b[..2].copy_from_slice(&len.to_le_bytes());
    let n=(if ty==1{val.len()/2}else{val.len()})as u16;
    b[2..4].copy_from_slice(&n.to_le_bytes());b[4..6].copy_from_slice(&ty.to_le_bytes());b
}
fn version()->Vec<u8>{
    let s=env!("CARGO_PKG_VERSION");let v:Vec<u32>=s.split('.').map(|s|s.parse().unwrap()).collect();let ms=v[0]<<16|v[1];let ls=v[2]<<16;
    let mut fixed=Vec::new();for x in [0xfeef04bd,0x10000,ms,ls,ms,ls,0x3f,0,0x40004,1,0,0,0]{d(&mut fixed,x);}
    let strings:Vec<_>=[("FileDescription","MouScroll Rust"),("FileVersion",s),("ProductName","MouScroll Rust"),("ProductVersion",s),("OriginalFilename","MouScrollRust.exe")].iter().map(|(k,v)|vb(k,&utf(v),1,&[])).collect();
    let si=vb("StringFileInfo",&[],1,&[vb("040904B0",&[],1,&strings)]);
    let vi=vb("VarFileInfo",&[],1,&[vb("Translation",&[9,4,0xb0,4],0,&[])]);
    vb("VS_VERSION_INFO",&fixed,0,&[si,vi])
}
fn directory(b:&mut Vec<u8>,ids:&[u32])->usize{
    let at=b.len();b.extend([0;14]);w(b,ids.len()as u16);for &id in ids{d(b,id);d(b,0);}at
}
fn main(){
    println!("cargo:rerun-if-changed=../MouScroll.ico");
    println!("cargo:rerun-if-changed=build.rs");
    if env::var("CARGO_CFG_TARGET_OS").as_deref()!=Ok("windows")||env::var("CARGO_CFG_TARGET_ARCH").as_deref()!=Ok("x86_64"){return}
    let root=PathBuf::from(env::var_os("CARGO_MANIFEST_DIR").unwrap());let ico=fs::read(root.join("../MouScroll.ico")).unwrap();
    assert_eq!(&ico[..4],&[0,0,1,0]);let count=u16::from_le_bytes([ico[4],ico[5]])as usize;assert!((1..=32).contains(&count));
    let mut payload=Vec::new();let mut group=ico[..6].to_vec();
    for i in 0..count{let p=6+i*16;let n=get(&ico,p+8)as usize;let offset=get(&ico,p+12)as usize;payload.push(ico[offset..offset+n].to_vec());group.extend(&ico[p..p+12]);w(&mut group,(i+1)as u16);}
    payload.push(group);payload.push(version());
    let mut data=Vec::new();let root_at=directory(&mut data,&[3,14,16]);let mut nodes=Vec::new();
    for (j,ids) in [(0,(1..=count as u32).collect::<Vec<_>>()),(1,vec![101]),(2,vec![1])]{
        let t=directory(&mut data,&ids);put(&mut data,root_at+20+j*8,0x80000000|t as u32);
        for k in 0..ids.len(){let lang=directory(&mut data,&[0x409]);put(&mut data,t+20+k*8,0x80000000|lang as u32);nodes.push(lang);}
    }
    let mut relocs=Vec::new();
    for (i,lang) in nodes.iter().enumerate(){let e=data.len();put(&mut data,lang+20,e as u32);data.extend([0;16]);put(&mut data,e+4,payload[i].len()as u32);relocs.push(e);}
    for (i,e) in relocs.iter().enumerate(){align(&mut data);let at=data.len()as u32;put(&mut data,*e,at);data.extend(&payload[i]);}
    align(&mut data);
    // Native x64 COFF .rsrc object with ADDR32NB relocations.
    let raw=60u32;let rel=raw+data.len()as u32;let sym=rel+relocs.len()as u32*10;
    let mut b=Vec::new();w(&mut b,0x8664);w(&mut b,1);d(&mut b,0);d(&mut b,sym);d(&mut b,1);w(&mut b,0);w(&mut b,0);
    b.extend(b".rsrc\0\0\0");d(&mut b,0);d(&mut b,0);d(&mut b,data.len()as u32);d(&mut b,raw);d(&mut b,rel);d(&mut b,0);w(&mut b,relocs.len()as u16);w(&mut b,0);d(&mut b,0x40300040);
    b.extend(data);for r in relocs{d(&mut b,r as u32);d(&mut b,0);w(&mut b,3);}
    b.extend(b".rsrc\0\0\0");d(&mut b,0);w(&mut b,1);w(&mut b,0);b.push(3);b.push(0);d(&mut b,4);
    let p=PathBuf::from(env::var_os("OUT_DIR").unwrap()).join("mouscroll-resource.obj");fs::write(&p,b).unwrap();
    println!("cargo:rustc-link-arg-bin=mouscroll-core={}",p.display());
}
