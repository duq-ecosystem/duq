//go:build (linux && cgo) || (windows && amd64)

package voice

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	fakeFnGetAPIBase uintptr = 900
	fakeFnGetAPI     uintptr = 901
	fakeSlotBase     uintptr = 1000
)

type fakeOrtRuntime struct {
	mu           sync.Mutex
	minSupported uintptr
	maxSupported uintptr
	requestedVer []uintptr
	sessions     map[uintptr]string
	allocNames   map[unsafe.Pointer][]byte
	tensors      map[uintptr][]float32
	shapes       map[uintptr][]int64
	nextHandle   uintptr
	failSlot     int
	errMsg       []byte
	statusFreed  int
	envFreed     int
	memFreed     int
	optsFreed    int
	sessFreed    int
	namesFreed   int
	libClosed    int
	clsScores    map[string]float32
	scalarOutput bool
	zeroDimOut   bool
	base         ortAPIBase
	table        ortAPITable
}

func newFakeOrtRuntime() *fakeOrtRuntime {
	f := &fakeOrtRuntime{
		minSupported: 14,
		maxSupported: 15, // forces fallback 17 -> 16 -> 15
		sessions:     make(map[uintptr]string),
		allocNames:   make(map[unsafe.Pointer][]byte),
		tensors:      make(map[uintptr][]float32),
		shapes:       make(map[uintptr][]int64),
		nextHandle:   100,
		failSlot:     -1,
		errMsg:       []byte("synthetic ort failure\x00"),
		clsScores: map[string]float32{
			"hey_duq.onnx":   0.42,
			"ey_duq.onnx":    0.91,
			"utka_zdes.onnx": 0.65,
		},
	}
	f.base = ortAPIBase{GetAPI: fakeFnGetAPI}
	for i := range f.table {
		f.table[i] = fakeSlotBase + uintptr(i)
	}
	return f
}

func (f *fakeOrtRuntime) binding() OrtBinding {
	return OrtBinding{
		GetAPIBase: fakeFnGetAPIBase,
		Call:       f.call,
		CallPtr:    f.callPtr,
		CloseLib: func() error {
			f.mu.Lock()
			f.libClosed++
			f.mu.Unlock()
			return nil
		},
	}
}

func decodeUTF16Z(ptr *uint16) string {
	base := unsafe.Pointer(ptr) //nolint:gosec // Test UTF-16 string pointer.
	var u []uint16
	for i := range 512 {
		ch := *(*uint16)(unsafe.Add(base, i*2))
		if ch == 0 {
			break
		}
		u = append(u, ch)
	}
	return string(utf16.Decode(u))
}

func (f *fakeOrtRuntime) newStatus() uintptr {
	f.nextHandle++
	return f.nextHandle
}

func (f *fakeOrtRuntime) callPtr(fn uintptr, args ...CArg) unsafe.Pointer {
	f.mu.Lock()
	defer f.mu.Unlock()

	if fn == fakeFnGetAPIBase {
		return unsafe.Pointer(&f.base) //nolint:gosec // Test C struct pointer.
	}
	if fn == fakeFnGetAPI {
		ver := args[0].Val
		f.requestedVer = append(f.requestedVer, ver)
		if ver >= f.minSupported && ver <= f.maxSupported {
			return unsafe.Pointer(&f.table) //nolint:gosec // Test C table pointer.
		}
		return nil
	}
	if int(fn-fakeSlotBase) == ortSlotGetErrorMessage {
		return unsafe.Pointer(&f.errMsg[0]) //nolint:gosec // Test C error message pointer.
	}
	return nil
}

