//go:build windows && amd64

package voice

import (
	"errors"
	"strings"
)

func newPlatformOrtRunner(onnxLib, wakeDir string) (ortRunner, error) {
	libPath := strings.TrimSpace(onnxLib)
	if libPath == "" {
		libPath = "onnxruntime.dll"
	}
	dll, err := loadWinDLL(libPath)
	if err != nil {
		return nil, err
	}
	getBase, err := dll.proc("OrtGetApiBase")
	if err != nil {
		return nil, errors.Join(err, dll.close())
	}
	return NewOrtAPIRunner(OrtBinding{
		GetAPIBase: getBase,
		Call:       winSyscallN,
		CallPtr:    winSyscallPtr,
		CloseLib:   dll.close,
	}, wakeDir)
}
