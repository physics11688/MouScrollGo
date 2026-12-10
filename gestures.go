package main

import "time"

type Config struct {
	TimeIV           float64                      `json:"time_iv"`
	PointerSpeed     int32                        `json:"pointer_speed"`
	CntSpeed         int                          `json:"cnt_speed"`
	FlickMode        string                       `json:"flick_mode"`
	FlickEnabled     bool                         `json:"flick_enabled"`
	FlickMinDistance int32                        `json:"flick_min_distance"`
	FlickMinSpeed    int32                        `json:"flick_min_speed"`
	FlickEdgePercent float64                      `json:"flick_edge_percent"`
	EdgePath         string                       `json:"edge_path"`
	CodePath         string                       `json:"code_path"`
	MultiMonitor     bool                         `json:"multi_monitor"`
	PauseFullscreen  bool                         `json:"pause_fullscreen"`
	AppBindings      map[string]map[string]string `json:"app_bindings"`
	ExcludedApps     []string                     `json:"excluded_apps"`
}

func defaults() Config {
	return Config{TimeIV: .027, PointerSpeed: 12, CntSpeed: 8, FlickMode: "timed", FlickEnabled: true, FlickMinDistance: 180, FlickMinSpeed: 9500, FlickEdgePercent: 5, MultiMonitor: true, PauseFullscreen: true}
}

type point struct{ X, Y int32 }
type action uint8

const (
	none action = iota
	desktopLeft
	desktopRight
	taskLeft
	taskRight
	showDesktop
	restoreDesktop
	search
	privateSearch
	mute
	altTab
	openCode
	openTerminal
	screenshot
	selectTask
)

type gestures struct {
	c                 Config
	lastWheel         time.Time
	lastSearchWheel   time.Time
	lastDesktopWheel  time.Time
	lastDesktopAction action
	lastSwitchWheel   time.Time
	lastSwitchAction  action
	lastFolderWheel   time.Time
	lastFolderAction  action
	motion            []motionSample
	edgeLatch         int
	lastFlick         flickInfo
}

func (g *gestures) wheel(p point, w, h int32, up bool, now time.Time) action {
	g.motion = g.motion[:0] // a wheel gesture is not part of a flick
	prev := g.lastWheel
	g.lastWheel = now
	if p.X < 0 || p.Y < 0 || p.X >= w || p.Y >= h || w <= 0 || h <= 0 {
		return none
	}
	l, r, t, b := p.X < w*5/100, p.X > w*95/100, p.Y < h*5/100, p.Y > h*95/100
	mx, my := p.X > w*40/100 && p.X < w*60/100, p.Y > h*35/100 && p.Y < h*65/100
	// Single-shot gestures have independent idle-gap debounce. Every tick
	// refreshes the gap, even if it is suppressed or the worker is busy.
	if r && b {
		last := g.lastSearchWheel
		g.lastSearchWheel = now
		if !last.IsZero() && now.Sub(last) < 600*time.Millisecond {
			return none
		}
		if up {
			return privateSearch
		}
		return search
	}
	if l && b {
		a := showDesktop
		if up {
			a = restoreDesktop
		}
		last, previous := g.lastDesktopWheel, g.lastDesktopAction
		g.lastDesktopWheel, g.lastDesktopAction = now, a
		if previous == a && !last.IsZero() && now.Sub(last) < 350*time.Millisecond {
			return none
		}
		return a
	}
	if r && t {
		a := desktopLeft
		if up {
			a = desktopRight
		}
		last, previous := g.lastSwitchWheel, g.lastSwitchAction
		g.lastSwitchWheel, g.lastSwitchAction = now, a
		if previous == a && !last.IsZero() && now.Sub(last) < time.Duration(g.c.TimeIV*float64(time.Second)) {
			return none
		}
		return a
	}
	if r && my {
		a := openCode
		if up {
			a = openTerminal
		}
		last, previous := g.lastFolderWheel, g.lastFolderAction
		g.lastFolderWheel, g.lastFolderAction = now, a
		if previous == a && !last.IsZero() && now.Sub(last) < 350*time.Millisecond {
			return none
		}
		return a
	}
	if !prev.IsZero() && now.Sub(prev) < time.Duration(g.c.TimeIV*float64(time.Second)) {
		return none
	}
	switch {
	case l && t:
		if up {
			return taskRight
		}
		return taskLeft
	case mx && b && !up:
		return mute
	case mx && t && up:
		return screenshot
	case l && my:
		return altTab
	}
	return none
}
func (g *gestures) click(p point, w, h int32) action {
	if p.X >= 0 && p.Y >= 0 && p.X < w*5/100 && p.Y < h*5/100 {
		return selectTask
	}
	return none
}

type flickInfo struct {
	x, width int32
	distance int64
	elapsed  time.Duration
	speed    float64
	count    int
	mode     string
}

func (g *gestures) finishFlick(p point, w int32, edge int, info flickInfo) action {
	info.x, info.width = p.X, w
	g.lastFlick = info
	g.edgeLatch = edge
	g.motion = g.motion[:0]
	if edge == 1 {
		return desktopRight
	}
	return desktopLeft
}

type motionSample struct {
	x int32
	t time.Time
}

