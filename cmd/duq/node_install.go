package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/duq-ecosystem/duq/internal/channel"
	"github.com/duq-ecosystem/duq/internal/client"
	"github.com/duq-ecosystem/duq/internal/nodes"
	nodesmanager "github.com/duq-ecosystem/duq/internal/nodes/manager"
	tunneltls "github.com/duq-ecosystem/duq/internal/tunnel/tls"
)

func (p program) newNodesManager(
	workCtx context.Context,
	cfg setup,
	db database,
	l nodes.Control,
	files nodes.FileTransfer,
	actions nodes.DeviceActions,
	connected func() map[string]bool,
	notify func(context.Context, string),
	startProgress func(context.Context, string) (channel.ProgressHandle, error),
) *nodesmanager.Manager {
	return nodesmanager.New(nodesmanager.Dependencies{
		Store:         db.nodes,
		Invites:       db.invites,
		Transfers:     db.transfers,
		Keys:          db.secrets,
		Control:       l,
		Files:         files,
		Actions:       actions,
		Connected:     connected,
		WorkCtx:       workCtx,
		Notify:        notify,
		StartProgress: startProgress,
		TLSPin: func(ctx context.Context) (string, error) {
			_, pin, err := tunneltls.EnsureCert(ctx, db.secrets)
			return pin, err
		},
		Revision:     p.revision,
		Arch:         runtime.GOARCH,
		ClientOrigin: string(cfg.ClientOrigin),
		CoreAddr:     coreNodesAddr(string(cfg.ClientOrigin), cfg.NodesPort, cfg.NodesAddr),
	})
}

func coreNodesAddr(clientOrigin, nodesPort, nodesAddr string) string {
	u, err := url.Parse(clientOrigin)
	host := ""
	if err == nil {
		host = u.Hostname()
	}
	port := strings.TrimSpace(nodesPort)
	if port == "" {
		if _, p, err := net.SplitHostPort(nodesAddr); err == nil {
			port = p
		}
	}
	if port == "" {
		port = "9090"
	}
	if host == "" {
		return "127.0.0.1:" + port
	}
	return net.JoinHostPort(host, port)
}

type nodeActionsAdapter struct {
	mgr *nodesmanager.Manager
}

func (a nodeActionsAdapter) Invite(ctx context.Context, name, title, description string) (client.NodeInvite, error) {
	offer, err := a.mgr.Invite(ctx, name, title, description)
	if err != nil {
		return client.NodeInvite{}, err
	}
	return client.NodeInvite{
		ID:                    offer.ID,
		Name:                  offer.Name,
		Title:                 offer.Title,
		Description:           offer.Description,
		InstallCommand:        offer.InstallCommand,
		WindowsInstallCommand: offer.WindowsInstallCommand,
		AndroidInstallURL:     offer.AndroidInstallURL,
		AndroidPairURL:        offer.AndroidPairURL,
		ExpiresAt:             offer.ExpiresAt.UTC().Format(time.RFC3339),
	}, nil
}

func (a nodeActionsAdapter) Rename(ctx context.Context, name, title string, description *string) (client.NodeStatus, error) {
	st, err := a.mgr.Rename(ctx, name, title, description)
	if err != nil {
		return client.NodeStatus{}, err
	}
	return client.NodeStatus{
		ID:          st.ID,
		Name:        st.Name,
		Title:       st.Title,
		Description: st.Description,
		Connected:   st.Connected,
		Voice:       st.Voice,
		Version:     st.Version,
		Upgradable:  st.Upgradable,
	}, nil
}

func (a nodeActionsAdapter) Upgrade(ctx context.Context, name, requestID string) (string, error) {
	return a.mgr.Upgrade(ctx, name, requestID)
}

func (a nodeActionsAdapter) Remove(ctx context.Context, name string) error {
	return a.mgr.Remove(ctx, name)
}

func nodeBinaryPath(hostOS, hostArch, targetOS, targetArch string) (string, bool) {
	if targetOS == "" {
		targetOS = hostOS
	}
	if targetArch == "" {
		targetArch = hostArch
	}
	if targetOS == hostOS && targetArch == hostArch {
		return nodePath, true
	}
	switch targetOS + "/" + targetArch {
	case "linux/arm64":
		return nodePath + "-linux-arm64", true
	case "windows/amd64":
		return nodePath + "-windows-amd64.exe", true
	default:
		return "", false
	}
}

func (o outside) readNodeTargetBinary(goos, goarch string) ([]byte, []byte, error) {
	if o.nodeTargetBinary != nil {
		return o.nodeTargetBinary(goos, goarch)
	}
	if o.nodeBinary == nil || o.nodeSignature == nil {
		return nil, nil, os.ErrNotExist
	}
	if (goos != "" && goos != runtime.GOOS) || (goarch != "" && goarch != runtime.GOARCH) {
		return nil, nil, os.ErrNotExist
	}
	data, err := o.nodeBinary()
	if err != nil {
		return nil, nil, err
	}
	sig, err := o.nodeSignature()
	if err != nil {
		return nil, nil, err
	}
	return data, sig, nil
}

func (o outside) readNodeBinaryOnly(goos, goarch string) ([]byte, error) {
	if o.nodeTargetBinary != nil {
		data, _, err := o.nodeTargetBinary(goos, goarch)
		return data, err
	}
	if o.nodeBinary == nil {
		return nil, os.ErrNotExist
	}
	if (goos != "" && goos != runtime.GOOS) || (goarch != "" && goarch != runtime.GOARCH) {
		return nil, os.ErrNotExist
	}
	return o.nodeBinary()
}

