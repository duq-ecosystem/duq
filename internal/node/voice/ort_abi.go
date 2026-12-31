//go:build (linux && cgo) || (windows && amd64)

package voice

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"
)

// Stable ABI-frozen OrtApi C function-pointer table indices from onnxruntime_c_api.h (v1.14..v1.31+).
const (
	ortAPIVersionMax = 17
	ortAPIVersionMin = 14
	ortLogWarning    = 2
	ortTensorFloat   = 1
	ortArenaAlloc    = 1
	ortMemDefault    = 0

	ortSlotGetErrorMessage                = 2
	ortSlotCreateEnv                      = 3
	ortSlotCreateSession                  = 7
	ortSlotRun                            = 9
	ortSlotCreateSessionOptions           = 10
	ortSlotSetIntraOpNumThreads           = 24
	ortSlotSetInterOpNumThreads           = 25
	ortSlotSessionGetInputName            = 36
	ortSlotSessionGetOutputName           = 37
	ortSlotCreateTensorWithDataAsOrtValue = 49
	ortSlotGetTensorMutableData           = 51
	ortSlotGetDimensionsCount             = 61
	ortSlotGetDimensions                  = 62
	ortSlotGetTensorTypeAndShape          = 65
	ortSlotCreateCPUMemoryInfo            = 69
	ortSlotAllocatorFree                  = 76
	ortSlotGetAllocatorWithDefaultOptions = 78
	ortSlotReleaseEnv                     = 92
	ortSlotReleaseStatus                  = 93
	ortSlotReleaseMemoryInfo              = 94
	ortSlotReleaseSession                 = 95
	ortSlotReleaseValue                   = 96
	ortSlotReleaseTensorTypeAndShapeInfo  = 99
	ortSlotReleaseSessionOptions          = 100
	ortTableMinSlots                      = 101
)

// CArg holds either a GC-tracked Go/C pointer or an integer scalar argument for native ABI calls.
type CArg struct {
	Ptr unsafe.Pointer
	Val uintptr
}

func ptrArg[T any](p *T) CArg {
	return CArg{Ptr: unsafe.Pointer(p)} //nolint:gosec // Typed pointer argument kept live across native call.
}

func rawPtrArg(p unsafe.Pointer) CArg {
	return CArg{Ptr: p}
}

func valArg(v uintptr) CArg {
	return CArg{Val: v}
}

// NativeCallFunc invokes a C function returning an integer/handle scalar.
type NativeCallFunc func(fn uintptr, args ...CArg) uintptr

// NativeCallPtrFunc invokes a C function returning a raw C pointer.
type NativeCallPtrFunc func(fn uintptr, args ...CArg) unsafe.Pointer

// OrtBinding binds OrtGetApiBase and its native call dispatchers without CGO.
type OrtBinding struct {
	GetAPIBase uintptr
	Call       NativeCallFunc
	CallPtr    NativeCallPtrFunc
	CloseLib   func() error
}

type ortAPIBase struct {
	GetAPI           uintptr
	GetVersionString uintptr
}

type ortAPITable [ortTableMinSlots]uintptr

type ortSession struct {
	handle  uintptr
	inName  unsafe.Pointer
	outName unsafe.Pointer
}

// OrtAPIRunner executes openWakeWord ONNX sessions directly over the C OrtApi vtable without CGO.
type OrtAPIRunner struct {
	call        NativeCallFunc
	callPtr     NativeCallPtrFunc
	closeLib    func() error
	api         *ortAPITable
	env         uintptr
	memInfo     uintptr
	alloc       uintptr
	melSess     ortSession
	embSess     ortSession
	classifiers []ortSession
}

// NewOrtAPIRunner initializes an ONNX Runtime environment and wake-word sessions via OrtGetApiBase.
func NewOrtAPIRunner(bind OrtBinding, wakeDir string) (*OrtAPIRunner, error) {
	api, err := resolveOrtAPITable(bind)
	if err != nil {
		return nil, closeBindOnErr(bind.CloseLib, err)
	}
	r := &OrtAPIRunner{call: bind.Call, callPtr: bind.CallPtr, closeLib: bind.CloseLib, api: api}
	if err := r.initEnvAndMemory(); err != nil {
		return nil, errors.Join(err, r.Close())
	}
	if err := r.loadWakeSessions(wakeDir); err != nil {
		return nil, errors.Join(err, r.Close())
	}
	return r, nil
}

