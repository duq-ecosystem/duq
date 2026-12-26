//go:build windows

package host

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	winSMCXScreen        = 0
	winSMCYScreen        = 1
	winSMCMons           = 80
	winWMApp             = 0x8000
	winWMClose           = 0x0010
	winWMDestroy         = 0x0002
	winWMLButtonUp       = 0x0202
	winWMRButtonUp       = 0x0205
	winWMUserTray        = winWMApp + 1
	winNIMAdd            = 0x00000000
	winNIMModify         = 0x00000001
	winNIMDelete         = 0x00000002
	winNIFMessage        = 0x00000001
	winNIFIcon           = 0x00000002
	winNIFTip            = 0x00000004
	winTPMReturnCmd      = 0x0100
	winTPMNonotify       = 0x0080
	winMFString          = 0x00000000
	winSWHide            = 0
	winSWShowNoActivate  = 4
	winGWLExStyle        = ^uintptr(19) // GWL_EXSTYLE (-20)
	winWSEXToolWindow    = 0x00000080
	winHWNDTopMost       = ^uintptr(0)
	winSWPNoMove         = 0x0002
	winSWPNoActivate     = 0x0010
	winIDIApplication    = 32512
	winMenuToggleVisible = 1
	winMenuPushToTalk    = 2
	winMenuToggleMute    = 3
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	shell32              = syscall.NewLazyDLL("shell32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procRegisterClassW   = user32.NewProc("RegisterClassW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procLoadIconW        = user32.NewProc("LoadIconW")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenuW      = user32.NewProc("AppendMenuW")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procGetCursorPos     = user32.NewProc("GetCursorPos")
	procSetForegroundWnd = user32.NewProc("SetForegroundWindow")
	procFindWindowW      = user32.NewProc("FindWindowW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	procGetWindowRect    = user32.NewProc("GetWindowRect")
	procGetWindowLongW   = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongW   = user32.NewProc("SetWindowLongPtrW")
	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

type winWNDCLASSW struct {
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
}

type winPOINT struct {
	x int32
	y int32
}

type winMSG struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      winPOINT
}

type winNOTIFYICONDATAW struct {
	cbSize           uint32
	hwnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
}

type winRECT struct {
	left   int32
	top    int32
	right  int32
	bottom int32
}

type winDesktop struct {
	mu       sync.Mutex
	onAction func(string)
	hwnd     uintptr
	cmd      *exec.Cmd
	dragSX   int
	dragSY   int
	dragWX   int
	dragWY   int
	closed   bool
	done     chan struct{}
}

// OpenWindowsDesktop opens the native Win32 system tray and topmost WebView Duck HUD on Windows.
// Returns nil cleanly in headless / non-interactive sessions or when disabled via DUQ_NODE_HUD=off.
func OpenWindowsDesktop(env func(string) (string, bool), hudURL string, onAction func(string)) HudDesktop {
	if !winDesktopAllowed(env) {
		return nil
	}
	d := &winDesktop{
		onAction: onAction,
		done:     make(chan struct{}),
	}
	ready := make(chan bool, 1)
	go d.runLoop(ready)
	if !<-ready {
		return nil
	}
	d.launchOverlay(env, hudURL)
	return d
}

func winDesktopAllowed(env func(string) (string, bool)) bool {
	if env == nil {
		return false
	}
	if v, _ := env("DUQ_NODE_HUD"); strings.EqualFold(strings.TrimSpace(v), "off") {
		return false
	}
	mons, _, _ := procGetSystemMetrics.Call(winSMCMons)
	return mons > 0
}

func (d *winDesktop) runLoop(ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(d.done)

	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsName, err := syscall.UTF16PtrFromString("DuqHudTrayClass")
	if err != nil {
		ready <- false
		return
	}
	wc := winWNDCLASSW{
		lpfnWndProc:   syscall.NewCallback(d.wndProc),
		hInstance:     hInst,
		lpszClassName: clsName,
	}
	if atom, _, _ := procRegisterClassW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		ready <- false
		return
	}
	hwnd, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(clsName)), uintptr(unsafe.Pointer(clsName)), 0, 0, 0, 0, 0, 0, 0, hInst, 0)
	if hwnd == 0 {
		ready <- false
		return
	}
	d.mu.Lock()
	d.hwnd = hwnd
	d.mu.Unlock()

	d.notifyIcon(winNIMAdd, "Duq — Ready")
	ready <- true

	var msg winMSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	d.notifyIcon(winNIMDelete, "")
}

