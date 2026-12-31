package voice

import (
	"archive/tar"
	"archive/zip"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Default NuGet package URLs, entries, and SHA-256 digests for Windows x64 voice runtime DLLs.
const (
	DefaultWindowsOnnxNuGetURL = "https://www.nuget.org/api/v2/package/Microsoft.ML.OnnxRuntime/1.20.1"
	DefaultWindowsOnnxEntry    = "runtimes/win-x64/native/onnxruntime.dll"
	DefaultWindowsOnnxSHA256   = "4cb41e89b8bf30578e1dd95e9c40292d61974a4bfcd666409302c4f0c5aa8ce0"

	DefaultWindowsOpusNuGetURL = "https://www.nuget.org/api/v2/package/DSharpPlus.Natives.Opus/1.6.1.34"
	DefaultWindowsOpusEntry    = "runtimes/win-x64/native/opus.dll"
	DefaultWindowsOpusSHA256   = "dbb2197d6bff666bf2c1ae24da8a028eefb74ce7b28e2a0abce27a4827ac82f4"

	defaultWakeThreshold  = 0.5
	bootstrapHTTPTimeout  = 45 * time.Second
	maxBootstrapAssetSize = 128 << 20 // 128 MiB per downloaded or extracted asset
)

// BootstrapOptions configures zero-touch Windows voice asset provisioning for already-paired nodes.
type BootstrapOptions struct {
	DataDir       string
	Env           func(string) (string, bool)
	ClientOrigin  string
	CoreAddr      string
	NodeID        string
	NodeName      string
	NodeKey       string
	WakeThreshold float32
	Transport     http.RoundTripper
	OnnxURL       string
	OnnxSHA256    string
	OpusURL       string
	OpusSHA256    string
}

// EnsureWindowsVoiceAssets verifies or provisions openWakeWord ONNX models, onnxruntime.dll, and opus.dll.
func EnsureWindowsVoiceAssets(ctx context.Context, opts BootstrapOptions) (Config, error) {
	dataDir, err := resolveBootstrapDataDir(opts.DataDir, opts.Env)
	if err != nil {
		return Config{}, err
	}
	threshold := opts.WakeThreshold
	if threshold <= 0 {
		threshold = defaultWakeThreshold
	}
	wakeDir := filepath.Join(dataDir, "wake")
	libDir := filepath.Join(dataDir, "lib")
	onnxDLL := filepath.Join(libDir, "onnxruntime.dll")
	opusDLL := filepath.Join(libDir, "opus.dll")
	onnxSHA := strings.ToLower(cmp.Or(strings.TrimSpace(opts.OnnxSHA256), DefaultWindowsOnnxSHA256))
	opusSHA := strings.ToLower(cmp.Or(strings.TrimSpace(opts.OpusSHA256), DefaultWindowsOpusSHA256))

	wakeReady := hasWakeModels(wakeDir)
	onnxReady := fileMatchesSHA256(onnxDLL, onnxSHA)
	opusReady := fileMatchesSHA256(opusDLL, opusSHA)
	if wakeReady && onnxReady && opusReady {
		return Config{WakeDir: wakeDir, WakeThreshold: threshold, OnnxLib: onnxDLL}, nil
	}
	if err := provisionWindowsAssets(ctx, opts, wakeDir, libDir, onnxDLL, opusDLL, onnxSHA, opusSHA, wakeReady, onnxReady, opusReady); err != nil {
		return Config{}, err
	}
	return Config{WakeDir: wakeDir, WakeThreshold: threshold, OnnxLib: onnxDLL}, nil
}

func provisionWindowsAssets(
	ctx context.Context,
	opts BootstrapOptions,
	wakeDir, libDir, onnxDLL, opusDLL, onnxSHA, opusSHA string,
	wakeReady, onnxReady, opusReady bool,
) error {
	if opts.Transport == nil {
		return errors.New("windows voice bootstrap: missing HTTP transport")
	}
	if err := os.MkdirAll(wakeDir, 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(libDir, 0o700); err != nil {
		return err
	}
	client := &http.Client{Transport: opts.Transport, Timeout: bootstrapHTTPTimeout}
	if !wakeReady {
		if err := fetchWakeModels(ctx, client, opts, wakeDir); err != nil {
			return err
		}
	}
	if !onnxReady {
		onnxURL := cmp.Or(strings.TrimSpace(opts.OnnxURL), DefaultWindowsOnnxNuGetURL)
		if err := installNuGetDLL(ctx, client, onnxURL, DefaultWindowsOnnxEntry, onnxDLL, onnxSHA); err != nil {
			return err
		}
	}
	if !opusReady {
		opusURL := cmp.Or(strings.TrimSpace(opts.OpusURL), DefaultWindowsOpusNuGetURL)
		if err := installNuGetDLL(ctx, client, opusURL, DefaultWindowsOpusEntry, opusDLL, opusSHA); err != nil {
			return err
		}
	}
	return nil
}

func resolveBootstrapDataDir(dataDir string, env func(string) (string, bool)) (string, error) {
	if trimmed := strings.TrimSpace(dataDir); trimmed != "" {
		return trimmed, nil
	}
	if env != nil {
		if localAppData, ok := env("LOCALAPPDATA"); ok && strings.TrimSpace(localAppData) != "" {
			return filepath.Join(strings.TrimSpace(localAppData), "Duq", "voice"), nil
		}
	}
	return "", errors.New("windows voice bootstrap: LOCALAPPDATA is not set")
}

func resolveBootstrapOrigin(clientOrigin, coreAddr string) (string, error) {
	if origin := strings.TrimRight(strings.TrimSpace(clientOrigin), "/"); origin != "" {
		return origin, nil
	}
	addr := strings.TrimSpace(coreAddr)
	if addr == "" {
		return "", errors.New("windows voice bootstrap: missing client origin and core address")
	}
	host, _, err := net.SplitHostPort(addr)
	if err != nil || strings.TrimSpace(host) == "" {
		return "", fmt.Errorf("windows voice bootstrap: cannot derive origin from core address %q", coreAddr)
	}
	if strings.Contains(host, ":") {
		return (&url.URL{Scheme: "https", Host: "[" + host + "]"}).String(), nil
	}
	return (&url.URL{Scheme: "https", Host: host}).String(), nil
}

func resolveBootstrapAuth(nodeID, nodeName, nodeKey string) (string, error) {
	ref := cmp.Or(strings.TrimSpace(nodeID), strings.TrimSpace(nodeName))
	key := strings.TrimSpace(nodeKey)
	if ref == "" || key == "" {
		return "", errors.New("windows voice bootstrap: missing node credentials")
	}
	return "node " + ref + ":" + key, nil
}

func hasWakeModels(wakeDir string) bool {
	if !isNonEmptyRegularFile(filepath.Join(wakeDir, "melspectrogram.onnx")) ||
		!isNonEmptyRegularFile(filepath.Join(wakeDir, "embedding_model.onnx")) {
		return false
	}
	entries, err := os.ReadDir(wakeDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || name == "melspectrogram.onnx" || name == "embedding_model.onnx" {
			continue
		}
		if strings.HasSuffix(strings.ToLower(name), ".onnx") && isNonEmptyRegularFile(filepath.Join(wakeDir, name)) {
			return true
		}
	}
	return false
}

func isNonEmptyRegularFile(filePath string) bool {
	st, err := os.Stat(filePath)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

func fileMatchesSHA256(filePath, expectedHex string) bool {
	f, err := os.Open(filePath) //nolint:gosec // G304: fixed DLL filename inside the node's local voice directory.
	if err != nil {
		return false
	}
	h := sha256.New()
	_, copyErr := io.Copy(h, io.LimitReader(f, maxBootstrapAssetSize))
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		return false
	}
	return hex.EncodeToString(h.Sum(nil)) == expectedHex
}

func fetchWakeModels(ctx context.Context, client *http.Client, opts BootstrapOptions, wakeDir string) (err error) {
	origin, err := resolveBootstrapOrigin(opts.ClientOrigin, opts.CoreAddr)
	if err != nil {
		return err
	}
	authHeader, err := resolveBootstrapAuth(opts.NodeID, opts.NodeName, opts.NodeKey)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+"/node-voice-assets.tar.gz", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", authHeader)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("windows voice bootstrap: GET /node-voice-assets.tar.gz returned %d", resp.StatusCode)
	}
	if err := extractWakeTarGz(resp.Body, wakeDir); err != nil {
		return err
	}
	if !hasWakeModels(wakeDir) {
		return errors.New("windows voice bootstrap: archive missing required wake ONNX models")
	}
	return nil
}

func extractWakeTarGz(src io.Reader, wakeDir string) (err error) {
	gz, err := gzip.NewReader(io.LimitReader(src, maxBootstrapAssetSize))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, gz.Close()) }()
	tr := tar.NewReader(gz)
	for {
		hdr, nextErr := tr.Next()
		if errors.Is(nextErr, io.EOF) {
			return nil
		}
		if nextErr != nil {
			return nextErr
		}
		base, want, cleanErr := cleanWakeEntryName(hdr.Name)
		if cleanErr != nil {
			return cleanErr
		}
		if !want || hdr.Typeflag != tar.TypeReg {
			continue
		}
		if err := writeAtomicFile(wakeDir, base, tr); err != nil {
			return err
		}
	}
}