func (f *fakeOrtRuntime) call(fn uintptr, args ...CArg) uintptr {
	f.mu.Lock()
	defer f.mu.Unlock()

	slot := int(fn - fakeSlotBase)
	if slot == f.failSlot {
		return f.newStatus()
	}
	switch slot {
	case ortSlotReleaseStatus:
		f.statusFreed++
		return 0
	case ortSlotCreateEnv, ortSlotGetAllocatorWithDefaultOptions, ortSlotCreateSessionOptions:
		f.nextHandle++
		*(*uintptr)(args[len(args)-1].Ptr) = f.nextHandle
		return 0
	case ortSlotCreateCPUMemoryInfo:
		f.nextHandle++
		*(*uintptr)(args[2].Ptr) = f.nextHandle
		return 0
	case ortSlotSetIntraOpNumThreads, ortSlotSetInterOpNumThreads:
		if args[1].Val != 1 {
			return f.newStatus()
		}
		return 0
	case ortSlotCreateSession:
		modelPath := decodeUTF16Z((*uint16)(args[1].Ptr))
		base := filepath.Base(modelPath)
		if len(f.clsScores) == 0 && (base == "hey_duq.onnx" || base == "ey_duq.onnx" || base == "utka_zdes.onnx") {
			return f.newStatus()
		}
		f.nextHandle++
		f.sessions[f.nextHandle] = base
		*(*uintptr)(args[3].Ptr) = f.nextHandle
		return 0
	case ortSlotSessionGetInputName, ortSlotSessionGetOutputName:
		buf := []byte("tensor_io\x00")
		ptr := unsafe.Pointer(&buf[0]) //nolint:gosec // Test allocated C string pointer.
		f.allocNames[ptr] = buf
		*(*unsafe.Pointer)(args[3].Ptr) = ptr
		return 0
	case ortSlotAllocatorFree:
		if _, ok := f.allocNames[args[1].Ptr]; ok {
			delete(f.allocNames, args[1].Ptr)
			f.namesFreed++
		}
		return 0
	case ortSlotCreateTensorWithDataAsOrtValue:
		elems := int(args[2].Val) / 4
		shapeLen := int(args[4].Val)
		cp := make([]float32, elems)
		copy(cp, unsafe.Slice((*float32)(args[1].Ptr), elems)) //nolint:gosec // Test float32 input slice.
		sh := make([]int64, shapeLen)
		copy(sh, unsafe.Slice((*int64)(args[3].Ptr), shapeLen)) //nolint:gosec // Test int64 shape slice.
		f.nextHandle++
		f.tensors[f.nextHandle] = cp
		f.shapes[f.nextHandle] = sh
		*(*uintptr)(args[6].Ptr) = f.nextHandle
		return 0
	case ortSlotRun:
		sess := args[0].Val
		inVal := *(*uintptr)(args[3].Ptr)
		inData := f.tensors[inVal]
		inShape := f.shapes[inVal]
		base := f.sessions[sess]
		var out []float32
		var outShape []int64
		switch base {
		case "melspectrogram.onnx":
			rows := max(1, len(inData)/160)
			out = make([]float32, rows*melBins)
			outShape = []int64{1, 1, int64(rows), melBins}
		case "embedding_model.onnx":
			batch := int(inShape[0])
			out = make([]float32, batch*embDim)
			outShape = []int64{int64(batch), 1, 1, embDim}
		default:
			out = []float32{f.clsScores[base]}
			outShape = []int64{1, 1}
		}
		if f.scalarOutput {
			out = []float32{0.77}
			outShape = nil
		} else if f.zeroDimOut {
			out = []float32{}
			outShape = []int64{1, 0}
		}
		f.nextHandle++
		f.tensors[f.nextHandle] = out
		f.shapes[f.nextHandle] = outShape
		*(*uintptr)(args[7].Ptr) = f.nextHandle
		return 0
	case ortSlotGetTensorTypeAndShape:
		*(*uintptr)(args[1].Ptr) = args[0].Val
		return 0
	case ortSlotGetDimensionsCount:
		sh := f.shapes[args[0].Val]
		*(*uintptr)(args[1].Ptr) = uintptr(len(sh))
		return 0
	case ortSlotGetDimensions:
		sh := f.shapes[args[0].Val]
		dst := unsafe.Slice((*int64)(args[1].Ptr), int(args[2].Val)) //nolint:gosec // Test int64 output shape buffer.
		copy(dst, sh)
		return 0
	case ortSlotGetTensorMutableData:
		buf := f.tensors[args[0].Val]
		if len(buf) == 0 {
			*(**float32)(args[1].Ptr) = nil
		} else {
			*(**float32)(args[1].Ptr) = &buf[0]
		}
		return 0
	case ortSlotReleaseTensorTypeAndShapeInfo:
		return 0
	case ortSlotReleaseValue:
		delete(f.tensors, args[0].Val)
		delete(f.shapes, args[0].Val)
		return 0
	case ortSlotReleaseSession:
		delete(f.sessions, args[0].Val)
		f.sessFreed++
		return 0
	case ortSlotReleaseSessionOptions:
		f.optsFreed++
		return 0
	case ortSlotReleaseMemoryInfo:
		f.memFreed++
		return 0
	case ortSlotReleaseEnv:
		f.envFreed++
		return 0
	}
	return 0
}

