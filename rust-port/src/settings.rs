// Native settings process. No GUI toolkit or resident GUI allocation.
use super::*;
#[link(name="user32",kind="raw-dylib")] extern "system" {
    fn ShowWindow(h:H,cmd:i32)->B; fn UpdateWindow(h:H)->B; fn EnableWindow(h:H,enable:B)->B;
    fn SetWindowTextW(h:H,s:*const u16)->B; fn GetWindowTextLengthW(h:H)->i32;
    fn SendMessageW(h:H,m:U,w:W,l:L)->L; fn IsDialogMessageW(h:H,m:*mut Msg)->B;
    fn LoadCursorW(h:H,n:*const u16)->H; fn GetDpiForSystem()->U; fn SetFocus(h:H)->H;
    fn GetClientRect(h:H,r:*mut R)->B; fn AdjustWindowRectEx(r:*mut R,style:U,menu:B,ex:U)->B;
    fn GetSysColorBrush(i:i32)->H;
}
#[link(name="gdi32",kind="raw-dylib")] extern "system" {
    fn CreateFontW(h:i32,w:i32,e:i32,o:i32,weight:i32,italic:U,underline:U,strike:U,charset:U,out:U,clip:U,quality:U,pitch:U,face:*const u16)->H;
    fn DeleteObject(h:H)->B;
}
#[link(name="kernel32",kind="raw-dylib")] extern "system" {fn MoveFileExW(old:*const u16,new:*const u16,flags:U)->B;}
const SAVE:W=1; const APPLY:W=101; const CANCEL:W=2; const RESET:W=103; const ADD:W=104; const REMOVE:W=105; const OPEN:W=106;
const FIRST:W=120;
const WS_CHILD:U=0x40000000; const WS_VISIBLE:U=0x10000000; const TAB:U=0x10000;
const WS_BORDER:U=0x00800000; const MULTI:U=4|0x40|0x200000|0x1000;
const ZONES_LABELS:[(&str,&str);8]=[("top_left","左上"),("top_right","右上"),("bottom_left","左下"),("bottom_right","右下"),("left_center","左中央"),("right_center","右中央"),("top_center","上中央"),("bottom_center","下中央")];
struct Ui { path:PathBuf, original:Vec<u8>, cfg:Config, hwnd:H, font:H, heading:H, dpi:i32, pages:[Vec<H>;4], current:usize,
    flick:H, multi:H, full:H, mode:H, speed:H, distance:H, edge:H, interval:H, legacy_speed:H, legacy_count:H,
    excluded:H, app:H, zone:H, direction:H, keys:H, rules:H, edge_path:H, code_path:H, status:H, selected:Vec<(String,String)> }
