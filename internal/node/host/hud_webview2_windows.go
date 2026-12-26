//go:build windows

package host

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	winHKEYCurrentUser = uintptr(0x80000001)
	winHKEYLocalMach   = uintptr(0x80000002)
	winKeyRead         = uintptr(0x20019)
	winKeyReadWow64    = uintptr(0x20219)
	winENOInterface    = uintptr(0x80004002)
	winPermClipboard   = 6
	winPermMicrophone  = 1
	winPermStateAllow  = 2
	winFocusProgram    = 0
	winRegBufChars     = 512
)

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func guidIUnknown() comGUID {
	return comGUID{0x00000000, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
}

func guidEnvCompleted() comGUID {
	return comGUID{0x4E8A3389, 0xC9D8, 0x4BD2, [8]byte{0xB6, 0xB5, 0x12, 0x4F, 0xEE, 0x6C, 0xC1, 0x4D}}
}

func guidCtrlCompleted() comGUID {
	return comGUID{0x6C4819F3, 0xC9B7, 0x4260, [8]byte{0x81, 0x27, 0xC9, 0xF5, 0xBD, 0xE7, 0xF6, 0x8C}}
}

func guidPermRequested() comGUID {
	return comGUID{0x15E1C6A3, 0xC72A, 0x4DF3, [8]byte{0x91, 0xD7, 0xD0, 0x97, 0xFB, 0xEC, 0x6B, 0xFD}}
}

func guidController2() comGUID {
	return comGUID{0xC979903E, 0xD4CA, 0x4228, [8]byte{0x92, 0xEB, 0x47, 0xEE, 0x3F, 0xA9, 0x6E, 0xAB}}
}

type wv2IUnknownVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
}

type wv2HandlerVtbl struct {
	wv2IUnknownVtbl
	Invoke uintptr
}

type wv2HandlerObj struct {
	vtbl *wv2HandlerVtbl
}

type wv2EnvVtbl struct {
	wv2IUnknownVtbl
	CreateCoreWebView2Controller uintptr
}

type wv2Environment struct {
	vtbl *wv2EnvVtbl
}

type wv2ControllerVtbl struct {
	wv2IUnknownVtbl
	GetIsVisible                      uintptr
	PutIsVisible                      uintptr
	GetBounds                         uintptr
	PutBounds                         uintptr
	GetZoomFactor                     uintptr
	PutZoomFactor                     uintptr
	AddZoomFactorChanged              uintptr
	RemoveZoomFactorChanged           uintptr
	SetBoundsAndZoomFactor            uintptr
	MoveFocus                         uintptr
	AddMoveFocusRequested             uintptr
	RemoveMoveFocusRequested          uintptr
	AddGotFocus                       uintptr
	RemoveGotFocus                    uintptr
	AddLostFocus                      uintptr
	RemoveLostFocus                   uintptr
	AddAcceleratorKeyPressed          uintptr
	RemoveAcceleratorKeyPressed       uintptr
	GetParentWindow                   uintptr
	PutParentWindow                   uintptr
	NotifyParentWindowPositionChanged uintptr
	Close                             uintptr
	GetCoreWebView2                   uintptr
	GetDefaultBackgroundColor         uintptr
	PutDefaultBackgroundColor         uintptr
}

type wv2Controller struct {
	vtbl *wv2ControllerVtbl
}

type wv2CoreVtbl struct {
	wv2IUnknownVtbl
	GetSettings                    uintptr
	GetSource                      uintptr
	Navigate                       uintptr
	NavigateToString               uintptr
	AddNavigationStarting          uintptr
	RemoveNavigationStarting       uintptr
	AddContentLoading              uintptr
	RemoveContentLoading           uintptr
	AddSourceChanged               uintptr
	RemoveSourceChanged            uintptr
	AddHistoryChanged              uintptr
	RemoveHistoryChanged           uintptr
	AddNavigationCompleted         uintptr
	RemoveNavigationCompleted      uintptr
	AddFrameNavigationStarting     uintptr
	RemoveFrameNavigationStarting  uintptr
	AddFrameNavigationCompleted    uintptr
	RemoveFrameNavigationCompleted uintptr
	AddScriptDialogOpening         uintptr
	RemoveScriptDialogOpening      uintptr
	AddPermissionRequested         uintptr
}

type wv2Core struct {
	vtbl *wv2CoreVtbl
}

