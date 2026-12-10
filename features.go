package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

type rect struct{ Left, Top, Right, Bottom int32 }

func (r rect) contains(p point) bool {
	return p.X >= r.Left && p.X < r.Right && p.Y >= r.Top && p.Y < r.Bottom
}
func monitorAt(rs []rect, p point) (rect, bool) {
	for _, r := range rs {
		if r.contains(p) {
			return r, true
		}
	}
	return rect{}, false
}

// An edge shared by a neighboring monitor is not an external hotspot.
func sharedEdge(rs []rect, r rect, p point, side string) bool {
	for _, n := range rs {
		if n == r {
			continue
		}
		switch side {
		case "left":
			if n.Right == r.Left && p.Y >= n.Top && p.Y < n.Bottom {
				return true
			}
		case "right":
			if n.Left == r.Right && p.Y >= n.Top && p.Y < n.Bottom {
				return true
			}
		case "top":
			if n.Bottom == r.Top && p.X >= n.Left && p.X < n.Right {
				return true
			}
		case "bottom":
			if n.Top == r.Bottom && p.X >= n.Left && p.X < n.Right {
				return true
			}
		}
	}
	return false
}
func hotspot(p point, w, h int32) string {
	if w <= 0 || h <= 0 || p.X < 0 || p.Y < 0 || p.X >= w || p.Y >= h {
		return ""
	}
	l, r, t, b := p.X < w*5/100, p.X > w*95/100, p.Y < h*5/100, p.Y > h*95/100
	mx, my := p.X > w*40/100 && p.X < w*60/100, p.Y > h*35/100 && p.Y < h*65/100
	switch {
	case l && t:
		return "top_left"
	case r && t:
		return "top_right"
	case l && b:
		return "bottom_left"
	case r && b:
		return "bottom_right"
	case l && my:
		return "left_center"
	case r && my:
		return "right_center"
	case mx && t:
		return "top_center"
	case mx && b:
		return "bottom_center"
	}
	return ""
}
func externalHotspot(rs []rect, r rect, p point, z string) bool {
	for _, s := range []string{"left", "right", "top", "bottom"} {
		if strings.Contains(z, s) && sharedEdge(rs, r, p, s) {
			return false
		}
	}
	return true
}
func fullCoverage(window, monitor rect) bool {
	const tolerance int32 = 2
	return window.Right > window.Left && window.Bottom > window.Top && window.Left <= monitor.Left+tolerance && window.Top <= monitor.Top+tolerance && window.Right >= monitor.Right-tolerance && window.Bottom >= monitor.Bottom-tolerance
}
func appRule(c Config, exe, z string, up bool) (string, bool) {
	suffix := ".down"
	if up {
		suffix = ".up"
	}
	key := z + suffix
	if rules, ok := c.AppBindings[strings.ToLower(exe)]; ok {
		if v, ok := rules[key]; ok {
			return v, true
		}
	}
	if rules, ok := c.AppBindings["*"]; ok {
		v, ok := rules[key]
		return v, ok
	}
	return "", false
}
func parseKeys(s string) ([]uint16, error) {
	if s == "disabled" {
		return nil, nil
	}
	parts := strings.Split(strings.ToLower(s), "+")
	if len(parts) > 5 {
		return nil, fmt.Errorf("too many keys: %s", s)
	}
	names := map[string]uint16{"ctrl": 0x11, "alt": 0x12, "shift": 0x10, "win": 0x5b, "left": 0x25, "right": 0x27, "up": 0x26, "down": 0x28, "tab": 9, "enter": 13, "esc": 27, "space": 32, "backspace": 8, "delete": 46, "home": 36, "end": 35, "pageup": 33, "pagedown": 34, "volume_up": 0xaf, "volume_down": 0xae, "volume_mute": 0xad, "play_pause": 0xb3, "next_track": 0xb0, "prev_track": 0xb1}
	var keys []uint16
	seen := map[uint16]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		v, ok := names[p]
		if !ok && len(p) == 1 && ((p[0] >= 'a' && p[0] <= 'z') || (p[0] >= '0' && p[0] <= '9')) {
			v = uint16(strings.ToUpper(p)[0])
			ok = true
		}
		if !ok {
			for i := 1; i <= 12; i++ {
				if p == fmt.Sprintf("f%d", i) {
					v = uint16(0x6f + i)
					ok = true
					break
				}
			}
		}
		if !ok || seen[v] {
			return nil, fmt.Errorf("invalid key: %q", p)
		}
		seen[v] = true
		keys = append(keys, v)
	}
	return keys, nil
}
func decodeConfig(b []byte) (Config, error) {
	c := defaults()
	b = bytes.TrimSpace(bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf}))
	if len(b) == 0 || b[0] != '{' {
		return c, fmt.Errorf("config must be a JSON object")
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, err
	}
	if (c.FlickMode != "timed" && c.FlickMode != "legacy") || c.TimeIV < 0 || c.TimeIV > 10 || c.PointerSpeed < 0 || c.CntSpeed < 0 || c.CntSpeed > 10 || c.FlickMinDistance < 1 || c.FlickMinDistance > 10000 || c.FlickMinSpeed < 1 || c.FlickMinSpeed > 100000 || c.FlickEdgePercent <= 0 || c.FlickEdgePercent > 20 {
		return c, fmt.Errorf("invalid gesture config")
	}
	rules := map[string]map[string]string{}
	for app, m := range c.AppBindings {
		app = strings.ToLower(strings.TrimSpace(app))
		if app == "" || rules[app] != nil {
			return c, fmt.Errorf("invalid/duplicate app name %q", app)
		}
		rules[app] = map[string]string{}
		for k, v := range m {
			valid := false
			for _, z := range []string{"top_left", "top_right", "bottom_left", "bottom_right", "left_center", "right_center", "top_center", "bottom_center"} {
				if k == z+".up" || k == z+".down" {
					valid = true
					break
				}
			}
			if !valid {
				return c, fmt.Errorf("invalid hotspot %s", k)
			}
			v = strings.ToLower(strings.TrimSpace(v))
			if _, e := parseKeys(v); e != nil {
				return c, e
			}
			rules[app][k] = v
		}
	}
	c.AppBindings = rules
	return c, nil
}