// Pipeline: Windows OrtApi runner initializes UTF-16 sessions and executes openWakeWord tensors
func TestPipelineWindowsOrtApiRunnerInitializesUTF16SessionsAndExecutesOpenWakeWordTensors(t *testing.T) {
	t.Parallel()

	// Verify exact byte offsets of critical OrtApi slots on 64-bit targets.
	var tbl ortAPITable
	baseAddr := uintptr(unsafe.Pointer(&tbl[0])) //nolint:gosec // Offset verification.
	for _, tc := range []struct {
		slot       int
		wantOffset uintptr
	}{
		{ortSlotGetErrorMessage, 16},
		{ortSlotCreateEnv, 24},
		{ortSlotCreateSession, 56},
		{ortSlotRun, 72},
		{ortSlotCreateSessionOptions, 80},
		{ortSlotSetIntraOpNumThreads, 192},
		{ortSlotSetInterOpNumThreads, 200},
		{ortSlotSessionGetInputName, 288},
		{ortSlotSessionGetOutputName, 296},
		{ortSlotCreateTensorWithDataAsOrtValue, 392},
		{ortSlotGetTensorMutableData, 408},
		{ortSlotGetDimensionsCount, 488},
		{ortSlotGetDimensions, 496},
		{ortSlotGetTensorTypeAndShape, 520},
		{ortSlotCreateCPUMemoryInfo, 552},
		{ortSlotAllocatorFree, 608},
		{ortSlotGetAllocatorWithDefaultOptions, 624},
		{ortSlotReleaseEnv, 736},
		{ortSlotReleaseStatus, 744},
		{ortSlotReleaseMemoryInfo, 752},
		{ortSlotReleaseSession, 760},
		{ortSlotReleaseValue, 768},
		{ortSlotReleaseTensorTypeAndShapeInfo, 792},
		{ortSlotReleaseSessionOptions, 800},
	} {
		got := uintptr(unsafe.Pointer(&tbl[tc.slot])) - baseAddr //nolint:gosec // Offset check.
		if got != tc.wantOffset {
			t.Fatalf("slot %d byte offset = %d, want %d", tc.slot, got, tc.wantOffset)
		}
	}

	rt := newFakeOrtRuntime()
	wakeDir := filepath.Join(t.TempDir(), "wake_модели")
	runner, err := NewOrtAPIRunner(rt.binding(), wakeDir)
	if err != nil {
		t.Fatalf("NewOrtAPIRunner() error = %v", err)
	}
	if !slices.Equal(rt.requestedVer, []uintptr{17, 16, 15}) {
		t.Fatalf("GetApi fallback versions = %v, want [17 16 15]", rt.requestedVer)
	}
	if rt.optsFreed != 1 {
		t.Fatalf("optsFreed = %d, want 1", rt.optsFreed)
	}

	// End-to-end integration with WakeWord DSP over OrtAPIRunner.
	now := time.Unix(1_700_000_000, 0)
	w, err := newWakeWordWithRunner(runner, 0.5, time.Second, func() time.Time { return now })
	if err != nil {
		t.Fatalf("newWakeWordWithRunner() error = %v", err)
	}
	voiced := make([]byte, wakeStepBytes)
	for i := 0; i+1 < len(voiced); i += 2 {
		voiced[i], voiced[i+1] = 0x58, 0x02 // 600 little-endian
	}
	var hit float32
	for range 4 {
		hit = w.Feed(voiced)
	}
	if hit < 0.9 {
		t.Fatalf("WakeWord hit via OrtAPIRunner = %v, want >= 0.9", hit)
	}

	// Verify scalar and zero-dimension tensor reads and empty input guard.
	if _, err := runner.RunEmbedding(nil, 0); err == nil {
		t.Fatal("RunEmbedding(empty) succeeded, want error")
	}
	rt.scalarOutput = true
	if score, err := runner.RunClassifiers(make([]float32, featWindowRows*embDim)); err != nil || score < 0.7 {
		t.Fatalf("scalar RunClassifiers = (%v, %v), want >=0.7", score, err)
	}
	rt.scalarOutput = false
	rt.zeroDimOut = true
	if out, err := runner.RunEmbedding(make([]float32, melWindowRows*melBins), 1); err != nil || len(out) != 0 {
		t.Fatalf("zeroDim RunEmbedding = (%v, %v), want empty nil", out, err)
	}
	rt.zeroDimOut = false

	if err := w.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if rt.sessFreed != 5 || rt.namesFreed != 10 || rt.memFreed != 1 || rt.envFreed != 1 || rt.libClosed != 1 {
		t.Fatalf("cleanup counts: sess=%d names=%d mem=%d env=%d lib=%d", rt.sessFreed, rt.namesFreed, rt.memFreed, rt.envFreed, rt.libClosed)
	}

	// Exercise error branches and status message formatting + ReleaseStatus.
	if _, err := NewOrtAPIRunner(OrtBinding{}, wakeDir); err == nil {
		t.Fatal("expected error for empty OrtBinding")
	}
	for _, failSlot := range []int{
		ortSlotCreateEnv,
		ortSlotGetAllocatorWithDefaultOptions,
		ortSlotCreateCPUMemoryInfo,
		ortSlotCreateSessionOptions,
		ortSlotSetIntraOpNumThreads,
		ortSlotSetInterOpNumThreads,
		ortSlotCreateSession,
		ortSlotSessionGetInputName,
		ortSlotSessionGetOutputName,
	} {
		bad := newFakeOrtRuntime()
		bad.failSlot = failSlot
		_, err := NewOrtAPIRunner(bad.binding(), wakeDir)
		if err == nil || !strings.Contains(err.Error(), "synthetic ort failure") {
			t.Fatalf("failSlot %d error = %v, want synthetic ort failure", failSlot, err)
		}
		if bad.statusFreed == 0 || bad.libClosed != 1 {
			t.Fatalf("failSlot %d leaked status (%d) or lib (%d)", failSlot, bad.statusFreed, bad.libClosed)
		}
	}

	noVer := newFakeOrtRuntime()
	noVer.maxSupported = 13
	if _, err := NewOrtAPIRunner(noVer.binding(), wakeDir); err == nil {
		t.Fatal("expected unsupported OrtApi version error")
	}
	noCls := newFakeOrtRuntime()
	noCls.clsScores = nil
	if _, err := NewOrtAPIRunner(noCls.binding(), wakeDir); err == nil {
		t.Fatal("expected missing classifier models error")
	}
	if _, err := encodeUTF16Z("bad\x00path"); err == nil {
		t.Fatal("expected NUL byte error in encodeUTF16Z")
	}
}

type fakeOpusDLL struct {
	failEncCreate bool
	failDecCreate bool
	negEncode     bool
	negDecode     bool
	encFreed      int
	decFreed      int
	closed        int
}

func (f *fakeOpusDLL) binding() OpusBinding {
	return OpusBinding{
		Call:           f.call,
		EncoderCreate:  1,
		Encode:         2,
		EncoderDestroy: 3,
		DecoderCreate:  4,
		Decode:         5,
		DecoderDestroy: 6,
		CloseLib: func() error {
			f.closed++
			return nil
		},
	}
}

func (f *fakeOpusDLL) call(fn uintptr, args ...CArg) uintptr {
	switch fn {
	case 1: // opus_encoder_create
		if args[0].Val != sampleRate || args[1].Val != 1 || args[2].Val != opusAppVOIP {
			*(*int32)(args[3].Ptr) = -1
			return 0
		}
		if f.failEncCreate {
			*(*int32)(args[3].Ptr) = -7
			return 0
		}
		*(*int32)(args[3].Ptr) = 0
		return 0xE1
	case 2: // opus_encode
		if f.negEncode {
			return uintptr(uint32(0xFFFFFFFE)) // -2 zero-extended in 64-bit RAX as on Windows x64
		}
		src := unsafe.Slice((*byte)(args[1].Ptr), 12) //nolint:gosec // Test PCM input slice.
		dst := unsafe.Slice((*byte)(args[3].Ptr), 12) //nolint:gosec // Test Opus output slice.
		copy(dst, src)
		return 12
	case 3: // opus_encoder_destroy
		f.encFreed++
		return 0
	case 4: // opus_decoder_create
		if f.failDecCreate {
			*(*int32)(args[2].Ptr) = -3
			return 0
		}
		*(*int32)(args[2].Ptr) = 0
		return 0xD1
	case 5: // opus_decode
		if f.negDecode {
			return uintptr(uint32(0xFFFFFFFF)) // -1 zero-extended in 64-bit RAX
		}
		inLen := int(args[2].Val)
		src := unsafe.Slice((*byte)(args[1].Ptr), inLen)      //nolint:gosec // Test Opus input slice.
		dst := unsafe.Slice((*byte)(args[3].Ptr), frameBytes) //nolint:gosec // Test PCM output slice.
		clear(dst)
		copy(dst, src)
		return frameSamples
	case 6: // opus_decoder_destroy
		f.decFreed++
		return 0
	}
	return 0
}