func (d *winDesktop) wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case winWMUserTray:
		d.handleTrayEvent(hwnd, uint32(lParam))
		return 0
	case winWMClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case winWMDestroy:
		procPostQuitMessage.Call(0)
		return 0
	default:
		ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
		return ret
	}
}

func (d *winDesktop) handleTrayEvent(hwnd uintptr, ev uint32) {
	if ev == winWMLButtonUp {
		d.dispatchAction("toggle_visible")
		return
	}
	if ev != winWMRButtonUp {
		return
	}
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	appendWinMenuItem(menu, winMenuToggleVisible, "Show / Hide Duq")
	appendWinMenuItem(menu, winMenuPushToTalk, "Push to Talk")
	appendWinMenuItem(menu, winMenuToggleMute, "Mute / Unmute Mic")

	var pt winPOINT
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWnd.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, winTPMReturnCmd|winTPMNonotify, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
	switch cmd {
	case winMenuToggleVisible:
		d.dispatchAction("toggle_visible")
	case winMenuPushToTalk:
		d.dispatchAction("push_to_talk")
	case winMenuToggleMute:
		d.dispatchAction("toggle_mute")
	}
}

func appendWinMenuItem(menu, id uintptr, label string) {
	ptr, err := syscall.UTF16PtrFromString(label)
	if err != nil {
		return
	}
	procAppendMenuW.Call(menu, winMFString, id, uintptr(unsafe.Pointer(ptr)))
}

func (d *winDesktop) dispatchAction(action string) {
	if d.onAction != nil {
		d.onAction(action)
	}
}

func (d *winDesktop) notifyIcon(action uint32, tip string) {
	d.mu.Lock()
	hwnd := d.hwnd
	d.mu.Unlock()
	if hwnd == 0 {
		return
	}
	icon, _, _ := procLoadIconW.Call(0, winIDIApplication)
	var nid winNOTIFYICONDATAW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hwnd = hwnd
	nid.uID = 1
	nid.uFlags = winNIFMessage | winNIFIcon | winNIFTip
	nid.uCallbackMessage = winWMUserTray
	nid.hIcon = icon
	if tipUTF16, err := syscall.UTF16FromString(tip); err == nil {
		copy(nid.szTip[:len(nid.szTip)-1], tipUTF16)
	}
	procShellNotifyIconW.Call(uintptr(action), uintptr(unsafe.Pointer(&nid)))
}

func (d *winDesktop) launchOverlay(env func(string) (string, bool), hudURL string) {
	bin := findEdgeBinary(env)
	if bin == "" {
		return
	}
	w, _, _ := procGetSystemMetrics.Call(winSMCXScreen)
	h, _, _ := procGetSystemMetrics.Call(winSMCYScreen)
	profileDir := edgeProfileDir(env)
	args := edgeArgs(hudURL, profileDir, int(w), int(h))
	cmd := exec.Command(bin, args...) //nolint:gosec // Resolved local Edge binary with loopback HUD URL.
	if err := cmd.Start(); err != nil {
		return
	}
	d.mu.Lock()
	d.cmd = cmd
	d.mu.Unlock()
}

func findEdgeBinary(env func(string) (string, bool)) string {
	for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
		base, _ := env(key)
		if strings.TrimSpace(base) == "" {
			continue
		}
		cand := filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	if p, err := exec.LookPath("msedge.exe"); err == nil {
		return p
	}
	return ""
}

func edgeProfileDir(env func(string) (string, bool)) string {
	if env != nil {
		if base, _ := env("LocalAppData"); strings.TrimSpace(base) != "" {
			dir := filepath.Join(base, "duq-node", "hud")
			if err := os.MkdirAll(dir, 0o700); err == nil {
				return dir
			}
		}
	}
	dir, err := os.MkdirTemp("", "duq-node-hud-*")
	if err != nil {
		return ""
	}
	return dir
}