func closeBindOnErr(closeLib func() error, err error) error {
	if closeLib == nil {
		return err
	}
	return errors.Join(err, closeLib())
}

func resolveOrtAPITable(bind OrtBinding) (*ortAPITable, error) {
	if bind.Call == nil || bind.CallPtr == nil || bind.GetAPIBase == 0 {
		return nil, errors.New("onnxruntime: missing OrtGetApiBase binding")
	}
	basePtr := bind.CallPtr(bind.GetAPIBase)
	if basePtr == nil {
		return nil, errors.New("onnxruntime: OrtGetApiBase returned nil")
	}
	base := (*ortAPIBase)(basePtr)
	if base.GetAPI == 0 {
		return nil, errors.New("onnxruntime: OrtApiBase.GetApi is nil")
	}
	for ver := uintptr(ortAPIVersionMax); ver >= ortAPIVersionMin; ver-- {
		if apiPtr := bind.CallPtr(base.GetAPI, valArg(ver)); apiPtr != nil {
			return (*ortAPITable)(apiPtr), nil
		}
	}
	return nil, errors.New("onnxruntime: unsupported OrtApi version (14..17)")
}

func (r *OrtAPIRunner) initEnvAndMemory() error {
	logID := []byte("duq-wake\x00")
	st := r.call(r.api[ortSlotCreateEnv], valArg(ortLogWarning), ptrArg(&logID[0]), ptrArg(&r.env))
	if err := r.statusErr(st); err != nil {
		return err
	}
	st = r.call(r.api[ortSlotGetAllocatorWithDefaultOptions], ptrArg(&r.alloc))
	if err := r.statusErr(st); err != nil {
		return err
	}
	st = r.call(r.api[ortSlotCreateCPUMemoryInfo], valArg(ortArenaAlloc), valArg(ortMemDefault), ptrArg(&r.memInfo))
	return r.statusErr(st)
}

func (r *OrtAPIRunner) loadWakeSessions(wakeDir string) error {
	var opts uintptr
	if err := r.statusErr(r.call(r.api[ortSlotCreateSessionOptions], ptrArg(&opts))); err != nil {
		return err
	}
	defer r.call(r.api[ortSlotReleaseSessionOptions], valArg(opts))

	if err := r.statusErr(r.call(r.api[ortSlotSetIntraOpNumThreads], valArg(opts), valArg(1))); err != nil {
		return err
	}
	if err := r.statusErr(r.call(r.api[ortSlotSetInterOpNumThreads], valArg(opts), valArg(1))); err != nil {
		return err
	}
	mel, err := r.openSession(filepath.Join(wakeDir, "melspectrogram.onnx"), opts)
	if err != nil {
		return err
	}
	r.melSess = mel
	emb, err := r.openSession(filepath.Join(wakeDir, "embedding_model.onnx"), opts)
	if err != nil {
		return err
	}
	r.embSess = emb
	for _, name := range defaultWakeFiles() {
		if s, err := r.openSession(filepath.Join(wakeDir, name), opts); err == nil {
			r.classifiers = append(r.classifiers, s)
		}
	}
	if len(r.classifiers) == 0 {
		return fmt.Errorf("no wake-word ONNX models found in %s", wakeDir)
	}
	return nil
}