// Pipeline: CGO-free Windows Opus DLL codec frames 20ms 16kHz PCM and resolves DLL search paths
func TestPipelineCGOFreeWindowsOpusDLLCodecFrames20ms16kHzPCMAndResolvesDLLSearchPaths(t *testing.T) {
	t.Parallel()

	explicit := ResolveWindowsOpusPaths("/a/onnxruntime.dll", "/b/duq-node.exe", "/custom/opus.dll")
	if !slices.Equal(explicit, []string{"/custom/opus.dll"}) {
		t.Fatalf("ResolveWindowsOpusPaths(explicit) = %v", explicit)
	}
	cands := ResolveWindowsOpusPaths(
		filepath.Join("voice", "lib", "onnxruntime.dll"),
		filepath.Join("bin", "duq-node.exe"),
	)
	wantCands := []string{
		filepath.Join("voice", "lib", "opus.dll"),
		filepath.Join("bin", "opus.dll"),
		"opus.dll",
	}
	if !slices.Equal(cands, wantCands) {
		t.Fatalf("ResolveWindowsOpusPaths() = %v, want %v", cands, wantCands)
	}
	dedup := ResolveWindowsOpusPaths(
		filepath.Join("same", "onnxruntime.dll"),
		filepath.Join("same", "duq-node.exe"),
	)
	if len(dedup) != 2 {
		t.Fatalf("ResolveWindowsOpusPaths(dedup) = %v, want 2 entries", dedup)
	}

	fake := &fakeOpusDLL{}
	codec, err := NewOpusDLLCodec(fake.binding())
	if err != nil {
		t.Fatalf("NewOpusDLLCodec() error = %v", err)
	}
	pcmIn := make([]byte, frameBytes)
	copy(pcmIn, []byte("hello-duq-20"))
	pkt, err := codec.Encode(pcmIn)
	if err != nil || string(pkt) != "hello-duq-20" {
		t.Fatalf("Encode() = (%q, %v)", pkt, err)
	}
	pcmOut, err := codec.Decode(pkt)
	if err != nil || len(pcmOut) != frameBytes || !bytes.HasPrefix(pcmOut, []byte("hello-duq-20")) {
		t.Fatalf("Decode() = (len=%d, %v)", len(pcmOut), err)
	}

	// Signed 32-bit negative C error codes in 64-bit RAX must return errors without panicking.
	fake.negEncode = true
	if _, err := codec.Encode(pcmIn); err == nil {
		t.Fatal("Encode(negative int32) succeeded, want error")
	}
	fake.negEncode = false
	fake.negDecode = true
	if _, err := codec.Decode(pkt); err == nil {
		t.Fatal("Decode(negative int32) succeeded, want error")
	}
	fake.negDecode = false

	if _, err := codec.Encode([]byte{1, 2}); err == nil {
		t.Fatal("Encode(short) succeeded, want error")
	}
	if _, err := codec.Decode(nil); err == nil {
		t.Fatal("Decode(empty) succeeded, want error")
	}
	if err := codec.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	if err := codec.Close(); err != nil {
		t.Fatalf("second Close() error = %v", err)
	}
	if fake.encFreed != 1 || fake.decFreed != 1 || fake.closed != 1 {
		t.Fatalf("opus cleanup = enc:%d dec:%d lib:%d", fake.encFreed, fake.decFreed, fake.closed)
	}
	if _, err := codec.Encode(pcmIn); err == nil {
		t.Fatal("Encode(after Close) succeeded, want error")
	}
	if _, err := codec.Decode(pkt); err == nil {
		t.Fatal("Decode(after Close) succeeded, want error")
	}

	if _, err := NewOpusDLLCodec(OpusBinding{}); err == nil {
		t.Fatal("NewOpusDLLCodec(empty) succeeded, want error")
	}
	failEnc := &fakeOpusDLL{failEncCreate: true}
	if _, err := NewOpusDLLCodec(failEnc.binding()); err == nil || failEnc.closed != 1 {
		t.Fatalf("failEnc = (%v, closed=%d)", err, failEnc.closed)
	}
	failDec := &fakeOpusDLL{failDecCreate: true}
	if _, err := NewOpusDLLCodec(failDec.binding()); err == nil || failDec.encFreed != 1 || failDec.closed != 1 {
		t.Fatalf("failDec = (%v, encFreed=%d, closed=%d)", err, failDec.encFreed, failDec.closed)
	}
}

type fakeWasapiPacket struct {
	data   []byte
	frames uint32
	flags  uint32
}

