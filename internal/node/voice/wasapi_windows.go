//go:build windows && amd64

package voice

import (
	"runtime"
	"syscall"
	"unsafe"
)

// NewWindowsWasapiCOM binds ole32.dll COM procedures for native WASAPI capture and playback.
func NewWindowsWasapiCOM() WasapiCOM {
	ole32 := syscall.NewLazyDLL("ole32.dll")
	coInit := ole32.NewProc("CoInitializeEx")
	coUninit := ole32.NewProc("CoUninitialize")
	coCreate := ole32.NewProc("CoCreateInstance")
	return WasapiCOM{
		Call: winSyscallN,
		CoInitializeEx: func(coinit uintptr) uintptr {
			r, _, errno := coInit.Call(0, coinit)
			if errno != nil {
				return r
			}
			return r
		},
		CoUninitialize: func() {
			if _, _, errno := coUninit.Call(); errno != nil {
				return
			}
		},
		CoCreateInstance: func(clsid, iid *ComGUID, ppv unsafe.Pointer) uintptr {
			r, _, errno := coCreate.Call(
				uintptr(unsafe.Pointer(clsid)), //nolint:gosec // Win32 CLSID pointer.
				0,
				clsctxAll,
				uintptr(unsafe.Pointer(iid)), //nolint:gosec // Win32 IID pointer.
				uintptr(ppv),
			)
			runtime.KeepAlive(clsid)
			runtime.KeepAlive(iid)
			runtime.KeepAlive(ppv)
			if errno != nil {
				return r
			}
			return r
		},
	}
}

// NewWasapiRecorder creates a Windows WASAPI communications recorder.
func NewWasapiRecorder() *WasapiRecorder {
	return &WasapiRecorder{COM: NewWindowsWasapiCOM()}
}

// NewWasapiPlayer creates a Windows WASAPI communications player.
func NewWasapiPlayer() *WasapiPlayer {
	return &WasapiPlayer{COM: NewWindowsWasapiCOM()}
}
