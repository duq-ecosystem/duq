//go:build windows

package host

import (
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	winSMCMons           = 80
	winSPIWorkArea       = 0x0030
	winWMApp             = 0x8000
	winWMClose           = 0x0010
	winWMDestroy         = 0x0002
	winWMEraseBkgnd      = 0x0014
	winWMNCCalcSize      = 0x0083
	winWMLButtonUp       = 0x0202
	winWMRButtonUp       = 0x0205
	winWMUserTray        = winWMApp + 1
	winWMHudCmd          = winWMApp + 2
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
	winSWShow            = 5
	winSWShowNoActivate  = 4
	winGWLExStyle        = ^uintptr(19) // GWL_EXSTYLE (-20)
	winWSPopup           = 0x80000000
	winWSClipSiblings    = 0x04000000
	winWSClipChildren    = 0x02000000
	winWSEXTopMost       = 0x00000008
	winWSEXTransparent   = 0x00000020
	winWSEXToolWindow    = 0x00000080
	winWSEXLayered       = 0x00080000
	winWSEXNoActivate    = 0x08000000
	winLWAAlpha          = 0x00000002
	winBorderYellowBGR   = 0x0015CCFA
	winBorderAlpha       = 230
	winHWNDTopMost       = ^uintptr(0)
	winSWPNoSize         = 0x0001
	winSWPNoMove         = 0x0002
	winSWPNoActivate     = 0x0010
	winSWPFrameChanged   = 0x0020
	winIDCArrow          = 32512
	winIDIApplication    = 32512
	winDWMBlurEnable     = 0x00000001
	winDWMBlurRegion     = 0x00000002
	winDWMWABorderColor  = 34
	winDWMColorNone      = 0xFFFFFFFE
	winPNGIconVersion    = 0x00030000
	winMenuToggleVisible = 1
	winMenuPushToTalk    = 2
	winMenuToggleMute    = 3
	hudCmdLayout         = 1
	hudCmdShow           = 3
	hudCmdHide           = 4
	hudCmdStatus         = 5
	hudCmdDragStart      = 6
	hudCmdDragMove       = 7
)

type win32Procs struct {
	getSystemMetrics *syscall.LazyProc
	systemParamsInfo *syscall.LazyProc
	setDPIAwareness  *syscall.LazyProc
	getDPIForWindow  *syscall.LazyProc
	registerClassW   *syscall.LazyProc
	createWindowExW  *syscall.LazyProc
	defWindowProcW   *syscall.LazyProc
	destroyWindow    *syscall.LazyProc
	postQuitMessage  *syscall.LazyProc
	postMessageW     *syscall.LazyProc
	getMessageW      *syscall.LazyProc
	translateMessage *syscall.LazyProc
	dispatchMessageW *syscall.LazyProc
	loadIconW        *syscall.LazyProc
	loadCursorW      *syscall.LazyProc
	createIconFromRs *syscall.LazyProc
	destroyIcon      *syscall.LazyProc
	createPopupMenu  *syscall.LazyProc
	appendMenuW      *syscall.LazyProc
	trackPopupMenu   *syscall.LazyProc
	destroyMenu      *syscall.LazyProc
	getCursorPos     *syscall.LazyProc
	setForegroundWnd *syscall.LazyProc
	findWindowExW    *syscall.LazyProc
	showWindow       *syscall.LazyProc
	setWindowPos     *syscall.LazyProc
	getWindowRect    *syscall.LazyProc
	getClientRect    *syscall.LazyProc
	getWindowLongW   *syscall.LazyProc
	setWindowLongW   *syscall.LazyProc
	setLayeredAttrs  *syscall.LazyProc
	shellNotifyIconW *syscall.LazyProc
	getModuleHandleW *syscall.LazyProc
	setEnvVarW       *syscall.LazyProc
	coInitializeEx   *syscall.LazyProc
	coUninitialize   *syscall.LazyProc
	dwmBlurBehind    *syscall.LazyProc
	dwmSetAttr       *syscall.LazyProc
	createRectRgn    *syscall.LazyProc
	createBrush      *syscall.LazyProc
	deleteObject     *syscall.LazyProc
	regOpenKeyExW    *syscall.LazyProc
	regQueryValueEx  *syscall.LazyProc
	regCloseKey      *syscall.LazyProc
}

