package main

import (
	"testing"
	"time"
)

func TestHotspots(t *testing.T) {
	cases := []struct {
		p        point
		up, down action
	}{
		{point{1, 1}, taskRight, taskLeft}, {point{1919, 1}, desktopRight, desktopLeft}, {point{1, 1079}, restoreDesktop, showDesktop}, {point{1919, 1079}, privateSearch, search}, {point{960, 1}, screenshot, none}, {point{960, 1079}, none, mute}, {point{1, 540}, altTab, altTab}, {point{1919, 540}, openTerminal, openCode}, {point{960, 540}, none, none}, {point{-1, 1}, none, none}, {point{1920, 1}, none, none},
	}
	for _, c := range cases {
		g := gestures{c: testDefaults()}
		now := time.Now()
		if a := g.wheel(c.p, 1920, 1080, true, now); a != c.up {
			t.Errorf("%v up: %v != %v", c.p, a, c.up)
		}
		if a := g.wheel(c.p, 1920, 1080, false, now.Add(time.Second)); a != c.down {
			t.Errorf("%v down: %v != %v", c.p, a, c.down)
		}
	}
}
func TestDebounce(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	p := point{1919, 1}
	for i, want := range []action{desktopRight, none, none, desktopRight} {
		ms := []int{0, 10, 30, 60}[i]
		if a := g.wheel(p, 1920, 1080, true, now.Add(time.Duration(ms)*time.Millisecond)); a != want {
			t.Fatalf("%d: %v != %v", ms, a, want)
		}
	}
}
func TestFlick(t *testing.T) {
	for _, right := range []bool{false, true} {
		g := gestures{c: testDefaults()}
		now := time.Now()
		want := desktopLeft
		if right {
			want = desktopRight
		}
		count := 0
		for i := 0; i <= 20; i++ {
			x := int32(401 - i*20)
			if right {
				x = 1919 - x
			}
			a := g.moveAt(point{x, 540}, 1920, 1080, now.Add(time.Duration(i)*2*time.Millisecond))
			if a != none {
				if a != want {
					t.Fatalf("wrong direction %v", a)
				}
				count++
			}
		}
		if count != 1 {
			t.Fatalf("flick count %d", count)
		}
		x := int32(1)
		if right {
			x = 1918
		}
		if a := g.moveAt(point{x, 540}, 1920, 1080, now.Add(50*time.Millisecond)); a != none {
			t.Fatal("retrigger")
		}
	}
}
func TestSlowMovementAndPause(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	for i := 0; i <= 20; i++ {
		if a := g.moveAt(point{int32(201 - i*10), 540}, 1920, 1080, now.Add(time.Duration(i)*25*time.Millisecond)); a != none {
			t.Fatal("slow movement triggered")
		}
	}
	g = gestures{c: testDefaults()}
	g.moveAt(point{300, 540}, 1920, 1080, now)
	g.moveAt(point{200, 540}, 1920, 1080, now.Add(time.Millisecond))
	if a := g.moveAt(point{1, 540}, 1920, 1080, now.Add(time.Second)); a != none {
		t.Fatal("stale movement triggered")
	}
}
func TestFlickDirection(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	for i, x := range []int32{1900, 1850, 1800, 1780, 1770, 1760} {
		if a := g.moveAt(point{x, 540}, 1920, 1080, now.Add(time.Duration(i)*time.Millisecond)); a != none {
			t.Fatal("movement away from edge triggered")
		}
	}
}
func TestDesktopToggle(t *testing.T) {
	d := desktopToggle{}
	now := time.Now()
	if !d.shouldToggle(viewDesktop, viewApps, now) {
		t.Fatal("show")
	}
	d.record(viewDesktop, now)
	if d.shouldToggle(viewDesktop, viewApps, now.Add(50*time.Millisecond)) {
		t.Fatal("double toggle during transition")
	}
	if !d.shouldToggle(viewApps, viewApps, now.Add(100*time.Millisecond)) {
		t.Fatal("immediate reversal")
	}
	d.record(viewApps, now.Add(100*time.Millisecond))
	if d.shouldToggle(viewApps, viewDesktop, now.Add(150*time.Millisecond)) {
		t.Fatal("double restore")
	}
	if !d.shouldToggle(viewApps, viewDesktop, now.Add(time.Second)) {
		t.Fatal("external desktop toggle not noticed")
	}
	if !d.shouldToggle(viewDesktop, viewApps, now.Add(time.Second)) {
		t.Fatal("retry after external change")
	}
}
func TestFolderBurst(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	p := point{1919, 540}
	for _, c := range []struct {
		ms   int
		up   bool
		want action
	}{{0, false, openCode}, {50, false, none}, {100, false, none}, {110, true, openTerminal}, {150, true, none}, {500, true, openTerminal}} {
		if a := g.wheel(p, 1920, 1080, c.up, now.Add(time.Duration(c.ms)*time.Millisecond)); a != c.want {
			t.Errorf("%d: %v != %v", c.ms, a, c.want)
		}
	}
}
func TestClick(t *testing.T) {
	g := gestures{c: testDefaults()}
	if g.click(point{2, 2}, 1920, 1080) != selectTask || g.click(point{2, 200}, 1920, 1080) != none {
		t.Fatal("click hotspot")
	}
}