func (r *OrtAPIRunner) openSession(path string, opts uintptr) (ortSession, error) {
	utf16Path, err := encodeUTF16Z(path)
	if err != nil {
		return ortSession{}, err
	}
	var handle uintptr
	st := r.call(r.api[ortSlotCreateSession], valArg(r.env), ptrArg(&utf16Path[0]), valArg(opts), ptrArg(&handle))
	if err := r.statusErr(st); err != nil {
		return ortSession{}, fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	var inName, outName unsafe.Pointer
	if err := r.statusErr(r.call(r.api[ortSlotSessionGetInputName], valArg(handle), valArg(0), valArg(r.alloc), ptrArg(&inName))); err != nil {
		r.call(r.api[ortSlotReleaseSession], valArg(handle))
		return ortSession{}, err
	}
	if err := r.statusErr(r.call(r.api[ortSlotSessionGetOutputName], valArg(handle), valArg(0), valArg(r.alloc), ptrArg(&outName))); err != nil {
		r.freeAllocPtr(inName)
		r.call(r.api[ortSlotReleaseSession], valArg(handle))
		return ortSession{}, err
	}
	return ortSession{handle: handle, inName: inName, outName: outName}, nil
}

func (r *OrtAPIRunner) runFloatSession(s ortSession, shape []int64, input []float32) ([]float32, error) {
	if len(input) == 0 || len(shape) == 0 {
		return nil, errors.New("onnxruntime: empty input tensor")
	}
	var inVal uintptr
	byteLen := uintptr(len(input)) * 4
	st := r.call(
		r.api[ortSlotCreateTensorWithDataAsOrtValue],
		valArg(r.memInfo),
		ptrArg(&input[0]),
		valArg(byteLen),
		ptrArg(&shape[0]),
		valArg(uintptr(len(shape))),
		valArg(ortTensorFloat),
		ptrArg(&inVal),
	)
	if err := r.statusErr(st); err != nil {
		return nil, err
	}
	defer r.call(r.api[ortSlotReleaseValue], valArg(inVal))

	inNames := [1]unsafe.Pointer{s.inName}
	outNames := [1]unsafe.Pointer{s.outName}
	inVals := [1]uintptr{inVal}
	var outVals [1]uintptr
	st = r.call(
		r.api[ortSlotRun],
		valArg(s.handle),
		valArg(0),
		ptrArg(&inNames[0]),
		ptrArg(&inVals[0]),
		valArg(1),
		ptrArg(&outNames[0]),
		valArg(1),
		ptrArg(&outVals[0]),
	)
	if err := r.statusErr(st); err != nil {
		return nil, err
	}
	outVal := outVals[0]
	defer r.call(r.api[ortSlotReleaseValue], valArg(outVal))
	return r.readFloatTensor(outVal)
}

func (r *OrtAPIRunner) readFloatTensor(outVal uintptr) ([]float32, error) {
	if outVal == 0 {
		return nil, errors.New("onnxruntime: nil output OrtValue")
	}
	var info uintptr
	if err := r.statusErr(r.call(r.api[ortSlotGetTensorTypeAndShape], valArg(outVal), ptrArg(&info))); err != nil {
		return nil, err
	}
	defer r.call(r.api[ortSlotReleaseTensorTypeAndShapeInfo], valArg(info))

	total, err := r.tensorElementCount(info)
	if err != nil || total == 0 {
		return nil, err
	}
	var dataPtr *float32
	if err := r.statusErr(r.call(r.api[ortSlotGetTensorMutableData], valArg(outVal), ptrArg(&dataPtr))); err != nil {
		return nil, err
	}
	if dataPtr == nil {
		return nil, errors.New("onnxruntime: nil tensor buffer")
	}
	src := unsafe.Slice(dataPtr, total) //nolint:gosec // Float32 output buffer owned by outVal until ReleaseValue.
	cp := make([]float32, total)
	copy(cp, src)
	return cp, nil
}

func (r *OrtAPIRunner) tensorElementCount(info uintptr) (int, error) {
	var dimCount uintptr
	if err := r.statusErr(r.call(r.api[ortSlotGetDimensionsCount], valArg(info), ptrArg(&dimCount))); err != nil {
		return 0, err
	}
	if dimCount == 0 {
		return 1, nil
	}
	dims := make([]int64, dimCount)
	if err := r.statusErr(r.call(r.api[ortSlotGetDimensions], valArg(info), ptrArg(&dims[0]), valArg(dimCount))); err != nil {
		return 0, err
	}
	total := 1
	for _, d := range dims {
		if d <= 0 {
			return 0, nil
		}
		total *= int(d)
	}
	return total, nil
}

// RunMel computes openWakeWord melspectrogram rows from 16 kHz float32 audio samples.
func (r *OrtAPIRunner) RunMel(samples []float32) ([]float32, int, error) {
	cp, err := r.runFloatSession(r.melSess, []int64{1, int64(len(samples))}, samples)
	if err != nil {
		return nil, 0, err
	}
	return cp, len(cp) / melBins, nil
}

// RunEmbedding computes 96-dim openWakeWord embeddings for a batch of 76x32 mel windows.
func (r *OrtAPIRunner) RunEmbedding(windows []float32, batch int) ([]float32, error) {
	return r.runFloatSession(r.embSess, []int64{int64(batch), melWindowRows, melBins, 1}, windows)
}

// RunClassifiers evaluates all loaded wake-word classifiers and returns the maximum score.
func (r *OrtAPIRunner) RunClassifiers(features []float32) (float32, error) {
	var best float32
	shape := []int64{1, featWindowRows, embDim}
	for _, sess := range r.classifiers {
		data, err := r.runFloatSession(sess, shape, features)
		if err != nil {
			return 0, err
		}
		if len(data) > 0 && data[0] > best {
			best = data[0]
		}
	}
	return best, nil
}

// Close releases all ONNX sessions, memory info, environment, and underlying DLL handle.
func (r *OrtAPIRunner) Close() error {
	if r.api != nil && r.call != nil {
		r.closeSession(&r.melSess)
		r.closeSession(&r.embSess)
		for i := range r.classifiers {
			r.closeSession(&r.classifiers[i])
		}
		r.classifiers = nil
		if r.memInfo != 0 {
			r.call(r.api[ortSlotReleaseMemoryInfo], valArg(r.memInfo))
			r.memInfo = 0
		}
		if r.env != 0 {
			r.call(r.api[ortSlotReleaseEnv], valArg(r.env))
			r.env = 0
		}
	}
	if r.closeLib != nil {
		closeFn := r.closeLib
		r.closeLib = nil
		return closeFn()
	}
	return nil
}

func (r *OrtAPIRunner) closeSession(s *ortSession) {
	if s.inName != nil {
		r.freeAllocPtr(s.inName)
		s.inName = nil
	}
	if s.outName != nil {
		r.freeAllocPtr(s.outName)
		s.outName = nil
	}
	if s.handle != 0 {
		r.call(r.api[ortSlotReleaseSession], valArg(s.handle))
		s.handle = 0
	}
}

func (r *OrtAPIRunner) freeAllocPtr(p unsafe.Pointer) {
	if p == nil || r.alloc == 0 {
		return
	}
	if st := r.call(r.api[ortSlotAllocatorFree], valArg(r.alloc), rawPtrArg(p)); st != 0 {
		r.call(r.api[ortSlotReleaseStatus], valArg(st))
	}
}

func (r *OrtAPIRunner) statusErr(st uintptr) error {
	if st == 0 {
		return nil
	}
	var msg string
	if r.callPtr != nil {
		msg = cStringToGo((*byte)(r.callPtr(r.api[ortSlotGetErrorMessage], valArg(st))), 512)
	}
	r.call(r.api[ortSlotReleaseStatus], valArg(st))
	if msg == "" {
		msg = "status error"
	}
	return fmt.Errorf("onnxruntime: %s", msg)
}

func encodeUTF16Z(s string) ([]uint16, error) {
	if strings.IndexByte(s, 0) >= 0 {
		return nil, errors.New("path contains NUL byte")
	}
	encoded := utf16.Encode([]rune(s))
	return append(encoded, 0), nil
}

func cStringToGo(ptr *byte, maxLen int) string {
	if ptr == nil || maxLen <= 0 {
		return ""
	}
	base := unsafe.Pointer(ptr) //nolint:gosec // C NUL-terminated error message pointer.
	var out []byte
	for i := range maxLen {
		b := *(*byte)(unsafe.Add(base, i))
		if b == 0 {
			break
		}
		out = append(out, b)
	}
	return string(out)
}
