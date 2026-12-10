package main

import (
	"reflect"
	"testing"
	"time"
)

func TestMultiMonitorCoordinates(t *testing.T) {
	rs := []rect{{-1920, 0, 0, 1080}, {0, 0, 2560, 1440}, {2560, 400, 3840, 1120}}
	p := point{-1910, 540}
	r, ok := monitorAt(rs, p)
	if !ok || r != rs[0] {
		t.Fatal("negative origin")
	}
	if z := hotspot(point{p.X - r.Left, p.Y - r.Top}, r.Right-r.Left, r.Bottom-r.Top); z != "left_center" {
		t.Fatal(z)
	}
	if _, ok := monitorAt(rs, point{3000, 100}); ok {
		t.Fatal("gap must be outside")
	}
	if r, ok := monitorAt(rs, point{0, 0}); !ok || r != rs[1] {
		t.Fatal("exclusive monitor boundary")
	}
}
func TestSharedMonitorEdges(t *testing.T) {
	a := rect{0, 0, 1920, 1080}
	b := rect{1920, 200, 3200, 1000}
	c := rect{200, -900, 1600, 0}
	rs := []rect{a, b, c}
	if externalHotspot(rs, a, point{1919, 540}, "right_center") {
		t.Fatal("seam must be disabled")
	}
	if !externalHotspot(rs, a, point{1919, 10}, "top_right") {
		t.Fatal("unshared corner must work")
	}
	if externalHotspot(rs, a, point{960, 0}, "top_center") {
		t.Fatal("vertical seam")
	}
	if !externalHotspot(rs, a, point{1, 540}, "left_center") {
		t.Fatal("outer edge")
	}
	if externalHotspot([]rect{a, rect{-1280, 0, 0, 1080}}, a, point{1, 1}, "top_left") {
		t.Fatal("shared corner")
	}
}
func TestFullscreenCoverage(t *testing.T) {
	m := rect{-1920, 0, 0, 1080}
	if !fullCoverage(m, m) {
		t.Fatal("fullscreen")
	}
	if !fullCoverage(rect{-1919, 1, -1, 1079}, m) {
		t.Fatal("tolerance")
	}
	if fullCoverage(rect{-1920, 0, 0, 1040}, m) {
		t.Fatal("taskbar work area")
	}
	if fullCoverage(rect{}, m) {
		t.Fatal("empty bounds")
	}
}
func TestConfigDefaultsAndBOM(t *testing.T) {
	c, e := decodeConfig(append([]byte{0xef, 0xbb, 0xbf}, []byte(`{"flick_min_speed":9500,"flick_edge_percent":2.5}`)...))
	if e != nil || !c.MultiMonitor || !c.PauseFullscreen || c.FlickMinSpeed != 9500 || c.FlickEdgePercent != 2.5 {
		t.Fatalf("%+v %v", c, e)
	}
	c, e = decodeConfig([]byte(`{}`))
	if e != nil || c.FlickMinSpeed != 9500 {
		t.Fatal(c, e)
	}
}
func TestAppOverrides(t *testing.T) {
	c, e := decodeConfig([]byte(`{"app_bindings":{"MSEdge.EXE":{"top_center.down":"ctrl+shift+tab","top_left.up":"disabled"},"*":{"bottom_center.up":"volume_up"}}}`))
	if e != nil {
		t.Fatal(e)
	}
	if v, ok := appRule(c, "msedge.exe", "top_center", false); !ok || v != "ctrl+shift+tab" {
		t.Fatal(v, ok)
	}
	if v, ok := appRule(c, "MSEdge.EXE", "top_left", true); !ok || v != "disabled" {
		t.Fatal(v, ok)
	}
	if v, ok := appRule(c, "code.exe", "bottom_center", true); !ok || v != "volume_up" {
		t.Fatal(v, ok)
	}
	if _, ok := appRule(c, "code.exe", "top_center", false); ok {
		t.Fatal("default action should survive")
	}
}
func TestInvalidConfig(t *testing.T) {
	for _, s := range []string{`{"flick_min_speed":0}`, `{"flick_edge_percent":21}`, `{"app_bindings":{"code.exe":{"bad.up":"ctrl+a"}}}`, `{"app_bindings":{"code.exe":{"top_left.up":"ctrl+bad"}}}`, `{"app_bindings":{"code.exe":{"top_left.up":"ctrl+ctrl"}}}`, `{"flick_mode":"unknown"}`, `{`, `null`} {
		if _, e := decodeConfig([]byte(s)); e == nil {
			t.Fatalf("accepted %s", s)
		}
	}
}
func TestParseKeys(t *testing.T) {
	k, e := parseKeys("Ctrl+Shift+Tab")
	if e != nil || !reflect.DeepEqual(k, []uint16{0x11, 0x10, 9}) {
		t.Fatal(k, e)
	}
	k, e = parseKeys("win+f12")
	if e != nil || !reflect.DeepEqual(k, []uint16{0x5b, 0x7b}) {
		t.Fatal(k, e)
	}
}
func TestUserSpeed9500(t *testing.T) {
	for _, tc := range []struct {
		dx       int32
		interval time.Duration
		want     bool
	}{{20, 4 * time.Millisecond, false}, {25, 2 * time.Millisecond, true}} {
		c := defaults()
		c.FlickEdgePercent = 2.5
		g := gestures{c: c}
		now := time.Now()
		fired := false
		for i := int32(0); i <= 20; i++ {
			a := g.moveAt(point{1919 - 20*tc.dx + i*tc.dx, 540}, 1920, 1080, now.Add(time.Duration(i)*tc.interval))
			if a != none {
				fired = true
			}
		}
		if fired != tc.want {
			t.Fatalf("dx=%d interval=%v fired=%v", tc.dx, tc.interval, fired)
		}
	}
}