func TestSearchBurst(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	p := point{1919, 1079}
	cases := []struct {
		ms   int
		up   bool
		want action
	}{
		{0, false, search}, {40, false, none}, {100, false, none}, {250, false, none}, {500, true, none}, {900, false, none}, {1499, false, none}, {2099, true, privateSearch}, {2110, true, none}, {2710, false, search},
	}
	for _, c := range cases {
		if a := g.wheel(p, 1920, 1080, c.up, now.Add(time.Duration(c.ms)*time.Millisecond)); a != c.want {
			t.Errorf("%d: %v != %v", c.ms, a, c.want)
		}
	}
}
func TestDesktopBurstAndReverse(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	p := point{1, 1079}
	cases := []struct {
		ms   int
		up   bool
		want action
	}{
		{0, false, showDesktop}, {40, false, none}, {300, false, none}, {310, true, restoreDesktop}, {350, true, none}, {360, false, showDesktop}, {710, false, showDesktop},
	}
	for _, c := range cases {
		if a := g.wheel(p, 1920, 1080, c.up, now.Add(time.Duration(c.ms)*time.Millisecond)); a != c.want {
			t.Errorf("%d: %v != %v", c.ms, a, c.want)
		}
	}
}

func TestSwitchWheelIndependentAndReverse(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	g.wheel(point{500, 500}, 1920, 1080, true, now)
	p := point{1919, 1}
	if a := g.wheel(p, 1920, 1080, true, now.Add(time.Millisecond)); a != desktopRight {
		t.Fatal("first switch delayed by another hotspot")
	}
	if a := g.wheel(p, 1920, 1080, true, now.Add(2*time.Millisecond)); a != none {
		t.Fatal("same direction burst")
	}
	if a := g.wheel(p, 1920, 1080, false, now.Add(3*time.Millisecond)); a != desktopLeft {
		t.Fatal("direction reversal delayed")
	}
}

func TestFlickSpeedThreshold(t *testing.T) {
	for _, interval := range []time.Duration{10 * time.Millisecond, 15 * time.Millisecond, 20 * time.Millisecond} {
		for _, right := range []bool{false, true} {
			g := gestures{c: testDefaults()}
			now := time.Now()
			for i := 0; i <= 20; i++ {
				x := int32(401 - i*20)
				if right {
					x = 1919 - x
				}
				if a := g.moveAt(point{x, 540}, 1920, 1080, now.Add(time.Duration(i)*interval)); a != none {
					t.Fatalf("ordinary movement (%v per 20px) triggered", interval)
				}
			}
		}
	}
}
func TestFlickMustReachEdgeZone(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	for i := 0; i <= 20; i++ {
		if a := g.moveAt(point{int32(500 - i*20), 540}, 1920, 1080, now.Add(time.Duration(i)*2*time.Millisecond)); a != none {
			t.Fatal("flick outside edge zone")
		}
	}
}
func TestFlickShortJumpRejected(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.Now()
	for i, x := range []int32{160, 110, 60, 1} {
		if a := g.moveAt(point{x, 540}, 1920, 1080, now.Add(time.Duration(i)*5*time.Millisecond)); a != none {
			t.Fatal("short jump triggered")
		}
	}
}
func TestFlickTimestampWrap(t *testing.T) {
	g := gestures{c: testDefaults()}
	now := time.UnixMilli(4294967290)
	g.moveAt(point{500, 540}, 1920, 1080, now)
	g.moveAt(point{300, 540}, 1920, 1080, now.Add(3*time.Millisecond))
	if a := g.moveAt(point{1, 540}, 1920, 1080, time.UnixMilli(1)); a != none {
		t.Fatal("timestamp wrap triggered")
	}
}
func TestDesktopFolderTarget(t *testing.T) {
	for _, c := range []struct {
		class            string
		shell, hit, want bool
	}{
		{"Progman", false, false, true}, {"WorkerW", false, false, true}, {"", true, false, true}, {"", false, true, true}, {"Shell_TrayWnd", false, true, true}, {"ApplicationFrameWindow", false, true, true}, {"CabinetWClass", false, true, false}, {"ExploreWClass", false, false, false}, {"Chrome_WidgetWin_1", false, false, false},
	} {
		if got := folderOnDesktop(c.class, c.shell, c.hit); got != c.want {
			t.Errorf("%+v: got %t", c, got)
		}
	}
}

