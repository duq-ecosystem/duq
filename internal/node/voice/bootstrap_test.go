package voice

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func buildTestTarGz(t *testing.T, entries map[string][]byte, includeSymlink bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range entries {
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Typeflag: tar.TypeReg,
			Mode:     0o644,
			Size:     int64(len(body)),
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if includeSymlink {
		if err := tw.WriteHeader(&tar.Header{
			Name:     "lib/libonnxruntime.so",
			Typeflag: tar.TypeSymlink,
			Linkname: "libonnxruntime.so.1.20.0",
			Mode:     0o777,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func buildTestNuGetZip(t *testing.T, entryPath string, payload []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create(entryPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(payload); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Pipeline: Node-authenticated voice assets endpoint and Windows auto-bootstrapper provision wake models and verified DLLs
func TestPipelineEnsureWindowsVoiceAssetsProvisionsAndCachesZeroNetwork(t *testing.T) {
	t.Parallel()
	if DefaultWindowsOnnxSHA256 != "4cb41e89b8bf30578e1dd95e9c40292d61974a4bfcd666409302c4f0c5aa8ce0" {
		t.Fatalf("DefaultWindowsOnnxSHA256 = %q", DefaultWindowsOnnxSHA256)
	}
	if DefaultWindowsOpusSHA256 != "dbb2197d6bff666bf2c1ae24da8a028eefb74ce7b28e2a0abce27a4827ac82f4" {
		t.Fatalf("DefaultWindowsOpusSHA256 = %q", DefaultWindowsOpusSHA256)
	}

	tarGz := buildTestTarGz(t, map[string][]byte{
		"wake/melspectrogram.onnx":      []byte("mel-onnx"),
		"wake/embedding_model.onnx":     []byte("emb-onnx"),
		"wake/hey_duq.onnx":             []byte("cls-onnx"),
		"lib/libonnxruntime.so.1.20.0":  []byte("linux-so-ignored"),
		"wake/nested/ignored_file.onnx": []byte("nested-ignored"),
	}, true)
	onnxBytes := []byte("fake-win-x64-onnxruntime-dll")
	opusBytes := []byte("fake-win-x64-opus-dll")
	onnxZip := buildTestNuGetZip(t, DefaultWindowsOnnxEntry, onnxBytes)
	opusZip := buildTestNuGetZip(t, DefaultWindowsOpusEntry, opusBytes)

	var reqCount atomic.Int32
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		reqCount.Add(1)
		switch r.URL.String() {
		case "https://duq.example/node-voice-assets.tar.gz":
			if got := r.Header.Get("Authorization"); got != "node uuid-pc:secret-key" {
				return &http.Response{
					StatusCode: http.StatusUnauthorized,
					Body:       io.NopCloser(strings.NewReader("unauthorized")),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(tarGz)),
				Header:     http.Header{"Content-Type": []string{"application/gzip"}},
			}, nil
		case DefaultWindowsOnnxNuGetURL:
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(onnxZip)),
				Header:     make(http.Header),
			}, nil
		case DefaultWindowsOpusNuGetURL:
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(opusZip)),
				Header:     make(http.Header),
			}, nil
		default:
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(strings.NewReader("not found")),
				Header:     make(http.Header),
			}, nil
		}
	})

	localAppData := t.TempDir()
	opts := BootstrapOptions{
		Env: func(k string) (string, bool) {
			if k == "LOCALAPPDATA" {
				return localAppData, true
			}
			return "", false
		},
		CoreAddr:   "duq.example:9090",
		NodeID:     "uuid-pc",
		NodeName:   "pc",
		NodeKey:    "secret-key",
		Transport:  transport,
		OnnxSHA256: sha256Hex(onnxBytes),
		OpusSHA256: sha256Hex(opusBytes),
	}

	cfg, err := EnsureWindowsVoiceAssets(t.Context(), opts)
	if err != nil {
		t.Fatalf("EnsureWindowsVoiceAssets: %v", err)
	}
	wantDataDir := filepath.Join(localAppData, "Duq", "voice")
	if cfg.WakeDir != filepath.Join(wantDataDir, "wake") || cfg.OnnxLib != filepath.Join(wantDataDir, "lib", "onnxruntime.dll") || cfg.WakeThreshold != 0.5 {
		t.Fatalf("cfg = %+v", cfg)
	}
	if reqCount.Load() != 3 {
		t.Fatalf("reqCount = %d, want 3 (wake tar + onnx + opus)", reqCount.Load())
	}
	if !fileMatchesSHA256(filepath.Join(wantDataDir, "lib", "opus.dll"), sha256Hex(opusBytes)) {
		t.Fatal("opus.dll missing or SHA-256 mismatch")
	}

	// Second run hits fast local check with ZERO network calls (even with Transport: nil).
	opts.Transport = nil
	opts.WakeThreshold = 0.65
	cachedCfg, err := EnsureWindowsVoiceAssets(t.Context(), opts)
	if err != nil {
		t.Fatalf("cached EnsureWindowsVoiceAssets: %v", err)
	}
	if reqCount.Load() != 3 || cachedCfg.WakeThreshold != 0.65 {
		t.Fatalf("cached run reqCount=%d threshold=%v", reqCount.Load(), cachedCfg.WakeThreshold)
	}
}

