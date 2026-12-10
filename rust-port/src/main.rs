#![cfg_attr(windows, windows_subsystem = "windows")]
#[cfg(not(all(windows, target_arch = "x86_64")))]
fn main() { eprintln!("MouScroll Rust preview requires Windows x64."); }

#[cfg(all(windows, target_arch = "x86_64"))]
mod win {
mod settings { include!("settings.rs"); }
use mouscroll_core::*;
use std::os::windows::process::CommandExt;
use std::os::windows::ffi::OsStrExt;
use std::{cell::RefCell, ffi::c_void, fs, io::Write, mem::{size_of, zeroed}, path::{Path,PathBuf}, process::Command, ptr::{null,null_mut}, sync::{mpsc::{sync_channel,SyncSender,Receiver},Arc,Mutex,atomic::{AtomicBool,AtomicU64,Ordering}}, thread, time::{Duration,Instant}};
type H = isize;
type U = u32;
type B = i32;
type L = isize;
type W = usize;
#[repr(C)] #[derive(Clone,Copy,Default)] struct P { x:i32,y:i32 }
#[repr(C)] #[derive(Clone,Copy,Default)] struct R { left:i32,top:i32,right:i32,bottom:i32 }
impl From<R> for Rect { fn from(r:R)->Self {Self{left:r.left,top:r.top,right:r.right,bottom:r.bottom}} }
#[repr(C)] struct Mouse { p:P,data:U,flags:U,time:U,extra:W }
#[repr(C)] struct Msg { hwnd:H,msg:U,w:W,l:L,time:U,p:P,private:U }
#[repr(C)] struct WC { style:U,proc:Option<unsafe extern "system" fn(H,U,W,L)->L>,cls:i32,wnd:i32,instance:H,icon:H,cursor:H,bg:H,menu:*const u16,name:*const u16 }
#[repr(C)] struct MI { size:U,monitor:R,work:R,flags:U }
#[repr(C)] struct Guid { a:U,b:u16,c:u16,d:[u8;8] }
#[repr(C)] struct Nid { size:U,hwnd:H,id:U,flags:U,callback:U,icon:H,tip:[u16;128],state:U,state_mask:U,info:[u16;256],timeout:U,title:[u16;64],info_flags:U,guid:Guid,balloon_icon:H }
// INPUT and KEYBDINPUT use the Win64 ABI; assert size and offsets.
#[repr(C)] #[derive(Clone,Copy)] struct KeyInput { kind:U,pad:U,vk:u16,scan:u16,flags:U,time:U,pad2:U,extra:W,tail:[u8;8] }
const _: [();40] = [();size_of::<KeyInput>()];
const _: [();32] = [();size_of::<Mouse>()];
const _: [();976] = [();size_of::<Nid>()];
#[link(name="user32",kind="raw-dylib")] extern "system" {
fn SetWindowsHookExW(id:i32,callback:Option<unsafe extern "system" fn(i32,W,L)->L>,module:H,thread:U)->H;
fn UnhookWindowsHookEx(h:H)->B; fn CallNextHookEx(h:H,code:i32,w:W,l:L)->L;
fn GetMessageW(m:*mut Msg,h:H,min:U,max:U)->B; fn TranslateMessage(m:*const Msg)->B; fn DispatchMessageW(m:*const Msg)->L;
fn RegisterClassW(c:*const WC)->u16; fn RegisterWindowMessageW(s:*const u16)->U; fn ChangeWindowMessageFilterEx(h:H,m:U,action:U,change:*mut c_void)->B; fn FindWindowW(class:*const u16,title:*const u16)->H; fn ShowWindow(h:H,cmd:i32)->B;
fn CreateWindowExW(ex:U,cl:*const u16,title:*const u16,style:U,x:i32,y:i32,w:i32,h:i32,parent:H,menu:H,instance:H,param:*mut c_void)->H;
fn DefWindowProcW(h:H,m:U,w:W,l:L)->L; fn DestroyWindow(h:H)->B; fn PostQuitMessage(code:i32);
fn SetTimer(h:H,id:W,ms:U,cb:W)->W; fn KillTimer(h:H,id:W)->B;
fn SetProcessDpiAwarenessContext(c:H)->B;
fn GetSystemMetrics(i:i32)->i32; fn GetForegroundWindow()->H; fn GetShellWindow()->H;
fn GetClassNameW(h:H,s:*mut u16,n:i32)->i32; fn GetWindowTextW(h:H,s:*mut u16,n:i32)->i32;
fn IsWindowVisible(h:H)->B; fn IsIconic(h:H)->B; fn GetWindow(h:H,cmd:U)->H;
fn GetWindowLongPtrW(h:H,index:i32)->L; fn GetWindowRect(h:H,r:*mut R)->B;
fn WindowFromPoint(p:P)->H; fn GetAncestor(h:H,flags:U)->H;
fn EnumWindows(cb:Option<unsafe extern "system" fn(H,L)->B>,l:L)->B;
fn EnumDisplayMonitors(dc:H,clip:*const R,cb:Option<unsafe extern "system" fn(H,H,*const R,L)->B>,l:L)->B;
fn GetMonitorInfoW(h:H,mi:*mut MI)->B; fn MonitorFromWindow(h:H,flags:U)->H;
fn GetWindowThreadProcessId(h:H,p:*mut U)->U;
fn SendInput(n:U,i:*const KeyInput,size:i32)->U;
fn GetClipboardSequenceNumber()->U; fn OpenClipboard(h:H)->B; fn CloseClipboard()->B; fn GetClipboardData(format:U)->H;
fn LoadIconW(h:H,name:*const u16)->H; fn LoadImageW(h:H,name:*const u16,kind:U,w:i32,hgt:i32,flags:U)->H; fn DestroyIcon(h:H)->B;
fn CreatePopupMenu()->H; fn AppendMenuW(h:H,flags:U,id:W,s:*const u16)->B; fn DestroyMenu(h:H)->B;
fn TrackPopupMenu(h:H,flags:U,x:i32,y:i32,reserved:i32,w:H,rect:*const R)->B;
fn GetCursorPos(p:*mut P)->B; fn SetForegroundWindow(h:H)->B; fn PostMessageW(h:H,m:U,w:W,l:L)->B;
fn MessageBoxW(h:H,text:*const u16,title:*const u16,flags:U)->i32;
}
#[link(name="kernel32",kind="raw-dylib")] extern "system" {
fn GetModuleHandleW(s:*const u16)->H; fn CreateMutexW(a:*const c_void,b:B,s:*const u16)->H; fn GetLastError()->U; fn CloseHandle(h:H)->B;
fn OpenProcess(a:U,inherit:B,pid:U)->H; fn QueryFullProcessImageNameW(h:H,flags:U,b:*mut u16,n:*mut U)->B;
fn GlobalLock(h:H)->*const u16; fn GlobalUnlock(h:H)->B; fn GlobalSize(h:H)->W;
}
#[link(name="shell32",kind="raw-dylib")] extern "system" {
fn Shell_NotifyIconW(op:U,n:*mut Nid)->B;
fn SHGetKnownFolderPath(g:*const Guid,flags:U,token:H,out:*mut *mut u16)->i32;
}
#[link(name="ole32",kind="raw-dylib")] extern "system" {fn CoTaskMemFree(p:*mut c_void);}
#[link(name="dwmapi",kind="raw-dylib")] extern "system" {fn DwmGetWindowAttribute(h:H,a:U,p:*mut c_void,n:U)->i32;}
fn wide(s:&str)->Vec<u16>{s.encode_utf16().chain(Some(0)).collect()}
fn path_wide(p:&Path)->Vec<u16>{p.as_os_str().encode_wide().chain(Some(0)).collect()}
fn notify(msg:&str){unsafe{MessageBoxW(0,wide(msg).as_ptr(),wide("MouScroll Rust").as_ptr(),0x10);}}
#[link(name="advapi32",kind="raw-dylib")] extern "system" {fn RegGetValueW(h:H,sub:*const u16,value:*const u16,flags:U,typ:*mut U,data:*mut c_void,size:*mut U)->i32;}
fn registry_code()->Option<PathBuf>{let sub=wide(r"SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\Code.exe");for root in [0x80000001u32,0x80000002]{for view in [0,0x10000,0x20000]{let mut b=[0u16;32768];let mut n=(b.len()*2)as U;let rc=unsafe{RegGetValueW(root as i32 as H,sub.as_ptr(),null(),6|view,null_mut(),b.as_mut_ptr().cast(),&mut n)};if rc==0{let end=b.iter().position(|x|*x==0).unwrap_or(b.len());let p=PathBuf::from(String::from_utf16_lossy(&b[..end]).trim_matches('"'));if p.is_file(){return Some(p)}}}}None}
fn text(h:H, class:bool)->String{if h==0{return String::new()} let mut b=[0u16;512];let n=unsafe{if class{GetClassNameW(h,b.as_mut_ptr(),512)}else{GetWindowTextW(h,b.as_mut_ptr(),512)}};String::from_utf16_lossy(&b[..n.max(0) as usize])}
fn shell(h:H)->bool{h!=0 && (h==unsafe{GetShellWindow()} || matches!(text(h,true).as_str(),"Progman"|"WorkerW"|"Shell_TrayWnd"|"Shell_SecondaryTrayWnd"))}
fn desktop_at(p:P)->bool{let h=unsafe{WindowFromPoint(p)};if h==0{return false} let root=unsafe{GetAncestor(h,2)};let root=if root==0{h}else{root}; root==unsafe{GetShellWindow()} || matches!(text(root,true).as_str(),"Progman"|"WorkerW")}
fn switcher(h:H)->bool{h!=0 && unsafe{IsWindowVisible(h)!=0} && (matches!(text(h,true).as_str(),"TaskSwitcherWnd"|"MultitaskingViewFrame") || matches!(text(h,false).as_str(),"タスクの切り替え"|"Task Switching"|"Task Switcher"))}
unsafe extern "system" fn find_switcher(h:H,l:L)->B{if switcher(h){*(l as *mut bool)=true;0}else{1}}
fn task_switcher()->bool{let mut found=false;unsafe{EnumWindows(Some(find_switcher),&mut found as *mut bool as L)};found}
unsafe extern "system" fn app_window(h:H,l:L)->B{
if IsWindowVisible(h)==0 || IsIconic(h)!=0 || GetWindow(h,4)!=0 || GetWindowLongPtrW(h,-20)&(0x80|0x08000000|8)!=0 || shell(h) || switcher(h) || text(h,false).is_empty(){return 1}
let mut cloaked=0u32;if DwmGetWindowAttribute(h,14,(&mut cloaked as *mut U).cast(),4)>=0 && cloaked!=0{return 1}
*(l as *mut bool)=true;0
}
fn observe()->DesktopView{let h=unsafe{GetForegroundWindow()};if h!=0 && !shell(h) && !switcher(h) && unsafe{IsIconic(h)==0}{return DesktopView::Apps}let mut yes=false;let ok=unsafe{EnumWindows(Some(app_window),&mut yes as *mut bool as L)};if yes{DesktopView::Apps}else if ok!=0 && shell(h){DesktopView::Desktop}else{DesktopView::Unknown}}
fn process(h:H)->String{unsafe{let mut pid=0;GetWindowThreadProcessId(h,&mut pid);if pid==0{return String::new()} let p=OpenProcess(0x1000,0,pid);if p==0{return String::new()}let mut b=[0u16;32768];let mut n=b.len() as U;let ok=QueryFullProcessImageNameW(p,0,b.as_mut_ptr(),&mut n);CloseHandle(p);if ok==0{return String::new()}let path=String::from_utf16_lossy(&b[..n as usize]);Path::new(&path).file_name().unwrap_or_default().to_string_lossy().to_lowercase()}}
fn fullscreen(h:H)->bool{if h==0 || shell(h) || switcher(h) || text(h,true)=="Windows.Internal.Shell.TabProxyWindow"{return false}
unsafe{let style=GetWindowLongPtrW(h,-16);if style&0x00c00000==0x00c00000 && style&0x01000000!=0{return false}
let mut r=R::default();if DwmGetWindowAttribute(h,9,(&mut r as *mut R).cast(),size_of::<R>() as U)<0 && GetWindowRect(h,&mut r)==0{return false}
let mut m:MI=zeroed();m.size=size_of::<MI>() as U;GetMonitorInfoW(MonitorFromWindow(h,2),&mut m)!=0 && full_coverage(r.into(),m.monitor.into())}}
unsafe extern "system" fn enum_mon(h:H,_:H,_:*const R,l:L)->B{let (rs,primary)=&mut *(l as *mut (Vec<Rect>,Rect));let mut m:MI=zeroed();m.size=size_of::<MI>() as U;if GetMonitorInfoW(h,&mut m)!=0{let r:Rect=m.monitor.into();rs.push(r);if m.flags&1!=0{*primary=r;}}1}
fn monitors()->(Vec<Rect>,Rect){let mut a=(Vec::new(),Rect{left:0,top:0,right:unsafe{GetSystemMetrics(0)},bottom:unsafe{GetSystemMetrics(1)}});unsafe{EnumDisplayMonitors(0,null(),Some(enum_mon),&mut a as *mut _ as L)};if a.0.is_empty(){a.0.push(a.1)}a}
fn key(v:u16,up:bool)->KeyInput{let extended=matches!(v,0x21..=0x28|0x2d|0x2e|0x5b|0x5c|0xa3|0xa5|0xad..=0xb3);KeyInput{kind:1,pad:0,vk:v,scan:0,flags:(if extended{1}else{0})|(if up{2}else{0}),time:0,pad2:0,extra:0,tail:[0;8]}}
fn hotkey(keys:&[u16],lock:&Mutex<()>)->Result<(),String>{hotkey_target(keys,lock,None)}
fn hotkey_target(keys:&[u16],lock:&Mutex<()>,target:Option<H>)->Result<(),String>{if keys.is_empty(){return Ok(())}if keys.len()>5{return Err("too many keys".into())}let _guard=lock.lock().map_err(|_|"key lock poisoned")?;if target.is_some_and(|h|unsafe{GetForegroundWindow()}!=h){return Err("foreground changed".into())}let mut a=[key(0,false);10];let n=keys.len();for(i,&k)in keys.iter().enumerate(){a[i]=key(k,false);a[2*n-1-i]=key(k,true);}let sent=unsafe{SendInput((2*n)as U,a.as_ptr(),size_of::<KeyInput>()as i32)};if sent!=(2*n)as U{let remaining=unreleased_keys(n,sent as usize);if remaining>0{let mut release=[key(0,true);5];for i in 0..remaining{release[i]=key(keys[remaining-1-i],true);}unsafe{SendInput(remaining as U,release.as_ptr(),size_of::<KeyInput>()as i32);}}return Err(format!("SendInput {sent}/{} (UIPI?)",2*n))}Ok(())}
fn copy_selection(h:H,lock:&Mutex<()>)->Result<String,String>{if h==0 || unsafe{GetForegroundWindow()}!=h{return Err("foreground changed".into())}let old=unsafe{GetClipboardSequenceNumber()};hotkey_target(&[0x11,67],lock,Some(h))?;let start=Instant::now();while start.elapsed()<Duration::from_millis(800){thread::sleep(Duration::from_millis(20));unsafe{if GetForegroundWindow()!=h{return Err("foreground changed".into())}if GetClipboardSequenceNumber()==old || OpenClipboard(0)==0{continue}let mem=GetClipboardData(13);let mut result=None;if mem!=0{let n=GlobalSize(mem);if (2..=16*1024*1024).contains(&n){let p=GlobalLock(mem);if !p.is_null(){let a=std::slice::from_raw_parts(p,n/2);let len=a.iter().position(|x|*x==0).unwrap_or(a.len());let s=String::from_utf16_lossy(&a[..len]);if !s.trim().is_empty(){result=Some(s)}GlobalUnlock(mem);}}}CloseClipboard();if let Some(s)=result{return Ok(s)}}}Err("no newly copied text".into())}
fn encode(s:&str)->String{let mut out=String::new();for b in s.bytes(){if b.is_ascii_alphanumeric()||matches!(b,b'-'|b'_'|b'.'|b'~'){out.push(b as char)}else{out.push_str(&format!("%{b:02X}"))}}out}
fn executable(config:&str,paths:&[(&str,&str)],name:&str)->Result<PathBuf,String>{if !config.is_empty(){let p=PathBuf::from(config);return if p.is_file(){Ok(p)}else{Err(format!("configured executable missing: {config}"))}}for (env,rel) in paths{if let Some(b)=std::env::var_os(env){let p=PathBuf::from(b).join(rel);if p.is_file(){return Ok(p)}}}if name.eq_ignore_ascii_case("code.exe"){if let Some(p)=registry_code(){return Ok(p)}}if let Some(path)=std::env::var_os("PATH"){for d in std::env::split_paths(&path){let p=d.join(name);if p.is_file(){return Ok(p)}if name.eq_ignore_ascii_case("code.exe")&&d.join("code.cmd").is_file(){let p=d.join("..").join("Code.exe");if p.is_file(){return Ok(p)}}}}Err(format!("{name} not found"))}
fn desktop_path()->Result<PathBuf,String>{let g=Guid{a:0xb4bfcc3a,b:0xdb2c,c:0x424c,d:[0xb0,0x29,0x7f,0xe9,0x9a,0x87,0xc6,0x41]};unsafe{let mut p=null_mut();if SHGetKnownFolderPath(&g,0,0,&mut p)<0 || p.is_null(){return Err("desktop path unavailable".into())}let mut n=0;while n<32768 && *p.add(n)!=0{n+=1}let path=PathBuf::from(String::from_utf16_lossy(std::slice::from_raw_parts(p,n)));CoTaskMemFree(p.cast());if path.is_dir(){Ok(path)}else{Err("desktop directory missing".into())}}}
fn explorer_fallback(h:H)->Result<PathBuf,String>{
    // Same conservative Shell.Application COM fallback as Go, off the hook thread.
    let ps=PathBuf::from(std::env::var_os("SystemRoot").ok_or("SystemRoot missing")?).join("System32/WindowsPowerShell/v1.0/powershell.exe");
    let script=format!("[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false); $sh=New-Object -ComObject Shell.Application; foreach($w in $sh.Windows()){{if([int64]$w.HWND -eq {h}){{try{{$p=$w.Document.Folder.Self.Path;if([IO.Directory]::Exists($p)){{[Console]::WriteLine($p)}}}}catch{{}}}}}}");
    let mut child=Command::new(ps).args(["-NoProfile","-NonInteractive","-Command",&script]).creation_flags(0x08000000).stdout(std::process::Stdio::piped()).stderr(std::process::Stdio::null()).spawn().map_err(|e|e.to_string())?;
    let start=Instant::now();
    loop{match child.try_wait(){Ok(Some(_))=>break,Ok(None) if start.elapsed()<Duration::from_secs(3)=>thread::sleep(Duration::from_millis(20)),_=>{let _=child.kill();let _=child.wait();return Err("Explorer COM timeout".into())}}}
    let output=child.wait_with_output().map_err(|e|e.to_string())?;
    if unsafe{GetForegroundWindow()}!=h{return Err("foreground changed".into())}
    let mut found:Option<PathBuf>=None;
    for line in String::from_utf8_lossy(&output.stdout).lines(){let p=PathBuf::from(line.trim());if !p.is_absolute()||!p.is_dir(){continue}if found.as_ref().is_some_and(|q|!q.to_string_lossy().eq_ignore_ascii_case(&p.to_string_lossy())){return Err("multiple Explorer tabs; active path unavailable".into())}found=Some(p);}
    if let Some(p)=found{return Ok(p)}let p=PathBuf::from(text(h,false));if p.is_absolute()&&p.is_dir(){return Ok(p)}Err("Explorer path unavailable".into())
}
fn folder(h:H,on_desktop:bool,lock:&Mutex<()>)->Result<PathBuf,String>{
    let class=text(h,true);
    if folder_on_desktop(&class,h==unsafe{GetShellWindow()},on_desktop){return desktop_path()}
    if unsafe{GetForegroundWindow()}!=h || !matches!(class.as_str(),"CabinetWClass"|"ExploreWClass"){return Err("not active Explorer".into())}
    if hotkey_target(&[0x11,76],lock,Some(h)).is_ok(){thread::sleep(Duration::from_millis(45));let result=copy_selection(h,lock);
        if unsafe{GetForegroundWindow()}==h{let _=hotkey_target(&[27],lock,Some(h));}else{return Err("foreground changed".into())}
        if let Ok(s)=result{let p=PathBuf::from(s.trim().trim_matches('"'));if p.is_absolute()&&p.is_dir(){return Ok(p)}}
    }
    explorer_fallback(h)
}
static LOG_LOCK:Mutex<()>=Mutex::new(());
fn log(path:&Path,msg:&str){
    let Ok(_guard)=LOG_LOCK.lock()else{return};
    if fs::metadata(path).is_ok_and(|m|m.len()>=512*1024){
        let old=path.with_extension("log.1");
        let _=fs::remove_file(&old);
        let _=fs::rename(path,&old);
    }
    if let Ok(mut f)=fs::OpenOptions::new().create(true).append(true).open(path){let _=writeln!(f,"{:?} {msg}",std::time::SystemTime::now());}
}
#[derive(Clone)]enum JobKind{Default(Action),Keys(Vec<u16>)}
struct Job{kind:JobKind,h:H,on_desktop:bool,at:Instant,c:Arc<Config>,flick:Option<FlickInfo>,pending:Option<Pending>,generation:u64}
struct Pending(Arc<AtomicBool>);
impl Drop for Pending{fn drop(&mut self){self.0.store(false,Ordering::Release);}}
fn worker(rx:Receiver<Job>,lock:Arc<Mutex<()>>,logpath:PathBuf,slow:bool,gate:Arc<Gate>){let start=Instant::now();let mut desktop=DesktopToggle::default();while let Ok(job)=rx.recv(){let _pending=job.pending.as_ref();if !gate.valid(job.generation)||job.at.elapsed()>Duration::from_millis(if slow{350}else{100}){continue}let result=(||->Result<(),String>{use Action::*;let a=match job.kind{JobKind::Keys(ref k)=>{if unsafe{GetForegroundWindow()}!=job.h{return Ok(())}return hotkey_target(k,&lock,Some(job.h))},JobKind::Default(a)=>a};match a{
DesktopLeft|DesktopRight=>{hotkey(&[0x11,0x5b,if a==DesktopLeft{0x25}else{0x27}],&lock)?;desktop=DesktopToggle::default();if let Some(f)=job.flick{log(&logpath,&format!("flick {} x={} width={} distance={} elapsed_us={} speed={:.0} count={}",f.mode,f.x,f.width,f.distance,f.elapsed_us,f.speed,f.count));}Ok(())},
TaskLeft|TaskRight=>if task_switcher(){hotkey(&[if a==TaskLeft{0x25}else{0x27}],&lock)}else{hotkey(&[0x11,0x12,9],&lock)},
SelectTask=>if task_switcher(){hotkey(&[13],&lock)}else{Ok(())},
ShowDesktop|RestoreDesktop=>{let target=if a==ShowDesktop{DesktopView::Desktop}else{DesktopView::Apps};let now=start.elapsed().as_micros()as u64;if desktop.should_toggle(target,observe(),now){hotkey(&[0x5b,68],&lock)?;desktop.record(target,now)}Ok(())},
Mute=>hotkey(&[0xad],&lock),AltTab=>hotkey(&[0x12,9],&lock),Screenshot=>hotkey(&[0x5b,0x10,83],&lock),
Search|PrivateSearch=>{let s=copy_selection(job.h,&lock)?;if !gate.valid(job.generation){return Ok(())}let p=executable(&job.c.edge_path,&[("ProgramFiles(x86)","Microsoft/Edge/Application/msedge.exe"),("ProgramFiles","Microsoft/Edge/Application/msedge.exe"),("LOCALAPPDATA","Microsoft/Edge/Application/msedge.exe")],"msedge.exe")?;let mut cmd=Command::new(p);if a==PrivateSearch{cmd.arg("--inprivate");}cmd.arg(format!("https://www.google.co.jp/search?q={}",encode(&s))).spawn().map_err(|e|e.to_string())?;Ok(())},
OpenCode|OpenTerminal=>{let p=folder(job.h,job.on_desktop,&lock)?;if !gate.valid(job.generation){return Ok(())}if a==OpenCode{let exe=executable(&job.c.code_path,&[("LOCALAPPDATA","Programs/Microsoft VS Code/Code.exe"),("ProgramFiles","Microsoft VS Code/Code.exe"),("ProgramFiles(x86)","Microsoft VS Code/Code.exe")],"Code.exe")?;Command::new(exe).arg(p).spawn().map_err(|e|e.to_string())?;}else{let wt=executable("",&[],"wt.exe")?;let pwsh=executable("",&[],"pwsh.exe")?;Command::new(wt).arg("-d").arg(p).arg(pwsh).spawn().map_err(|e|e.to_string())?;}Ok(())}
}})();if let Err(e)=result{log(&logpath,&e)}}}
#[derive(Default)]
struct Gate{generation:AtomicU64,blocked:AtomicBool}
impl Gate{
    fn valid(&self,g:u64)->bool{current_generation(g,self.generation.load(Ordering::Acquire),self.blocked.load(Ordering::Acquire))}
    fn invalidate(&self){self.generation.fetch_add(1,Ordering::AcqRel);}
}
struct State{g:Gestures,c:Arc<Config>,key:SyncSender<Job>,slow:SyncSender<Job>,start:Instant,rs:Vec<Rect>,primary:Rect,last_mon:Option<Rect>,app:String,active:H,full:bool,paused:bool,path:PathBuf,log:PathBuf,env:Arc<Mutex<Snapshot>>,pending:Arc<AtomicBool>,icon:H,own_icon:bool,settings:Option<std::process::Child>,override_last:Option<(String,u64)>,gate:Arc<Gate>,hook:H,taskbar:U,tray_ready:bool,retry_ticks:u8,suspended:bool,session_locked:bool,menu_open:bool}
thread_local!{static STATE:RefCell<Option<State>>=const{RefCell::new(None)};}
fn with_state<R>(f:impl FnOnce(&mut State)->R)->Option<R>{STATE.with(|s|s.try_borrow_mut().ok().and_then(|mut b|b.as_mut().map(f)))}
struct Snapshot{c:Arc<Config>,rs:Arc<Vec<Rect>>,primary:Rect,active:H,app:Arc<str>,full:bool}
fn watch(env:Arc<Mutex<Snapshot>>,path:PathBuf,logpath:PathBuf,mut raw:Vec<u8>){
    // Blocking file access and environment detection never run on the hook thread.
    unsafe{SetProcessDpiAwarenessContext(-4);}
    let mut ticks=0u32;let mut active=0;let mut app:Arc<str>=Arc::from("");
    loop{
        thread::sleep(Duration::from_millis(100));ticks=ticks.wrapping_add(1);
        let h=unsafe{GetForegroundWindow()};if h!=active{active=h;app=Arc::from(process(h));}
        let full=fullscreen(h);
        let screens=if ticks%10==0{Some(monitors())}else{None};
        let mut config=None;
        if ticks%5==0{if let Ok(bytes)=fs::read(&path){if bytes!=raw{raw=bytes;match Config::decode(&raw){Ok(c)=>{log(&logpath,&format!("configuration reloaded: flick distance={} speed={} edge={:.2}%",c.flick_min_distance,c.flick_min_speed,c.flick_edge_percent));config=Some(Arc::new(c));},Err(e)=>log(&logpath,&format!("invalid config retained: {e}"))}}}}
        if let Ok(mut s)=env.lock(){s.active=h;s.app=Arc::clone(&app);s.full=full;if let Some((rs,p))=screens{if *s.rs!=rs||s.primary!=p{s.rs=Arc::new(rs);s.primary=p;}}if let Some(c)=config{s.c=c;}}
    }
}
fn refresh(s:&mut State){
    let was_blocked=s.gate.blocked.load(Ordering::Acquire);
    // Nonblocking snapshot: a slow worker cannot delay the low-level hook.
    if let Ok(e)=s.env.try_lock(){
        if !Arc::ptr_eq(&s.c,&e.c){s.c=Arc::clone(&e.c);s.g=Gestures::new((*s.c).clone());s.last_mon=None;s.override_last=None;s.gate.invalidate();}
        if *e.rs!=s.rs||e.primary!=s.primary{s.rs=(*e.rs).clone();s.primary=e.primary;s.g.reset_motion();s.last_mon=None;}
        if e.active!=s.active{s.active=e.active;s.app=e.app.to_string();s.override_last=None;}
        s.full=e.full;
    }
    let blocked=s.blocked();if blocked!=was_blocked{s.g.reset_motion();s.gate.invalidate();s.gate.blocked.store(blocked,Ordering::Release);}
}
impl State{
    fn blocked(&self)->bool{self.paused||self.suspended||self.session_locked||self.menu_open||(self.c.pause_fullscreen&&self.full)||(!self.app.is_empty()&&self.c.excluded_apps.iter().any(|a|a.trim().eq_ignore_ascii_case(&self.app)))}
    fn reset(&mut self){self.g=Gestures::new((*self.c).clone());self.last_mon=None;self.override_last=None;self.gate.invalidate();self.gate.blocked.store(self.blocked(),Ordering::Release);}
    unsafe fn rehook(&mut self){self.reset();if self.hook!=0{UnhookWindowsHookEx(self.hook);self.hook=0;}if !self.suspended&&!self.session_locked{self.hook=SetWindowsHookExW(14,Some(mouse_hook),GetModuleHandleW(null()),0);}}
}
unsafe extern "system" fn mouse_hook(code:i32,w:W,l:L)->L{if code>=0 && l!=0 && matches!(w,0x200|0x201|0x20a){let m=&*(l as *const Mouse);if m.flags&1==0{with_state(|s|{if s.blocked(){s.g.reset_motion();return}let p=Point{x:m.p.x,y:m.p.y};let r=if s.c.multi_monitor{monitor_at(&s.rs,p)}else{s.primary.contains(p).then_some(s.primary)};let Some(r)=r else{s.g.reset_motion();s.last_mon=None;return};if s.last_mon!=Some(r){s.g.reset_motion();s.last_mon=Some(r)}let q=Point{x:p.x-r.left,y:p.y-r.top};let width=r.right-r.left;let height=r.bottom-r.top;let now=s.start.elapsed().as_micros()as u64;
let kind=if w==0x200{let a=s.g.move_at(q,width,height,u64::from(m.time)*1000);a.filter(|a|external_hotspot(&s.rs,r,p,if *a==Action::DesktopLeft{"left_center"}else{"right_center"})).map(JobKind::Default)}else{let z=hotspot(q,width,height);if z.is_empty()||!external_hotspot(&s.rs,r,p,z){s.g.reset_motion();return}if w==0x201{s.g.click(q,width,height).map(JobKind::Default)}else{let delta=(m.data>>16)as i16;if delta==0{return}let up=delta>0;if (!s.c.app_bindings.is_empty()||!s.c.excluded_apps.is_empty())&&GetForegroundWindow()!=s.active{return}let a=s.g.wheel(q,width,height,up,now);if let Some(rule)=s.c.app_rule(&s.app,z,up){let id=format!("{}.{z}.{rule}",s.app);let allowed=s.override_last.as_ref().is_none_or(|(old,t)|old!=&id||now.saturating_sub(*t) as f64>=s.c.time_iv*1_000_000.0);s.override_last=Some((id,now));if allowed{parse_keys(rule).ok().filter(|k|!k.is_empty()).map(JobKind::Keys)}else{None}}else{a.map(JobKind::Default)}}};
if let Some(kind)=kind{let slow=matches!(&kind,JobKind::Default(Action::Search|Action::PrivateSearch|Action::OpenCode|Action::OpenTerminal));let on_desktop=matches!(&kind,JobKind::Default(Action::OpenCode|Action::OpenTerminal))&&desktop_at(m.p);let pending=if slow{if s.pending.compare_exchange(false,true,Ordering::AcqRel,Ordering::Acquire).is_err(){return}Some(Pending(Arc::clone(&s.pending)))}else{None};let flick=if w==0x200{s.g.last_flick}else{None};let target=if matches!(&kind,JobKind::Keys(_)){s.active}else{GetForegroundWindow()};let job=Job{kind,h:target,on_desktop,at:Instant::now(),c:Arc::clone(&s.c),flick,pending,generation:s.gate.generation.load(Ordering::Acquire)};let _=if slow{s.slow.try_send(job)}else{s.key.try_send(job)};}});}}CallNextHookEx(0,code,w,l)}
#[link(name="wtsapi32",kind="raw-dylib")] extern "system" {fn WTSRegisterSessionNotification(h:H,flags:U)->B;fn WTSUnRegisterSessionNotification(h:H)->B;}
const TRAY:U=0x8001;
fn tray(h:H,icon:H,op:U,paused:bool)->bool{let mut n:Nid=unsafe{zeroed()};n.size=size_of::<Nid>()as U;n.hwnd=h;n.id=1;n.flags=7;n.callback=TRAY;n.icon=icon;let tip=wide(if paused{"MouScroll Rust（停止中）"}else{"MouScroll Rust"});n.tip[..tip.len()].copy_from_slice(&tip);unsafe{Shell_NotifyIconW(op,&mut n)!=0}}
fn ensure_tray(h:H,s:&mut State){s.tray_ready=tray(h,s.icon,1,s.paused)||tray(h,s.icon,0,s.paused);}
unsafe extern "system" fn window(h:H,m:U,w:W,l:L)->L{
    if with_state(|s|s.taskbar!=0&&m==s.taskbar).unwrap_or(false){with_state(|s|{s.tray_ready=false;ensure_tray(h,s);});return 0}
    match m{
        0x113=>{with_state(|s|{refresh(s);s.retry_ticks=(s.retry_ticks+1)%10;if s.retry_ticks==0{
            if !s.tray_ready{ensure_tray(h,s);}
            if s.hook==0&&!s.suspended&&!s.session_locked{s.rehook();}
        }});0},
        // PBT_APMSUSPEND, PBT_APMRESUMEAUTOMATIC / RESUMESUSPEND.
        0x218=>{match w{4=>{with_state(|s|{s.suspended=true;s.rehook();});},7|18=>{with_state(|s|{if s.suspended||s.hook==0{s.suspended=false;s.rehook();}ensure_tray(h,s);});},_=>{}}1},
        // WTS_SESSION_LOCK / UNLOCK, including reconnects.
        0x2b1=>{match w{2|4|7=>{with_state(|s|{s.session_locked=true;s.rehook();});},1|3|8=>{with_state(|s|{s.session_locked=false;s.rehook();ensure_tray(h,s);});},_=>{}}0},
        0x7e=>{with_state(|s|{s.reset();});0}, // display change; watcher refreshes geometry
        TRAY if l as U==0x205||l as U==0x7b=>{
            let paused=with_state(|s|s.paused).unwrap_or(false);
            let menu=CreatePopupMenu();if menu==0{return 0}
            for(id,t)in[(1,if paused{"ジェスチャーを再開"}else{"ジェスチャーを一時停止"}),(2,"設定..."),(3,"インストールフォルダを開く"),(4,"ログを開く"),(6,"再起動（フックを復旧）"),(5,"終了")]{AppendMenuW(menu,0,id,wide(t).as_ptr());}
            with_state(|s|{s.menu_open=true;s.reset();});
            let mut p=P::default();GetCursorPos(&mut p);SetForegroundWindow(h);
            let id=TrackPopupMenu(menu,0x100|2,p.x,p.y,0,h,null());DestroyMenu(menu);PostMessageW(h,0,0,0);
            with_state(|s|{s.menu_open=false;s.reset();});
            if id==5{DestroyWindow(h);return 0}
            with_state(|s|match id{
                1=>{s.paused=!s.paused;s.reset();ensure_tray(h,s);},
                2=>{let running=s.settings.as_mut().is_some_and(|c|matches!(c.try_wait(),Ok(None)));if running{
                    let window=FindWindowW(wide("MouScrollRustSettings").as_ptr(),null());if window!=0{ShowWindow(window,9);SetForegroundWindow(window);}
                }else{match std::env::current_exe().and_then(|p|Command::new(p).arg("--settings").arg(&s.path).spawn()){Ok(c)=>s.settings=Some(c),Err(e)=>log(&s.log,&format!("settings launch: {e}"))}}},
                6=>{s.paused=false;s.rehook();ensure_tray(h,s);},
                3=>{if let Some(p)=s.path.parent(){let _=Command::new("explorer.exe").arg(p).spawn();}},
                4=>{let _=Command::new("notepad.exe").arg(&s.log).spawn();},_=>{}
            });0
        },
        2=>{KillTimer(h,1);WTSUnRegisterSessionNotification(h);with_state(|s|{s.gate.blocked.store(true,Ordering::Release);s.gate.invalidate();if s.hook!=0{UnhookWindowsHookEx(s.hook);s.hook=0;}tray(h,s.icon,2,s.paused);});PostQuitMessage(0);0},
        _=>DefWindowProcW(h,m,w,l)
    }
}
pub fn run()->Result<(),String>{unsafe{SetProcessDpiAwarenessContext(-4);let mutex=CreateMutexW(null(),0,wide("Local\\MouScroll.Go").as_ptr());if mutex==0{return Err("CreateMutex failed".into())}if GetLastError()==183{CloseHandle(mutex);return Err("already-running".into())}
let result=run_inner();CloseHandle(mutex);result}}
unsafe fn run_inner()->Result<(),String>{let dir=std::env::current_exe().map_err(|e|e.to_string())?.parent().ok_or("exe has no directory")?.to_path_buf();let path=dir.join("config.json");let logpath=dir.join("mouscroll.log");if !path.exists(){fs::write(&path,serde_json::to_vec_pretty(&Config::default()).map_err(|e|e.to_string())?).map_err(|e|e.to_string())?;}let raw=fs::read(&path).map_err(|e|e.to_string())?;let c=Config::decode(&raw)?;let instance=GetModuleHandleW(null());let name=wide("MouScrollRustPreviewWindow");let icon_path=wide(&dir.join("MouScroll.ico").to_string_lossy());let mut icon=LoadIconW(instance,101usize as *const u16);let mut own_icon=false;if icon==0{icon=LoadImageW(0,icon_path.as_ptr(),1,32,32,0x10);own_icon=icon!=0;}if icon==0{icon=LoadIconW(0,32512usize as *const u16);}
let wc=WC{style:0,proc:Some(window),cls:0,wnd:0,instance,icon,cursor:0,bg:0,menu:null(),name:name.as_ptr()};if RegisterClassW(&wc)==0{return Err("RegisterClassW failed".into())}
let h=CreateWindowExW(0,name.as_ptr(),name.as_ptr(),0,0,0,0,0,0,0,instance,null_mut());if h==0{return Err("CreateWindowExW failed".into())}
let (key,kr)=sync_channel(16);let(slow,sr)=sync_channel(1);let lock=Arc::new(Mutex::new(()));let gate=Arc::new(Gate::default());let l=Arc::clone(&lock);let p=logpath.clone();let g=Arc::clone(&gate);let _=thread::spawn(move||worker(kr,l,p,false,g));let p=logpath.clone();let g=Arc::clone(&gate);let _=thread::spawn(move||worker(sr,lock,p,true,g));let(rs,primary)=monitors();let active=GetForegroundWindow();let app=process(active);let full=fullscreen(active);let c=Arc::new(c);let env=Arc::new(Mutex::new(Snapshot{c:Arc::clone(&c),rs:Arc::new(rs.clone()),primary,active,app:Arc::from(app.as_str()),full}));let watcher=Arc::clone(&env);let watchpath=path.clone();let watchlog=logpath.clone();let _=thread::spawn(move||watch(watcher,watchpath,watchlog,raw));STATE.with(|s|*s.borrow_mut()=Some(State{g:Gestures::new((*c).clone()),c,key,slow,start:Instant::now(),rs,primary,last_mon:None,app,active,full,paused:false,path,log:logpath.clone(),env,pending:Arc::new(AtomicBool::new(false)),icon,own_icon,settings:None,override_last:None,gate,hook:0,taskbar:RegisterWindowMessageW(wide("TaskbarCreated").as_ptr()),tray_ready:false,retry_ticks:0,suspended:false,session_locked:false,menu_open:false}));log(&logpath,concat!("MouScroll Rust ",env!("CARGO_PKG_VERSION")," started"));
with_state(|s|{if s.taskbar!=0{ChangeWindowMessageFilterEx(h,s.taskbar,1,null_mut());}s.tray_ready=tray(h,s.icon,0,false);s.rehook();});WTSRegisterSessionNotification(h,0);if SetTimer(h,1,100,0)==0{DestroyWindow(h);return Err("SetTimer failed".into())}
let mut msg:Msg=zeroed();let result=loop{let r=GetMessageW(&mut msg,0,0,0);if r<=0{break if r==0{Ok(())}else{Err("GetMessageW failed".into())}}TranslateMessage(&msg);DispatchMessageW(&msg);};STATE.with(|s|{if let Some(state)=s.borrow_mut().take(){if state.hook!=0{UnhookWindowsHookEx(state.hook);}if state.own_icon{DestroyIcon(state.icon);}}});result}
pub fn entry(){
    let mut args=std::env::args_os().skip(1);
    let mode=args.next();
    if mode.as_deref()==Some(std::ffi::OsStr::new("--validate-config")){
        let valid=args.next().is_some_and(|p|fs::read(p).ok().is_some_and(|b|Config::decode(&b).is_ok()));
        std::process::exit(if valid{0}else{1});
    }
    if mode.as_deref()==Some(std::ffi::OsStr::new("--settings")){
        if let Some(p)=args.next(){if let Err(e)=settings::run(PathBuf::from(p)){notify(&e);std::process::exit(1)}return}
        notify("設定ファイルのパスがありません。");std::process::exit(1);
    }
    if let Err(e)=run(){if e=="already-running"{std::process::exit(2)}notify(&e);std::process::exit(1)}
}
}
#[cfg(all(windows,target_arch="x86_64"))]
fn main(){win::entry()}
