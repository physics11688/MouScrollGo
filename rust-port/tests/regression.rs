use mouscroll_core::*;
const W:i32=1920; const H:i32=1080;
fn p(x:i32,y:i32)->Point {Point{x,y}}
fn at(ms:u64)->u64 {ms*1000}
fn tuned()->Config {Config{flick_min_speed:2300,..Config::default()}}
#[test]
fn defaults_and_partial_json() {
    let c=Config::decode(b"{}").unwrap();
    assert_eq!(c.flick_min_speed,9500);
    assert_eq!(c.flick_min_distance,180);
    assert_eq!(c.flick_edge_percent,5.0);
    let c=Config::decode(br#"{"flick_edge_percent":2.5,"flick_min_speed":9500}"#).unwrap();
    assert_eq!(c.flick_edge_percent,2.5);
    assert_eq!(c.time_iv,0.027);
}
#[test]
fn invalid_config() {
    for b in ["null","[]","{} garbage",r#"{"flick_mode":"x"}"#,r#"{"cnt_speed":11}"#,r#"{"flick_min_speed":0}"#,r#"{"app_bindings":{"x.exe":{"bad.up":"ctrl+a"}}}"#] {
        assert!(Config::decode(b.as_bytes()).is_err(),"{b}");
    }
}
#[test]
fn default_hotspots() {
    use Action::*;
    for (point,up,expected) in [(p(1,1),true,Some(TaskRight)),(p(1,1),false,Some(TaskLeft)),(p(1919,1),true,Some(DesktopRight)),(p(1919,1),false,Some(DesktopLeft)),(p(1,1079),true,Some(ToggleDesktop)),(p(1,1079),false,Some(ToggleDesktop)),(p(1919,1079),true,Some(PrivateSearch)),(p(1919,1079),false,Some(Search)),(p(1,540),true,Some(AltTab)),(p(1,540),false,Some(AltTab)),(p(1919,540),true,Some(OpenTerminal)),(p(1919,540),false,Some(OpenCode)),(p(960,1),true,Some(Screenshot)),(p(960,1),false,None),(p(960,1079),false,Some(Mute)),(p(960,1079),true,None),(p(960,540),true,None)] {
        let mut g=Gestures::new(Config::default());
        assert_eq!(g.wheel(point,W,H,up,at(1)),expected,"{point:?}, up={up}");
    }
}
#[test]
fn search_burst() {
    let mut g=Gestures::new(Config::default()); let q=p(1919,1079);
    assert_eq!(g.wheel(q,W,H,false,at(0)),Some(Action::Search));
    for t in [100,500,900,1400] {assert_eq!(g.wheel(q,W,H,true,at(t)),None);}
    assert_eq!(g.wheel(q,W,H,true,at(2000)),Some(Action::PrivateSearch));
}
#[test]
fn reverse_and_independent_bursts() {
    let mut g=Gestures::new(Config::default()); let q=p(1,1079);
    assert_eq!(g.wheel(q,W,H,false,at(0)),Some(Action::ToggleDesktop));
    assert_eq!(g.wheel(q,W,H,false,at(10)),None);
    assert_eq!(g.wheel(q,W,H,true,at(11)),None);
    assert_eq!(g.wheel(p(1919,1),W,H,true,at(12)),Some(Action::DesktopRight));
    assert_eq!(g.wheel(p(1919,1),W,H,true,at(13)),None);
    assert_eq!(g.wheel(p(1919,1),W,H,false,at(14)),Some(Action::DesktopLeft));
}
#[test]
fn flick_speed_threshold_and_edge() {
    for speed in [2300,6000,9500] {
        let mut g=Gestures::new(Config{flick_min_speed:speed,flick_edge_percent:2.5,..Config::default()});
        let mut count=0;
        for i in 0..=20 {
            if let Some(a)=g.move_at(p(1519+i*20,540),W,H,at(i as u64*5)) {
                count+=1; assert_eq!(a,Action::DesktopRight);
                let f=g.last_flick.unwrap(); assert_eq!(f.speed,4000.0); assert!(f.x>=1872);
            }
        }
        assert_eq!(count,if speed==2300 {1} else {0});
    }
}
#[test]
fn intended_flick_with_user_threshold() {
    let mut g=Gestures::new(Config::default());
    for (x,t) in [(1520,0),(1620,10),(1720,20),(1820,30)] {assert_eq!(g.move_at(p(x,540),W,H,at(t)),None);}
    assert_eq!(g.move_at(p(1919,540),W,H,at(40)),Some(Action::DesktopRight));
}
#[test]
fn mirrored_edges_and_hysteresis() {
    for right in [false,true] {
        let mut g=Gestures::new(tuned()); let mut m=|x,t|g.move_at(p(if right{1919-x}else{x},540),W,H,at(t));
        let a=if right{Action::DesktopRight}else{Action::DesktopLeft};
        for (x,t) in [(400,0),(270,20),(150,40)] {assert_eq!(m(x,t),None);}
        assert_eq!(m(95,50),Some(a));
        assert_eq!(m(110,60),None); assert_eq!(m(30,70),None);
        for (x,t) in [(300,200),(200,220),(140,230)] {assert_eq!(m(x,t),None);}
        assert_eq!(m(80,240),Some(a));
    }
}
#[test]
fn legacy_strict_threshold() {
    for step in [12,13] {
        let mut g=Gestures::new(Config{flick_mode:"legacy".into(),flick_min_speed:100000,flick_min_distance:10000,..Config::default()});
        let mut count=0;
        for i in 0..=10 {if g.move_at(p(1+(10-i)*step,540),W,H,at(i as u64*8)).is_some(){count+=1;}}
        assert_eq!(count,if step==13{1}else{0});
    }
}
#[test]
fn timestamp_wrap_pause_and_short_jump() {
    let mut g=Gestures::new(tuned());
    assert_eq!(g.move_at(p(500,540),W,H,at(4294967290)),None);
    assert_eq!(g.move_at(p(300,540),W,H,at(4294967293)),None);
    assert_eq!(g.move_at(p(1,540),W,H,at(1)),None);
    g.reset_motion();
    for (x,t) in [(160,0),(110,5),(60,10),(1,15)] {assert_eq!(g.move_at(p(x,540),W,H,at(t)),None);}
    g.reset_motion();
    for (x,t) in [(500,0),(300,10),(1,200)] {assert_eq!(g.move_at(p(x,540),W,H,at(t)),None);}
}
#[test]
fn monitors_and_fullscreen() {
    let a=Rect{left:0,top:0,right:1920,bottom:1080};
    let b=Rect{left:-1280,top:100,right:0,bottom:900};
    let rs=[a,b];
    assert_eq!(monitor_at(&rs,p(-500,540)),Some(b));
    assert!(!external_hotspot(&rs,a,p(1,540),"left_center"));
    assert!(external_hotspot(&rs,a,p(1,10),"top_left"));
    assert!(full_coverage(Rect{left:1,top:1,right:1919,bottom:1079},a));
    assert!(!full_coverage(b,a));
}
#[test]
fn app_bindings() {
    let c=Config::decode(br#"{"app_bindings":{" Edge.EXE ":{"top_center.up":"Ctrl+Tab"},"*":{"bottom_center.down":"disabled"}}}"#).unwrap();
    assert_eq!(c.app_rule("EDGE.EXE","top_center",true),Some("ctrl+tab"));
    assert_eq!(c.app_rule("edge.exe","bottom_center",false),Some("disabled"));
    assert_eq!(parse_keys("win+ctrl+right").unwrap(),vec![0x5b,0x11,0x27]);
    assert!(parse_keys("ctrl+ctrl").is_err());
    assert!(parse_keys("f01").is_err());
}
#[test]
fn desktop_toggle_direction_independent_burst(){
    let mut g=Gestures::new(Config::default());let q=p(1,1079);
    for (ms,up,expected) in [(0,false,Some(Action::ToggleDesktop)),(40,true,None),(300,false,None),(310,true,None),(660,true,Some(Action::ToggleDesktop)),(1010,true,Some(Action::ToggleDesktop)),(1360,false,Some(Action::ToggleDesktop))]{
        assert_eq!(g.wheel(q,W,H,up,at(ms)),expected,"{ms} up={up}");
    }
}
#[test]
fn folder_desktop_detection(){
    assert!(folder_on_desktop("WorkerW",false,false));
    assert!(!folder_on_desktop("CabinetWClass",false,true));
}
#[test]
fn partial_keyboard_input_releases_only_held_keys(){
    assert_eq!((0..=6).map(|n|unreleased_keys(3,n)).collect::<Vec<_>>(),vec![0,1,2,3,2,1,0]);
    assert_eq!(unreleased_keys(3,99),0);
}
#[test]
fn queued_actions_invalidated_on_pause_or_reload(){
    assert!(current_generation(4,4,false));
    assert!(!current_generation(4,4,true));
    assert!(!current_generation(4,5,false));
}
