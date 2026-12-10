//go:build windows

package main

import (
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var registerClass = user32.NewProc("RegisterClassExW")
var createWindow = user32.NewProc("CreateWindowExW")
var defWindow = user32.NewProc("DefWindowProcW")
var destroyWindow = user32.NewProc("DestroyWindow")
var postQuit = user32.NewProc("PostQuitMessage")
var postMessage = user32.NewProc("PostMessageW")
var registerMessage = user32.NewProc("RegisterWindowMessageW")
var loadIcon = user32.NewProc("LoadIconW")
var createMenu = user32.NewProc("CreatePopupMenu")
var appendMenu = user32.NewProc("AppendMenuW")
var destroyMenu = user32.NewProc("DestroyMenu")
var trackMenu = user32.NewProc("TrackPopupMenu")
var getCursor = user32.NewProc("GetCursorPos")
var setForeground = user32.NewProc("SetForegroundWindow")
var notifyIcon = shell32.NewProc("Shell_NotifyIconW")

type wndClass struct {
	Size, Style                                                        uint32
	Proc                                                               uintptr
	ClsExtra, WndExtra                                                 int32
	Instance, Icon, Cursor, Background, MenuName, ClassName, IconSmall uintptr
}
type notifyData struct {
	Size                uint32
	Hwnd                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	Guid                syscall.GUID
	BalloonIcon         uintptr
}

const trayMsg = 0x8001

func trayIcon(h uintptr, op uintptr, paused bool) bool {
	icon := appIcon()
	n := notifyData{Size: uint32(unsafe.Sizeof(notifyData{})), Hwnd: h, ID: 1, Flags: 7, Callback: trayMsg, Icon: icon}
	tip := "MouScroll"
	if paused {
		tip += "（一時停止中）"
	}
	t, _ := syscall.UTF16FromString(tip)
	copy(n.Tip[:], t)
	r, _, _ := notifyIcon.Call(op, uintptr(unsafe.Pointer(&n)))
	return r != 0
}
func psPath() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}
func appIcon() uintptr {
	module, _, _ := getModule.Call(0)
	icon, _, _ := loadIcon.Call(module, 101)
	if icon == 0 {
		icon, _, _ = loadIcon.Call(0, 32512)
	}
	return icon
}
func showSettings(path string) {
	exe, e := os.Executable()
	if e == nil {
		e = exec.Command(exe, "--settings", path).Run()
	}
	if e != nil {
		log.Printf("settings GUI: %v", e)
		settingsError("設定画面を起動できませんでした。\n" + e.Error())
	}
}
func runTray(path string, paused *atomic.Bool, shutdown func(bool)) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var settingsOpen atomic.Bool
	openSettings := func() {
		if settingsOpen.CompareAndSwap(false, true) {
			go func() { defer settingsOpen.Store(false); showSettings(path) }()
		}
	}
	restartMsg, _, _ := registerMessage.Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	proc := syscall.NewCallback(func(h uintptr, m uint32, w, l uintptr) uintptr {
		if uintptr(m) == restartMsg && restartMsg != 0 {
			trayIcon(h, 0, paused.Load())
			return 0
		}
		switch m {
		case trayMsg:
			switch l & 0xffff {
			case 0x202:
				openSettings()
			case 0x205:
				menu, _, _ := createMenu.Call()
				if menu == 0 {
					return 0
				}
				defer destroyMenu.Call(menu)
				items := []struct {
					id    uintptr
					label string
				}{
					{1, "設定..."},
					{2, "ジェスチャーを一時停止"},
					{0, ""},
					{4, "ログを開く"},
					{5, "インストールフォルダを開く"},
					{0, ""},
					{6, "再起動"},
					{7, "終了"},
				}
				if paused.Load() {
					items[1].label = "ジェスチャーを再開"
				}
				for _, item := range items {
					if item.id == 0 {
						appendMenu.Call(menu, 0x800, 0, 0) // MF_SEPARATOR
					} else {
						appendMenu.Call(menu, 0, item.id, uintptr(unsafe.Pointer(wide(item.label))))
					}
				}
				var p point
				getCursor.Call(uintptr(unsafe.Pointer(&p)))
				setForeground.Call(h)
				id, _, _ := trackMenu.Call(menu, 0x102, uintptr(p.X), uintptr(p.Y), 0, h, 0)
				postMessage.Call(h, 0, 0, 0)
				switch id {
				case 1:
					openSettings()
				case 2:
					paused.Store(!paused.Load())
					trayIcon(h, 1, paused.Load())
				case 4:
					go func() {
						p := filepath.Join(filepath.Dir(path), "mouscroll.log")
						if e := launchVisible("notepad.exe", p); e != nil {
							log.Print(e)
						}
					}()
				case 5:
					go func() {
						if err := launchVisible("explorer.exe", filepath.Dir(path)); err != nil {
							log.Print(err)
							settingsError("フォルダを開けませんでした。\n" + err.Error())
						}
					}()
				case 6, 7:
					if settingsOpen.Load() && id == 6 {
						openSettings()
						return 0
					}
					trayIcon(h, 2, false)
					shutdown(id == 6)
					destroyWindow.Call(h)
				}
				return 0
			}
		case 0x10:
			destroyWindow.Call(h)
			return 0
		case 2:
			trayIcon(h, 2, false)
			postQuit.Call(0)
			return 0
		}
		r, _, _ := defWindow.Call(h, uintptr(m), w, l)
		return r
	})
	module, _, _ := getModule.Call(0)
	name := wide("MouScrollGoTray")
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: proc, Instance: module, Icon: appIcon(), IconSmall: appIcon(), ClassName: uintptr(unsafe.Pointer(name))}
	r, _, e := registerClass.Call(uintptr(unsafe.Pointer(&wc)))
	if r == 0 {
		log.Printf("tray class: %v", e)
		return
	}
	defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(name)), module)
	h, _, e := createWindow.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(wide("MouScroll"))), 0, 0, 0, 0, 0, 0, 0, module, 0)
	if h == 0 {
		log.Printf("tray window: %v", e)
		return
	}
	defer destroyWindow.Call(h)
	if !trayIcon(h, 0, false) {
		log.Print("tray icon creation failed")
	}
	var m msg
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