type wv2SettingsVtbl struct {
	wv2IUnknownVtbl
	GetIsScriptEnabled                uintptr
	PutIsScriptEnabled                uintptr
	GetIsWebMessageEnabled            uintptr
	PutIsWebMessageEnabled            uintptr
	GetAreDefaultScriptDialogsEnabled uintptr
	PutAreDefaultScriptDialogsEnabled uintptr
	GetIsStatusBarEnabled             uintptr
	PutIsStatusBarEnabled             uintptr
	GetAreDevToolsEnabled             uintptr
	PutAreDevToolsEnabled             uintptr
	GetAreDefaultContextMenusEnabled  uintptr
	PutAreDefaultContextMenusEnabled  uintptr
	GetAreHostObjectsAllowed          uintptr
	PutAreHostObjectsAllowed          uintptr
	GetIsZoomControlEnabled           uintptr
	PutIsZoomControlEnabled           uintptr
}

type wv2Settings struct {
	vtbl *wv2SettingsVtbl
}

type wv2PermArgsVtbl struct {
	wv2IUnknownVtbl
	GetURI             uintptr
	GetPermissionKind  uintptr
	GetIsUserInitiated uintptr
	GetState           uintptr
	PutState           uintptr
	GetDeferral        uintptr
}

type wv2PermArgs struct {
	vtbl *wv2PermArgsVtbl
}

type wv2Host struct {
	hwnd        uintptr
	url         string
	w32         *win32Procs
	dll         *syscall.DLL
	ctrl        *wv2Controller
	webview     *wv2Core
	envVtbl     wv2HandlerVtbl
	ctrlVtbl    wv2HandlerVtbl
	permVtbl    wv2HandlerVtbl
	envHandler  wv2HandlerObj
	ctrlHandler wv2HandlerObj
	permHandler wv2HandlerObj
}

func comCall(fn uintptr, args ...uintptr) uintptr {
	r, _, errno := syscall.SyscallN(fn, args...)
	if errno != 0 {
		return r
	}
	return r
}

func releaseDLLBestEffort(dll *syscall.DLL) {
	if dll == nil {
		return
	}
	if err := dll.Release(); err != nil {
		return
	}
}

func startWebView2(hwnd uintptr, w32 *win32Procs, env func(string) (string, bool), hudURL string) *wv2Host {
	dllPath := findWebView2DLL(w32, env)
	if dllPath == "" {
		return nil
	}
	dll, err := syscall.LoadDLL(dllPath)
	if err != nil {
		return nil
	}
	createFn, err := dll.FindProc("CreateWebViewEnvironmentWithOptionsInternal")
	if err != nil {
		releaseDLLBestEffort(dll)
		return nil
	}
	dataDir, err := syscall.UTF16PtrFromString(webview2ProfileDir(env))
	if err != nil {
		releaseDLLBestEffort(dll)
		return nil
	}
	h := newWV2Host(hwnd, w32, hudURL, dll)
	hr, _, errno := createFn.Call(1, 0, uintptr(unsafe.Pointer(dataDir)), 0, uintptr(unsafe.Pointer(&h.envHandler))) //nolint:gosec // Win32 COM pointer.
	if hrSignedNeg(hr) {
		_ = errno
		h.close()
		return nil
	}
	return h
}

func hrSignedNeg(hr uintptr) bool {
	return hr&0x80000000 != 0
}

func newWV2Host(hwnd uintptr, w32 *win32Procs, hudURL string, dll *syscall.DLL) *wv2Host {
	add := syscall.NewCallback(wv2AddRef)
	rel := syscall.NewCallback(wv2Release)
	h := &wv2Host{hwnd: hwnd, url: hudURL, w32: w32, dll: dll}
	h.envHandler = wv2HandlerObj{vtbl: &h.envVtbl}
	h.ctrlHandler = wv2HandlerObj{vtbl: &h.ctrlVtbl}
	h.permHandler = wv2HandlerObj{vtbl: &h.permVtbl}
	h.envVtbl = wv2HandlerVtbl{
		wv2IUnknownVtbl{makeWV2QueryInterface(&h.envHandler, guidEnvCompleted()), add, rel},
		syscall.NewCallback(func(_ uintptr, hr uintptr, env *wv2Environment) uintptr {
			if !hrSignedNeg(hr) && env != nil {
				comCall(env.vtbl.CreateCoreWebView2Controller, uintptr(unsafe.Pointer(env)), h.hwnd, uintptr(unsafe.Pointer(&h.ctrlHandler))) //nolint:gosec // Win32 COM call.
			}
			return 0
		}),
	}
	h.ctrlVtbl = wv2HandlerVtbl{
		wv2IUnknownVtbl{makeWV2QueryInterface(&h.ctrlHandler, guidCtrlCompleted()), add, rel},
		syscall.NewCallback(func(_ uintptr, hr uintptr, ctrl *wv2Controller) uintptr {
			h.onCtrl(hr, ctrl)
			return 0
		}),
	}
	h.permVtbl = wv2HandlerVtbl{
		wv2IUnknownVtbl{makeWV2QueryInterface(&h.permHandler, guidPermRequested()), add, rel},
		syscall.NewCallback(wv2OnPerm),
	}
	return h
}