func cleanWakeEntryName(raw string) (string, bool, error) {
	if strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "\\") || strings.Contains(raw, "..") {
		return "", false, fmt.Errorf("windows voice bootstrap: unsafe tar entry %q", raw)
	}
	norm := path.Clean(strings.ReplaceAll(raw, "\\", "/"))
	base, ok := strings.CutPrefix(norm, "wake/")
	if !ok || base == "" || strings.Contains(base, "/") || !strings.HasSuffix(strings.ToLower(base), ".onnx") {
		return "", false, nil
	}
	return base, true, nil
}

func writeAtomicFile(dir, base string, src io.Reader) (err error) {
	tmp, err := os.CreateTemp(dir, base+".*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() {
		if tmpPath != "" {
			err = errors.Join(err, removeIfExists(tmpPath))
		}
	}()
	if err := errors.Join(copyLimited(tmp, src, maxBootstrapAssetSize), tmp.Close()); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, base)); err != nil {
		return err
	}
	tmpPath = ""
	return nil
}

func installNuGetDLL(ctx context.Context, client *http.Client, pkgURL, entryPath, destPath, expectedSHA string) (err error) {
	libDir := filepath.Dir(destPath)
	base := filepath.Base(destPath)
	pkgPath, err := downloadToTempFile(ctx, client, libDir, base+".*.nupkg", pkgURL)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeIfExists(pkgPath)) }()
	return extractVerifiedZipEntry(pkgPath, entryPath, destPath, expectedSHA)
}