func loadWin32Procs() *win32Procs {
	user32 := syscall.NewLazyDLL("user32.dll")
	shell32 := syscall.NewLazyDLL("shell32.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	ole32 := syscall.NewLazyDLL("ole32.dll")
	dwmapi := syscall.NewLazyDLL("dwmapi.dll")
	gdi32 := syscall.NewLazyDLL("gdi32.dll")
	advapi32 := syscall.NewLazyDLL("advapi32.dll")
	return &win32Procs{
		getSystemMetrics: user32.NewProc("GetSystemMetrics"),
		systemParamsInfo: user32.NewProc("SystemParametersInfoW"),
		setDPIAwareness:  user32.NewProc("SetProcessDpiAwarenessContext"),
		getDPIForWindow:  user32.NewProc("GetDpiForWindow"),
		registerClassW:   user32.NewProc("RegisterClassW"),
		createWindowExW:  user32.NewProc("CreateWindowExW"),
		defWindowProcW:   user32.NewProc("DefWindowProcW"),
		destroyWindow:    user32.NewProc("DestroyWindow"),
		postQuitMessage:  user32.NewProc("PostQuitMessage"),
		postMessageW:     user32.NewProc("PostMessageW"),
		getMessageW:      user32.NewProc("GetMessageW"),
		translateMessage: user32.NewProc("TranslateMessage"),
		dispatchMessageW: user32.NewProc("DispatchMessageW"),
		loadIconW:        user32.NewProc("LoadIconW"),
		loadCursorW:      user32.NewProc("LoadCursorW"),
		createIconFromRs: user32.NewProc("CreateIconFromResourceEx"),
		destroyIcon:      user32.NewProc("DestroyIcon"),
		createPopupMenu:  user32.NewProc("CreatePopupMenu"),
		appendMenuW:      user32.NewProc("AppendMenuW"),
		trackPopupMenu:   user32.NewProc("TrackPopupMenu"),
		destroyMenu:      user32.NewProc("DestroyMenu"),
		getCursorPos:     user32.NewProc("GetCursorPos"),
		setForegroundWnd: user32.NewProc("SetForegroundWindow"),
		findWindowExW:    user32.NewProc("FindWindowExW"),
		showWindow:       user32.NewProc("ShowWindow"),
		setWindowPos:     user32.NewProc("SetWindowPos"),
		getWindowRect:    user32.NewProc("GetWindowRect"),
		getClientRect:    user32.NewProc("GetClientRect"),
		getWindowLongW:   user32.NewProc("GetWindowLongPtrW"),
		setWindowLongW:   user32.NewProc("SetWindowLongPtrW"),
		setLayeredAttrs:  user32.NewProc("SetLayeredWindowAttributes"),
		shellNotifyIconW: shell32.NewProc("Shell_NotifyIconW"),
		getModuleHandleW: kernel32.NewProc("GetModuleHandleW"),
		setEnvVarW:       kernel32.NewProc("SetEnvironmentVariableW"),
		coInitializeEx:   ole32.NewProc("CoInitializeEx"),
		coUninitialize:   ole32.NewProc("CoUninitialize"),
		dwmBlurBehind:    dwmapi.NewProc("DwmEnableBlurBehindWindow"),
		dwmSetAttr:       dwmapi.NewProc("DwmSetWindowAttribute"),
		createRectRgn:    gdi32.NewProc("CreateRectRgn"),
		createBrush:      gdi32.NewProc("CreateSolidBrush"),
		deleteObject:     gdi32.NewProc("DeleteObject"),
		regOpenKeyExW:    advapi32.NewProc("RegOpenKeyExW"),
		regQueryValueEx:  advapi32.NewProc("RegQueryValueExW"),
		regCloseKey:      advapi32.NewProc("RegCloseKey"),
	}
}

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

type winDWMBlurBehind struct {
	dwFlags                uint32
	fEnable                int32
	hRgnBlur               uintptr
	fTransitionOnMaximized int32
}

type winDesktop struct {
	mu          sync.Mutex
	w32         *win32Procs
	onAction    func(string)
	hwnd        uintptr
	borders     [4]uintptr
	borderBrush uintptr
	wv2         *wv2Host
	iconActive  uintptr
	iconMuted   uintptr
	phase       string
	muted       bool
	visible     bool
	expanded    bool
	acting      bool
	dragSX      int
	dragSY      int
	dragWX      int
	dragWY      int
	closed      bool
	done        chan struct{}
}

func winCall(proc *syscall.LazyProc, args ...uintptr) uintptr {
	r, _, errno := proc.Call(args...)
	if errno != nil {
		return r
	}
	return r
}

// OpenWindowsDesktop opens the native Win32 system tray and frameless translucent WebView2 Duck HUD on Windows.
// Returns nil cleanly in headless / non-interactive sessions or when disabled via DUQ_NODE_HUD=off.
func OpenWindowsDesktop(env func(string) (string, bool), hudURL string, onAction func(string)) HudDesktop {
	if !winDesktopAllowed(env) {
		return nil
	}
	w32 := loadWin32Procs()
	if winCall(w32.getSystemMetrics, winSMCMons) == 0 {
		return nil
	}
	closeLegacyEdgeHud(w32)
	d := &winDesktop{w32: w32, onAction: onAction, visible: true, done: make(chan struct{})}
	ready := make(chan bool, 1)
	go d.runLoop(env, hudURL, ready)
	if !<-ready {
		return nil
	}
	return d
}

func winDesktopAllowed(env func(string) (string, bool)) bool {
	if env == nil {
		return false
	}
	if v, _ := env("DUQ_NODE_HUD"); strings.EqualFold(strings.TrimSpace(v), "off") {
		return false
	}
	return true
}

func closeLegacyEdgeHud(w32 *win32Procs) {
	cls, err := syscall.UTF16PtrFromString("Chrome_WidgetWin_1")
	if err != nil {
		return
	}
	title, err := syscall.UTF16PtrFromString("Duq HUD")
	if err != nil {
		return
	}
	if old := winCall(w32.findWindowExW, 0, 0, uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(title))); old != 0 { //nolint:gosec // Win32 API string pointers.
		winCall(w32.postMessageW, old, winWMClose, 0, 0)
	}
}