func makeWV2QueryInterface(obj *wv2HandlerObj, target comGUID) uintptr {
	unk := guidIUnknown()
	ptr := uintptr(unsafe.Pointer(obj)) //nolint:gosec // COM self pointer.
	return syscall.NewCallback(func(_ uintptr, riid *comGUID, ppv *uintptr) uintptr {
		if ppv == nil {
			return 0x80004003 // E_POINTER
		}
		if riid != nil && (*riid == unk || *riid == target) {
			*ppv = ptr
			return 0
		}
		*ppv = 0
		return winENOInterface
	})
}

func wv2AddRef(uintptr) uintptr  { return 1 }
func wv2Release(uintptr) uintptr { return 1 }

func (h *wv2Host) onCtrl(hr uintptr, ctrl *wv2Controller) {
	if hrSignedNeg(hr) || ctrl == nil {
		return
	}
	comCall(ctrl.vtbl.AddRef, uintptr(unsafe.Pointer(ctrl))) //nolint:gosec // Win32 COM call.
	h.ctrl = ctrl
	h.applyControllerSettings()
	var wv *wv2Core
	comCall(ctrl.vtbl.GetCoreWebView2, uintptr(unsafe.Pointer(ctrl)), uintptr(unsafe.Pointer(&wv))) //nolint:gosec // Win32 COM call.
	if wv != nil {
		h.webview = wv
		h.configureCoreAndNavigate()
	}
}

func wv2OnPerm(_ uintptr, _ uintptr, args *wv2PermArgs) uintptr {
	if args == nil {
		return 0
	}
	var kind uint32
	comCall(args.vtbl.GetPermissionKind, uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&kind))) //nolint:gosec // Win32 COM call.
	if kind == winPermClipboard || kind == winPermMicrophone {
		comCall(args.vtbl.PutState, uintptr(unsafe.Pointer(args)), winPermStateAllow) //nolint:gosec // Win32 COM call.
	}
	return 0
}

func (h *wv2Host) applyControllerSettings() {
	var ctrl2 *wv2Controller
	iid := guidController2()
	comCall(h.ctrl.vtbl.QueryInterface, uintptr(unsafe.Pointer(h.ctrl)), uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&ctrl2))) //nolint:gosec // Win32 COM call.
	if ctrl2 != nil {
		comCall(ctrl2.vtbl.PutDefaultBackgroundColor, uintptr(unsafe.Pointer(ctrl2)), 0) //nolint:gosec // Win32 COM call.
		comCall(ctrl2.vtbl.Release, uintptr(unsafe.Pointer(ctrl2)))                      //nolint:gosec // Win32 COM call.
	}
	var rc winRECT
	winCall(h.w32.getClientRect, h.hwnd, uintptr(unsafe.Pointer(&rc))) //nolint:gosec // Win32 API struct pointer.
	h.syncBounds(int(rc.right-rc.left), int(rc.bottom-rc.top))
	comCall(h.ctrl.vtbl.PutIsVisible, uintptr(unsafe.Pointer(h.ctrl)), 1) //nolint:gosec // Win32 COM call.
}

func (h *wv2Host) configureCoreAndNavigate() {
	var tok int64
	comCall(h.webview.vtbl.AddPermissionRequested, uintptr(unsafe.Pointer(h.webview)), uintptr(unsafe.Pointer(&h.permHandler)), uintptr(unsafe.Pointer(&tok))) //nolint:gosec // Win32 COM call.
	var settings *wv2Settings
	comCall(h.webview.vtbl.GetSettings, uintptr(unsafe.Pointer(h.webview)), uintptr(unsafe.Pointer(&settings))) //nolint:gosec // Win32 COM call.
	if settings != nil {
		comCall(settings.vtbl.PutIsStatusBarEnabled, uintptr(unsafe.Pointer(settings)), 0)            //nolint:gosec // Win32 COM call.
		comCall(settings.vtbl.PutAreDefaultContextMenusEnabled, uintptr(unsafe.Pointer(settings)), 0) //nolint:gosec // Win32 COM call.
		comCall(settings.vtbl.PutIsZoomControlEnabled, uintptr(unsafe.Pointer(settings)), 0)          //nolint:gosec // Win32 COM call.
		comCall(settings.vtbl.Release, uintptr(unsafe.Pointer(settings)))                             //nolint:gosec // Win32 COM call.
	}
	if u, err := syscall.UTF16PtrFromString(h.url); err == nil {
		comCall(h.webview.vtbl.Navigate, uintptr(unsafe.Pointer(h.webview)), uintptr(unsafe.Pointer(u))) //nolint:gosec // Win32 COM call.
	}
}