// Only a deliberate, fast movement into the edge zone triggers a switch.
// The timestamps are from the mouse event, not the time the hook was scheduled.
func (g *gestures) moveAt(p point, w, h int32, now time.Time) action {
	if !g.c.FlickEnabled || p.X < 0 || p.Y < 0 || p.X >= w || p.Y >= h || p.Y <= h*20/100 || p.Y >= h*80/100 {
		g.motion = g.motion[:0]
		g.edgeLatch = 0
		return none
	}
	// Use symmetric zones measured from the outermost valid pixel.
	// Add 2 percentage points of hysteresis to avoid repeated switches.
	zone := int32(float64(w) * g.c.FlickEdgePercent / 100)
	if zone < 1 {
		zone = 1
	}
	rearm := int32(float64(w) * (g.c.FlickEdgePercent + 2) / 100)
	if rearm <= zone {
		rearm = zone + 1
	}
	edge := 0
	if p.X < zone {
		edge = -1
	} else if p.X >= w-zone {
		edge = 1
	}
	if (g.edgeLatch == -1 && p.X >= rearm) || (g.edgeLatch == 1 && p.X < w-rearm) {
		g.edgeLatch = 0
	}
	if g.c.FlickMode == "legacy" {
		// Match Python's 10 deltas and strict > thresholds. Keep the existing
		// edge latch and discard history across pauses/invalid regions.
		if n := len(g.motion); n > 0 && (now.Before(g.motion[n-1].t) || now.Sub(g.motion[n-1].t) > 100*time.Millisecond) {
			g.motion = g.motion[:0]
		}
		if len(g.motion) >= 11 {
			g.motion = g.motion[1:]
		}
		g.motion = append(g.motion, motionSample{p.X, now})
		if edge == 0 || edge == g.edgeLatch || len(g.motion) < 11 {
			return none
		}
		count := 0
		for i := 1; i < len(g.motion); i++ {
			if int64(g.motion[i].x-g.motion[i-1].x)*int64(edge) > int64(g.c.PointerSpeed) {
				count++
			}
		}
		if count <= g.c.CntSpeed {
			return none
		}
		net := int64(p.X-g.motion[0].x) * int64(edge)
		elapsed := now.Sub(g.motion[0].t)
		speed := float64(0)
		if elapsed > 0 {
			speed = float64(net) / elapsed.Seconds()
		}
		return g.finishFlick(p, w, edge, flickInfo{distance: net, elapsed: elapsed, speed: speed, count: count, mode: "legacy"})
	}
	const window = 100 * time.Millisecond
	if n := len(g.motion); n > 0 && (now.Before(g.motion[n-1].t) || now.Sub(g.motion[n-1].t) > window) {
		g.motion = g.motion[:0]
	}
	for len(g.motion) > 0 && now.Sub(g.motion[0].t) > window {
		g.motion = g.motion[1:]
	}
	if len(g.motion) >= 256 {
		g.motion = g.motion[1:]
	}
	g.motion = append(g.motion, motionSample{p.X, now})
	if edge == 0 || g.edgeLatch == edge || len(g.motion) < 3 || g.c.CntSpeed >= 10 {
		return none
	}
	// Preserve the legacy tuning as an additional lower bound, not a replacement
	// for the new distance and speed constraints.
	threshold := int64(g.c.FlickMinDistance)
	legacy := (int64(g.c.PointerSpeed) + 1) * int64(g.c.CntSpeed+1)
	if legacy > threshold {
		threshold = legacy
	}
	// Scan recent suffixes: a slow approach followed by a genuine flick is OK.
	var forward, backward int64
	last := len(g.motion) - 1
	for i := last - 1; i >= 0; i-- {
		sample := g.motion[i]
		d := int64(g.motion[i+1].x-sample.x) * int64(edge)
		if d > 0 {
			forward += d
		} else {
			backward -= d
		}
		elapsed := now.Sub(sample.t)
		if last-i < 2 || elapsed < 10*time.Millisecond {
			continue
		}
		net := forward - backward
		if net < threshold || backward*4 > forward || float64(net)/elapsed.Seconds() < float64(g.c.FlickMinSpeed) {
			continue
		}
		return g.finishFlick(p, w, edge, flickInfo{distance: net, elapsed: elapsed, speed: float64(net) / elapsed.Seconds(), mode: "timed"})
	}
	return none
}

// Desktop surface detection is independent of the foreground window, which
// can be the taskbar, a shell popup, or absent on Windows 11.
func explorerClass(c string) bool { return c == "CabinetWClass" || c == "ExploreWClass" }
func folderOnDesktop(foregroundClass string, foregroundIsShell, pointerIsDesktop bool) bool {
	return foregroundIsShell || foregroundClass == "Progman" || foregroundClass == "WorkerW" || (!explorerClass(foregroundClass) && pointerIsDesktop)
}

// The shell has no documented public query for the Win+D toggle state.
// Prefer an observed foreground state, with a short transition guard.
type desktopView uint8

const (
	viewUnknown desktopView = iota
	viewApps
	viewDesktop
)

type desktopToggle struct {
	last desktopView
	at   time.Time
}

func (d *desktopToggle) shouldToggle(target, observed desktopView, now time.Time) bool {
	current := observed
	if d.last != viewUnknown && (observed == viewUnknown || now.Sub(d.at) < 400*time.Millisecond) {
		current = d.last
	}
	if current == viewUnknown {
		return target == viewDesktop
	}
	return current != target
}
func (d *desktopToggle) record(target desktopView, now time.Time) { d.last = target; d.at = now }