type fakeWasapiHarness struct {
	mu             sync.Mutex
	coInitHR       uintptr
	coCreateHR     uintptr
	failFn         map[uintptr]uintptr
	coInits        int
	coUninits      int
	failCommsRole  bool
	failClient2    bool
	bufferFrames   uint32
	paddingSeq     []uint32
	invalidateOnce bool
	setProps       []AudioClientProperties
	initFormats    []WaveFormatEx
	initFlags      []uint32
	capturePackets []fakeWasapiPacket
	scratchBuf     [64]byte
	renderBuf      [2048]byte
	rendered       []byte
	ops            []string
	enumVtbl       mmDeviceEnumeratorVtbl
	devVtbl        mmDeviceVtbl
	clientVtbl     audioClient2Vtbl
	capVtbl        audioCaptureClientVtbl
	renVtbl        audioRenderClientVtbl
	enumObj        mmDeviceEnumeratorObj
	devObj         mmDeviceObj
	clientObj      audioClient2Obj
	capObj         audioCaptureClientObj
	renObj         audioRenderClientObj
}

func newFakeWasapiHarness() *fakeWasapiHarness {
	h := &fakeWasapiHarness{bufferFrames: 4}
	for i := range h.scratchBuf {
		h.scratchBuf[i] = 0xAA // non-zero noise to verify AUDCLNT_BUFFERFLAGS_SILENT zeroes output
	}
	h.enumVtbl = mmDeviceEnumeratorVtbl{
		comUnknownVtbl:          comUnknownVtbl{Release: 10},
		GetDefaultAudioEndpoint: 11,
	}
	h.devVtbl = mmDeviceVtbl{
		comUnknownVtbl: comUnknownVtbl{Release: 20},
		Activate:       21,
	}
	h.clientVtbl = audioClient2Vtbl{
		comUnknownVtbl:      comUnknownVtbl{Release: 30},
		Initialize:          31,
		GetBufferSize:       32,
		GetCurrentPadding:   33,
		Start:               34,
		Stop:                35,
		Reset:               36,
		GetService:          37,
		SetClientProperties: 38,
	}
	h.capVtbl = audioCaptureClientVtbl{
		comUnknownVtbl:    comUnknownVtbl{Release: 40},
		GetBuffer:         41,
		ReleaseBuffer:     42,
		GetNextPacketSize: 43,
	}
	h.renVtbl = audioRenderClientVtbl{
		comUnknownVtbl: comUnknownVtbl{Release: 50},
		GetBuffer:      51,
		ReleaseBuffer:  52,
	}
	h.enumObj = mmDeviceEnumeratorObj{vtbl: &h.enumVtbl}
	h.devObj = mmDeviceObj{vtbl: &h.devVtbl}
	h.clientObj = audioClient2Obj{vtbl: &h.clientVtbl}
	h.capObj = audioCaptureClientObj{vtbl: &h.capVtbl}
	h.renObj = audioRenderClientObj{vtbl: &h.renVtbl}
	return h
}

func (h *fakeWasapiHarness) com() WasapiCOM {
	return WasapiCOM{
		Call:         h.call,
		PollInterval: time.Millisecond,
		CoInitializeEx: func(coinit uintptr) uintptr {
			h.mu.Lock()
			defer h.mu.Unlock()
			if coinit != coinitMultithreaded {
				return uintptr(0x80070057)
			}
			h.coInits++
			return h.coInitHR
		},
		CoUninitialize: func() {
			h.mu.Lock()
			h.coUninits++
			h.mu.Unlock()
		},
		CoCreateInstance: func(clsid, iid *ComGUID, ppv unsafe.Pointer) uintptr {
			h.mu.Lock()
			hr := h.coCreateHR
			h.mu.Unlock()
			if hr != 0 {
				return hr
			}
			if *clsid != clsidMMDeviceEnumerator() || *iid != iidIMMDeviceEnumerator() {
				return uintptr(0x80004002)
			}
			*(**mmDeviceEnumeratorObj)(ppv) = &h.enumObj
			return 0
		},
	}
}

func (h *fakeWasapiHarness) call(fn uintptr, args ...CArg) uintptr {
	h.mu.Lock()
	defer h.mu.Unlock()

	if hr, ok := h.failFn[fn]; ok && hr != 0 {
		return hr
	}

	switch fn {
	case 10, 20, 30, 40, 50:
		return 0
	case 11: // GetDefaultAudioEndpoint
		role := args[2].Val
		if role == eCommunications && h.failCommsRole {
			return uintptr(0x80070490) // E_NOTFOUND -> triggers eConsole fallback
		}
		*(**mmDeviceObj)(args[3].Ptr) = &h.devObj
		return 0
	case 21: // IMMDevice.Activate
		iid := *(*ComGUID)(args[1].Ptr)
		if iid == iidIAudioClient2() && h.failClient2 {
			return uintptr(0x80004002) // E_NOINTERFACE -> triggers IAudioClient fallback
		}
		if iid != iidIAudioClient2() && iid != iidIAudioClient() {
			return uintptr(0x80004002)
		}
		*(**audioClient2Obj)(args[4].Ptr) = &h.clientObj
		return 0
	case 38: // IAudioClient2.SetClientProperties
		h.setProps = append(h.setProps, *(*AudioClientProperties)(args[1].Ptr))
		return 0
	case 31: // IAudioClient.Initialize
		h.initFlags = append(h.initFlags, uint32(args[2].Val)) //nolint:gosec // StreamFlags DWORD.
		h.initFormats = append(h.initFormats, *(*WaveFormatEx)(args[5].Ptr))
		return 0
	case 32: // GetBufferSize
		*(*uint32)(args[1].Ptr) = h.bufferFrames
		return 0
	case 33: // GetCurrentPadding
		if h.invalidateOnce {
			h.invalidateOnce = false
			return uintptr(audclntEDeviceInvalidated)
		}
		var pad uint32
		if len(h.paddingSeq) > 0 {
			pad = h.paddingSeq[0]
			h.paddingSeq = h.paddingSeq[1:]
		}
		*(*uint32)(args[1].Ptr) = pad
		return 0
	case 34: // Start
		h.ops = append(h.ops, "Start")
		return 0
	case 35: // Stop
		h.ops = append(h.ops, "Stop")
		return 0
	case 36: // Reset
		h.ops = append(h.ops, "Reset")
		return 0
	case 37: // GetService
		iid := *(*ComGUID)(args[1].Ptr)
		switch iid {
		case iidIAudioCaptureClient():
			*(**audioCaptureClientObj)(args[2].Ptr) = &h.capObj
			return 0
		case iidIAudioRenderClient():
			*(**audioRenderClientObj)(args[2].Ptr) = &h.renObj
			return 0
		default:
			return uintptr(0x80004002)
		}
	case 43: // IAudioCaptureClient.GetNextPacketSize
		if len(h.capturePackets) == 0 {
			*(*uint32)(args[1].Ptr) = 0
			return 0
		}
		*(*uint32)(args[1].Ptr) = h.capturePackets[0].frames
		return 0
	case 41: // IAudioCaptureClient.GetBuffer
		pkt := h.capturePackets[0]
		copy(h.scratchBuf[:], pkt.data)
		*(**byte)(args[1].Ptr) = &h.scratchBuf[0]
		*(*uint32)(args[2].Ptr) = pkt.frames
		*(*uint32)(args[3].Ptr) = pkt.flags
		return 0
	case 42: // IAudioCaptureClient.ReleaseBuffer
		if len(h.capturePackets) > 0 {
			h.capturePackets = h.capturePackets[1:]
		}
		return 0
	case 51: // IAudioRenderClient.GetBuffer
		*(**byte)(args[2].Ptr) = &h.renderBuf[0]
		return 0
	case 52: // IAudioRenderClient.ReleaseBuffer
		frames := int(args[1].Val)
		h.rendered = append(h.rendered, h.renderBuf[:frames*wasapiBytesPerFrame]...)
		return 0
	}
	return 0
}