func (h *wv2Host) syncBounds(w, hPx int) {
	if h == nil || h.ctrl == nil {
		return
	}
	bounds := winRECT{right: int32(max(1, w)), bottom: int32(max(1, hPx))}                            //nolint:gosec // Window pixel bounds.
	comCall(h.ctrl.vtbl.PutBounds, uintptr(unsafe.Pointer(h.ctrl)), uintptr(unsafe.Pointer(&bounds))) //nolint:gosec // Win32 COM call.
}

func (h *wv2Host) setVisible(visible bool) {
	if h == nil || h.ctrl == nil {
		return
	}
	v := uintptr(0)
	if visible {
		v = 1
	}
	comCall(h.ctrl.vtbl.PutIsVisible, uintptr(unsafe.Pointer(h.ctrl)), v) //nolint:gosec // Win32 COM call.
}

func (h *wv2Host) focus() {
	if h == nil || h.ctrl == nil {
		return
	}
	comCall(h.ctrl.vtbl.MoveFocus, uintptr(unsafe.Pointer(h.ctrl)), winFocusProgram) //nolint:gosec // Win32 COM call.
}

func (h *wv2Host) notifyMoved() {
	if h == nil || h.ctrl == nil {
		return
	}
	comCall(h.ctrl.vtbl.NotifyParentWindowPositionChanged, uintptr(unsafe.Pointer(h.ctrl))) //nolint:gosec // Win32 COM call.
}

func (h *wv2Host) close() {
	if h == nil {
		return
	}
	if h.webview != nil {
		comCall(h.webview.vtbl.Release, uintptr(unsafe.Pointer(h.webview))) //nolint:gosec // Win32 COM call.
		h.webview = nil
	}
	if h.ctrl != nil {
		comCall(h.ctrl.vtbl.Close, uintptr(unsafe.Pointer(h.ctrl)))   //nolint:gosec // Win32 COM call.
		comCall(h.ctrl.vtbl.Release, uintptr(unsafe.Pointer(h.ctrl))) //nolint:gosec // Win32 COM call.
		h.ctrl = nil
	}
	releaseDLLBestEffort(h.dll)
	h.dll = nil
}

func webview2ProfileDir(env func(string) (string, bool)) string {
	if env != nil {
		if base, _ := env("LocalAppData"); strings.TrimSpace(base) != "" {
			dir := filepath.Join(base, "duq-node", "webview2")
			if err := os.MkdirAll(dir, 0o700); err == nil {
				return dir
			}
		}
	}
	dir, err := os.MkdirTemp("", "duq-node-wv2-*")
	if err != nil {
		return ""
	}
	return dir
}

func findWebView2DLL(w32 *win32Procs, env func(string) (string, bool)) string {
	var regDirs []string
	subKeys := []string{
		`SOFTWARE\Microsoft\EdgeUpdate\ClientState\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`,
		`SOFTWARE\Microsoft\EdgeUpdate\ClientState\{56EB18F8-B008-4CBD-B6D2-8C97FE7E9062}`,
	}
	for _, root := range []uintptr{winHKEYLocalMach, winHKEYCurrentUser} {
		for _, sub := range subKeys {
			for _, access := range []uintptr{winKeyReadWow64, winKeyRead} {
				if val := readWinRegString(w32, root, sub, "EBWebView", access); val != "" {
					regDirs = append(regDirs, val)
				}
			}
		}
	}
	var appRoots []string
	if env != nil {
		for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LocalAppData"} {
			base, _ := env(key)
			if strings.TrimSpace(base) == "" {
				continue
			}
			appRoots = append(appRoots,
				filepath.Join(base, "Microsoft", "EdgeWebView", "Application"),
				filepath.Join(base, "Microsoft", "EdgeCore"),
				filepath.Join(base, "Microsoft", "Edge", "Application"),
			)
		}
	}
	return resolveWebView2DLL(regDirs, appRoots, runtime.GOARCH, readDirNames, isRegularFile)
}

func readWinRegString(w32 *win32Procs, root uintptr, subKey, valueName string, access uintptr) string {
	if w32 == nil {
		return ""
	}
	sk, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return ""
	}
	vn, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return ""
	}
	var hKey uintptr
	if r := winCall(w32.regOpenKeyExW, root, uintptr(unsafe.Pointer(sk)), 0, access, uintptr(unsafe.Pointer(&hKey))); r != 0 { //nolint:gosec // Win32 API pointer.
		return ""
	}
	defer winCall(w32.regCloseKey, hKey)
	buf := make([]uint16, winRegBufChars)
	cb := uint32(winRegBufChars * 2)
	if r := winCall(w32.regQueryValueEx, hKey, uintptr(unsafe.Pointer(vn)), 0, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&cb))); r != 0 { //nolint:gosec // Win32 API pointer.
		return ""
	}
	return syscall.UTF16ToString(buf[:cb/2])
}

func readDirNames(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
