//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32                = syscall.NewLazyDLL("user32.dll")
	kernel32              = syscall.NewLazyDLL("kernel32.dll")
	setHook               = user32.NewProc("SetWindowsHookExW")
	unhook                = user32.NewProc("UnhookWindowsHookEx")
	nextHook              = user32.NewProc("CallNextHookEx")
	getMessage            = user32.NewProc("GetMessageW")
	translateMessage      = user32.NewProc("TranslateMessage")
	dispatchMessage       = user32.NewProc("DispatchMessageW")
	metrics               = user32.NewProc("GetSystemMetrics")
	sendInput             = user32.NewProc("SendInput")
	foreground            = user32.NewProc("GetForegroundWindow")
	windowText            = user32.NewProc("GetWindowTextW")
	className             = user32.NewProc("GetClassNameW")
	enumWindows           = user32.NewProc("EnumWindows")
	isVisible             = user32.NewProc("IsWindowVisible")
	clipboardSeq          = user32.NewProc("GetClipboardSequenceNumber")
	openClipboard         = user32.NewProc("OpenClipboard")
	closeClipboard        = user32.NewProc("CloseClipboard")
	getClipboard          = user32.NewProc("GetClipboardData")
	globalLock            = kernel32.NewProc("GlobalLock")
	globalUnlock          = kernel32.NewProc("GlobalUnlock")
	globalSize            = kernel32.NewProc("GlobalSize")
	createMutex           = kernel32.NewProc("CreateMutexW")
	closeHandle           = kernel32.NewProc("CloseHandle")
	getModule             = kernel32.NewProc("GetModuleHandleW")
	dpiContext            = user32.NewProc("SetProcessDpiAwarenessContext")
	dpiAware              = user32.NewProc("SetProcessDPIAware")
	messageBox            = user32.NewProc("MessageBoxW")
	isIconic              = user32.NewProc("IsIconic")
	getShellWindow        = user32.NewProc("GetShellWindow")
	windowFromPoint       = user32.NewProc("WindowFromPoint")
	getAncestor           = user32.NewProc("GetAncestor")
	getWindowLong         = user32.NewProc("GetWindowLongPtrW")
	getWindow             = user32.NewProc("GetWindow")
	dwmapi                = syscall.NewLazyDLL("dwmapi.dll")
	dwmGetWindowAttribute = dwmapi.NewProc("DwmGetWindowAttribute")
	shell32               = syscall.NewLazyDLL("shell32.dll")
	knownFolderPath       = shell32.NewProc("SHGetKnownFolderPath")
	ole32                 = syscall.NewLazyDLL("ole32.dll")
	coTaskMemFree         = ole32.NewProc("CoTaskMemFree")
	lstrlen               = kernel32.NewProc("lstrlenW")
	advapi32              = syscall.NewLazyDLL("advapi32.dll")
	regGetValue           = advapi32.NewProc("RegGetValueW")
)

const (
	whMouseLL     = 14
	wmMouseMove   = 0x200
	wmLButtonDown = 0x201
	wmRButtonDown = 0x204
	wmMButtonDown = 0x207
	wmXButtonDown = 0x20B
	wmMouseWheel  = 0x20A
	vkCtrl        = 0x11
	vkAlt         = 0x12
	vkShift       = 0x10
	vkWin         = 0x5B
	vkLeft        = 0x25
	vkRight       = 0x27
	vkTab         = 0x09
	vkEnter       = 0x0D
	vkMute        = 0xAD
)

type mouseInfo struct {
	Pt                     point
	MouseData, Flags, Time uint32
	Extra                  uintptr
}
type msg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	Pt             point
	Private        uint32
}

// MOUSEINPUT is the largest member of the Win32 INPUT union, including alignment.
type mouseInput struct {
	DX, DY                 int32
	MouseData, Flags, Time uint32
	Extra                  uintptr
}
type input struct {
	Type uint32
	Data mouseInput
}
type keyboardInput struct {
	VK, Scan    uint16
	Flags, Time uint32
	Extra       uintptr
}