// Pipeline: Windows WASAPI communications audio streams 16kHz mono PCM, zero-fills silent packets, and flushes on barge-in
func TestPipelineWindowsWASAPICommunicationsAudioStreams16kHzMonoPCMZeroFillsSilentPacketsAndFlushesOnBargeIn(t *testing.T) {
	t.Parallel()

	// Verify exact C ABI layout of WaveFormatEx and AudioClientProperties.
	wfx := pcm16kMonoFormat()
	if wfx.WFormatTag != waveFormatPCM || wfx.NChannels != 1 || wfx.NSamplesPerSec != 16000 || wfx.NAvgBytesPerSec != 32000 || wfx.NBlockAlign != 2 || wfx.WBitsPerSample != 16 {
		t.Fatalf("pcm16kMonoFormat() = %+v", wfx)
	}
	if unsafe.Offsetof(wfx.WFormatTag) != 0 ||
		unsafe.Offsetof(wfx.NChannels) != 2 ||
		unsafe.Offsetof(wfx.NSamplesPerSec) != 4 ||
		unsafe.Offsetof(wfx.NAvgBytesPerSec) != 8 ||
		unsafe.Offsetof(wfx.NBlockAlign) != 12 ||
		unsafe.Offsetof(wfx.WBitsPerSample) != 14 ||
		unsafe.Offsetof(wfx.CbSize) != 16 {
		t.Fatal("WaveFormatEx field offsets do not match packed Win32 WAVEFORMATEX")
	}
	props := communicationsClientProps()
	if unsafe.Sizeof(props) != 16 || props.CbSize != 16 || props.ECategory != audioCategoryCommunications {
		t.Fatalf("AudioClientProperties = %+v (sizeof=%d)", props, unsafe.Sizeof(props))
	}
	var rawProps [16]byte
	binary.LittleEndian.PutUint32(rawProps[0:4], props.CbSize)
	if binary.LittleEndian.Uint32(rawProps[0:4]) != 16 {
		t.Fatalf("unexpected rawProps = %x", rawProps)
	}

	// 1. WasapiRecorder: eCommunications -> eConsole fallback, IAudioClient2 SetClientProperties, normal + SILENT packet zero-fill.
	capHarness := newFakeWasapiHarness()
	capHarness.failCommsRole = true
	capHarness.capturePackets = []fakeWasapiPacket{
		{data: []byte{0x11, 0x22, 0x33, 0x44}, frames: 2, flags: 0},
		{data: []byte{0xFF, 0xFF, 0xFF, 0xFF}, frames: 2, flags: audclntBufferFlagsSilent},
	}
	rec := &WasapiRecorder{COM: capHarness.com()}
	rc, err := rec.Capture(t.Context())
	if err != nil {
		t.Fatalf("WasapiRecorder.Capture() error = %v", err)
	}
	buf := make([]byte, 8)
	if _, err := io.ReadFull(rc, buf); err != nil {
		t.Fatalf("io.ReadFull(capture) error = %v", err)
	}
	wantCap := []byte{0x11, 0x22, 0x33, 0x44, 0x00, 0x00, 0x00, 0x00}
	if !bytes.Equal(buf, wantCap) {
		t.Fatalf("captured bytes = %x, want %x", buf, wantCap)
	}
	if err := rc.Close(); err != nil {
		t.Fatalf("capture Close() error = %v", err)
	}
	if len(capHarness.setProps) != 1 || capHarness.setProps[0].ECategory != audioCategoryCommunications {
		t.Fatalf("capture SetClientProperties = %+v", capHarness.setProps)
	}
	if len(capHarness.initFormats) != 1 || capHarness.initFormats[0].NSamplesPerSec != 16000 || capHarness.initFlags[0] != audclntStreamFlagsConvert {
		t.Fatalf("capture Initialize = (%+v, flags=0x%X)", capHarness.initFormats, capHarness.initFlags)
	}
	if capHarness.coInits != 1 || capHarness.coUninits != 1 {
		t.Fatalf("capture COM balance = (%d, %d), want (1, 1)", capHarness.coInits, capHarness.coUninits)
	}

	// 2. WasapiPlayer: IAudioClient fallback, full-buffer padding wait, chunking, AUDCLNT_E_DEVICE_INVALIDATED recovery, and Stop+Reset+Start Flush.
	playHarness := newFakeWasapiHarness()
	playHarness.failClient2 = true
	playHarness.coInitHR = uintptr(rpcEChangedMode) // RPC_E_CHANGED_MODE skips CoUninitialize
	playHarness.bufferFrames = 2                    // 4 bytes per buffer -> forces multi-chunk writes
	playHarness.paddingSeq = []uint32{2, 0, 1, 0}   // first full (2), then empty (0), then 1 frame left, then 0
	player := &WasapiPlayer{COM: playHarness.com()}

	// Pre-start Flush and empty WritePCM are fast no-ops.
	if err := player.Flush(); err != nil {
		t.Fatalf("idle Flush() error = %v", err)
	}
	if err := player.WritePCM(t.Context(), nil); err != nil {
		t.Fatalf("WritePCM(nil) error = %v", err)
	}
	if err := player.WritePCM(t.Context(), []byte{1, 2, 3}); err == nil {
		t.Fatal("WritePCM(odd) succeeded, want error")
	}

	payload1 := []byte{1, 2, 3, 4, 5, 6}
	if err := player.WritePCM(t.Context(), payload1); err != nil {
		t.Fatalf("WritePCM(payload1) error = %v", err)
	}

	// Simulate device invalidation (e.g. Bluetooth headset hot-plug) during next WritePCM.
	playHarness.mu.Lock()
	playHarness.invalidateOnce = true
	playHarness.mu.Unlock()
	payload2 := []byte{7, 8, 9, 10}
	if err := player.WritePCM(t.Context(), payload2); err != nil {
		t.Fatalf("WritePCM(after invalidation) error = %v", err)
	}
	if !bytes.Equal(playHarness.rendered, append(payload1, payload2...)) {
		t.Fatalf("rendered = %v, want %v", playHarness.rendered, append(payload1, payload2...))
	}

	// Flush executes Stop -> Reset -> Start in exact order.
	playHarness.mu.Lock()
	playHarness.ops = nil
	playHarness.mu.Unlock()
	if err := player.Flush(); err != nil {
		t.Fatalf("active Flush() error = %v", err)
	}
	playHarness.mu.Lock()
	flushOps := slices.Clone(playHarness.ops)
	playHarness.mu.Unlock()
	if !slices.Equal(flushOps, []string{"Stop", "Reset", "Start"}) {
		t.Fatalf("Flush() ops = %v, want [Stop Reset Start]", flushOps)
	}

	if err := player.Close(); err != nil {
		t.Fatalf("player Close() error = %v", err)
	}
	if err := player.Close(); err != nil {
		t.Fatalf("second player Close() error = %v", err)
	}
	if err := player.WritePCM(t.Context(), []byte{1, 2}); err == nil {
		t.Fatal("WritePCM(after Close) succeeded, want error")
	}
	if playHarness.coUninits != 0 {
		t.Fatalf("RPC_E_CHANGED_MODE called CoUninitialize %d times, want 0", playHarness.coUninits)
	}

	// Incomplete COM binding fails fast on Capture and WritePCM.
	badRec := &WasapiRecorder{}
	if _, err := badRec.Capture(context.Background()); err == nil {
		t.Fatal("Capture(empty COM) succeeded, want error")
	}
	badPlay := &WasapiPlayer{}
	if err := badPlay.WritePCM(t.Context(), []byte{1, 2}); err == nil {
		t.Fatal("WritePCM(empty COM) succeeded, want error")
	}
	if err := badPlay.Close(); err != nil {
		t.Fatalf("badPlay.Close() error = %v", err)
	}
}