func (d *winDesktop) runLoop(env func(string) (string, bool), hudURL string, ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(d.done)

	initWindowsUIThread(d.w32)
	defer winCall(d.w32.coUninitialize)

	hwnd := d.createOverlayWindow()
	if hwnd == 0 {
		ready <- false
		return
	}
	d.createBorderWindows(hwnd)
	d.mu.Lock()
	d.hwnd = hwnd
	d.iconActive = createTrayIconFromPNG(d.w32, trayDuckPNG(false))
	d.iconMuted = createTrayIconFromPNG(d.w32, trayDuckPNG(true))
	d.mu.Unlock()

	d.notifyIcon(winNIMAdd, "Duq — Ready", false)
	ready <- true

	winCall(d.w32.showWindow, hwnd, winSWShowNoActivate)
	d.wv2 = startWebView2(hwnd, d.w32, env, hudURL)

	var msg winMSG
	for int32(winCall(d.w32.getMessageW, uintptr(unsafe.Pointer(&msg)), 0, 0, 0)&0xFFFFFFFF) > 0 { //nolint:gosec // Win32 message struct pointer.
		winCall(d.w32.translateMessage, uintptr(unsafe.Pointer(&msg))) //nolint:gosec // Win32 message struct pointer.
		winCall(d.w32.dispatchMessageW, uintptr(unsafe.Pointer(&msg))) //nolint:gosec // Win32 message struct pointer.
	}
	d.cleanupResources()
}

func initWindowsUIThread(w32 *win32Procs) {
	if w32.setDPIAwareness.Find() == nil {
		winCall(w32.setDPIAwareness, ^uintptr(3)) // PER_MONITOR_AWARE_V2
	}
	winCall(w32.coInitializeEx, 0, 2) // COINIT_APARTMENTTHREADED
	if k, err := syscall.UTF16PtrFromString("WEBVIEW2_DEFAULT_BACKGROUND_COLOR"); err == nil {
		if v, err := syscall.UTF16PtrFromString("00000000"); err == nil {
			winCall(w32.setEnvVarW, uintptr(unsafe.Pointer(k)), uintptr(unsafe.Pointer(v))) //nolint:gosec // Win32 API string pointers.
		}
	}
}

