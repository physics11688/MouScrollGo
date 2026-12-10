//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	sendMessage   = user32.NewProc("SendMessageW")
	showWindow    = user32.NewProc("ShowWindow")
	updateWindow  = user32.NewProc("UpdateWindow")
	dialogMessage = user32.NewProc("IsDialogMessageW")
	loadCursor    = user32.NewProc("LoadCursorW")
	getDpiSystem  = user32.NewProc("GetDpiForSystem")
	moveFileEx    = kernel32.NewProc("MoveFileExW")
	gdi           = syscall.NewLazyDLL("gdi32.dll")
	createFont    = gdi.NewProc("CreateFontW")
	deleteObject  = gdi.NewProc("DeleteObject")
	getTextLength = user32.NewProc("GetWindowTextLengthW")
	setFocus      = user32.NewProc("SetFocus")
	enableWindow  = user32.NewProc("EnableWindow")
	setWindowText = user32.NewProc("SetWindowTextW")
	createBrush   = gdi.NewProc("CreateSolidBrush")
	setTextColor  = gdi.NewProc("SetTextColor")
	setBkMode     = gdi.NewProc("SetBkMode")
	setTheme      = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")
)

func settingsError(s string) {
	messageBox.Call(0, uintptr(unsafe.Pointer(wide(s))), uintptr(unsafe.Pointer(wide("MouScroll 設定"))), 0x10)
}

type settingField struct {
	key, label, kind, value string
	h                       uintptr
}