func TestWindowsORTAndWASAPIErrorBranches(t *testing.T) {
	t.Parallel()

	// 1. OrtAPIRunner edge and runtime error branches.
	if cStringToGo(nil, 0) != "" {
		t.Fatal("cStringToGo(nil) must return empty string")
	}
	if _, err := NewOrtAPIRunner(OrtBinding{
		GetAPIBase: fakeFnGetAPIBase,
		Call:       func(uintptr, ...CArg) uintptr { return 0 },
		CallPtr:    func(uintptr, ...CArg) unsafe.Pointer { return nil },
	}, t.TempDir()); err == nil {
		t.Fatal("expected nil OrtGetApiBase error")
	}
	emptyBase := ortAPIBase{}
	if _, err := NewOrtAPIRunner(OrtBinding{
		GetAPIBase: fakeFnGetAPIBase,
		Call:       func(uintptr, ...CArg) uintptr { return 0 },
		CallPtr:    func(uintptr, ...CArg) unsafe.Pointer { return unsafe.Pointer(&emptyBase) }, //nolint:gosec // Test pointer.
	}, t.TempDir()); err == nil {
		t.Fatal("expected nil OrtApiBase.GetAPI error")
	}

	rt := newFakeOrtRuntime()
	bind := rt.binding()
	bind.CloseLib = nil
	runner, err := NewOrtAPIRunner(bind, t.TempDir())
	if err != nil {
		t.Fatalf("NewOrtAPIRunner() error = %v", err)
	}
	for _, slot := range []int{
		ortSlotCreateTensorWithDataAsOrtValue,
		ortSlotRun,
		ortSlotGetTensorTypeAndShape,
		ortSlotGetDimensionsCount,
		ortSlotGetDimensions,
		ortSlotGetTensorMutableData,
	} {
		rt.mu.Lock()
		rt.failSlot = slot
		rt.errMsg = []byte{0}
		rt.mu.Unlock()
		if _, _, err := runner.RunMel([]float32{1, 2}); err == nil {
			t.Fatalf("RunMel(failSlot=%d) succeeded, want error", slot)
		}
		if _, err := runner.RunClassifiers(make([]float32, featWindowRows*embDim)); err == nil {
			t.Fatalf("RunClassifiers(failSlot=%d) succeeded, want error", slot)
		}
	}
	rt.mu.Lock()
	rt.failSlot = ortSlotAllocatorFree
	rt.mu.Unlock()
	runner.freeAllocPtr(nil)
	if err := runner.Close(); err != nil {
		t.Fatalf("runner.Close() error = %v", err)
	}

	// 2. WASAPI COM initialization, endpoint open, packet read, render write, flush, and cancellation branches.
	if (WasapiCOM{}).pollDelay() != wasapiDefaultPoll {
		t.Fatal("pollDelay(0) must return wasapiDefaultPoll")
	}
	if aborted(nil) {
		t.Fatal("aborted(nil) must be false")
	}

	coFail := newFakeWasapiHarness()
	coFail.coInitHR = uintptr(0x80004005)
	if _, err := (&WasapiRecorder{COM: coFail.com()}).Capture(t.Context()); err == nil {
		t.Fatal("Capture(CoInitializeEx fail) succeeded, want error")
	}
	coCreateFail := newFakeWasapiHarness()
	coCreateFail.coCreateHR = uintptr(0x80004005)
	if _, err := (&WasapiRecorder{COM: coCreateFail.com()}).Capture(t.Context()); err == nil {
		t.Fatal("Capture(CoCreateInstance fail) succeeded, want error")
	}

	for _, failVtblFn := range []uintptr{11, 21, 31, 32, 34, 37} {
		ch := newFakeWasapiHarness()
		ch.failFn = map[uintptr]uintptr{failVtblFn: 0x80004005}
		if _, err := (&WasapiRecorder{COM: ch.com()}).Capture(t.Context()); err == nil {
			t.Fatalf("Capture(fail fn=%d) succeeded, want error", failVtblFn)
		}
		ph := newFakeWasapiHarness()
		ph.failFn = map[uintptr]uintptr{failVtblFn: 0x80004005}
		pl := &WasapiPlayer{COM: ph.com()}
		if err := pl.WritePCM(t.Context(), []byte{1, 2}); err == nil {
			t.Fatalf("WritePCM(fail fn=%d) succeeded, want error", failVtblFn)
		}
		if err := pl.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}

	// Capture runtime errors (GetNextPacketSize, GetBuffer, ReleaseBuffer) surface on Read.
	for _, capFn := range []uintptr{43, 41, 42} {
		ch := newFakeWasapiHarness()
		ch.capturePackets = []fakeWasapiPacket{{data: []byte{1, 2}, frames: 1}}
		ch.failFn = map[uintptr]uintptr{capFn: 0x80004005}
		rc, err := (&WasapiRecorder{COM: ch.com()}).Capture(t.Context())
		if err != nil {
			t.Fatalf("Capture() error = %v", err)
		}
		if _, err := rc.Read(make([]byte, 4)); err == nil {
			t.Fatalf("Read(fail capFn=%d) succeeded, want error", capFn)
		}
		if err := rc.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}

	// Render GetBuffer, ReleaseBuffer, Flush errors, device invalidation on Flush, and context cancel while buffer is full.
	for _, renFn := range []uintptr{51, 52} {
		ph := newFakeWasapiHarness()
		ph.failFn = map[uintptr]uintptr{renFn: 0x80004005}
		pl := &WasapiPlayer{COM: ph.com()}
		if err := pl.WritePCM(t.Context(), []byte{1, 2}); err == nil {
			t.Fatalf("WritePCM(fail renFn=%d) succeeded, want error", renFn)
		}
		if err := pl.Close(); err != nil {
			t.Fatalf("Close() error = %v", err)
		}
	}

	fh := newFakeWasapiHarness()
	fpl := &WasapiPlayer{COM: fh.com()}
	if err := fpl.WritePCM(t.Context(), []byte{1, 2}); err != nil {
		t.Fatalf("WritePCM() error = %v", err)
	}
	for _, flushFailFn := range []uintptr{35, 36, 34} {
		fh.mu.Lock()
		fh.failFn = map[uintptr]uintptr{flushFailFn: 0x80004005}
		fh.mu.Unlock()
		if err := fpl.Flush(); err == nil {
			t.Fatalf("Flush(fail fn=%d) succeeded, want error", flushFailFn)
		}
	}
	fh.mu.Lock()
	fh.failFn = map[uintptr]uintptr{35: uintptr(audclntEDeviceInvalidated)}
	fh.mu.Unlock()
	if err := fpl.Flush(); err != nil {
		t.Fatalf("Flush(AUDCLNT_E_DEVICE_INVALIDATED) = %v, want nil", err)
	}
	fh.mu.Lock()
	fh.failFn = nil
	fh.bufferFrames = 2
	fh.paddingSeq = []uint32{2, 2, 2, 2, 2, 2}
	fh.mu.Unlock()
	cancelCtx, cancel := context.WithTimeout(t.Context(), 3*time.Millisecond)
	defer cancel()
	if err := fpl.WritePCM(cancelCtx, []byte{1, 2, 3, 4}); err == nil {
		t.Fatal("WritePCM(full buffer timeout) succeeded, want context error")
	}
	if err := fpl.Close(); err != nil {
		t.Fatalf("fpl.Close() error = %v", err)
	}
}
