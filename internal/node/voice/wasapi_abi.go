//go:build (linux && cgo) || (windows && amd64)

package voice

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"
	"unsafe"
)

const (
	coinitMultithreaded         = 0
	clsctxAll                   = 0x17
	eRender                     = 0
	eCapture                    = 1
	eConsole                    = 0
	eCommunications             = 2
	audioCategoryCommunications = 3
	audclntShareModeShared      = 0
	audclntStreamFlagsConvert   = 0x80000000 | 0x08000000 // AUTOCONVERTPCM | SRC_DEFAULT_QUALITY
	audclntBufferFlagsSilent    = 0x2
	audclntEDeviceInvalidated   = uint32(0x88890004)
	rpcEChangedMode             = uint32(0x80010106)
	waveFormatPCM               = 1
	wasapiBytesPerFrame         = 2
	wasapiBufferDurationHNS     = 2_000_000 // 200 ms in 100-ns REFERENCE_TIME units
	wasapiDefaultPoll           = 5 * time.Millisecond
)

// ComGUID matches the Win32 GUID binary layout.
type ComGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

func clsidMMDeviceEnumerator() ComGUID {
	return ComGUID{0xBCDE0395, 0xE52F, 0x467C, [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
}

func iidIMMDeviceEnumerator() ComGUID {
	return ComGUID{0xA95664D2, 0x9614, 0x4F35, [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
}

func iidIAudioClient() ComGUID {
	return ComGUID{0x1CB9AD4C, 0xDBFA, 0x4C32, [8]byte{0xB1, 0x78, 0xC2, 0xF5, 0x68, 0xA7, 0x03, 0xB2}}
}

func iidIAudioClient2() ComGUID {
	return ComGUID{0x726778CD, 0xF60A, 0x4EDA, [8]byte{0x82, 0xDE, 0xE4, 0x76, 0x10, 0xCD, 0x78, 0xAA}}
}

func iidIAudioCaptureClient() ComGUID {
	return ComGUID{0xC8ADBD64, 0xE71E, 0x48A0, [8]byte{0xA4, 0xDE, 0x18, 0x5C, 0x39, 0x5C, 0xD3, 0x17}}
}

func iidIAudioRenderClient() ComGUID {
	return ComGUID{0xF294ACFC, 0x3146, 0x4483, [8]byte{0xA7, 0xBF, 0xAD, 0xDC, 0xA7, 0xC2, 0x60, 0xE2}}
}

// WaveFormatEx matches the Win32 WAVEFORMATEX header for 16 kHz mono s16le PCM.
type WaveFormatEx struct {
	WFormatTag      uint16
	NChannels       uint16
	NSamplesPerSec  uint32
	NAvgBytesPerSec uint32
	NBlockAlign     uint16
	WBitsPerSample  uint16
	CbSize          uint16
}

func pcm16kMonoFormat() WaveFormatEx {
	return WaveFormatEx{
		WFormatTag:      waveFormatPCM,
		NChannels:       1,
		NSamplesPerSec:  sampleRate,
		NAvgBytesPerSec: sampleRate * wasapiBytesPerFrame,
		NBlockAlign:     wasapiBytesPerFrame,
		WBitsPerSample:  16,
		CbSize:          0,
	}
}

// AudioClientProperties matches the Win32 AudioClientProperties struct (16 bytes).
type AudioClientProperties struct {
	CbSize     uint32
	BIsOffload int32
	ECategory  int32
	Options    int32
}

func communicationsClientProps() AudioClientProperties {
	return AudioClientProperties{
		CbSize:     16,
		BIsOffload: 0,
		ECategory:  audioCategoryCommunications,
		Options:    0,
	}
}

type comUnknownVtbl struct {
	QueryInterface uintptr
	AddRef         uintptr
	Release        uintptr
}

type mmDeviceEnumeratorVtbl struct {
	comUnknownVtbl
	EnumAudioEndpoints                     uintptr
	GetDefaultAudioEndpoint                uintptr
	GetDevice                              uintptr
	RegisterEndpointNotificationCallback   uintptr
	UnregisterEndpointNotificationCallback uintptr
}

type mmDeviceEnumeratorObj struct {
	vtbl *mmDeviceEnumeratorVtbl
}

type mmDeviceVtbl struct {
	comUnknownVtbl
	Activate          uintptr
	OpenPropertyStore uintptr
	GetID             uintptr
	GetState          uintptr
}

type mmDeviceObj struct {
	vtbl *mmDeviceVtbl
}

type audioClient2Vtbl struct {
	comUnknownVtbl
	Initialize          uintptr
	GetBufferSize       uintptr
	GetStreamLatency    uintptr
	GetCurrentPadding   uintptr
	IsFormatSupported   uintptr
	GetMixFormat        uintptr
	GetDevicePeriod     uintptr
	Start               uintptr
	Stop                uintptr
	Reset               uintptr
	SetEventHandle      uintptr
	GetService          uintptr
	IsOffloadCapable    uintptr
	SetClientProperties uintptr
	GetBufferSizeLimits uintptr
}

type audioClient2Obj struct {
	vtbl *audioClient2Vtbl
}

type audioCaptureClientVtbl struct {
	comUnknownVtbl
	GetBuffer         uintptr
	ReleaseBuffer     uintptr
	GetNextPacketSize uintptr
}

type audioCaptureClientObj struct {
	vtbl *audioCaptureClientVtbl
}

type audioRenderClientVtbl struct {
	comUnknownVtbl
	GetBuffer     uintptr
	ReleaseBuffer uintptr
}

type audioRenderClientObj struct {
	vtbl *audioRenderClientVtbl
}

// WasapiCOM binds Win32 COM entry points for WASAPI capture and render streams.
type WasapiCOM struct {
	Call             NativeCallFunc
	CoInitializeEx   func(coinit uintptr) uintptr
	CoUninitialize   func()
	CoCreateInstance func(clsid, iid *ComGUID, ppv unsafe.Pointer) uintptr
	PollInterval     time.Duration
}

func (c WasapiCOM) pollDelay() time.Duration {
	if c.PollInterval > 0 {
		return c.PollInterval
	}
	return wasapiDefaultPoll
}

func (c WasapiCOM) initThread() (func(), error) {
	if c.Call == nil || c.CoInitializeEx == nil || c.CoCreateInstance == nil {
		return nil, errors.New("wasapi: incomplete COM binding")
	}
	hr := c.CoInitializeEx(coinitMultithreaded)
	if uint32(hr) == rpcEChangedMode { //nolint:gosec // Low 32 bits hold Win32 HRESULT.
		return func() {}, nil
	}
	if hrFailed(hr) {
		return nil, fmt.Errorf("CoInitializeEx: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	return func() {
		if c.CoUninitialize != nil {
			c.CoUninitialize()
		}
	}, nil
}

func hrFailed(hr uintptr) bool {
	return int32(hr) < 0 //nolint:gosec // Win32 HRESULT sign bit is bit 31.
}

func comReleaseObj[T any](call NativeCallFunc, obj *T, releaseFn uintptr) {
	if obj != nil && releaseFn != 0 && call != nil {
		call(releaseFn, ptrArg(obj))
	}
}

func openWasapiClient(com WasapiCOM, dataFlow uintptr) (*audioClient2Obj, uint32, error) {
	devObj, err := resolveDefaultEndpoint(com, dataFlow)
	if err != nil {
		return nil, 0, err
	}
	defer comReleaseObj(com.Call, devObj, devObj.vtbl.Release)

	clientObj, isClient2, err := activateAudioClient(com, devObj)
	if err != nil {
		return nil, 0, err
	}
	if isClient2 && clientObj.vtbl.SetClientProperties != 0 {
		props := communicationsClientProps()
		com.Call(clientObj.vtbl.SetClientProperties, ptrArg(clientObj), ptrArg(&props))
	}
	wfx := pcm16kMonoFormat()
	hr := com.Call(
		clientObj.vtbl.Initialize,
		ptrArg(clientObj),
		valArg(audclntShareModeShared),
		valArg(audclntStreamFlagsConvert),
		valArg(wasapiBufferDurationHNS),
		valArg(0),
		ptrArg(&wfx),
		valArg(0),
	)
	if hrFailed(hr) {
		comReleaseObj(com.Call, clientObj, clientObj.vtbl.Release)
		return nil, 0, fmt.Errorf("IAudioClient.Initialize: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	var bufFrames uint32
	hr = com.Call(clientObj.vtbl.GetBufferSize, ptrArg(clientObj), ptrArg(&bufFrames))
	if hrFailed(hr) || bufFrames == 0 {
		comReleaseObj(com.Call, clientObj, clientObj.vtbl.Release)
		return nil, 0, fmt.Errorf("IAudioClient.GetBufferSize: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	return clientObj, bufFrames, nil
}

func resolveDefaultEndpoint(com WasapiCOM, dataFlow uintptr) (*mmDeviceObj, error) {
	clsid := clsidMMDeviceEnumerator()
	iid := iidIMMDeviceEnumerator()
	var enumObj *mmDeviceEnumeratorObj
	hr := com.CoCreateInstance(&clsid, &iid, unsafe.Pointer(&enumObj)) //nolint:gosec // Win32 COM out-pointer.
	if hrFailed(hr) || enumObj == nil {
		return nil, fmt.Errorf("CoCreateInstance(MMDeviceEnumerator): HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	defer comReleaseObj(com.Call, enumObj, enumObj.vtbl.Release)

	var devObj *mmDeviceObj
	hr = com.Call(enumObj.vtbl.GetDefaultAudioEndpoint, ptrArg(enumObj), valArg(dataFlow), valArg(eCommunications), ptrArg(&devObj))
	if hrFailed(hr) || devObj == nil {
		hr = com.Call(enumObj.vtbl.GetDefaultAudioEndpoint, ptrArg(enumObj), valArg(dataFlow), valArg(eConsole), ptrArg(&devObj))
	}
	if hrFailed(hr) || devObj == nil {
		return nil, fmt.Errorf("GetDefaultAudioEndpoint: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	return devObj, nil
}

func activateAudioClient(com WasapiCOM, devObj *mmDeviceObj) (*audioClient2Obj, bool, error) {
	iid2 := iidIAudioClient2()
	var clientObj *audioClient2Obj
	hr := com.Call(devObj.vtbl.Activate, ptrArg(devObj), ptrArg(&iid2), valArg(clsctxAll), valArg(0), ptrArg(&clientObj))
	if !hrFailed(hr) && clientObj != nil {
		return clientObj, true, nil
	}
	iid1 := iidIAudioClient()
	hr = com.Call(devObj.vtbl.Activate, ptrArg(devObj), ptrArg(&iid1), valArg(clsctxAll), valArg(0), ptrArg(&clientObj))
	if hrFailed(hr) || clientObj == nil {
		return nil, false, fmt.Errorf("IMMDevice.Activate(IAudioClient): HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	return clientObj, false, nil
}

// WasapiRecorder captures 16 kHz mono s16le PCM from the Windows communications microphone via WASAPI.
type WasapiRecorder struct {
	COM WasapiCOM
}

// Capture opens the WASAPI communications capture stream on a locked OS thread and returns an io.ReadCloser.
func (r *WasapiRecorder) Capture(ctx context.Context) (io.ReadCloser, error) {
	capCtx, cancel := context.WithCancel(ctx)
	pr, pw := io.Pipe()
	ready := make(chan error, 1)
	done := make(chan struct{})
	go r.captureThread(capCtx, pw, ready, done)

	if err := <-ready; err != nil {
		cancel()
		<-done
		return nil, errors.Join(err, pr.Close())
	}
	return &wasapiCaptureReader{pr: pr, cancel: cancel, done: done}, nil
}

func (r *WasapiRecorder) captureThread(ctx context.Context, pw *io.PipeWriter, ready chan<- error, done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)

	uninit, err := r.COM.initThread()
	if err != nil {
		ready <- err
		return
	}
	defer uninit()

	clientObj, capObj, err := r.openCaptureService()
	if err != nil {
		ready <- err
		return
	}
	defer comReleaseObj(r.COM.Call, clientObj, clientObj.vtbl.Release)
	defer comReleaseObj(r.COM.Call, capObj, capObj.vtbl.Release)

	if hr := r.COM.Call(clientObj.vtbl.Start, ptrArg(clientObj)); hrFailed(hr) {
		ready <- fmt.Errorf("IAudioClient.Start(capture): HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
		return
	}
	defer r.COM.Call(clientObj.vtbl.Stop, ptrArg(clientObj))

	ready <- nil
	loopErr := drainCaptureLoop(ctx, r.COM, capObj, pw)
	if errors.Is(loopErr, io.ErrClosedPipe) {
		loopErr = nil
	}
	if closeErr := pw.CloseWithError(loopErr); closeErr != nil {
		return
	}
}

func (r *WasapiRecorder) openCaptureService() (*audioClient2Obj, *audioCaptureClientObj, error) {
	clientObj, _, err := openWasapiClient(r.COM, eCapture)
	if err != nil {
		return nil, nil, err
	}
	iidCap := iidIAudioCaptureClient()
	var capObj *audioCaptureClientObj
	hr := r.COM.Call(clientObj.vtbl.GetService, ptrArg(clientObj), ptrArg(&iidCap), ptrArg(&capObj))
	if hrFailed(hr) || capObj == nil {
		comReleaseObj(r.COM.Call, clientObj, clientObj.vtbl.Release)
		return nil, nil, fmt.Errorf("GetService(IAudioCaptureClient): HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	return clientObj, capObj, nil
}

func drainCaptureLoop(ctx context.Context, com WasapiCOM, capObj *audioCaptureClientObj, pw *io.PipeWriter) error {
	poll := com.pollDelay()
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		wrote, err := drainAvailablePackets(com, capObj, pw)
		if err != nil {
			return err
		}
		if !wrote && !waitPoll(ctx, nil, poll) {
			return nil
		}
	}
}

func drainAvailablePackets(com WasapiCOM, capObj *audioCaptureClientObj, pw *io.PipeWriter) (bool, error) {
	wrote := false
	for {
		var packetFrames uint32
		hr := com.Call(capObj.vtbl.GetNextPacketSize, ptrArg(capObj), ptrArg(&packetFrames))
		if hrFailed(hr) {
			return wrote, fmt.Errorf("GetNextPacketSize: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
		}
		if packetFrames == 0 {
			return wrote, nil
		}
		chunk, err := readCapturePacket(com, capObj)
		if err != nil {
			return wrote, err
		}
		wrote = true
		if len(chunk) > 0 {
			if _, werr := pw.Write(chunk); werr != nil {
				return wrote, werr
			}
		}
	}
}

func readCapturePacket(com WasapiCOM, capObj *audioCaptureClientObj) ([]byte, error) {
	var pData *byte
	var numFrames, flags uint32
	hr := com.Call(
		capObj.vtbl.GetBuffer,
		ptrArg(capObj),
		ptrArg(&pData),
		ptrArg(&numFrames),
		ptrArg(&flags),
		valArg(0),
		valArg(0),
	)
	if hrFailed(hr) {
		return nil, fmt.Errorf("IAudioCaptureClient.GetBuffer: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	byteLen := int(numFrames) * wasapiBytesPerFrame
	var chunk []byte
	if byteLen > 0 {
		chunk = make([]byte, byteLen)
		if flags&audclntBufferFlagsSilent == 0 && pData != nil {
			copy(chunk, unsafe.Slice(pData, byteLen)) //nolint:gosec // WASAPI capture buffer valid until ReleaseBuffer.
		}
	}
	rhr := com.Call(capObj.vtbl.ReleaseBuffer, ptrArg(capObj), valArg(uintptr(numFrames)))
	if hrFailed(rhr) {
		return nil, fmt.Errorf("IAudioCaptureClient.ReleaseBuffer: HRESULT 0x%08X", uint32(rhr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	return chunk, nil
}

type wasapiCaptureReader struct {
	pr     *io.PipeReader
	cancel context.CancelFunc
	done   <-chan struct{}
	once   sync.Once
}

func (r *wasapiCaptureReader) Read(p []byte) (int, error) {
	return r.pr.Read(p)
}

func (r *wasapiCaptureReader) Close() error {
	var err error
	r.once.Do(func() {
		r.cancel()
		err = r.pr.Close()
		<-r.done
	})
	return err
}

// WasapiPlayer plays 16 kHz mono s16le PCM over WASAPI with instant Stop+Reset+Start barge-in Flush.
type WasapiPlayer struct {
	COM     WasapiCOM
	mu      sync.Mutex
	started bool
	closed  bool
	reqCh   chan wasapiPlayReq
	flushCh chan struct{}
	done    chan struct{}
}

type wasapiPlayReq struct {
	flush  bool
	pcm    []byte
	abort  <-chan struct{}
	cancel <-chan struct{}
	errFn  func() error
	resp   chan error
}

// WritePCM writes 16 kHz mono s16le PCM frames to the Windows communications render endpoint.
func (p *WasapiPlayer) WritePCM(ctx context.Context, pcm []byte) error {
	if len(pcm) == 0 {
		return nil
	}
	if len(pcm)%wasapiBytesPerFrame != 0 {
		return fmt.Errorf("wasapi write: odd PCM byte length %d", len(pcm))
	}
	reqCh, abortCh, doneCh, err := p.prepareWrite()
	if err != nil {
		return err
	}
	resp := make(chan error, 1)
	req := wasapiPlayReq{pcm: pcm, abort: abortCh, cancel: ctx.Done(), errFn: ctx.Err, resp: resp}
	select {
	case reqCh <- req:
	case <-ctx.Done():
		return ctx.Err()
	case <-doneCh:
		return errors.New("wasapi player closed")
	}
	select {
	case err := <-resp:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-doneCh:
		return errors.New("wasapi player closed")
	}
}

// Flush immediately stops, resets, and restarts the active WASAPI render buffer for instant barge-in silence.
func (p *WasapiPlayer) Flush() error {
	p.mu.Lock()
	if !p.started || p.closed {
		p.mu.Unlock()
		return nil
	}
	p.interruptLocked()
	reqCh, doneCh := p.reqCh, p.done
	p.mu.Unlock()

	resp := make(chan error, 1)
	select {
	case reqCh <- wasapiPlayReq{flush: true, resp: resp}:
		return <-resp
	case <-doneCh:
		return nil
	}
}

// Close flushes, stops, and releases the WASAPI render stream and its COM apartment thread.
func (p *WasapiPlayer) Close() error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	if !p.started {
		p.mu.Unlock()
		return nil
	}
	p.interruptLocked()
	close(p.reqCh)
	doneCh := p.done
	p.mu.Unlock()
	<-doneCh
	return nil
}

func (p *WasapiPlayer) prepareWrite() (chan wasapiPlayReq, <-chan struct{}, <-chan struct{}, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil, nil, nil, errors.New("wasapi player closed")
	}
	if !p.started {
		p.reqCh = make(chan wasapiPlayReq, 8)
		p.flushCh = make(chan struct{})
		p.done = make(chan struct{})
		p.started = true
		go p.renderThread(p.reqCh, p.done)
	}
	return p.reqCh, p.flushCh, p.done, nil
}

func (p *WasapiPlayer) interruptLocked() {
	if p.flushCh != nil {
		close(p.flushCh)
		p.flushCh = make(chan struct{})
	}
}

func (p *WasapiPlayer) renderThread(reqCh <-chan wasapiPlayReq, done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)

	uninit, initErr := p.COM.initThread()
	if initErr == nil {
		defer uninit()
	}
	st := wasapiRenderStream{com: p.COM}
	defer st.close()

	for req := range reqCh {
		if initErr != nil {
			req.resp <- initErr
			continue
		}
		if req.flush {
			req.resp <- st.flush()
		} else {
			req.resp <- st.writeWithRecovery(req.cancel, req.errFn, req.abort, req.pcm)
		}
	}
}

type wasapiRenderStream struct {
	com          WasapiCOM
	client       *audioClient2Obj
	render       *audioRenderClientObj
	bufferFrames uint32
}

func (s *wasapiRenderStream) ensureOpen() error {
	if s.client != nil && s.render != nil {
		return nil
	}
	clientObj, bufFrames, err := openWasapiClient(s.com, eRender)
	if err != nil {
		return err
	}
	iidRen := iidIAudioRenderClient()
	var renObj *audioRenderClientObj
	hr := s.com.Call(clientObj.vtbl.GetService, ptrArg(clientObj), ptrArg(&iidRen), ptrArg(&renObj))
	if hrFailed(hr) || renObj == nil {
		comReleaseObj(s.com.Call, clientObj, clientObj.vtbl.Release)
		return fmt.Errorf("GetService(IAudioRenderClient): HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	if hr = s.com.Call(clientObj.vtbl.Start, ptrArg(clientObj)); hrFailed(hr) {
		comReleaseObj(s.com.Call, renObj, renObj.vtbl.Release)
		comReleaseObj(s.com.Call, clientObj, clientObj.vtbl.Release)
		return fmt.Errorf("IAudioClient.Start(render): HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	s.client = clientObj
	s.render = renObj
	s.bufferFrames = bufFrames
	return nil
}

func (s *wasapiRenderStream) writeWithRecovery(cancel <-chan struct{}, errFn func() error, abort <-chan struct{}, pcm []byte) error {
	invalidated, err := s.writeChunks(cancel, errFn, abort, pcm)
	if !invalidated {
		return err
	}
	s.close()
	_, retryErr := s.writeChunks(cancel, errFn, abort, pcm)
	return retryErr
}

func (s *wasapiRenderStream) writeChunks(cancel <-chan struct{}, errFn func() error, abort <-chan struct{}, pcm []byte) (bool, error) {
	if err := s.ensureOpen(); err != nil {
		return false, err
	}
	poll := s.com.pollDelay()
	offset := 0
	rem := uint32(len(pcm) / wasapiBytesPerFrame) //nolint:gosec // PCM frame count fits in uint32.
	for rem > 0 {
		avail, done, inv, err := s.waitAvailableFrames(cancel, errFn, abort, poll)
		if err != nil || done {
			return inv, err
		}
		n := min(rem, avail)
		byteLen := int(n) * wasapiBytesPerFrame
		if inv, err := s.writeBufferSlice(n, pcm[offset:offset+byteLen]); err != nil {
			return inv, err
		}
		offset += byteLen
		rem -= n
	}
	return false, nil
}

func (s *wasapiRenderStream) waitAvailableFrames(cancel <-chan struct{}, errFn func() error, abort <-chan struct{}, poll time.Duration) (uint32, bool, bool, error) {
	for {
		if aborted(abort) {
			return 0, true, false, nil
		}
		if errFn != nil && errFn() != nil {
			return 0, true, false, errFn()
		}
		avail, inv, err := s.availableFrames()
		if err != nil || avail > 0 {
			return avail, false, inv, err
		}
		if !waitChannelPoll(cancel, abort, poll) {
			if aborted(abort) || errFn == nil {
				return 0, true, false, nil
			}
			return 0, true, false, errFn()
		}
	}
}

func (s *wasapiRenderStream) availableFrames() (uint32, bool, error) {
	var padding uint32
	hr := s.com.Call(s.client.vtbl.GetCurrentPadding, ptrArg(s.client), ptrArg(&padding))
	if hrFailed(hr) {
		code := uint32(hr) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
		return 0, code == audclntEDeviceInvalidated, fmt.Errorf("GetCurrentPadding: HRESULT 0x%08X", code)
	}
	if s.bufferFrames <= padding {
		return 0, false, nil
	}
	return s.bufferFrames - padding, false, nil
}

func (s *wasapiRenderStream) writeBufferSlice(frames uint32, src []byte) (bool, error) {
	var pData *byte
	hr := s.com.Call(s.render.vtbl.GetBuffer, ptrArg(s.render), valArg(uintptr(frames)), ptrArg(&pData))
	if hrFailed(hr) || pData == nil {
		code := uint32(hr) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
		return code == audclntEDeviceInvalidated, fmt.Errorf("IAudioRenderClient.GetBuffer: HRESULT 0x%08X", code)
	}
	copy(unsafe.Slice(pData, len(src)), src) //nolint:gosec // WASAPI render buffer valid until ReleaseBuffer.
	rhr := s.com.Call(s.render.vtbl.ReleaseBuffer, ptrArg(s.render), valArg(uintptr(frames)), valArg(0))
	if hrFailed(rhr) {
		code := uint32(rhr) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
		return code == audclntEDeviceInvalidated, fmt.Errorf("IAudioRenderClient.ReleaseBuffer: HRESULT 0x%08X", code)
	}
	return false, nil
}

func (s *wasapiRenderStream) flush() error {
	if s.client == nil {
		return nil
	}
	if hr := s.com.Call(s.client.vtbl.Stop, ptrArg(s.client)); hrFailed(hr) {
		if uint32(hr) == audclntEDeviceInvalidated { //nolint:gosec // Low 32 bits hold Win32 HRESULT.
			s.close()
			return nil
		}
		return fmt.Errorf("IAudioClient.Stop: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	if hr := s.com.Call(s.client.vtbl.Reset, ptrArg(s.client)); hrFailed(hr) {
		return fmt.Errorf("IAudioClient.Reset: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	if hr := s.com.Call(s.client.vtbl.Start, ptrArg(s.client)); hrFailed(hr) {
		return fmt.Errorf("IAudioClient.Start: HRESULT 0x%08X", uint32(hr)) //nolint:gosec // Low 32 bits hold Win32 HRESULT.
	}
	return nil
}

func (s *wasapiRenderStream) close() {
	if s.render != nil {
		comReleaseObj(s.com.Call, s.render, s.render.vtbl.Release)
		s.render = nil
	}
	if s.client != nil {
		s.com.Call(s.client.vtbl.Stop, ptrArg(s.client))
		comReleaseObj(s.com.Call, s.client, s.client.vtbl.Release)
		s.client = nil
	}
	s.bufferFrames = 0
}

func aborted(ch <-chan struct{}) bool {
	if ch == nil {
		return false
	}
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func waitPoll(ctx context.Context, abort <-chan struct{}, d time.Duration) bool {
	return waitChannelPoll(ctx.Done(), abort, d)
}

func waitChannelPoll(cancel, abort <-chan struct{}, d time.Duration) bool {
	waitCtx, stop := context.WithTimeout(context.Background(), d)
	defer stop()
	select {
	case <-cancel:
		return false
	case <-abort:
		return false
	case <-waitCtx.Done():
		return true
	}
}