func (d *winDesktop) createOverlayWindow() uintptr {
	hInst := winCall(d.w32.getModuleHandleW, 0)
	clsName, err := syscall.UTF16PtrFromString("DuqHudOverlayClass")
	if err != nil {
		return 0
	}
	title, err := syscall.UTF16PtrFromString("Duq HUD")
	if err != nil {
		return 0
	}
	wc := winWNDCLASSW{
		lpfnWndProc:   syscall.NewCallback(d.wndProc),
		hInstance:     hInst,
		hCursor:       winCall(d.w32.loadCursorW, 0, winIDCArrow),
		lpszClassName: clsName,
	}
	winCall(d.w32.registerClassW, uintptr(unsafe.Pointer(&wc))) //nolint:gosec // Win32 struct pointer.
	work := workAreaRect(d.w32)
	x, y, w, h := hudOverlayBounds(int(work.left), int(work.top), int(work.right), int(work.bottom), 96, false, false)
	exStyle := uintptr(winWSEXTopMost | winWSEXToolWindow | winWSEXNoActivate)
	style := uintptr(winWSPopup | winWSClipSiblings | winWSClipChildren)
	hwnd := winCall(d.w32.createWindowExW, exStyle, uintptr(unsafe.Pointer(clsName)), uintptr(unsafe.Pointer(title)), style, //nolint:gosec // Win32 API string pointers.
		uintptr(max(0, x)), uintptr(max(0, y)), uintptr(max(1, w)), uintptr(max(1, h)), 0, 0, hInst, 0)
	if hwnd == 0 {
		return 0
	}
	enableOverlayTransparency(d.w32, hwnd)
	if dpi := windowDPI(d.w32, hwnd); dpi != 96 {
		dx, dy, dw, dh := hudOverlayBounds(int(work.left), int(work.top), int(work.right), int(work.bottom), dpi, false, false)
		winCall(d.w32.setWindowPos, hwnd, winHWNDTopMost, uintptr(max(0, dx)), uintptr(max(0, dy)), uintptr(max(1, dw)), uintptr(max(1, dh)), winSWPNoActivate)
	}
	return hwnd
}

func enableOverlayTransparency(w32 *win32Procs, hwnd uintptr) {
	rgn := winCall(w32.createRectRgn, 0, 0, ^uintptr(0), ^uintptr(0))
	if rgn != 0 {
		bb := winDWMBlurBehind{dwFlags: winDWMBlurEnable | winDWMBlurRegion, fEnable: 1, hRgnBlur: rgn}
		winCall(w32.dwmBlurBehind, hwnd, uintptr(unsafe.Pointer(&bb))) //nolint:gosec // Win32 struct pointer.
		winCall(w32.deleteObject, rgn)
	}
	if w32.dwmSetAttr.Find() == nil {
		none := uint32(winDWMColorNone)
		winCall(w32.dwmSetAttr, hwnd, winDWMWABorderColor, uintptr(unsafe.Pointer(&none)), unsafe.Sizeof(none)) //nolint:gosec // Win32 API pointer.
	}
}

func (d *winDesktop) createBorderWindows(hwnd uintptr) {
	strips, ok := d.screenBorderStrips(hwnd)
	if !ok {
		return
	}
	clsName, err := syscall.UTF16PtrFromString("DuqHudBorderClass")
	if err != nil {
		return
	}
	title, err := syscall.UTF16PtrFromString("Duq Screen Frame")
	if err != nil {
		return
	}
	hInst := winCall(d.w32.getModuleHandleW, 0)
	brush := winCall(d.w32.createBrush, winBorderYellowBGR)
	wc := winWNDCLASSW{
		lpfnWndProc:   syscall.NewCallback(d.borderWndProc),
		hInstance:     hInst,
		hbrBackground: brush,
		lpszClassName: clsName,
	}
	winCall(d.w32.registerClassW, uintptr(unsafe.Pointer(&wc))) //nolint:gosec // Win32 struct pointer.
	ex := uintptr(winWSEXTopMost | winWSEXToolWindow | winWSEXNoActivate | winWSEXTransparent | winWSEXLayered)
	var borders [4]uintptr
	for i, st := range strips {
		bw := winCall(d.w32.createWindowExW, ex, uintptr(unsafe.Pointer(clsName)), uintptr(unsafe.Pointer(title)), //nolint:gosec // Win32 API string pointers.
			winWSPopup, uintptr(max(0, st.X)), uintptr(max(0, st.Y)), uintptr(max(1, st.W)), uintptr(max(1, st.H)), 0, 0, hInst, 0)
		if bw != 0 {
			winCall(d.w32.setLayeredAttrs, bw, 0, winBorderAlpha, winLWAAlpha)
			borders[i] = bw
		}
	}
	d.mu.Lock()
	d.borderBrush = brush
	d.borders = borders
	d.mu.Unlock()
}