func TestFlick4000PixelsPerSecond(t *testing.T) {
	for _, interval := range []time.Duration{time.Millisecond, 5 * time.Millisecond, 10 * time.Millisecond} {
		for _, right := range []bool{false, true} {
			g := gestures{c: testDefaults()}
			now := time.Now()
			step := int32(interval/time.Millisecond) * 4
			count := 0
			for n, x := 0, int32(401); x > 1; n, x = n+1, x-step {
				px, want := x, desktopLeft
				if right {
					px, want = 1919-x, desktopRight
				}
				a := g.moveAt(point{px, 540}, 1920, 1080, now.Add(time.Duration(n)*interval))
				if a != none {
					if a != want || x >= 96 || x <= 3 {
						t.Fatalf("wrong edge or direction: %d %v", x, a)
					}
					count++
				}
			}
			if count != 1 {
				t.Fatalf("4000px/s flick at %v right=%t count=%d", interval, right, count)
			}
		}
	}
}

func TestFlickZoneAndHysteresis(t *testing.T) {
	for _, right := range []bool{false, true} {
		g := gestures{c: testDefaults()}
		now := time.Now()
		want := desktopLeft
		if right {
			want = desktopRight
		}
		move := func(x int32, ms int) action {
			if right {
				x = 1919 - x
			}
			return g.moveAt(point{x, 540}, 1920, 1080, now.Add(time.Duration(ms)*time.Millisecond))
		}
		if move(400, 0) != none || move(270, 20) != none || move(150, 40) != none || move(95, 50) != want {
			t.Fatal("must trigger upon entering 5% zone")
		}
		if move(110, 60) != none || move(30, 70) != none || g.edgeLatch == 0 {
			t.Fatal("jitter must not rearm")
		}
		if move(300, 200) != none || g.edgeLatch != 0 {
			t.Fatal("failed to rearm")
		}
		if move(200, 220) != none || move(140, 230) != none || move(80, 240) != want {
			t.Fatal("second intentional flick not recognized")
		}
	}
}

func TestCustomFlickZone(t *testing.T) {
	for _, width := range []int32{1920, 3840} {
		for _, right := range []bool{false, true} {
			c := testDefaults()
			c.FlickEdgePercent = 2
			g := gestures{c: c}
			now := time.Now()
			zone := width * 2 / 100
			want := desktopLeft
			if right {
				want = desktopRight
			}
			move := func(x int32, ms int) action {
				if right {
					x = width - 1 - x
				}
				return g.moveAt(point{x, 540}, width, 1080, now.Add(time.Duration(ms)*time.Millisecond))
			}
			if move(zone+300, 0) != none || move(zone+150, 20) != none || move(zone, 40) != none || move(zone-1, 41) != want {
				t.Fatalf("custom zone width=%d right=%t", width, right)
			}
		}
	}
}

func TestLegacyFlickCounts(t *testing.T) {
	for _, right := range []bool{false, true} {
		for _, step := range []int32{12, 13} {
			c := testDefaults()
			c.FlickMode = "legacy"
			c.FlickMinSpeed = 100000
			c.FlickMinDistance = 10000
			g := gestures{c: c}
			now := time.Now()
			count := 0
			for i := 0; i <= 10; i++ {
				x := int32(1) + (10-int32(i))*step
				if right {
					x = 1919 - x
				}
				a := g.moveAt(point{x, 540}, 1920, 1080, now.Add(time.Duration(i)*8*time.Millisecond))
				if a != none {
					count++
					if (right && a != desktopRight) || (!right && a != desktopLeft) {
						t.Fatal("direction")
					}
				}
			}
			want := 0
			if step == 13 {
				want = 1
			}
			if count != want {
				t.Fatalf("step=%d right=%t got=%d want=%d", step, right, count, want)
			}
			if count == 1 && (g.lastFlick.count != 10 || g.lastFlick.mode != "legacy") {
				t.Fatal("missing diagnostics")
			}
		}
	}
}
func TestTimedFlickDiagnosticsAndHighThreshold(t *testing.T) {
	for _, speed := range []int32{2300, 6000} {
		c := testDefaults()
		c.FlickMinSpeed = speed
		c.FlickEdgePercent = 2.5
		g := gestures{c: c}
		now := time.Now()
		count := 0
		for i := 0; i <= 20; i++ {
			a := g.moveAt(point{int32(1519 + i*20), 540}, 1920, 1080, now.Add(time.Duration(i)*5*time.Millisecond))
			if a != none {
				count++
				if g.lastFlick.speed != 4000 || g.lastFlick.x < 1872 || g.lastFlick.mode != "timed" {
					t.Fatalf("bad diagnostic %+v", g.lastFlick)
				}
			}
		}
		want := 0
		if speed == 2300 {
			want = 1
		}
		if count != want {
			t.Fatalf("speed=%d got=%d", speed, count)
		}
	}
}

func testDefaults() Config { c := defaults(); c.FlickMinSpeed = 2300; return c }
