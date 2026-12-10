//go:build windows

package main

import (
	"log"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var enumMonitors = user32.NewProc("EnumDisplayMonitors")
var getMonitorInfo = user32.NewProc("GetMonitorInfoW")
var monitorFromWindow = user32.NewProc("MonitorFromWindow")
var getWindowRect = user32.NewProc("GetWindowRect")
var getWindowPID = user32.NewProc("GetWindowThreadProcessId")
var openProcess = kernel32.NewProc("OpenProcess")
var queryImage = kernel32.NewProc("QueryFullProcessImageNameW")

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}
type environment struct {
	monitors   []rect
	primary    rect
	hwnd       uintptr
	app        string
	fullscreen bool
}

func readMonitors() ([]rect, rect) {
	var rs []rect
	var primary rect
	monitorMu.Lock()
	defer monitorMu.Unlock()
	monitorData = monitorResult{}
	enumMonitors.Call(0, 0, monitorEnumCB, 0)
	rs, primary = monitorData.rs, monitorData.primary
	if len(rs) == 0 {
		w, h := screen()
		primary = rect{0, 0, w, h}
		rs = []rect{primary}
	}
	return rs, primary
}

type monitorResult struct {
	rs      []rect
	primary rect
}

var monitorMu sync.Mutex
var monitorData monitorResult
var monitorEnumCB = syscall.NewCallback(func(h, dc, r, l uintptr) uintptr {
	d := &monitorData
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	ok, _, _ := getMonitorInfo.Call(h, uintptr(unsafe.Pointer(&mi)))
	if ok != 0 {
		d.rs = append(d.rs, mi.Monitor)
		if mi.Flags&1 != 0 {
			d.primary = mi.Monitor
		}
	}
	return 1
})

func processName(h uintptr) string {
	var pid uint32
	getWindowPID.Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return ""
	}
	p, _, _ := openProcess.Call(0x1000, 0, uintptr(pid))
	if p == 0 {
		return ""
	}
	defer closeHandle.Call(p)
	var buf [32768]uint16
	n := uint32(len(buf))
	ok, _, _ := queryImage.Call(p, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return ""
	}
	return strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:n])))
}
func fullscreen(h uintptr) bool {
	if h == 0 {
		return false
	}
	cl := class(h)
	switch cl {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "TaskSwitcherWnd", "MultitaskingViewFrame", "Windows.Internal.Shell.TabProxyWindow":
		return false
	}
	// Extended frame bounds exclude the invisible resize border of maximized windows.
	var r rect
	hr, _, _ := dwmGetWindowAttribute.Call(h, 9, uintptr(unsafe.Pointer(&r)), unsafe.Sizeof(r))
	if int32(hr) < 0 {
		ok, _, _ := getWindowRect.Call(h, uintptr(unsafe.Pointer(&r)))
		if ok == 0 {
			return false
		}
	}
	mon, _, _ := monitorFromWindow.Call(h, 2)
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	ok, _, _ := getMonitorInfo.Call(mon, uintptr(unsafe.Pointer(&mi)))
	if ok == 0 {
		return false
	}
	// Ordinary maximized titled windows are not fullscreen, even with an auto-hidden taskbar.
	style, _, _ := getWindowLong.Call(h, ^uintptr(15))
	if style&0x00c00000 == 0x00c00000 && style&0x01000000 != 0 {
		return false
	}
	return fullCoverage(r, mi.Monitor)
}
func collectEnvironment(old *environment, refresh bool) *environment {
	h := active()
	e := &environment{hwnd: h, fullscreen: fullscreen(h)}
	if old == nil || refresh {
		e.monitors, e.primary = readMonitors()
	} else {
		e.monitors, e.primary = old.monitors, old.primary
	}
	if old != nil && old.hwnd == h {
		e.app = old.app
	} else {
		e.app = processName(h)
	}
	return e
}
func watchEnvironment(dst *atomic.Pointer[environment], done <-chan struct{}) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	i := 0
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			i++
			dst.Store(collectEnvironment(dst.Load(), i%10 == 0))
		}
	}
}
func blocked(c Config, e *environment) bool {
	if e == nil {
		return false
	}
	if c.PauseFullscreen && e.fullscreen {
		return true
	}
	for _, app := range c.ExcludedApps {
		if strings.EqualFold(strings.TrimSpace(app), e.app) && e.app != "" {
			return true
		}
	}
	return false
}
func logConfig(c Config, path string) {
	log.Printf("MouScroll v%s config=%s flick mode=%s distance=%dpx speed=%dpx/s edge=%.2f%% enabled=%t multi_monitor=%t pause_fullscreen=%t", Version, path, c.FlickMode, c.FlickMinDistance, c.FlickMinSpeed, c.FlickEdgePercent, c.FlickEnabled, c.MultiMonitor, c.PauseFullscreen)
}

func blockedNow(c Config, e *environment) bool {
	if !c.PauseFullscreen && len(c.ExcludedApps) == 0 {
		return false
	}
	h := active()
	if e != nil && e.hwnd == h {
		return blocked(c, e)
	}
	n := &environment{hwnd: h}
	if c.PauseFullscreen {
		n.fullscreen = fullscreen(h)
	}
	if len(c.ExcludedApps) > 0 {
		n.app = processName(h)
	}
	return blocked(c, n)
}