func nodeInstallHandler(mgr *nodesmanager.Manager, readBinary func() ([]byte, error), writeVoice func(io.Writer) error) http.Handler {
	var readTarget func(string, string) ([]byte, error)
	if readBinary != nil {
		readTarget = func(goos, goarch string) ([]byte, error) {
			if (goos != "" && goos != runtime.GOOS) || (goarch != "" && goarch != runtime.GOARCH) {
				return nil, os.ErrNotExist
			}
			return readBinary()
		}
	}
	return nodeTargetInstallHandler(mgr, readTarget, writeVoice)
}

func nodeTargetInstallHandler(mgr *nodesmanager.Manager, readBinary func(goos, goarch string) ([]byte, error), writeVoice func(io.Writer) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/node-install/")
		token, sub, hasSub := strings.Cut(rest, "/")
		if token == "" {
			http.NotFound(w, r)
			return
		}
		if !hasSub && r.Method == http.MethodGet {
			serveInviteScript(w, r, mgr, token)
			return
		}
		switch sub {
		case "install.ps1":
			serveWindowsInviteScript(w, r, mgr, token)
		case "android":
			serveAndroidInvitePage(w, r, mgr, token)
		case "duq-node":
			serveNodeBinary(w, r, mgr, token, readBinary)
		case "voice-assets.tar.gz":
			serveVoiceAssets(w, r, mgr, token, writeVoice)
		case "claim":
			serveNodeClaim(w, r, mgr, token)
		default:
			http.NotFound(w, r)
		}
	})
}

func serveInviteScript(w http.ResponseWriter, r *http.Request, mgr *nodesmanager.Manager, token string) {
	script, ok, err := mgr.Script(r.Context(), token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/x-shellscript; charset=utf-8")
	_, _ = io.WriteString(w, script) //nolint:errcheck,gosec // G705: non-HTML shell script response.
}

func serveWindowsInviteScript(w http.ResponseWriter, r *http.Request, mgr *nodesmanager.Manager, token string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	script, ok, err := mgr.WindowsScript(r.Context(), token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, script) //nolint:errcheck,gosec // G705: plain-text PowerShell script response.
}

func serveAndroidInvitePage(w http.ResponseWriter, r *http.Request, mgr *nodesmanager.Manager, token string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	page, ok, err := mgr.AndroidPage(r.Context(), token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, page) //nolint:errcheck,gosec // G705: HTML values are escaped with html.EscapeString in AndroidPage.
}

func serveNodeBinary(w http.ResponseWriter, r *http.Request, mgr *nodesmanager.Manager, token string, readBinary func(goos, goarch string) ([]byte, error)) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ok, err := mgr.ValidInvite(r.Context(), token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok || readBinary == nil {
		http.NotFound(w, r)
		return
	}
	data, err := readBinary(r.URL.Query().Get("os"), r.URL.Query().Get("arch"))
	if errors.Is(err, os.ErrNotExist) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(data) //nolint:errcheck // best-effort HTTP body write.
}

func serveVoiceAssets(w http.ResponseWriter, r *http.Request, mgr *nodesmanager.Manager, token string, writeVoice func(io.Writer) error) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ok, err := mgr.ValidInvite(r.Context(), token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok || writeVoice == nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	if err := writeVoice(w); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func serveNodeClaim(w http.ResponseWriter, r *http.Request, mgr *nodesmanager.Manager, token string) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	payload, ok, err := mgr.Claim(r.Context(), token)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, payload) //nolint:errcheck,gosec // G705: non-HTML plain-text env response.
}

func writeVoiceAssetsTarGz(w io.Writer) error {
	return writeVoiceAssetsTarGzFrom(w, "/opt/duq-voice/wake", "/opt/duq-voice/.venv/lib/python3.12/site-packages/onnxruntime/capi")
}

func writeVoiceAssetsTarGzFrom(w io.Writer, wakeDir, capiDir string) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	if err := addTarDir(tw, wakeDir, "wake"); err != nil {
		return errors.Join(err, tw.Close(), gz.Close())
	}
	if err := addOnnxRuntimeLibsFrom(tw, capiDir); err != nil {
		return errors.Join(err, tw.Close(), gz.Close())
	}
	return errors.Join(tw.Close(), gz.Close())
}

func addTarDir(tw *tar.Writer, srcDir, dstPrefix string) error {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := addTarFile(tw, filepath.Join(srcDir, entry.Name()), dstPrefix+"/"+entry.Name(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func addOnnxRuntimeLibsFrom(tw *tar.Writer, capiDir string) error {
	entries, err := os.ReadDir(capiDir)
	if err != nil {
		return err
	}
	var versioned string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "libonnxruntime") {
			continue
		}
		if strings.HasPrefix(name, "libonnxruntime.so.") {
			versioned = name
		}
		if err := addTarFile(tw, filepath.Join(capiDir, name), "lib/"+name, 0o755); err != nil {
			return err
		}
	}
	if versioned != "" {
		return tw.WriteHeader(&tar.Header{
			Name:     "lib/libonnxruntime.so",
			Typeflag: tar.TypeSymlink,
			Linkname: versioned,
			Mode:     0o777,
		})
	}
	return nil
}

func addTarFile(tw *tar.Writer, path, archiveName string, mode fs.FileMode) error {
	data, err := os.ReadFile(path) //nolint:gosec // fixed container asset directory paths.
	if err != nil {
		return err
	}
	if err := tw.WriteHeader(&tar.Header{
		Name: archiveName,
		Mode: int64(mode),
		Size: int64(len(data)),
	}); err != nil {
		return err
	}
	_, err = tw.Write(data)
	return err
}