func TestEnsureWindowsVoiceAssetsRejectsTamperedDLLAndUnsafeArchives(t *testing.T) {
	t.Parallel()
	validWake := buildTestTarGz(t, map[string][]byte{
		"wake/melspectrogram.onnx":  []byte("mel"),
		"wake/embedding_model.onnx": []byte("emb"),
		"wake/hey_duq.onnx":         []byte("cls"),
	}, false)
	badOnnxZip := buildTestNuGetZip(t, DefaultWindowsOnnxEntry, []byte("tampered-dll"))

	// 1. Tampered DLL fails against DefaultWindowsOnnxSHA256 and leaves no onnxruntime.dll or temp files behind.
	dataDir := t.TempDir()
	_, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{
		DataDir:      dataDir,
		ClientOrigin: "https://duq.example/",
		NodeName:     "pc",
		NodeKey:      "k1",
		OnnxURL:      "https://nuget.example/onnx.nupkg",
		OpusURL:      "https://nuget.example/opus.nupkg",
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case "https://duq.example/node-voice-assets.tar.gz":
				if r.Header.Get("Authorization") != "node pc:k1" {
					t.Fatalf("Authorization = %q, want node pc:k1", r.Header.Get("Authorization"))
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(validWake)), Header: make(http.Header)}, nil
			case "https://nuget.example/onnx.nupkg":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(badOnnxZip)), Header: make(http.Header)}, nil
			default:
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
			}
		}),
	})
	if err == nil || !strings.Contains(err.Error(), "SHA-256 mismatch") {
		t.Fatalf("tampered DLL err = %v, want SHA-256 mismatch", err)
	}
	libEntries, err := os.ReadDir(filepath.Join(dataDir, "lib"))
	if err != nil {
		t.Fatal(err)
	}
	if len(libEntries) != 0 {
		t.Fatalf("expected temp files cleaned in libDir after SHA-256 mismatch, found %v", libEntries)
	}

	// 2. Path traversal in tar archive is rejected.
	traversalTar := buildTestTarGz(t, map[string][]byte{
		"../evil.onnx": []byte("evil"),
	}, false)
	_, err = EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{
		DataDir:      t.TempDir(),
		ClientOrigin: "https://duq.example",
		NodeName:     "pc",
		NodeKey:      "k1",
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(traversalTar)), Header: make(http.Header)}, nil
		}),
	})
	if err == nil || !strings.Contains(err.Error(), "unsafe tar entry") {
		t.Fatalf("traversal tar err = %v, want unsafe tar entry", err)
	}

	// 3. Incomplete wake archive (missing classifier .onnx) is rejected.
	incompleteWake := buildTestTarGz(t, map[string][]byte{
		"wake/melspectrogram.onnx":  []byte("mel"),
		"wake/embedding_model.onnx": []byte("emb"),
	}, false)
	_, err = EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{
		DataDir:      t.TempDir(),
		ClientOrigin: "https://duq.example",
		NodeName:     "pc",
		NodeKey:      "k1",
		Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(incompleteWake)), Header: make(http.Header)}, nil
		}),
	})
	if err == nil || !strings.Contains(err.Error(), "missing required wake ONNX models") {
		t.Fatalf("incomplete wake err = %v, want missing required wake ONNX models", err)
	}

	// 4. Missing LOCALAPPDATA, missing transport, missing origin, and missing credentials errors.
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{}); err == nil {
		t.Fatal("expected error when DataDir and LOCALAPPDATA are empty")
	}
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{DataDir: t.TempDir()}); err == nil {
		t.Fatal("expected error when Transport is nil and assets missing")
	}
	noopTransport := roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
	})
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{DataDir: t.TempDir(), Transport: noopTransport}); err == nil {
		t.Fatal("expected error when ClientOrigin and CoreAddr are empty")
	}
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{DataDir: t.TempDir(), CoreAddr: "invalid-addr", Transport: noopTransport}); err == nil {
		t.Fatal("expected error when CoreAddr lacks host:port")
	}
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{DataDir: t.TempDir(), CoreAddr: "[2001:db8::1]:9090", Transport: noopTransport}); err == nil {
		t.Fatal("expected error when node credentials are empty")
	}
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{
		DataDir:   t.TempDir(),
		CoreAddr:  "[2001:db8::1]:9090",
		NodeName:  "pc",
		NodeKey:   "k1",
		Transport: noopTransport,
	}); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}

	// 5. Missing DLL entry inside NuGet zip and Opus download 404 after Onnx succeeds.
	wrongEntryZip := buildTestNuGetZip(t, "wrong/path.dll", []byte("dll"))
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{
		DataDir:      t.TempDir(),
		ClientOrigin: "https://duq.example",
		NodeName:     "pc",
		NodeKey:      "k1",
		OnnxURL:      "https://nuget.example/wrong.nupkg",
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if strings.HasSuffix(r.URL.Path, ".tar.gz") {
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(validWake)), Header: make(http.Header)}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(wrongEntryZip)), Header: make(http.Header)}, nil
		}),
	}); err == nil || !strings.Contains(err.Error(), "missing "+DefaultWindowsOnnxEntry) {
		t.Fatalf("missing zip entry err = %v", err)
	}

	goodOnnxBytes := []byte("onnx-ok")
	goodOnnxZip := buildTestNuGetZip(t, DefaultWindowsOnnxEntry, goodOnnxBytes)
	if _, err := EnsureWindowsVoiceAssets(t.Context(), BootstrapOptions{
		DataDir:      t.TempDir(),
		ClientOrigin: "https://duq.example",
		NodeName:     "pc",
		NodeKey:      "k1",
		OnnxURL:      "https://nuget.example/onnx.nupkg",
		OnnxSHA256:   sha256Hex(goodOnnxBytes),
		OpusURL:      "https://nuget.example/opus-404.nupkg",
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.String() {
			case "https://duq.example/node-voice-assets.tar.gz":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(validWake)), Header: make(http.Header)}, nil
			case "https://nuget.example/onnx.nupkg":
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(goodOnnxZip)), Header: make(http.Header)}, nil
			default:
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header)}, nil
			}
		}),
	}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("opus 404 err = %v", err)
	}
}