func runSettings(path string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// The settings process is independent of the hook and its mutex.
	if dpiContext.Find() == nil {
		r, _, _ := dpiContext.Call(^uintptr(3))
		if r == 0 {
			dpiAware.Call()
		}
	} else {
		dpiAware.Call()
	}
	lock, _, e := createMutex.Call(0, 0, uintptr(unsafe.Pointer(wide(`Local\MouScroll.Go.Settings`))))
	if lock == 0 {
		return e
	}
	defer closeHandle.Call(lock)
	if e == syscall.Errno(183) {
		return nil
	}
	original, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	c, err := decodeConfig(original)
	if err != nil {
		return fmt.Errorf("設定ファイルが不正です: %w", err)
	}
	// Preserve unknown fields and even fields not exposed in the UI.
	raw := map[string]json.RawMessage{}
	if err = json.Unmarshal(bytes.TrimSpace(bytes.TrimPrefix(original, []byte{0xef, 0xbb, 0xbf})), &raw); err != nil {
		return err
	}
	full, _ := json.Marshal(c)
	vals := map[string]json.RawMessage{}
	_ = json.Unmarshal(full, &vals)
	fields := []settingField{
		{key: "flick_enabled", label: "高速移動で仮想デスクトップを切り替える", kind: "check"},
		{key: "multi_monitor", label: "すべてのモニターを使用する", kind: "check"},
		{key: "pause_fullscreen", label: "全画面表示中は操作を停止する", kind: "check"},
		{key: "flick_mode", label: "高速移動の判定方式", kind: "mode"},
		{key: "flick_min_speed", label: "最低移動速度 (px/s)", kind: "number"},
		{key: "flick_min_distance", label: "最低移動距離 (px)", kind: "number"},
		{key: "flick_edge_percent", label: "画面端の判定範囲 (%)", kind: "number"},
		{key: "time_iv", label: "ホイール入力の間隔 (秒)", kind: "number"},
		{key: "pointer_speed", label: "従来方式：移動量 (px)", kind: "number"},
		{key: "cnt_speed", label: "従来方式：判定回数 (0–10)", kind: "number"},
		{key: "edge_path", label: "Edge のパス（空欄で自動検出）", kind: "text"},
		{key: "code_path", label: "VSCode のパス（空欄で自動検出）", kind: "text"},
		{key: "app_bindings", kind: "json"},
		{key: "excluded_apps", kind: "list"},
	}
	for i := range fields {
		f := &fields[i]
		switch f.kind {
		case "text":
			_ = json.Unmarshal(vals[f.key], &f.value)
		case "list":
			f.value = strings.Join(c.ExcludedApps, ", ")
		case "json":
			b, _ := json.MarshalIndent(c.AppBindings, "", "  ")
			f.value = strings.ReplaceAll(string(b), "\n", "\r\n")
		default:
			f.value = string(vals[f.key])
		}
	}
	dpi := uintptr(96)
	if getDpiSystem.Find() == nil {
		if d, _, _ := getDpiSystem.Call(); d > 0 {
			dpi = d
		}
	}
	scale := func(n int) uintptr { return uintptr(n * int(dpi) / 96) }
	module, _, _ := getModule.Call(0)
	font, _, _ := createFont.Call(uintptr(-int32(16*int(dpi)/96)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Yu Gothic UI"))))
	if font != 0 {
		defer deleteObject.Call(font)
	}
	headingFont, _, _ := createFont.Call(uintptr(-int32(25*int(dpi)/96)), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Yu Gothic UI"))))
	if headingFont != 0 {
		defer deleteObject.Call(headingFont)
	}
	smallFont, _, _ := createFont.Call(uintptr(-int32(13*int(dpi)/96)), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Yu Gothic UI"))))
	if smallFont != 0 {
		defer deleteObject.Call(smallFont)
	}
	// COLORREF is 0x00BBGGRR. Native controls keep their system colors.
	bg, _, _ := createBrush.Call(0x00faf8f5)
	if bg != 0 {
		defer deleteObject.Call(bg)
	}
	colors := map[uintptr]uintptr{}
	var h uintptr
	var pages [4][]uintptr
	var nav [4]uintptr
	var page = 0
	var switchPage func(int)
	var refreshMode func()
	var editBinding func(bool) error
	var info uintptr
	fail := func(err error) {
		messageBox.Call(h, uintptr(unsafe.Pointer(wide("設定を保存できませんでした。\n"+err.Error()))), uintptr(unsafe.Pointer(wide("MouScroll 設定"))), 0x10)
	}
	read := func(h uintptr) (string, error) {
		n, _, _ := getTextLength.Call(h)
		if n > 2*1024*1024 {
			return "", fmt.Errorf("入力が長すぎます")
		}
		buf := make([]uint16, n+1)
		windowText.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
		return syscall.UTF16ToString(buf), nil
	}
	save := func() error {
		now, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(now, original) {
			return fmt.Errorf("設定ファイルが外部で変更されました。設定画面を開き直してください。")
		}
		for _, f := range fields {
			var b []byte
			switch f.kind {
			case "check":
				r, _, _ := sendMessage.Call(f.h, 0xf0, 0, 0)
				b, _ = json.Marshal(r == 1)
			case "mode":
				r, _, _ := sendMessage.Call(f.h, 0x147, 0, 0)
				mode := "timed"
				if r == 1 {
					mode = "legacy"
				}
				b, _ = json.Marshal(mode)
			default:
				v, e := read(f.h)
				if e != nil {
					return e
				}
				switch f.kind {
				case "number":
					b = []byte(strings.TrimSpace(v))
					if !json.Valid(b) || len(b) == 0 || (b[0] != '-' && (b[0] < '0' || b[0] > '9')) {
						return fmt.Errorf("%s：数値を入力してください。", f.label)
					}
				case "json":
					b = []byte(strings.TrimSpace(v))
					if !json.Valid(b) || len(b) == 0 || b[0] != '{' {
						return fmt.Errorf("アプリ別割り当て：JSONオブジェクトを入力してください。")
					}
				case "list":
					list := []string{}
					for _, s := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == '\r' || r == '\n' }) {
						if s = strings.TrimSpace(s); s != "" {
							list = append(list, s)
						}
					}
					b, _ = json.Marshal(list)
				default:
					b, _ = json.Marshal(v)
				}
			}
			raw[f.key] = json.RawMessage(b)
		}
		data, e := json.MarshalIndent(raw, "", "  ")
		if e != nil {
			return e
		}
		if _, e = decodeConfig(data); e != nil {
			return fmt.Errorf("数値の範囲・キーの割り当てを確認してください。\n%w", e)
		}
		temp, e := os.CreateTemp(filepath.Dir(path), ".mouscroll-*.tmp")
		if e != nil {
			return e
		}
		name := temp.Name()
		defer os.Remove(name)
		if _, e = temp.Write(append(data, '\n')); e != nil {
			temp.Close()
			return e
		}
		if e = temp.Sync(); e != nil {
			temp.Close()
			return e
		}
		if e = temp.Close(); e != nil {
			return e
		}
		now, e = os.ReadFile(path)
		if e != nil {
			return e
		}
		if !bytes.Equal(now, original) {
			return fmt.Errorf("設定ファイルが外部で変更されました。開き直してください。")
		}
		r, _, e2 := moveFileEx.Call(uintptr(unsafe.Pointer(wide(name))), uintptr(unsafe.Pointer(wide(path))), 9)
		if r == 0 {
			return e2
		}
		original = append(data, '\n')
		return nil
	}
	proc := syscall.NewCallback(func(hwnd uintptr, m uint32, w, l uintptr) uintptr {
		switch m {
		case 0x138: // WM_CTLCOLORSTATIC
			setTextColor.Call(w, 0x003a2c1e)
			if color, ok := colors[l]; ok {
				setTextColor.Call(w, color)
			}
			setBkMode.Call(w, 1)
			if bg != 0 {
				return bg
			}
		case 0x111:
			switch w & 0xffff {
			case 1:
				if err := save(); err != nil {
					fail(err)
				} else {
					destroyWindow.Call(hwnd)
				}
				return 0
			case 2:
				destroyWindow.Call(hwnd)
				return 0
			case 3: // Apply without closing
				if err := save(); err != nil {
					fail(err)
				} else {
					setWindowText.Call(info, uintptr(unsafe.Pointer(wide("保存しました。約0.5秒で反映されます。"))))
				}
				return 0
			case 10, 11, 12, 13:
				if switchPage != nil {
					switchPage(int(w&0xffff) - 10)
				}
				return 0
			case 103:
				if w>>16 == 1 && refreshMode != nil {
					refreshMode()
				}
				return 0
			case 210, 211:
				if editBinding != nil {
					if e := editBinding(w&0xffff == 211); e != nil {
						fail(e)
					}
				}
				return 0
			case 220:
				if err := launchVisible("explorer.exe", filepath.Dir(path)); err != nil {
					fail(err)
				}
				return 0
			}
		case 0x10:
			destroyWindow.Call(hwnd)
			return 0
		case 2:
			postQuit.Call(0)
			return 0
		}
		r, _, _ := defWindow.Call(hwnd, uintptr(m), w, l)
		return r
	})
	cn := wide("MouScrollNativeSettings")
	cursor, _, _ := loadCursor.Call(0, 32512)
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Proc: proc, Instance: module, Icon: appIcon(), IconSmall: appIcon(), Cursor: cursor, Background: bg, ClassName: uintptr(unsafe.Pointer(cn))}
	r, _, e := registerClass.Call(uintptr(unsafe.Pointer(&wc)))
	if r == 0 {
		return e
	}
	defer user32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(cn)), module)
	// Fixed layout in logical units; maximize is deliberately disabled.
	h, _, e = createWindow.Call(0, uintptr(unsafe.Pointer(cn)), uintptr(unsafe.Pointer(wide("MouScroll の設定"))), 0x00ca0000, 0x80000000, 0x80000000, scale(800), scale(600), 0, 0, module, 0)
	if h == 0 {
		return e
	}
	defer destroyWindow.Call(h)
	const child = 0x50000000
	const tab = 0x00010000
	var controlErr error
	control := func(class, text string, style, ex uintptr, x, y, w, hh int, id uintptr) uintptr {
		ch, _, e := createWindow.Call(ex, uintptr(unsafe.Pointer(wide(class))), uintptr(unsafe.Pointer(wide(text))), child|style, scale(x), scale(y), scale(w), scale(hh), h, id, module, 0)
		if ch == 0 {
			controlErr = fmt.Errorf("%s: %w", class, e)
			return 0
		}
		if font != 0 {
			sendMessage.Call(ch, 0x30, font, 1)
		}
		return ch
	}
	// Navigation and content are kept separate. The controls on inactive pages
	// remain alive so changes are not lost when switching sections.
	group := -1
	makeControl := func(class, text string, style, ex uintptr, x, y, w, hh int, id uintptr) uintptr {
		ch := control(class, text, style, ex, x, y, w, hh, id)
		if group >= 0 {
			pages[group] = append(pages[group], ch)
		}
		if class == "BUTTON" && setTheme.Find() == nil {
			setTheme.Call(ch, uintptr(unsafe.Pointer(wide("Explorer"))), 0)
		}
		return ch
	}
	label := func(t string, x, y, w, hh int, kind string) uintptr {
		ch := makeControl("STATIC", t, 0, 0, x, y, w, hh, 0)
		if kind == "title" {
			sendMessage.Call(ch, 0x30, headingFont, 1)
			colors[ch] = 0x00a85b14
		}
		if kind == "hint" {
			sendMessage.Call(ch, 0x30, smallFont, 1)
			colors[ch] = 0x00756a60
		}
		return ch
	}
	button := func(t string, x, y, w, hh int, id uintptr) uintptr {
		return makeControl("BUTTON", t, tab, 0, x, y, w, hh, id)
	}
	title := func(t, sub string) { label(t, 205, 24, 550, 36, "title"); label(sub, 205, 65, 550, 40, "hint") }
	label("MouScroll", 20, 24, 176, 35, "title")
	label("マウス操作設定", 20, 65, 170, 25, "hint")
	navNames := []string{"基本設定", "高速移動の感度", "アプリ別操作", "詳細・ファイル"}
	for i, n := range navNames {
		nav[i] = button(n, 18, 112+i*48, 168, 39, uintptr(10+i))
	}
	label("VERSION "+Version, 22, 435, 160, 22, "hint")
	label("保存後、自動反映", 22, 458, 160, 24, "hint")
	checkbox := func(i, x, y int, t, help string) {
		f := &fields[i]
		f.h = makeControl("BUTTON", t, tab|3, 0, x, y, 535, 28, uintptr(100+i))
		if f.value == "true" {
			sendMessage.Call(f.h, 0xf1, 1, 0)
		}
		label(help, x+22, y+30, 510, 38, "hint")
	}
	number := func(i, y int, t, help string) {
		f := &fields[i]
		label(t, 205, y, 370, 24, "")
		f.h = makeControl("EDIT", f.value, tab|0x80, 0x200, 595, y-2, 150, 28, uintptr(100+i))
		label(help, 205, y+25, 535, 36, "hint")
	}
	group = 0
	title("基本設定", "普段の操作に関係する項目だけをまとめました。")
	checkbox(0, 205, 116, "高速移動で仮想デスクトップを切り替える", "画面の左右へ勢いよくマウスを動かしたときに切り替えます。")
	checkbox(1, 205, 195, "すべてのモニターを使用する", "オフにするとメイン画面だけが対象になります。")
	checkbox(2, 205, 274, "全画面表示中は操作を停止する", "ゲームや動画の全画面表示中の誤操作を防止します。")
	number(7, 360, "ホイールの入力間隔（秒）", "小さいほど連続操作に反応します。検索などは別途連続入力を抑制します。")
	group = 1
	title("高速移動の感度", "値が大きいほど発動しにくくなります（画面端の範囲は逆）。")
	label("判定方式", 205, 112, 150, 24, "")
	fields[3].h = makeControl("COMBOBOX", "", tab|3|0x200000, 0, 340, 109, 405, 110, 103)
	for _, v := range []string{"速度・距離（通常）", "イベント数（Python互換）"} {
		sendMessage.Call(fields[3].h, 0x143, 0, uintptr(unsafe.Pointer(wide(v))))
	}
	idx := uintptr(0)
	if c.FlickMode == "legacy" {
		idx = 1
	}
	sendMessage.Call(fields[3].h, 0x14e, idx, 0)
	number(4, 155, "最低移動速度（px/s）", "大きいほど速く動かす必要があります。推奨の初期値：9500。")
	number(5, 215, "最低移動距離（px）", "大きいほど長く動かす必要があります。初期値：180。")
	number(6, 275, "左右の発動領域（%）", "画面幅に対する割合。2.5%なら1920px幅で左右48pxずつ。")
	number(8, 335, "1イベントの移動量（px）", "Python互換方式の閾値。通常方式でも距離の下限計算に使います。")
	number(9, 395, "必要なイベント数の閾値（0～10）", "Python互換方式ではこの値を超える回数が必要。通常方式の距離にも影響。")
	refreshMode = func() {
		r, _, _ := sendMessage.Call(fields[3].h, 0x147, 0, 0)
		en := uintptr(1)
		if r == 1 {
			en = 0
		}
		enableWindow.Call(fields[4].h, en)
		enableWindow.Call(fields[5].h, en)
	}
	refreshMode()
	group = 2
	title("アプリ別操作", "実行ファイル名と操作位置、キーを指定して割り当てを追加できます。")
	label("アプリ名（* は共通）", 205, 110, 270, 22, "")
	app := makeControl("EDIT", "msedge.exe", tab|0x80, 0x200, 205, 134, 235, 28, 201)
	label("画面上の位置・ホイール方向", 455, 110, 285, 22, "")
	zone := makeControl("COMBOBOX", "", tab|3|0x200000, 0, 455, 133, 290, 230, 202)
	zoneKeys := []string{}
	zoneJP := []string{"左上", "右上", "左下", "右下", "左中央", "右中央", "上中央", "下中央"}
	for i, k := range []string{"top_left", "top_right", "bottom_left", "bottom_right", "left_center", "right_center", "top_center", "bottom_center"} {
		for j, d := range []string{"up", "down"} {
			zoneKeys = append(zoneKeys, k+"."+d)
			suffix := []string{"上スクロール", "下スクロール"}[j]
			sendMessage.Call(zone, 0x143, 0, uintptr(unsafe.Pointer(wide(zoneJP[i]+" / "+suffix))))
		}
	}
	sendMessage.Call(zone, 0x14e, 0, 0)
	label("ショートカット（例：ctrl+tab、win+v、disabled）", 205, 172, 540, 23, "")
	shortcut := makeControl("EDIT", "ctrl+tab", tab|0x80, 0x200, 205, 196, 250, 28, 203)
	button("追加・更新", 465, 194, 135, 32, 210)
	button("割り当てを削除", 610, 194, 135, 32, 211)
	label("登録済みの割り当て（JSON・直接編集も可能）", 205, 244, 540, 24, "")
	fields[12].h = makeControl("EDIT", fields[12].value, tab|4|0x40|0x1000|0x200000|0x100000|0x80, 0x200, 205, 269, 540, 125, 112)
	label("除外アプリ（実行ファイル名をカンマ・改行で区切る）", 205, 404, 540, 24, "")
	fields[13].h = makeControl("EDIT", fields[13].value, tab|4|0x40|0x1000|0x200000, 0x200, 205, 429, 540, 48, 113)
	editBinding = func(remove bool) error {
		a, e := read(app)
		if e != nil {
			return e
		}
		k, _, _ := sendMessage.Call(zone, 0x147, 0, 0)
		if k >= uintptr(len(zoneKeys)) {
			return fmt.Errorf("操作位置を選択してください")
		}
		v, e := read(shortcut)
		if e != nil {
			return e
		}
		j, e := read(fields[12].h)
		if e != nil {
			return e
		}
		out, e := changeBinding(j, a, zoneKeys[k], v, remove)
		if e != nil {
			return e
		}
		sendMessage.Call(fields[12].h, 0x000c, 0, uintptr(unsafe.Pointer(wide(strings.ReplaceAll(out, "\n", "\r\n")))))
		return nil
	}
	group = 3
	title("詳細・ファイル", "アプリのパス指定や、設定ファイルの確認ができます。")
	for i, y := range []int{116, 205} {
		f := &fields[10+i]
		label(f.label, 205, y, 540, 24, "")
		f.h = makeControl("EDIT", f.value, tab|0x80, 0x200, 205, y+28, 540, 29, uintptr(110+i))
		label("通常は空欄のままで問題ありません。", 205, y+60, 540, 24, "hint")
	}
	label("現在使用中の設定ファイル", 205, 310, 540, 24, "")
	makeControl("EDIT", path, tab|0x800|0x80, 0x200, 205, 338, 540, 28, 0)
	button("インストールフォルダを開く", 205, 380, 200, 34, 220)
	label("設定ファイルを保存すると通常0.5秒程度で反映されます。", 205, 431, 540, 35, "hint")
	group = -1
	info = label("変更は保存するまで反映されません。", 20, 507, 435, 32, "hint")
	button("適用", 465, 500, 85, 35, 3)
	button("保存して閉じる", 559, 500, 115, 35, 1)
	button("キャンセル", 684, 500, 90, 35, 2)
	switchPage = func(n int) {
		page = n
		for i, controls := range pages {
			for _, ch := range controls {
				cmd := uintptr(0)
				if i == page {
					cmd = 5
				}
				showWindow.Call(ch, cmd)
			}
			t := navNames[i]
			if i == page {
				t = "●  " + t
			}
			setWindowText.Call(nav[i], uintptr(unsafe.Pointer(wide(t))))
		}
		setFocus.Call(nav[page])
	}
	switchPage(0)
	if controlErr != nil {
		return controlErr
	}
	showWindow.Call(h, 5)
	updateWindow.Call(h)
	setForeground.Call(h)
	setFocus.Call(nav[0])
	var m msg
	for {
		r, _, e := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) == -1 {
			return e
		}
		if r == 0 {
			return nil
		}
		handled, _, _ := dialogMessage.Call(h, uintptr(unsafe.Pointer(&m)))
		if handled == 0 {
			translateMessage.Call(uintptr(unsafe.Pointer(&m)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}
}