func (d *winDesktop) borderWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	return winCall(d.w32.defWindowProcW, hwnd, uintptr(msg), wParam, lParam)
}

func (d *winDesktop) screenBorderStrips(hwnd uintptr) ([4]HudRect, bool) {
	sw := int(winCall(d.w32.getSystemMetrics, 0) & 0xFFFFFFFF)
	sh := int(winCall(d.w32.getSystemMetrics, 1) & 0xFFFFFFFF)
	return hudBorderStrips(sw, sh, windowDPI(d.w32, hwnd))
}

func (d *winDesktop) syncBorders(hwnd uintptr) {
	d.mu.Lock()
	vis, act, borders := d.visible, d.acting, d.borders
	d.mu.Unlock()
	if !vis || !act {
		for _, bw := range borders {
			if bw != 0 {
				winCall(d.w32.showWindow, bw, winSWHide)
			}
		}
		return
	}
	strips, ok := d.screenBorderStrips(hwnd)
	if !ok {
		return
	}
	for i, bw := range borders {
		if bw == 0 {
			continue
		}
		st := strips[i]
		winCall(d.w32.setWindowPos, bw, winHWNDTopMost, uintptr(max(0, st.X)), uintptr(max(0, st.Y)), uintptr(max(1, st.W)), uintptr(max(1, st.H)), winSWPNoActivate)
		winCall(d.w32.showWindow, bw, winSWShowNoActivate)
	}
	if hwnd != 0 {
		winCall(d.w32.setWindowPos, hwnd, winHWNDTopMost, 0, 0, 0, 0, winSWPNoSize|winSWPNoMove|winSWPNoActivate)
	}
}

func (d *winDesktop) cleanupResources() {
	d.notifyIcon(winNIMDelete, "", false)
	if d.wv2 != nil {
		d.wv2.close()
		d.wv2 = nil
	}
	d.mu.Lock()
	aIcon, mIcon := d.iconActive, d.iconMuted
	borders, brush := d.borders, d.borderBrush
	d.iconActive, d.iconMuted = 0, 0
	d.borders = [4]uintptr{}
	d.borderBrush = 0
	d.mu.Unlock()
	for _, bw := range borders {
		if bw != 0 {
			winCall(d.w32.destroyWindow, bw)
		}
	}
	if brush != 0 {
		winCall(d.w32.deleteObject, brush)
	}
	if aIcon != 0 {
		winCall(d.w32.destroyIcon, aIcon)
	}
	if mIcon != 0 {
		winCall(d.w32.destroyIcon, mIcon)
	}
}

func createTrayIconFromPNG(w32 *win32Procs, pngBytes []byte) uintptr {
	if len(pngBytes) == 0 {
		return winCall(w32.loadIconW, 0, winIDIApplication)
	}
	h := winCall(w32.createIconFromRs, uintptr(unsafe.Pointer(&pngBytes[0])), uintptr(len(pngBytes)), 1, winPNGIconVersion, 32, 32, 0) //nolint:gosec // Win32 buffer pointer.
	if h == 0 {
		return winCall(w32.loadIconW, 0, winIDIApplication)
	}
	return h
}

func (d *winDesktop) wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case winWMEraseBkgnd:
		return 1
	case winWMNCCalcSize:
		if wParam != 0 {
			return 0
		}
	case winWMUserTray:
		d.handleTrayEvent(hwnd, uint32(lParam&0xFFFFFFFF))
		return 0
	case winWMHudCmd:
		d.handleHudCmd(hwnd, wParam)
		return 0
	case winWMClose:
		winCall(d.w32.destroyWindow, hwnd)
		return 0
	case winWMDestroy:
		winCall(d.w32.postQuitMessage, 0)
		return 0
	}
	return winCall(d.w32.defWindowProcW, hwnd, uintptr(msg), wParam, lParam)
}