thread_local!{static UI:RefCell<Option<Ui>>=const{RefCell::new(None)};}
fn scale(v:i32,dpi:i32)->i32{(v*dpi+48)/96}
unsafe fn control(ui:&Ui,class:&str,caption:&str,x:i32,y:i32,w:i32,h:i32,style:U,id:W)->H{
    let a=CreateWindowExW(if class=="EDIT"{0x200}else{0},wide(class).as_ptr(),wide(caption).as_ptr(),WS_CHILD|style,scale(x,ui.dpi),scale(y,ui.dpi),scale(w,ui.dpi),scale(h,ui.dpi),ui.hwnd,id as H,GetModuleHandleW(null()),null_mut());
    if a!=0{SendMessageW(a,0x30,ui.font as W,1);}a
}
unsafe fn add(ui:&mut Ui,page:usize,class:&str,caption:&str,x:i32,y:i32,w:i32,h:i32,style:U,id:W)->H{
    let a=control(ui,class,caption,x,y,w,h,style,id);ui.pages[page].push(a);a
}
unsafe fn label(ui:&mut Ui,page:usize,s:&str,x:i32,y:i32,w:i32,h:i32)->H{add(ui,page,"STATIC",s,x,y,w,h,0,0)}
unsafe fn edit(ui:&mut Ui,page:usize,x:i32,y:i32,w:i32,h:i32)->H{add(ui,page,"EDIT","",x,y,w,h,TAB|0x80,0)}
unsafe fn check(ui:&mut Ui,page:usize,s:&str,y:i32)->H{add(ui,page,"BUTTON",s,205,y,495,27,TAB|3,0)}
unsafe fn combo(ui:&mut Ui,page:usize,x:i32,y:i32,w:i32,values:&[&str])->H{
    let h=add(ui,page,"COMBOBOX","",x,y,w,240,TAB|3|0x200000,0);
    for v in values{SendMessageW(h,0x143,0,wide(v).as_ptr() as L);}SendMessageW(h,0x14e,0,0);h
}
unsafe fn set(h:H,s:&str){SetWindowTextW(h,wide(s).as_ptr());}
unsafe fn get(h:H)->String{let len=GetWindowTextLengthW(h).clamp(0,1_048_576);let mut b=vec![0u16;len as usize+1];let n=GetWindowTextW(h,b.as_mut_ptr(),len+1);String::from_utf16_lossy(&b[..n.max(0)as usize])}
unsafe fn checked(h:H)->bool{SendMessageW(h,0xf0,0,0)==1}
unsafe fn set_check(h:H,v:bool){SendMessageW(h,0xf1,v as W,0);}
unsafe fn sel(h:H)->usize{SendMessageW(h,0x147,0,0).max(0)as usize}
unsafe fn number<T:std::str::FromStr>(h:H,name:&str)->Result<T,String>{get(h).trim().parse().map_err(|_|format!("{name} に有効な数値を入力してください。"))}
unsafe fn show_page(ui:&mut Ui,page:usize){ui.current=page;for (i,items) in ui.pages.iter().enumerate(){for &h in items{ShowWindow(h,if i==page{5}else{0});}}}
unsafe fn field(ui:&mut Ui,page:usize,name:&str,desc:&str,y:i32)->H{
    label(ui,page,name,205,y,325,23);label(ui,page,desc,205,y+24,495,26);edit(ui,page,545,y-3,140,26)
}
unsafe fn refresh_rules(ui:&mut Ui){SendMessageW(ui.rules,0x184,0,0);ui.selected.clear();
    for (app,bindings) in &ui.cfg.app_bindings{for (key,value) in bindings{let row=format!("{app}   |   {key}   |   {value}");SendMessageW(ui.rules,0x180,0,wide(&row).as_ptr()as L);ui.selected.push((app.clone(),key.clone()));}}
}
unsafe fn populate(ui:&mut Ui){let c=&ui.cfg;
    set_check(ui.flick,c.flick_enabled);set_check(ui.multi,c.multi_monitor);set_check(ui.full,c.pause_fullscreen);
    SendMessageW(ui.mode,0x14e,if c.flick_mode=="legacy"{1}else{0},0);
    set(ui.speed,&c.flick_min_speed.to_string());set(ui.distance,&c.flick_min_distance.to_string());set(ui.edge,&c.flick_edge_percent.to_string());set(ui.interval,&c.time_iv.to_string());set(ui.legacy_speed,&c.pointer_speed.to_string());set(ui.legacy_count,&c.cnt_speed.to_string());
    set(ui.excluded,&c.excluded_apps.join("\r\n"));set(ui.edge_path,&c.edge_path);set(ui.code_path,&c.code_path);refresh_rules(ui);
}
unsafe fn collect(ui:&Ui)->Result<Config,String>{let mut c=ui.cfg.clone();
    c.flick_enabled=checked(ui.flick);c.multi_monitor=checked(ui.multi);c.pause_fullscreen=checked(ui.full);
    c.flick_mode=if sel(ui.mode)==1{"legacy"}else{"timed"}.into();
    c.flick_min_speed=number(ui.speed,"最低速度")?;c.flick_min_distance=number(ui.distance,"最低距離")?;c.flick_edge_percent=number(ui.edge,"判定範囲")?;c.time_iv=number(ui.interval,"ホイール間隔")?;c.pointer_speed=number(ui.legacy_speed,"互換方式の移動量")?;c.cnt_speed=number(ui.legacy_count,"互換方式の回数")?;
    c.excluded_apps=get(ui.excluded).split([',','\r','\n']).map(str::trim).filter(|s|!s.is_empty()).map(str::to_owned).collect();c.edge_path=get(ui.edge_path).trim().to_owned();c.code_path=get(ui.code_path).trim().to_owned();
    Config::decode(&serde_json::to_vec(&c).map_err(|e|e.to_string())?)
}
unsafe fn save(ui:&mut Ui)->Result<(),String>{
    let c=collect(ui)?;
    let disk=fs::read(&ui.path).map_err(|e|e.to_string())?;
    if disk!=ui.original{return Err("外部から設定が変更されました。設定画面を閉じて開き直してください。".into())}
    // Preserve unknown JSON fields for forward compatibility.
    let mut json:serde_json::Value=serde_json::from_slice(disk.strip_prefix(&[0xef,0xbb,0xbf]).unwrap_or(&disk)).map_err(|e|e.to_string())?;
    let next=serde_json::to_value(&c).map_err(|e|e.to_string())?;
    if let (Some(dst),Some(src))=(json.as_object_mut(),next.as_object()){for(k,v)in src{dst.insert(k.clone(),v.clone());}}
    let mut bytes=serde_json::to_vec_pretty(&json).map_err(|e|e.to_string())?;bytes.push(b'\n');
    let tmp=ui.path.with_extension(format!("json.{}.tmp",std::process::id()));
    let result=(||{let mut f=fs::OpenOptions::new().write(true).create_new(true).open(&tmp).map_err(|e|e.to_string())?;f.write_all(&bytes).map_err(|e|e.to_string())?;f.sync_all().map_err(|e|e.to_string())?;drop(f);if fs::read(&ui.path).map_err(|e|e.to_string())?!=disk{return Err("設定が外部から変更されました。".into())}if MoveFileExW(path_wide(&tmp).as_ptr(),path_wide(&ui.path).as_ptr(),1|8)==0{return Err(format!("設定の保存に失敗しました: {}",std::io::Error::last_os_error()))}Ok(())})();
    if result.is_err(){let _=fs::remove_file(&tmp);}result?;
    ui.original=bytes;ui.cfg=c;set(ui.status,"保存しました。自動で反映されます。");Ok(())
}
unsafe fn rule_add(ui:&mut Ui)->Result<(),String>{let app=get(ui.app).trim().to_lowercase();let keys=get(ui.keys).trim().to_lowercase();
    if app.is_empty(){return Err("対象アプリ名を入力してください。".into())}parse_keys(&keys)?;
    let zone=ZONES_LABELS[sel(ui.zone).min(7)].0;let direction=if sel(ui.direction)==0{"up"}else{"down"};let key=format!("{zone}.{direction}");
    ui.cfg.app_bindings.entry(app).or_default().insert(key,keys);refresh_rules(ui);set(ui.status,"割り当てを編集中。適用または保存してください。");Ok(())
}
unsafe fn rule_remove(ui:&mut Ui){let i=SendMessageW(ui.rules,0x188,0,0);if i<0{return}if let Some((app,key))=ui.selected.get(i as usize).cloned(){if let Some(r)=ui.cfg.app_bindings.get_mut(&app){r.remove(&key);if r.is_empty(){ui.cfg.app_bindings.remove(&app);}}refresh_rules(ui);set(ui.status,"割り当てを削除しました。適用または保存してください。");}}
unsafe extern "system" fn proc(h:H,m:U,w:W,l:L)->L{
    match m{
        0x111=>{let id=w&0xffff;let mut close=false;
            UI.with(|slot|{if let Ok(mut s)=slot.try_borrow_mut(){if let Some(ui)=s.as_mut(){let result=match id{
                SAVE=>{let r=save(ui);close=r.is_ok();r},APPLY=>save(ui),CANCEL=>{close=true;Ok(())},
                RESET=>{if MessageBoxW(h,wide("すべての設定を初期値に戻しますか？").as_ptr(),wide("初期値に戻す").as_ptr(),0x24)==6{ui.cfg=Config::default();populate(ui);set(ui.status,"初期値を設定しました。適用または保存してください。");}Ok(())},
                ADD=>rule_add(ui),REMOVE=>{rule_remove(ui);Ok(())},
                OPEN=>{if let Some(p)=ui.path.parent(){Command::new("explorer.exe").arg(p).spawn().map_err(|e|e.to_string()).map(|_|())}else{Ok(())}},
                FIRST..=123=>{show_page(ui,id-FIRST);Ok(())},_=>Ok(())};
                if let Err(e)=result{MessageBoxW(h,wide(&e).as_ptr(),wide("設定を確認してください").as_ptr(),0x10);}
            }}});if close{DestroyWindow(h);}0},
        0x10=>{DestroyWindow(h);0},2=>{PostQuitMessage(0);0},_=>DefWindowProcW(h,m,w,l)
    }
}
unsafe fn font(dpi:i32,size:i32,weight:i32)->H{CreateFontW(-scale(size,dpi),0,0,0,weight,0,0,0,1,0,0,5,0,wide("Yu Gothic UI").as_ptr())}
struct SettingsMutex(H);
impl Drop for SettingsMutex{fn drop(&mut self){unsafe{CloseHandle(self.0);}}}
pub fn run(path:PathBuf)->Result<(),String>{unsafe{
    SetProcessDpiAwarenessContext(-2); // Fixed-layout GUI: Windows scales it when moving across DPI settings.
    let mutex=CreateMutexW(null(),0,wide("Local\\MouScroll.Rust.Settings").as_ptr());if mutex==0{return Err("設定用Mutexを作成できません。".into())}let existed=GetLastError()==183;let _mutex=SettingsMutex(mutex);if existed{let h=FindWindowW(wide("MouScrollRustSettings").as_ptr(),null());if h!=0{ShowWindow(h,9);SetForegroundWindow(h);}return Ok(())}
    let raw=fs::read(&path).map_err(|e|e.to_string())?;let cfg=Config::decode(&raw)?;
    let inst=GetModuleHandleW(null());let class=wide("MouScrollRustSettings");let dpi=GetDpiForSystem().max(96)as i32;
    let mut wc:WC=zeroed();wc.proc=Some(proc);wc.instance=inst;wc.name=class.as_ptr();wc.bg=GetSysColorBrush(15);wc.cursor=LoadCursorW(0,32512usize as *const u16);wc.icon=LoadIconW(inst,101usize as *const u16);
    if RegisterClassW(&wc)==0{return Err("設定ウィンドウの登録に失敗しました。".into())}
    let style=0x00c80000|0x00020000;let mut rect=R{left:0,top:0,right:scale(740,dpi),bottom:scale(640,dpi)};AdjustWindowRectEx(&mut rect,style,0,0);
    let hwnd=CreateWindowExW(0,class.as_ptr(),wide("MouScroll Rust の設定").as_ptr(),style,i32::MIN,i32::MIN,rect.right-rect.left,rect.bottom-rect.top,0,0,inst,null_mut());if hwnd==0{return Err("設定ウィンドウを作成できませんでした。".into())}
    let mut ui=Ui{path,original:raw,cfg,hwnd,font:font(dpi,16,400),heading:font(dpi,22,600),dpi,pages:std::array::from_fn(|_|Vec::new()),current:0,flick:0,multi:0,full:0,mode:0,speed:0,distance:0,edge:0,interval:0,legacy_speed:0,legacy_count:0,excluded:0,app:0,zone:0,direction:0,keys:0,rules:0,edge_path:0,code_path:0,status:0,selected:Vec::new()};
    let heading=control(&ui,"STATIC","MouScroll",18,15,170,38,WS_VISIBLE,0);SendMessageW(heading,0x30,ui.heading as W,1);
    control(&ui,"STATIC","RUST  /  0.2.1",20,52,160,25,WS_VISIBLE,0);
    for(i,title)in ["基本設定","高速移動の感度","アプリ別操作","詳細・ファイル"].iter().enumerate(){control(&ui,"BUTTON",title,15,95+i as i32*46,168,38,WS_VISIBLE|TAB,FIRST+i);}
    label(&mut ui,0,"基本設定",205,20,495,30);
    label(&mut ui,0,"マウス操作・動作環境を調整します。",205,52,495,26);
    ui.flick=check(&mut ui,0,"高速移動で仮想デスクトップを切り替える",98);
    ui.multi=check(&mut ui,0,"すべてのモニターを使用する",140);
    ui.full=check(&mut ui,0,"全画面表示中はジェスチャーを停止する",182);
    label(&mut ui,0,"除外するアプリ（実行ファイル名を1行ずつ）",205,234,490,27);
    ui.excluded=add(&mut ui,0,"EDIT","",205,266,480,160,TAB|MULTI,0);
    label(&mut ui,1,"高速移動の感度",205,20,495,30);
    label(&mut ui,1,"判定方式",205,64,120,24);
    ui.mode=combo(&mut ui,1,335,60,350,&["速度・距離（Rust/Go方式）","Python互換方式"]);
    ui.speed=field(&mut ui,1,"最低移動速度 (px/s)","大きくすると速い移動が必要になります。",114);
    ui.distance=field(&mut ui,1,"最低移動距離 (px)","大きくすると長い移動が必要になります。",180);
    ui.edge=field(&mut ui,1,"左右の発動範囲 (%)","小さくすると画面端に近づく必要があります。",246);
    ui.interval=field(&mut ui,1,"ホイール間隔 (秒)","連続入力を間引く時間です。",312);
    ui.legacy_speed=field(&mut ui,1,"互換方式：移動量 (px)","速度方式の最低距離にも影響します。",378);
    ui.legacy_count=field(&mut ui,1,"互換方式：判定回数","0〜10。速度方式の最低距離にも影響します。",444);
    label(&mut ui,2,"アプリ別操作",205,20,495,30);
    label(&mut ui,2,"対象アプリ（例：msedge.exe、全アプリは *）",205,60,495,24);
    ui.app=edit(&mut ui,2,205,86,480,28);
    label(&mut ui,2,"操作位置",205,130,180,24);label(&mut ui,2,"方向",460,130,200,24);
    let labels:Vec<&str>=ZONES_LABELS.iter().map(|x|x.1).collect();
    ui.zone=combo(&mut ui,2,205,155,230,&labels);ui.direction=combo(&mut ui,2,460,155,225,&["上スクロール","下スクロール"]);
    label(&mut ui,2,"ショートカット（例：ctrl+tab、無効化：disabled）",205,200,490,24);ui.keys=edit(&mut ui,2,205,228,480,28);
    add(&mut ui,2,"BUTTON","追加・更新",425,270,125,32,TAB,ADD);add(&mut ui,2,"BUTTON","選択行を削除",560,270,125,32,TAB,REMOVE);
    ui.rules=add(&mut ui,2,"LISTBOX","",205,320,480,205,TAB|WS_BORDER|0x200000|1,0);
    label(&mut ui,3,"詳細・ファイル",205,20,495,30);
    label(&mut ui,3,"Edge の実行ファイル（空欄：自動検索）",205,70,480,25);ui.edge_path=edit(&mut ui,3,205,100,480,28);
    label(&mut ui,3,"VS Code の実行ファイル（空欄：自動検索）",205,150,480,25);ui.code_path=edit(&mut ui,3,205,180,480,28);
    label(&mut ui,3,"設定・ログ・実行ファイルは同じフォルダに保存します。",205,240,480,48);
    add(&mut ui,3,"BUTTON","インストールフォルダを開く",205,305,300,35,TAB,OPEN);
    add(&mut ui,3,"BUTTON","初期値に戻す",205,360,190,35,TAB,RESET);
    ui.status=control(&ui,"STATIC","変更後に保存すると自動で反映されます。",205,552,480,25,WS_VISIBLE,0);
    control(&ui,"BUTTON","キャンセル",340,590,110,34,WS_VISIBLE|TAB,CANCEL);
    control(&ui,"BUTTON","適用",460,590,100,34,WS_VISIBLE|TAB,APPLY);
    control(&ui,"BUTTON","保存して閉じる",570,590,135,34,WS_VISIBLE|TAB|1,SAVE);
    if ui.pages.iter().flatten().any(|&h|h==0){DestroyWindow(hwnd);return Err("設定コントロールを作成できませんでした。".into())}
    populate(&mut ui);show_page(&mut ui,0);UI.with(|s|*s.borrow_mut()=Some(ui));ShowWindow(hwnd,5);UpdateWindow(hwnd);
    let mut m:Msg=zeroed();let result=loop{let r=GetMessageW(&mut m,0,0,0);if r<=0{break if r==0{Ok(())}else{Err("設定画面のメッセージ処理に失敗しました。".into())}}if IsDialogMessageW(hwnd,&mut m)==0{TranslateMessage(&m);DispatchMessageW(&m);}};
    UI.with(|s|if let Some(ui)=s.borrow_mut().take(){DeleteObject(ui.font);DeleteObject(ui.heading);});result
}}
