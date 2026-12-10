//! First-stage Rust port of MouScrollGo's platform-independent behavior.
//! Timestamp arguments are microseconds; wheel times use a monotonic clock,
//! motion times use the original mouse-event clock (reset on wrap).
use serde::{Deserialize, Serialize};
use std::collections::BTreeMap;

#[derive(Clone, Debug, Serialize, Deserialize)]
#[serde(default)]
pub struct Config {
    pub time_iv: f64,
    pub pointer_speed: i32,
    pub cnt_speed: usize,
    pub flick_mode: String,
    pub flick_enabled: bool,
    pub flick_min_distance: i32,
    pub flick_min_speed: i32,
    pub flick_edge_percent: f64,
    pub edge_path: String,
    pub code_path: String,
    pub multi_monitor: bool,
    pub pause_fullscreen: bool,
    pub app_bindings: BTreeMap<String, BTreeMap<String, String>>,
    pub excluded_apps: Vec<String>,
}
impl Default for Config {
    fn default() -> Self {
        Self { time_iv: 0.027, pointer_speed: 12, cnt_speed: 8,
            flick_mode: "timed".into(), flick_enabled: true,
            flick_min_distance: 180, flick_min_speed: 9500, flick_edge_percent: 5.0,
            edge_path: String::new(), code_path: String::new(), multi_monitor: true,
            pause_fullscreen: true, app_bindings: BTreeMap::new(), excluded_apps: Vec::new() }
    }
}
impl Config {
    pub fn decode(bytes: &[u8]) -> Result<Self, String> {
        let bytes = bytes.strip_prefix(&[0xef, 0xbb, 0xbf]).unwrap_or(bytes);
        // serde accepts struct arrays in some contexts; explicitly require object like Go.
        if bytes.iter().copied().find(|b| !b.is_ascii_whitespace()) != Some(b'{') {
            return Err("config must be a JSON object".into());
        }
        let mut c: Self = serde_json::from_slice(bytes).map_err(|e| e.to_string())?;
        if !matches!(c.flick_mode.as_str(), "timed" | "legacy")
            || !c.time_iv.is_finite() || !(0.0..=10.0).contains(&c.time_iv)
            || c.pointer_speed < 0 || c.cnt_speed > 10
            || !(1..=10000).contains(&c.flick_min_distance)
            || !(1..=100000).contains(&c.flick_min_speed)
            || !(c.flick_edge_percent > 0.0 && c.flick_edge_percent <= 20.0) {
            return Err("invalid gesture config".into());
        }
        let mut rules = BTreeMap::new();
        for (app, bindings) in std::mem::take(&mut c.app_bindings) {
            let app = app.trim().to_lowercase();
            if app.is_empty() || rules.contains_key(&app) { return Err("invalid/duplicate app name".into()); }
            let mut normalized = BTreeMap::new();
            for (key, value) in bindings {
                let (z, direction) = key.split_once('.').ok_or("invalid hotspot")?;
                if !ZONES.contains(&z) || !matches!(direction, "up" | "down") { return Err("invalid hotspot".into()); }
                let value = value.trim().to_lowercase();
                parse_keys(&value)?;
                normalized.insert(key, value);
            }
            rules.insert(app, normalized);
        }
        c.app_bindings = rules;
        Ok(c)
    }
    pub fn app_rule(&self, exe: &str, zone: &str, up: bool) -> Option<&str> {
        let key = format!("{}.{}", zone, if up { "up" } else { "down" });
        self.app_bindings.get(&exe.to_lowercase()).and_then(|r| r.get(&key))
            .or_else(|| self.app_bindings.get("*").and_then(|r| r.get(&key))).map(String::as_str)
    }
}
/// Number of keys still held after a partial SendInput of down then reverse up.
pub fn unreleased_keys(n:usize,sent:usize)->usize { if sent<=n {sent} else {n.saturating_sub(sent-n)} }
/// A queued action is invalid after a pause, resume, or configuration change.
pub fn current_generation(queued:u64,current:u64,blocked:bool)->bool { !blocked && queued==current }
pub fn parse_keys(s: &str) -> Result<Vec<u16>, String> {
    if s == "disabled" { return Ok(Vec::new()); }
    let lower = s.to_ascii_lowercase();
    let mut keys = Vec::with_capacity(5);
    for part in lower.split('+') {
        let p = part.trim();
        let key = match p {
            "ctrl" => 0x11, "alt" => 0x12, "shift" => 0x10, "win" => 0x5b,
            "left" => 0x25, "right" => 0x27, "up" => 0x26, "down" => 0x28,
            "tab" => 9, "enter" => 13, "esc" => 27, "space" => 32, "backspace" => 8,
            "delete" => 46, "home" => 36, "end" => 35, "pageup" => 33, "pagedown" => 34,
            "volume_up" => 0xaf, "volume_down" => 0xae, "volume_mute" => 0xad,
            "play_pause" => 0xb3, "next_track" => 0xb0, "prev_track" => 0xb1,
            _ if p.len() == 1 && p.as_bytes()[0].is_ascii_alphanumeric() => p.as_bytes()[0].to_ascii_uppercase() as u16,
            _ => { let n = p.strip_prefix('f').and_then(|v| v.parse::<u16>().ok())
                .filter(|n| (1..=12).contains(n) && p == format!("f{n}"))
                .ok_or_else(|| format!("invalid key: {p}"))?; 0x6f + n }
        };
        if keys.len() == 5 || keys.contains(&key) { return Err(format!("invalid/duplicate key: {p}")); }
        keys.push(key);
    }
    Ok(keys)
}

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Point { pub x: i32, pub y: i32 }
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Action { DesktopLeft, DesktopRight, TaskLeft, TaskRight, ShowDesktop, RestoreDesktop, Search, PrivateSearch, Mute, AltTab, OpenCode, OpenTerminal, Screenshot, SelectTask }
const ZONES: [&str; 8] = ["top_left", "top_right", "bottom_left", "bottom_right", "left_center", "right_center", "top_center", "bottom_center"];
pub fn hotspot(p: Point, w: i32, h: i32) -> &'static str {
    if w <= 0 || h <= 0 || p.x < 0 || p.y < 0 || p.x >= w || p.y >= h { return ""; }
    let (l,r,t,b) = (p.x < w*5/100, p.x > w*95/100, p.y < h*5/100, p.y > h*95/100);
    let (mx,my) = (p.x > w*40/100 && p.x < w*60/100, p.y > h*35/100 && p.y < h*65/100);
    match (l,r,t,b,mx,my) {
        (true,_,true,_,_,_) => "top_left", (_,true,true,_,_,_) => "top_right",
        (true,_,_,true,_,_) => "bottom_left", (_,true,_,true,_,_) => "bottom_right",
        (true,_,_,_,_,true) => "left_center", (_,true,_,_,_,true) => "right_center",
        (_,_,true,_,true,_) => "top_center", (_,_,_,true,true,_) => "bottom_center", _ => ""
    }
}
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Rect { pub left: i32, pub top: i32, pub right: i32, pub bottom: i32 }
impl Rect {
    pub fn contains(self, p: Point) -> bool { p.x >= self.left && p.x < self.right && p.y >= self.top && p.y < self.bottom }
}
pub fn monitor_at(rs: &[Rect], p: Point) -> Option<Rect> { rs.iter().copied().find(|r| r.contains(p)) }
pub fn shared_edge(rs: &[Rect], r: Rect, p: Point, side: &str) -> bool {
    rs.iter().copied().filter(|n| *n != r).any(|n| match side {
        "left" => n.right == r.left && p.y >= n.top && p.y < n.bottom,
        "right" => n.left == r.right && p.y >= n.top && p.y < n.bottom,
        "top" => n.bottom == r.top && p.x >= n.left && p.x < n.right,
        "bottom" => n.top == r.bottom && p.x >= n.left && p.x < n.right, _ => false
    })
}
pub fn external_hotspot(rs: &[Rect], r: Rect, p: Point, zone: &str) -> bool {
    !["left", "right", "top", "bottom"].into_iter().any(|s| zone.contains(s) && shared_edge(rs,r,p,s))
}
pub fn full_coverage(window: Rect, monitor: Rect) -> bool {
    window.right > window.left && window.bottom > window.top && window.left <= monitor.left+2 && window.top <= monitor.top+2 && window.right >= monitor.right-2 && window.bottom >= monitor.bottom-2
}
#[derive(Clone, Copy, Default)]
struct Sample { x: i32, t: u64 }
// Fixed-size history: no heap allocation or element shifting in mouse motion path.
struct History { items: [Sample; 256], start: usize, len: usize }
impl Default for History { fn default() -> Self { Self { items: [Sample::default();256], start: 0, len: 0 } } }
impl History {
    fn clear(&mut self) { self.start = 0; self.len = 0; }
    fn get(&self, i: usize) -> Sample { self.items[(self.start+i)%256] }
    fn drop_first(&mut self) { if self.len > 0 { self.start = (self.start+1)%256; self.len -= 1; } }
    fn push(&mut self, sample: Sample, cap: usize) { if self.len >= cap { self.drop_first(); } self.items[(self.start+self.len)%256] = sample; self.len += 1; }
}
#[derive(Clone, Copy, Debug, Default, PartialEq)]
pub struct FlickInfo { pub x: i32, pub width: i32, pub distance: i64, pub elapsed_us: u64, pub speed: f64, pub count: usize, pub mode: &'static str }
#[derive(Default)]
struct Burst { last: Option<u64>, action: Option<Action> }
impl Burst {
    fn allow(&mut self, a: Action, now: u64, gap: f64, reverse: bool) -> bool {
        let blocked = self.last.is_some_and(|t| ((now.saturating_sub(t)) as f64) < gap) && (!reverse || self.action == Some(a));
        self.last = Some(now); self.action = Some(a); !blocked
    }
}
pub struct Gestures {
    pub config: Config, history: History, latch: i32,
    wheel: Burst, search: Burst, desktop: Burst, switch: Burst, folder: Burst,
    pub last_flick: Option<FlickInfo>,
}
impl Gestures {
    pub fn new(config: Config) -> Self { Self { config, history: History::default(), latch: 0, wheel: Burst::default(), search: Burst::default(), desktop: Burst::default(), switch: Burst::default(), folder: Burst::default(), last_flick: None } }
    pub fn reset_motion(&mut self) { self.history.clear(); self.latch = 0; }
    pub fn wheel(&mut self, p: Point, w: i32, h: i32, up: bool, now: u64) -> Option<Action> {
        use Action::*;
        self.history.clear();
        let interval = self.config.time_iv*1_000_000.0;
        // All ticks refresh the general interval, even when a dedicated burst handles them.
        let general = self.wheel.allow(Mute, now, interval, false);
        let (a, allowed) = match hotspot(p,w,h) {
            "bottom_right" => { let a = if up {PrivateSearch} else {Search}; (a,self.search.allow(a,now,600_000.0,false)) },
            "bottom_left" => { let a = if up {RestoreDesktop} else {ShowDesktop}; (a,self.desktop.allow(a,now,350_000.0,true)) },
            "top_right" => { let a = if up {DesktopRight} else {DesktopLeft}; (a,self.switch.allow(a,now,interval,true)) },
            "right_center" => { let a = if up {OpenTerminal} else {OpenCode}; (a,self.folder.allow(a,now,350_000.0,true)) },
            "top_left" => (if up {TaskRight} else {TaskLeft},general),
            "bottom_center" if !up => (Mute,general), "top_center" if up => (Screenshot,general),
            "left_center" => (AltTab,general), _ => return None
        };
        allowed.then_some(a)
    }
    pub fn click(&self, p: Point, w: i32, h: i32) -> Option<Action> { (hotspot(p,w,h) == "top_left").then_some(Action::SelectTask) }
    fn finish(&mut self, p: Point, w: i32, edge: i32, mut info: FlickInfo) -> Option<Action> {
        info.x=p.x; info.width=w; self.last_flick=Some(info); self.latch=edge; self.history.clear();
        Some(if edge==1 {Action::DesktopRight} else {Action::DesktopLeft})
    }
    pub fn move_at(&mut self, p: Point, w: i32, h: i32, now: u64) -> Option<Action> {
        if !self.config.flick_enabled || w <= 0 || h <= 0 || p.x<0 || p.y<0 || p.x>=w || p.y>=h || p.y<=h*20/100 || p.y>=h*80/100 { self.reset_motion(); return None; }
        let zone = ((w as f64*self.config.flick_edge_percent/100.0) as i32).max(1);
        let rearm = ((w as f64*(self.config.flick_edge_percent+2.0)/100.0) as i32).max(zone+1);
        let edge = if p.x<zone {-1} else if p.x>=w-zone {1} else {0};
        if (self.latch==-1 && p.x>=rearm) || (self.latch==1 && p.x<w-rearm) { self.latch=0; }
        let hist = &mut self.history;
        if hist.len>0 { let t=hist.get(hist.len-1).t; if now<t || now-t>100_000 {hist.clear();} }
        let legacy=self.config.flick_mode=="legacy";
        if !legacy { while hist.len>0 && now-hist.get(0).t>100_000 {hist.drop_first();} }
        hist.push(Sample{x:p.x,t:now},if legacy {11} else {256});
        if edge==0 || edge==self.latch {return None;}
        let dir=i64::from(edge);
        if legacy {
            if hist.len<11 {return None;}
            let count=(1..hist.len).filter(|i| (i64::from(hist.get(*i).x)-i64::from(hist.get(*i-1).x))*dir>i64::from(self.config.pointer_speed)).count();
            if count<=self.config.cnt_speed {return None;}
            let distance=(i64::from(p.x)-i64::from(hist.get(0).x))*dir;
            let elapsed_us=now-hist.get(0).t;
            let speed=if elapsed_us>0 {distance as f64*1_000_000.0/elapsed_us as f64} else {0.0};
            return self.finish(p,w,edge,FlickInfo{distance,elapsed_us,speed,count,mode:"legacy",..Default::default()});
        }
        if hist.len<3 || self.config.cnt_speed>=10 {return None;}
        let threshold=i64::from(self.config.flick_min_distance).max((i64::from(self.config.pointer_speed)+1)*(self.config.cnt_speed as i64+1));
        let (mut forward,mut backward)=(0i64,0i64);
        let last=hist.len-1;
        for i in (0..last).rev() {
            let sample=hist.get(i);
            let d=(i64::from(hist.get(i+1).x)-i64::from(sample.x))*dir;
            if d>0 {forward+=d;} else {backward-=d;}
            let elapsed_us=now-sample.t;
            if last-i<2 || elapsed_us<10_000 {continue;}
            let distance=forward-backward;
            let speed=distance as f64*1_000_000.0/elapsed_us as f64;
            if distance<threshold || backward*4>forward || speed<f64::from(self.config.flick_min_speed) {continue;}
            return self.finish(p,w,edge,FlickInfo{distance,elapsed_us,speed,mode:"timed",..Default::default()});
        }
        None
    }
}
pub fn folder_on_desktop(class: &str, is_shell: bool, pointer_is_desktop: bool) -> bool {
    is_shell || matches!(class,"Progman"|"WorkerW") || (!matches!(class,"CabinetWClass"|"ExploreWClass") && pointer_is_desktop)
}
#[derive(Clone,Copy,Debug,Default,PartialEq,Eq)]
pub enum DesktopView { #[default] Unknown, Apps, Desktop }
#[derive(Default)]
pub struct DesktopToggle { last: DesktopView, at: u64 }
impl DesktopToggle {
    pub fn should_toggle(&self,target:DesktopView,observed:DesktopView,now:u64)->bool {
        let current=if self.last!=DesktopView::Unknown && (observed==DesktopView::Unknown || now.saturating_sub(self.at)<400_000) {self.last} else {observed};
        if current==DesktopView::Unknown {target==DesktopView::Desktop} else {current!=target}
    }
    pub fn record(&mut self,target:DesktopView,now:u64) {self.last=target;self.at=now;}
}