func (d *winDesktop) handleHudCmd(hwnd uintptr, cmd uintptr) {
	switch cmd {
	case hudCmdLayout:
		d.mu.Lock()
		expanded, acting := d.expanded, d.acting
		d.mu.Unlock()
		d.resizeHud(hwnd, expanded, acting)
	case hudCmdShow:
		d.mu.Lock()
		d.visible = true
		d.mu.Unlock()
		winCall(d.w32.showWindow, hwnd, winSWShowNoActivate)
		d.wv2.setVisible(true)
		d.syncBorders(hwnd)
	case hudCmdHide:
		d.mu.Lock()
		d.visible = false
		d.mu.Unlock()
		d.wv2.setVisible(false)
		winCall(d.w32.showWindow, hwnd, winSWHide)
		d.syncBorders(hwnd)
	case hudCmdStatus:
		d.mu.Lock()
		phase, muted := d.phase, d.muted
		d.mu.Unlock()
		d.notifyIcon(winNIMModify, statusTooltip(phase, muted), muted)
	case hudCmdDragStart, hudCmdDragMove:
		d.handleDrag(hwnd, cmd == hudCmdDragStart)
	}
}

func (d *winDesktop) resizeHud(hwnd uintptr, expanded, acting bool) {
	ex := winCall(d.w32.getWindowLongW, hwnd, winGWLExStyle)
	if expanded {
		winCall(d.w32.setWindowLongW, hwnd, winGWLExStyle, ex&^uintptr(winWSEXNoActivate))
	} else {
		winCall(d.w32.setWindowLongW, hwnd, winGWLExStyle, ex|winWSEXNoActivate)
	}
	var rc winRECT
	winCall(d.w32.getWindowRect, hwnd, uintptr(unsafe.Pointer(&rc))) //nolint:gosec // Win32 struct pointer.
	work := workAreaRect(d.w32)
	x, y, w, h := hudAnchorResize(int(rc.left), int(rc.bottom), int(work.left), int(work.top), int(work.right), int(work.bottom), windowDPI(d.w32, hwnd), expanded, acting)
	flags := uintptr(winSWPFrameChanged)
	if !expanded {
		flags |= winSWPNoActivate
	}
	winCall(d.w32.setWindowPos, hwnd, winHWNDTopMost, uintptr(max(0, x)), uintptr(max(0, y)), uintptr(max(1, w)), uintptr(max(1, h)), flags)
	d.wv2.syncBounds(w, h)
	d.syncBorders(hwnd)
	if expanded {
		winCall(d.w32.showWindow, hwnd, winSWShow)
		winCall(d.w32.setForegroundWnd, hwnd)
		d.wv2.focus()
	}
}

func (d *winDesktop) handleDrag(hwnd uintptr, start bool) {
	var pt winPOINT
	winCall(d.w32.getCursorPos, uintptr(unsafe.Pointer(&pt))) //nolint:gosec // Win32 struct pointer.
	if start {
		var rc winRECT
		winCall(d.w32.getWindowRect, hwnd, uintptr(unsafe.Pointer(&rc))) //nolint:gosec // Win32 struct pointer.
		d.dragSX, d.dragSY = int(pt.x), int(pt.y)
		d.dragWX, d.dragWY = int(rc.left), int(rc.top)
		return
	}
	nx := max(0, d.dragWX+(int(pt.x)-d.dragSX))
	ny := max(0, d.dragWY+(int(pt.y)-d.dragSY))
	winCall(d.w32.setWindowPos, hwnd, winHWNDTopMost, uintptr(nx), uintptr(ny), 0, 0, winSWPNoSize|winSWPNoActivate)
	d.wv2.notifyMoved()
}

func (d *winDesktop) handleTrayEvent(hwnd uintptr, ev uint32) {
	if ev == winWMLButtonUp {
		d.dispatchAction("toggle_visible")
		return
	}
	if ev != winWMRButtonUp {
		return
	}
	menu := winCall(d.w32.createPopupMenu)
	if menu == 0 {
		return
	}
	defer winCall(d.w32.destroyMenu, menu)
	appendWinMenuItem(d.w32, menu, winMenuToggleVisible, "Show / Hide Duq")
	appendWinMenuItem(d.w32, menu, winMenuPushToTalk, "Push to Talk")
	appendWinMenuItem(d.w32, menu, winMenuToggleMute, "Mute / Unmute Mic")

	var pt winPOINT
	winCall(d.w32.getCursorPos, uintptr(unsafe.Pointer(&pt))) //nolint:gosec // Win32 struct pointer.
	winCall(d.w32.setForegroundWnd, hwnd)
	switch winCall(d.w32.trackPopupMenu, menu, winTPMReturnCmd|winTPMNonotify, uintptr(max(0, int(pt.x))), uintptr(max(0, int(pt.y))), 0, hwnd, 0) {
	case winMenuToggleVisible:
		d.dispatchAction("toggle_visible")
	case winMenuPushToTalk:
		d.dispatchAction("push_to_talk")
	case winMenuToggleMute:
		d.dispatchAction("toggle_mute")
	}
}

