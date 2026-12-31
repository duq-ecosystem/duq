//go:build windows && amd64

package voice

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

const winLoadLibrarySearchFlags = uintptr(0x00001100) // LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR | LOAD_LIBRARY_SEARCH_DEFAULT_DIRS

type winDLL struct {
	handle      uintptr
	getProcAddr *syscall.LazyProc
	freeLibrary *syscall.LazyProc
}

func loadWinDLL(path string) (*winDLL, error) {
	u16, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	k32 := syscall.NewLazyDLL("kernel32.dll")
	var h uintptr
	var callErr error
	if filepath.IsAbs(path) {
		h, _, callErr = k32.NewProc("LoadLibraryExW").Call(uintptr(unsafe.Pointer(u16)), 0, winLoadLibrarySearchFlags) //nolint:gosec // Win32 UTF-16 DLL path pointer.
	}
	if h == 0 {
		h, _, callErr = k32.NewProc("LoadLibraryW").Call(uintptr(unsafe.Pointer(u16))) //nolint:gosec // Win32 UTF-16 DLL path pointer.
	}
	runtime.KeepAlive(u16)
	if h == 0 {
		return nil, fmt.Errorf("load %s: %w", path, callErr)
	}
	return &winDLL{
		handle:      h,
		getProcAddr: k32.NewProc("GetProcAddress"),
		freeLibrary: k32.NewProc("FreeLibrary"),
	}, nil
}

func (d *winDLL) proc(name string) (uintptr, error) {
	cname, err := syscall.BytePtrFromString(name)
	if err != nil {
		return 0, err
	}
	addr, _, callErr := d.getProcAddr.Call(d.handle, uintptr(unsafe.Pointer(cname))) //nolint:gosec // Win32 ASCII symbol name pointer.
	runtime.KeepAlive(cname)
	if addr == 0 {
		return 0, fmt.Errorf("find %s: %w", name, callErr)
	}
	return addr, nil
}

func (d *winDLL) close() error {
	if d == nil || d.handle == 0 {
		return nil
	}
	h := d.handle
	d.handle = 0
	r, _, callErr := d.freeLibrary.Call(h)
	if r == 0 {
		return callErr
	}
	return nil
}

func winSyscallN(fn uintptr, args ...CArg) uintptr {
	var raw [12]uintptr
	u := raw[:0]
	if len(args) > len(raw) {
		u = make([]uintptr, 0, len(args))
	}
	for _, a := range args {
		if a.Ptr != nil {
			u = append(u, uintptr(a.Ptr))
		} else {
			u = append(u, a.Val)
		}
	}
	r, _, errno := syscall.SyscallN(fn, u...)
	runtime.KeepAlive(args)
	if errno != 0 {
		return r
	}
	return r
}

func winSyscallPtr(fn uintptr, args ...CArg) unsafe.Pointer {
	r := winSyscallN(fn, args...)
	return unsafe.Pointer(r) //nolint:gosec,govet // C DLL return pointer from SyscallN resides outside Go heap.
}