func wide(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func screen() (int32, int32) {
	w, _, _ := metrics.Call(0)
	h, _, _ := metrics.Call(1)
	return int32(w), int32(h)
}
func extendedKey(k uint16) bool {
	return (k >= 0x21 && k <= 0x2e) || k == vkWin || (k >= 0xad && k <= 0xb3)
}
func hotkey(keys ...uint16) error {
	if len(keys) == 0 {
		return nil
	}
	ins := make([]input, 0, len(keys)*2)
	add := func(v uint16, up bool) {
		var i input
		i.Type = 1
		k := (*keyboardInput)(unsafe.Pointer(&i.Data))
		k.VK = v
		if up {
			k.Flags |= 2
		}
		if extendedKey(v) {
			k.Flags |= 1
		}
		ins = append(ins, i)
	}
	for _, k := range keys {
		add(k, false)
	}
	for i := len(keys) - 1; i >= 0; i-- {
		add(keys[i], true)
	}
	n, _, e := sendInput.Call(uintptr(len(ins)), uintptr(unsafe.Pointer(&ins[0])), unsafe.Sizeof(ins[0]))
	runtime.KeepAlive(ins)
	if n != uintptr(len(ins)) { // Best effort release of any keys partially injected.
		var release []input
		for _, k := range keys {
			var i input
			i.Type = 1
			ki := (*keyboardInput)(unsafe.Pointer(&i.Data))
			ki.VK = k
			ki.Flags = 2
			if extendedKey(k) {
				ki.Flags |= 1
			}
			release = append(release, i)
		}
		sendInput.Call(uintptr(len(release)), uintptr(unsafe.Pointer(&release[0])), unsafe.Sizeof(release[0]))
		runtime.KeepAlive(release)
		return fmt.Errorf("SendInput %d/%d: %v (UIPI may block elevated windows)", n, len(ins), e)
	}
	return nil
}
func title(hwnd uintptr) string {
	var b [1024]uint16
	n, _, _ := windowText.Call(hwnd, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:int(n)])
}
func class(hwnd uintptr) string {
	var b [256]uint16
	n, _, _ := className.Call(hwnd, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b[:int(n)])
}
func active() uintptr { h, _, _ := foreground.Call(); return h }
func isSwitcher(h uintptr) bool {
	if h == 0 {
		return false
	}
	v, _, _ := isVisible.Call(h)
	if v == 0 {
		return false
	}
	t := title(h)
	c := class(h)
	return t == "タスクの切り替え" || strings.EqualFold(t, "Task Switching") || strings.EqualFold(t, "Task Switcher") || c == "TaskSwitcherWnd" || c == "MultitaskingViewFrame"
}

var switcherFound bool
var enumCallback = syscall.NewCallback(func(h, l uintptr) uintptr {
	if isSwitcher(h) {
		switcherFound = true
		return 0
	}
	return 1
})