func appendWinMenuItem(w32 *win32Procs, menu, id uintptr, label string) {
	if ptr, err := syscall.UTF16PtrFromString(label); err == nil {
		winCall(w32.appendMenuW, menu, winMFString, id, uintptr(unsafe.Pointer(ptr))) //nolint:gosec // Win32 API pointer.
	}
}

func (d *winDesktop) dispatchAction(action string) {
	if d.onAction != nil {
		d.onAction(action)
	}
}

func (d *winDesktop) notifyIcon(action uint32, tip string, muted bool) {
	d.mu.Lock()
	hwnd, icon := d.hwnd, d.iconActive
	if muted && d.iconMuted != 0 {
		icon = d.iconMuted
	}
	d.mu.Unlock()
	if hwnd == 0 {
		return
	}
	if icon == 0 {
		icon = winCall(d.w32.loadIconW, 0, winIDIApplication)
	}
	nid := winNOTIFYICONDATAW{
		cbSize: uint32(unsafe.Sizeof(winNOTIFYICONDATAW{})),
		hwnd:   hwnd, uID: 1, uFlags: winNIFMessage | winNIFIcon | winNIFTip,
		uCallbackMessage: winWMUserTray, hIcon: icon,
	}
	if tipUTF16, err := syscall.UTF16FromString(tip); err == nil {
		copy(nid.szTip[:len(nid.szTip)-1], tipUTF16)
	}
	winCall(d.w32.shellNotifyIconW, uintptr(action), uintptr(unsafe.Pointer(&nid))) //nolint:gosec // Win32 struct pointer.
}

func (d *winDesktop) postHudCmd(cmd uintptr) {
	d.mu.Lock()
	hwnd, closed := d.hwnd, d.closed
	d.mu.Unlock()
	if !closed && hwnd != 0 {
		winCall(d.w32.postMessageW, hwnd, winWMHudCmd, cmd, 0)
	}
}

func (d *winDesktop) SetLayout(expanded, acting bool) {
	d.mu.Lock()
	d.expanded, d.acting = expanded, acting
	d.mu.Unlock()
	d.postHudCmd(hudCmdLayout)
}

func (d *winDesktop) SetVisible(visible bool) {
	if visible {
		d.postHudCmd(hudCmdShow)
		return
	}
	d.postHudCmd(hudCmdHide)
}

func (d *winDesktop) SetStatus(phase string, muted bool) {
	d.mu.Lock()
	d.phase, d.muted = phase, muted
	d.mu.Unlock()
	d.postHudCmd(hudCmdStatus)
}

func (d *winDesktop) Drag(start bool, _, _ int) {
	if start {
		d.postHudCmd(hudCmdDragStart)
		return
	}
	d.postHudCmd(hudCmdDragMove)
}

func (d *winDesktop) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	hwnd := d.hwnd
	d.mu.Unlock()
	if hwnd != 0 {
		winCall(d.w32.postMessageW, hwnd, winWMClose, 0, 0)
		<-d.done
	}
	return nil
}

func workAreaRect(w32 *win32Procs) winRECT {
	var rc winRECT
	if winCall(w32.systemParamsInfo, winSPIWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0) != 0 { //nolint:gosec // Win32 struct pointer.
		return rc
	}
	return winRECT{
		right:  int32(winCall(w32.getSystemMetrics, 0) & 0xFFFFFFFF), //nolint:gosec // Screen pixel width.
		bottom: int32(winCall(w32.getSystemMetrics, 1) & 0xFFFFFFFF), //nolint:gosec // Screen pixel height.
	}
}

func windowDPI(w32 *win32Procs, hwnd uintptr) int {
	if hwnd != 0 && w32.getDPIForWindow.Find() == nil {
		if dpi := int(winCall(w32.getDPIForWindow, hwnd)); dpi > 0 {
			return dpi
		}
	}
	return hudBaseDPI
}
