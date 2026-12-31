package host

import (
	_ "embed"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	hudBaseDPI      = 96
	hudBaseWidth    = 380
	hudBaseHeight   = 58
	hudActingH      = 108
	hudExpandedH    = 460
	hudMarginPx     = 24
	hudBorderBasePx = 4
)

//go:embed tray_active.png
var trayActivePNG []byte

//go:embed tray_muted.png
var trayMutedPNG []byte

func trayDuckPNG(muted bool) []byte {
	if muted {
		return trayMutedPNG
	}
	return trayActivePNG
}

func statusTooltip(phase string, muted bool) string {
	if muted {
		return "Duq — Muted"
	}
	switch strings.ToLower(strings.TrimSpace(phase)) {
	case "", "idle":
		return "Duq — Ready"
	case "listening":
		return "Duq — Listening"
	case "thinking":
		return "Duq — Thinking"
	case "speaking":
		return "Duq — Speaking"
	default:
		return "Duq — " + phase
	}
}

func scaleHUDPx(px, dpi int) int {
	if dpi <= 0 {
		dpi = hudBaseDPI
	}
	return (px*dpi + hudBaseDPI/2) / hudBaseDPI
}

func hudTargetHeight(expanded, acting bool) int {
	if expanded {
		return hudExpandedH
	}
	if acting {
		return hudActingH
	}
	return hudBaseHeight
}

func hudOverlayBounds(workLeft, workTop, workRight, workBottom, dpi int, expanded, acting bool) (x, y, w, h int) {
	cssH := hudTargetHeight(expanded, acting)
	w = scaleHUDPx(hudBaseWidth, dpi)
	h = scaleHUDPx(cssH, dpi)
	margin := scaleHUDPx(hudMarginPx, dpi)
	x = workLeft + margin
	if workRight-workLeft > w+margin {
		x = workRight - w - margin
	}
	y = workTop + margin
	if workBottom-workTop > h+margin {
		y = workBottom - h - margin
	}
	return x, y, w, h
}

func hudAnchorResize(curLeft, curBottom, workLeft, workTop, workRight, workBottom, dpi int, expanded, acting bool) (x, y, w, h int) {
	cssH := hudTargetHeight(expanded, acting)
	w = scaleHUDPx(hudBaseWidth, dpi)
	h = scaleHUDPx(cssH, dpi)
	x = clampHUDCoord(curLeft, workLeft, workRight-w)
	y = clampHUDCoord(curBottom-h, workTop, workBottom-h)
	return x, y, w, h
}

func clampHUDCoord(val, lo, hi int) int {
	if hi < lo {
		return lo
	}
	if val < lo {
		return lo
	}
	if val > hi {
		return hi
	}
	return val
}

func hudBorderStrips(screenW, screenH, dpi int) ([4]HudRect, bool) {
	t := max(1, scaleHUDPx(hudBorderBasePx, dpi))
	if screenW <= 2*t || screenH <= 2*t {
		return [4]HudRect{}, false
	}
	return [4]HudRect{
		{X: 0, Y: 0, W: screenW, H: t},
		{X: 0, Y: screenH - t, W: screenW, H: t},
		{X: 0, Y: t, W: t, H: screenH - 2*t},
		{X: screenW - t, Y: t, W: t, H: screenH - 2*t},
	}, true
}

func webview2ArchDir(goarch string) string {
	switch strings.ToLower(strings.TrimSpace(goarch)) {
	case "arm64":
		return "arm64"
	case "386":
		return "x86"
	default:
		return "x64"
	}
}

func compareDotVersions(a, b string) int {
	pa := strings.Split(strings.TrimSpace(a), ".")
	pb := strings.Split(strings.TrimSpace(b), ".")
	n := max(len(pa), len(pb))
	for i := range n {
		va := parseVersionPart(pa, i)
		vb := parseVersionPart(pb, i)
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func parseVersionPart(parts []string, idx int) int {
	if idx >= len(parts) {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(parts[idx]))
	if err != nil {
		return -1
	}
	return v
}

func lookupEnvAny(env func(string) (string, bool), keys ...string) string {
	if env == nil {
		return ""
	}
	for _, key := range keys {
		if v, ok := env(key); ok {
			if trimmed := strings.TrimSpace(v); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func webview2AppRoots(env func(string) (string, bool)) []string {
	var appRoots []string
	for _, keys := range [][]string{
		{"PROGRAMFILES(X86)", "ProgramFiles(x86)", "programfiles(x86)"},
		{"PROGRAMFILES", "ProgramFiles", "programfiles"},
		{"LOCALAPPDATA", "LocalAppData", "localappdata"},
	} {
		base := lookupEnvAny(env, keys...)
		if base == "" {
			continue
		}
		appRoots = append(appRoots,
			filepath.Join(base, "Microsoft", "EdgeWebView", "Application"),
			filepath.Join(base, "Microsoft", "EdgeCore"),
			filepath.Join(base, "Microsoft", "Edge", "Application"),
		)
	}
	return appRoots
}

func resolveWebView2DLL(
	regDirs, appRoots []string,
	goarch string,
	readDir func(string) ([]string, error),
	isFile func(string) bool,
) string {
	if isFile == nil {
		return ""
	}
	rel := filepath.Join("EBWebView", webview2ArchDir(goarch), "EmbeddedBrowserWebView.dll")
	for _, dir := range regDirs {
		trimmed := strings.TrimSpace(dir)
		if trimmed == "" {
			continue
		}
		cand := filepath.Join(trimmed, rel)
		if isFile(cand) {
			return cand
		}
	}
	if readDir == nil {
		return ""
	}
	return findWebView2InRoots(appRoots, rel, readDir, isFile)
}

func findWebView2InRoots(
	appRoots []string,
	rel string,
	readDir func(string) ([]string, error),
	isFile func(string) bool,
) string {
	for _, root := range appRoots {
		trimmed := strings.TrimSpace(root)
		if trimmed == "" {
			continue
		}
		entries, err := readDir(trimmed)
		if err != nil || len(entries) == 0 {
			continue
		}
		sorted := slices.Clone(entries)
		slices.SortFunc(sorted, func(a, b string) int {
			return compareDotVersions(b, a)
		})
		for _, ver := range sorted {
			cand := filepath.Join(trimmed, ver, rel)
			if isFile(cand) {
				return cand
			}
		}
	}
	return ""
}