func edgeArgs(hudURL, profileDir string, screenW, screenH int) []string {
	x := 24
	y := 24
	if screenW > 404 {
		x = screenW - 404
	}
	if screenH > 106 {
		y = screenH - 106
	}
	args := []string{
		"--app=" + hudURL,
		"--window-size=380,58",
		"--window-position=" + strconv.Itoa(x) + "," + strconv.Itoa(y),
		"--no-first-run",
	}
	if profileDir != "" {
		args = append(args, "--user-data-dir="+profileDir)
	}
	return args
}

func findHudWindow() uintptr {
	title, err := syscall.UTF16PtrFromString("Duq HUD")
	if err != nil {
		return 0
	}
	hwnd, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(title)))
	if hwnd != 0 {
		ex, _, _ := procGetWindowLongW.Call(hwnd, uintptr(winGWLExStyle))
		procSetWindowLongW.Call(hwnd, uintptr(winGWLExStyle), ex|winWSEXToolWindow)
	}
	return hwnd
}

func (d *winDesktop) SetExpanded(expanded bool) {
	hwnd := findHudWindow()
	if hwnd == 0 {
		return
	}
	h := uintptr(58)
	if expanded {
		h = 460
	}
	sw, _, _ := procGetSystemMetrics.Call(winSMCXScreen)
	sh, _, _ := procGetSystemMetrics.Call(winSMCYScreen)
	if int(sw) > 410 && int(sh) > int(h)+64 {
		x := uintptr(int(sw) - 404)
		y := uintptr(int(sh) - int(h) - 48)
		procSetWindowPos.Call(hwnd, winHWNDTopMost, x, y, 380, h, winSWPNoActivate)
		return
	}
	procSetWindowPos.Call(hwnd, winHWNDTopMost, 0, 0, 380, h, winSWPNoMove|winSWPNoActivate)
}

func (d *winDesktop) SetVisible(visible bool) {
	hwnd := findHudWindow()
	if hwnd == 0 {
		return
	}
	if visible {
		procShowWindow.Call(hwnd, winSWShowNoActivate)
		procSetWindowPos.Call(hwnd, winHWNDTopMost, 0, 0, 0, 0, winSWPNoMove|winSWPNoActivate|0x0001)
		return
	}
	procShowWindow.Call(hwnd, winSWHide)
}

func (d *winDesktop) SetStatus(phase string, muted bool) {
	d.notifyIcon(winNIMModify, statusTooltip(phase, muted))
}

func (d *winDesktop) Drag(start bool, screenX, screenY int) {
	hwnd := findHudWindow()
	if hwnd == 0 {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if start {
		var rc winRECT
		procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		d.dragSX = screenX
		d.dragSY = screenY
		d.dragWX = int(rc.left)
		d.dragWY = int(rc.top)
		return
	}
	nx := max(0, d.dragWX+(screenX-d.dragSX))
	ny := max(0, d.dragWY+(screenY-d.dragSY))
	procSetWindowPos.Call(hwnd, winHWNDTopMost, uintptr(nx), uintptr(ny), 0, 0, 0x0001|winSWPNoActivate)
}

func statusTooltip(phase string, muted bool) string {
	if muted {
		return "Duq — Muted"
	}
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "", "idle":
		return "Duq — Ready"
	case "listening":
		return "Duq — Listening"
	case "thinking":
		return "Duq — Thinking"
	case "speaking":
		return "Duq — Speaking"
	default:
		return "Duq — " + phase
	}
}

func (d *winDesktop) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	hwnd := d.hwnd
	cmd := d.cmd
	d.mu.Unlock()

	if hwnd != 0 {
		procPostMessageW.Call(hwnd, winWMClose, 0, 0)
		<-d.done
	}
	if cmd != nil && cmd.Process != nil {
		if err := cmd.Process.Kill(); err != nil && !strings.Contains(err.Error(), "process already finished") {
			return err
		}
	}
	return nil
}