func downloadToTempFile(ctx context.Context, client *http.Client, dir, pattern, targetURL string) (tmpPath string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, resp.Body.Close()) }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("windows voice bootstrap: GET %s returned %d", targetURL, resp.StatusCode)
	}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := errors.Join(copyLimited(f, resp.Body, maxBootstrapAssetSize), f.Close()); err != nil {
		return "", errors.Join(err, removeIfExists(name))
	}
	return name, nil
}

func extractVerifiedZipEntry(pkgPath, entryPath, destPath, expectedSHA string) (err error) {
	zr, err := zip.OpenReader(pkgPath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, zr.Close()) }()
	for _, f := range zr.File {
		if strings.ReplaceAll(f.Name, "\\", "/") != entryPath {
			continue
		}
		return writeVerifiedZipFile(f, destPath, expectedSHA)
	}
	return fmt.Errorf("windows voice bootstrap: missing %s in NuGet archive", entryPath)
}

func writeVerifiedZipFile(zf *zip.File, destPath, expectedSHA string) (err error) {
	rc, err := zf.Open()
	if err != nil {
		return err
	}
	base := filepath.Base(destPath)
	out, err := os.CreateTemp(filepath.Dir(destPath), base+".*.tmp")
	if err != nil {
		return errors.Join(err, rc.Close())
	}
	tmpPath := out.Name()
	defer func() {
		if tmpPath != "" {
			err = errors.Join(err, removeIfExists(tmpPath))
		}
	}()
	h := sha256.New()
	if err := errors.Join(copyLimited(io.MultiWriter(out, h), rc, maxBootstrapAssetSize), out.Close(), rc.Close()); err != nil {
		return err
	}
	actualSHA := hex.EncodeToString(h.Sum(nil))
	if actualSHA != expectedSHA {
		return fmt.Errorf("windows voice bootstrap: SHA-256 mismatch for %s: got %s, expected %s", base, actualSHA, expectedSHA)
	}
	if err := os.Rename(tmpPath, destPath); err != nil {
		return err
	}
	tmpPath = ""
	return nil
}

func removeIfExists(filePath string) error {
	if err := os.Remove(filePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func copyLimited(dst io.Writer, src io.Reader, maxBytes int64) error {
	n, err := io.Copy(dst, io.LimitReader(src, maxBytes+1))
	if err != nil {
		return err
	}
	if n > maxBytes {
		return fmt.Errorf("windows voice bootstrap: asset exceeds %d bytes", maxBytes)
	}
	return nil
}