func taskSwitcher() bool {
	if isSwitcher(active()) {
		return true
	}
	switcherFound = false
	enumWindows.Call(enumCallback, 0)
	return switcherFound
}
func clipboardText() (string, error) {
	ok, _, e := openClipboard.Call(0)
	if ok == 0 {
		return "", e
	}
	defer closeClipboard.Call()
	h, _, _ := getClipboard.Call(13)
	if h == 0 {
		return "", errors.New("clipboard has no Unicode text")
	}
	p, _, e := globalLock.Call(h)
	if p == 0 {
		return "", e
	}
	defer globalUnlock.Call(h)
	size, _, _ := globalSize.Call(h)
	if size < 2 || size > 16*1024*1024 {
		return "", errors.New("invalid or oversized clipboard")
	}
	return syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(p)), int(size/2))), nil
}
func copySelection() (string, error) {
	before, _, _ := clipboardSeq.Call()
	if err := hotkey(vkCtrl, 'C'); err != nil {
		return "", err
	}
	deadline := time.Now().Add(800 * time.Millisecond)
	for time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
		seq, _, _ := clipboardSeq.Call()
		if seq == before {
			continue
		}
		s, e := clipboardText()
		if e == nil && strings.TrimSpace(s) != "" {
			return s, nil
		}
	}
	return "", errors.New("no newly copied text")
}
func hiddenCommand(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return c
}
func launch(name string, args ...string) error {
	c := hiddenCommand(name, args...)
	if e := c.Start(); e != nil {
		return e
	}
	return c.Process.Release()
}
func existing(paths ...string) string {
	for _, p := range paths {
		if p == "" {
			continue
		}
		if i, e := os.Stat(p); e == nil && !i.IsDir() {
			return p
		}
	}
	return ""
}
func edgePath(c Config) string {
	if c.EdgePath != "" {
		return existing(c.EdgePath)
	}
	rel := filepath.Join("Microsoft", "Edge", "Application", "msedge.exe")
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		if base := os.Getenv(env); base != "" {
			if p := existing(filepath.Join(base, rel)); p != "" {
				return p
			}
		}
	}
	p, _ := exec.LookPath("msedge.exe")
	return p
}
func google(c Config, private bool, hwnd uintptr) error {
	s, e := copySelection()
	if e != nil {
		return e
	}
	if active() != hwnd {
		return errors.New("foreground window changed during copy")
	}
	p := edgePath(c)
	if p == "" {
		return errors.New("Microsoft Edge not found; set edge_path in config.json")
	}
	u := "https://www.google.co.jp/search?q=" + url.QueryEscape(s)
	if private {
		return launch(p, "--inprivate", u)
	}
	return launch(p, u)
}
func launchVisible(name string, args ...string) error {
	c := exec.Command(name, args...)
	if e := c.Start(); e != nil {
		return e
	}
	return c.Process.Release()
}
func desktopPath() (string, error) {
	id := syscall.GUID{Data1: 0xb4bfcc3a, Data2: 0xdb2c, Data3: 0x424c, Data4: [8]byte{0xb0, 0x29, 0x7f, 0xe9, 0x9a, 0x87, 0xc6, 0x41}}
	var ptr uintptr
	r, _, _ := knownFolderPath.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&ptr)))
	if int32(r) < 0 || ptr == 0 {
		return "", fmt.Errorf("SHGetKnownFolderPath: 0x%x", uint32(r))
	}
	defer coTaskMemFree.Call(ptr)
	n, _, _ := lstrlen.Call(ptr)
	if n > 32767 {
		return "", errors.New("desktop path too long")
	}
	p := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), int(n)))
	if !directory(p) {
		return "", errors.New("desktop directory unavailable")
	}
	return p, nil
}
func directory(p string) bool {
	if p == "" || !filepath.IsAbs(p) {
		return false
	}
	i, e := os.Stat(p)
	return e == nil && i.IsDir()
}
func explorerPath(h uintptr) (string, error) {
	if h == 0 || active() != h {
		return "", errors.New("Explorer is no longer foreground")
	}
	c := class(h)
	if c == "Progman" || c == "WorkerW" || title(h) == "Program Manager" {
		return desktopPath()
	}
	if c != "CabinetWClass" && c != "ExploreWClass" {
		return "", fmt.Errorf("not File Explorer (class=%s)", c)
	}
	// Ask the active Explorer tab itself for its address, not the window title.
	// This also works for tabs with the same top-level HWND. Ctrl+L focuses
	// the address bar; Escape exits address editing after the copy.
	if err := hotkey(vkCtrl, 'L'); err == nil {
		time.Sleep(45 * time.Millisecond)
		if active() != h {
			return "", errors.New("foreground changed during address capture")
		}
		p, e := copySelection()
		if active() == h {
			_ = hotkey(0x1B)
		} else {
			return "", errors.New("foreground changed during address capture")
		}
		p = strings.Trim(strings.TrimSpace(p), "\"")
		if e == nil && directory(p) {
			return p, nil
		}
	}
	// Fallback: read a unique matching filesystem path from Shell.Application.
	// Do not silently choose another tab if Explorer reports multiple paths.
	script := "[Console]::OutputEncoding=[System.Text.UTF8Encoding]::new($false); $sh=New-Object -ComObject Shell.Application; foreach($w in $sh.Windows()){if([int64]$w.HWND -eq " + strconv.FormatUint(uint64(h), 10) + "){try{$p=$w.Document.Folder.Self.Path;if([IO.Directory]::Exists($p)){[Console]::WriteLine($p)}}catch{}}}"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	b, e := cmd.Output()
	if e == nil {
		var found string
		for _, line := range strings.Split(string(b), "\n") {
			p := strings.TrimSpace(line)
			if !directory(p) {
				continue
			}
			if found != "" && !strings.EqualFold(found, p) {
				return "", errors.New("multiple Explorer tabs; active path unavailable")
			}
			found = p
		}
		if found != "" {
			return found, nil
		}
	}
	if p := title(h); directory(p) {
		return p, nil
	}
	return "", errors.New("Explorer filesystem path unavailable (address bar and Shell fallback failed)")
}
func registryCodePath() string {
	const subkey = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths\Code.exe`
	for _, root := range []uintptr{0x80000001, 0x80000002} {
		for _, view := range []uintptr{0, 0x10000, 0x20000} {
			var b [32768]uint16
			size := uint32(len(b) * 2)
			r, _, _ := regGetValue.Call(root, uintptr(unsafe.Pointer(wide(subkey))), 0, 0x6|view, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&size)))
			if r == 0 {
				if p := existing(strings.Trim(syscall.UTF16ToString(b[:]), "\"")); p != "" {
					return p
				}
			}
		}
	}
	return ""
}
func codePath(c Config) string {
	if c.CodePath != "" {
		return existing(c.CodePath)
	}
	for _, base := range []string{os.Getenv("LOCALAPPDATA"), os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if base == "" {
			continue
		}
		if p := existing(filepath.Join(base, "Programs", "Microsoft VS Code", "Code.exe"), filepath.Join(base, "Microsoft VS Code", "Code.exe")); p != "" {
			return p
		}
	}
	if p := registryCodePath(); p != "" {
		return p
	}
	if p, e := exec.LookPath("code.exe"); e == nil {
		return p
	}
	if p, e := exec.LookPath("code.cmd"); e == nil {
		return existing(filepath.Join(filepath.Dir(p), "..", "Code.exe"))
	}
	return ""
}
func desktopAt(p point) bool {
	// POINT is an eight-byte value on Windows x64. GA_ROOT identifies the
	// shell desktop even when WindowFromPoint returns an icon/list-view child.
	packed := uintptr(uint64(uint32(p.X)) | uint64(uint32(p.Y))<<32)
	h, _, _ := windowFromPoint.Call(packed)
	if h == 0 {
		return false
	}
	root, _, _ := getAncestor.Call(h, 2)
	if root == 0 {
		root = h
	}
	sh, _, _ := getShellWindow.Call()
	cl := class(root)
	return (sh != 0 && root == sh) || cl == "Progman" || cl == "WorkerW"
}
func openFolder(a action, c Config, hwnd uintptr, onDesktop bool) error {
	var p string
	var e error
	if onDesktop {
		p, e = desktopPath()
	} else {
		p, e = explorerPath(hwnd)
	}
	if e != nil {
		return e
	}
	if !onDesktop && active() != hwnd {
		return errors.New("foreground changed before launching folder")
	}
	if a == openCode {
		code := codePath(c)
		if code == "" {
			return errors.New("VS Code executable not found; set code_path in config.json")
		}
		log.Printf("VS Code launch (desktop=%t)", onDesktop)
		return launchVisible(code, p)
	}
	wt, e := exec.LookPath("wt.exe")
	if e != nil {
		return e
	}
	pwsh, e := exec.LookPath("pwsh.exe")
	if e != nil {
		return e
	}
	return launchVisible(wt, "-d", p, pwsh)
}

// A focused desktop or taskbar does not by itself mean all windows are
// hidden. When the shell is foreground, inspect visible non-minimized,
// non-cloaked application windows on this virtual desktop.
var visibleApplication bool
var appEnumCallback = syscall.NewCallback(func(h, l uintptr) uintptr {
	v, _, _ := isVisible.Call(h)
	if v == 0 {
		return 1
	}
	v, _, _ = isIconic.Call(h)
	if v != 0 {
		return 1
	}
	owner, _, _ := getWindow.Call(h, 4)
	if owner != 0 {
		return 1
	}
	ex, _, _ := getWindowLong.Call(h, ^uintptr(19)) // GWL_EXSTYLE = -20
	if ex&(0x80|0x08000000|0x8) != 0 {
		return 1
	} // tool, no-activate, topmost
	c := class(h)
	switch c {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "TaskSwitcherWnd", "MultitaskingViewFrame":
		return 1
	}
	if title(h) == "" {
		return 1
	}
	var cloaked uint32
	hr, _, _ := dwmGetWindowAttribute.Call(h, 14, uintptr(unsafe.Pointer(&cloaked)), 4)
	if int32(hr) >= 0 && cloaked != 0 {
		return 1
	}
	visibleApplication = true
	return 0
})

func observeDesktop() desktopView {
	h := active()
	sh, _, _ := getShellWindow.Call()
	c := ""
	if h != 0 {
		c = class(h)
	}
	if h != 0 && h != sh && c != "Progman" && c != "WorkerW" && c != "Shell_TrayWnd" && c != "Shell_SecondaryTrayWnd" && !isSwitcher(h) {
		iconic, _, _ := isIconic.Call(h)
		if iconic == 0 {
			return viewApps
		}
	}
	visibleApplication = false
	ok, _, _ := enumWindows.Call(appEnumCallback, 0)
	if visibleApplication {
		return viewApps
	}
	if ok != 0 && (h == sh || c == "Progman" || c == "WorkerW" || c == "Shell_TrayWnd" || c == "Shell_SecondaryTrayWnd") {
		return viewDesktop
	}
	return viewUnknown
}
func setDesktop(d *desktopToggle, a action) error {
	target := viewDesktop
	if a == restoreDesktop {
		target = viewApps
	}
	now := time.Now()
	observed := observeDesktop()
	if !d.shouldToggle(target, observed, now) {
		log.Printf("desktop: target=%d observed=%d last=%d; skipped", target, observed, d.last)
		return nil
	}
	if e := hotkey(vkWin, 'D'); e != nil {
		return e
	}
	d.record(target, now)
	log.Printf("desktop: target=%d observed=%d Win+D sent", target, observed)
	return nil
}
func perform(a action, c Config, hwnd uintptr, desktop *desktopToggle, onDesktop bool) error {
	if (a == search || a == privateSearch || ((a == openCode || a == openTerminal) && !onDesktop)) && (hwnd == 0 || active() != hwnd) {
		return errors.New("foreground window changed; action canceled")
	}
	switch a {
	case desktopLeft, desktopRight:
		key := uint16(vkLeft)
		if a == desktopRight {
			key = vkRight
		}
		if err := hotkey(vkCtrl, vkWin, key); err != nil {
			return err
		}
		*desktop = desktopToggle{}
		return nil
	case taskLeft, taskRight:
		if taskSwitcher() {
			if a == taskLeft {
				return hotkey(vkLeft)
			}
			return hotkey(vkRight)
		}
		return hotkey(vkCtrl, vkAlt, vkTab)
	case selectTask:
		if taskSwitcher() {
			return hotkey(vkEnter)
		}
	case showDesktop, restoreDesktop:
		return setDesktop(desktop, a)
	case search:
		return google(c, false, hwnd)
	case privateSearch:
		return google(c, true, hwnd)
	case mute:
		return hotkey(vkMute)
	case altTab:
		return hotkey(vkAlt, vkTab)
	case openCode, openTerminal:
		return openFolder(a, c, hwnd, onDesktop)
	case screenshot:
		return hotkey(vkWin, vkShift, 'S')
	}
	return nil
}

var errRestart = errors.New("restart requested")

func run(c Config, path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if dpiContext.Find() == nil {
		ok, _, _ := dpiContext.Call(^uintptr(3))
		if ok == 0 {
			dpiAware.Call()
		}
	} else {
		dpiAware.Call()
	}
	mutex, _, e := createMutex.Call(0, 0, uintptr(unsafe.Pointer(wide(`Local\MouScroll.Go`))))
	if mutex == 0 {
		return e
	}
	defer closeHandle.Call(mutex)
	if e == syscall.Errno(183) {
		return nil
	}
	logConfig(c, path)
	var current atomic.Pointer[Config]
	current.Store(&c)
	var env atomic.Pointer[environment]
	env.Store(collectEnvironment(nil, true))
	var paused atomic.Bool
	done := make(chan struct{})
	var watchers sync.WaitGroup
	watchers.Add(2)
	defer func() { close(done); watchers.Wait() }()
	go func() { defer watchers.Done(); watchConfig(path, &current, done) }()
	go func() { defer watchers.Done(); watchEnvironment(&env, done) }()
	g := gestures{c: c}
	lastConfig := current.Load()
	var lastMonitor rect
	var wasBlocked bool
	var overrideLast time.Time
	var overrideKey string
	type request struct {
		a         action
		hwnd      uintptr
		at        time.Time
		onDesktop bool
		source    string
		flick     flickInfo
		cfg       *Config
		keys      []uint16
		custom    bool
	}
	// Separate keyboard operations from clipboard/Explorer work. A small
	// fast lane and an age limit prevent stale desktop switches.
	fastQueue := make(chan request, 2)
	searchQueue := make(chan request, 1)
	folderQueue := make(chan request, 1)
	var ioPending atomic.Bool // search and folder address capture share clipboard
	var workers sync.WaitGroup
	workers.Add(3)
	go func() {
		defer workers.Done()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		desktop := desktopToggle{}
		for r := range fastQueue {
			if time.Since(r.at) > 100*time.Millisecond || r.cfg != current.Load() || paused.Load() || blockedNow(*r.cfg, env.Load()) {
				continue
			}
			var err error
			if r.custom {
				if r.hwnd == active() {
					err = hotkey(r.keys...)
				}
			} else {
				err = perform(r.a, *r.cfg, r.hwnd, &desktop, r.onDesktop)
			}
			if r.a == desktopLeft || r.a == desktopRight {
				direction := "left"
				if r.a == desktopRight {
					direction = "right"
				}
				if r.source == "flick" {
					f := r.flick
					log.Printf("switch source=flick mode=%s direction=%s x=%d width=%d distance=%dpx elapsed=%.1fms speed=%.0fpx/s count=%d result=%v", f.mode, direction, f.x, f.width, f.distance, float64(f.elapsed)/float64(time.Millisecond), f.speed, f.count, err)
				} else {
					log.Printf("switch source=%s direction=%s result=%v", r.source, direction, err)
				}
			}
			if err != nil {
				log.Printf("action %d: %v", r.a, err)
			}
		}
	}()
	worker := func(queue <-chan request) {
		defer workers.Done()
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		for r := range queue {
			if time.Since(r.at) <= 250*time.Millisecond && r.cfg == current.Load() && !paused.Load() && !blockedNow(*r.cfg, env.Load()) {
				if err := perform(r.a, *r.cfg, r.hwnd, nil, r.onDesktop); err != nil {
					log.Printf("action %d (desktop=%t): %v", r.a, r.onDesktop, err)
				}
			}
			ioPending.Store(false)
		}
	}
	go worker(searchQueue)
	go worker(folderQueue)
	defer func() { paused.Store(true); close(fastQueue); close(searchQueue); close(folderQueue); workers.Wait() }()
	// The hook never waits for clipboard, disk, process or keyboard work.
	cb := syscall.NewCallback(func(code int32, w, l uintptr) uintptr {
		if code >= 0 && l != 0 {
			m := (*mouseInfo)(unsafe.Pointer(l))
			if m.Flags&1 == 0 {
				cfg := current.Load()
				en := env.Load()
				if cfg != lastConfig {
					g.c = *cfg
					g.motion = nil
					g.edgeLatch = 0
					lastConfig = cfg
					overrideLast = time.Time{}
					overrideKey = ""
				}
				isBlocked := paused.Load() || blocked(*cfg, en)
				if isBlocked || wasBlocked {
					g.motion = nil
					g.edgeLatch = 0
				}
				wasBlocked = isBlocked
				if !isBlocked {
					rs := en.monitors
					if !cfg.MultiMonitor {
						rs = []rect{en.primary}
					}
					mon, ok := monitorAt(rs, m.Pt)
					if ok {
						if mon != lastMonitor {
							g.motion = nil
							g.edgeLatch = 0
							lastMonitor = mon
						}
						p := point{m.Pt.X - mon.Left, m.Pt.Y - mon.Top}
						sw, sh := mon.Right-mon.Left, mon.Bottom-mon.Top
						z := ""
						external := false
						if w != wmMouseMove {
							z = hotspot(p, sw, sh)
							external = externalHotspot(rs, mon, m.Pt, z)
						}
						var a action
						var custom bool
						var keys []uint16
						var customHwnd uintptr
						switch w {
						case wmMouseMove:
							a = g.moveAt(p, sw, sh, time.UnixMilli(int64(m.Time)))
							if (a == desktopLeft && sharedEdge(rs, mon, m.Pt, "left")) || (a == desktopRight && sharedEdge(rs, mon, m.Pt, "right")) {
								a = none
							}
						case wmMouseWheel:
							d := int16(m.MouseData >> 16)
							if d != 0 && z != "" && external {
								now := time.Now()
								a = g.wheel(p, sw, sh, d > 0, now)
								if len(cfg.AppBindings) > 0 {
									customHwnd = active()
									if customHwnd != en.hwnd {
										a = none
									} else if rule, found := appRule(*cfg, en.app, z, d > 0); found {
										a = none
										key := en.app + z + rule
										prev := overrideLast
										previousKey := overrideKey
										overrideLast = now
										overrideKey = key
										if rule != "disabled" && (key != previousKey || prev.IsZero() || now.Sub(prev) >= time.Duration(cfg.TimeIV*float64(time.Second))) {
											keys, _ = parseKeys(rule)
											custom = len(keys) > 0
										}
									}
								}
							} else {
								g.motion = nil
							}
						case wmLButtonDown, wmRButtonDown, wmMButtonDown, wmXButtonDown:
							if external {
								a = g.click(p, sw, sh)
							}
						}
						if a != none || custom {
							r := request{a: a, at: time.Now(), cfg: cfg, custom: custom, keys: keys, hwnd: customHwnd}
							if w == wmMouseMove {
								r.source = "flick"
								r.flick = g.lastFlick
							} else if w == wmMouseWheel {
								r.source = "wheel"
							} else {
								r.source = "click"
							}
							slow := a == search || a == privateSearch || a == openCode || a == openTerminal
							if slow {
								if ioPending.CompareAndSwap(false, true) {
									r.hwnd = active()
									if a == openCode || a == openTerminal {
										sh, _, _ := getShellWindow.Call()
										r.onDesktop = folderOnDesktop(class(r.hwnd), sh != 0 && r.hwnd == sh, desktopAt(m.Pt))
									}
									q := folderQueue
									if a == search || a == privateSearch {
										q = searchQueue
									}
									select {
									case q <- r:
									default:
										ioPending.Store(false)
									}
								}
							} else {
								select {
								case fastQueue <- r:
								default:
								}
							}
						}
					}
				}
			}
		}
		r, _, _ := nextHook.Call(0, uintptr(code), w, l)
		return r
	})
	module, _, _ := getModule.Call(0)
	hook, _, e := setHook.Call(whMouseLL, cb, module, 0)
	if hook == 0 {
		return fmt.Errorf("SetWindowsHookExW: %v", e)
	}
	defer unhook.Call(hook)
	tid, _, _ := kernel32.NewProc("GetCurrentThreadId").Call()
	postThread := user32.NewProc("PostThreadMessageW")
	peek := user32.NewProc("PeekMessageW")
	var m msg
	peek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 0)
	var restartRequested, trayStopping atomic.Bool
	trayDone := make(chan struct{})
	go func() {
		defer close(trayDone)
		runTray(path, &paused, func(restart bool) {
			paused.Store(true)
			restartRequested.Store(restart)
			trayStopping.Store(true)
			postThread.Call(tid, 0x12, 0, 0)
		})
	}()
	for {
		r, _, e := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		switch int32(r) {
		case -1:
			return fmt.Errorf("GetMessageW: %v", e)
		case 0:
			if trayStopping.Load() {
				<-trayDone
			}
			if restartRequested.Load() {
				return errRestart
			}
			return nil
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
func main() {
	if len(os.Args) == 3 && os.Args[1] == "--validate-config" {
		b, e := os.ReadFile(os.Args[2])
		if e == nil {
			_, e = decodeConfig(b)
		}
		if e != nil {
			os.Exit(1)
		}
		return
	}

	exe, e := os.Executable()
	if e != nil {
		return
	}
	dir := filepath.Dir(exe)
	if f, err := os.OpenFile(filepath.Join(dir, "mouscroll.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err == nil {
		defer f.Close()
		log.SetOutput(f)
	} else {
		settingsError("ログファイルを開けませんでした。\n" + err.Error())
		os.Exit(1)
	}
	if len(os.Args) == 3 && os.Args[1] == "--settings" {
		log.Printf("settings: opening %s", os.Args[2])
		if e := runSettings(os.Args[2]); e != nil {
			log.Printf("settings: %v", e)
			settingsError("設定画面: " + e.Error())
		}
		return
	}
	path := configFile(dir)
	c, e := initConfig(path)
	if e == nil {
		for {
			e = run(c, path)
			if e != errRestart {
				break
			}
			log.Print("Restarting gesture runtime")
			next, loadErr := initConfig(path)
			if loadErr != nil {
				log.Printf("restart config rejected: %v", loadErr)
			} else {
				c = next
			}
		}
	}
	if e != nil {
		log.Print(e)
		messageBox.Call(0, uintptr(unsafe.Pointer(wide(e.Error()))), uintptr(unsafe.Pointer(wide("MouScroll"))), 0x10)
		os.Exit(1)
	}
}
