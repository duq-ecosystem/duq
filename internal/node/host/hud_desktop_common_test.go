package host

import (
	"bytes"
	"errors"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"
)

func TestStatusTooltip(t *testing.T) {
	t.Parallel()
	cases := []struct {
		phase string
		muted bool
		want  string
	}{
		{"", false, "Duq — Ready"},
		{"idle", false, "Duq — Ready"},
		{"listening", false, "Duq — Listening"},
		{"thinking", false, "Duq — Thinking"},
		{"speaking", false, "Duq — Speaking"},
		{"custom", false, "Duq — custom"},
		{"speaking", true, "Duq — Muted"},
	}
	for _, tc := range cases {
		if got := statusTooltip(tc.phase, tc.muted); got != tc.want {
			t.Fatalf("statusTooltip(%q, %v) = %q, want %q", tc.phase, tc.muted, got, tc.want)
		}
	}
}

func TestHUDGeometryHelpers(t *testing.T) {
	t.Parallel()
	if scaleHUDPx(380, 0) != 380 || scaleHUDPx(380, -1) != 380 || scaleHUDPx(1, 120) != 1 || scaleHUDPx(380, 144) != 570 {
		t.Fatal("scaleHUDPx mismatch")
	}
	x, y, w, h := hudOverlayBounds(0, 0, 1920, 1032, 96, false, false)
	if x != 1516 || y != 950 || w != 380 || h != 58 {
		t.Fatalf("collapsed bounds = (%d,%d,%d,%d)", x, y, w, h)
	}
	x, y, w, h = hudOverlayBounds(0, 0, 1920, 1032, 96, false, true)
	if x != 1516 || y != 900 || w != 380 || h != 108 {
		t.Fatalf("acting bounds = (%d,%d,%d,%d)", x, y, w, h)
	}
	x, y, w, h = hudOverlayBounds(0, 0, 1920, 1032, 96, true, false)
	if x != 1516 || y != 548 || w != 380 || h != 460 {
		t.Fatalf("expanded idle bounds = (%d,%d,%d,%d)", x, y, w, h)
	}
	x, y, w, h = hudOverlayBounds(0, 0, 1920, 1032, 96, true, true)
	if x != 1516 || y != 548 || w != 380 || h != 460 {
		t.Fatalf("expanded bounds = (%d,%d,%d,%d)", x, y, w, h)
	}
	dx, dy, dw, dh := hudOverlayBounds(0, 0, 2560, 1440, 144, false, false)
	if dx != 1954 || dy != 1317 || dw != 570 || dh != 87 {
		t.Fatalf("144dpi bounds = (%d,%d,%d,%d)", dx, dy, dw, dh)
	}
	// Exact boundary: workWidth == w + margin (404) stays left-anchored, +1 right-anchors.
	bx, by, _, _ := hudOverlayBounds(10, 20, 10+404, 20+82, 96, false, false)
	if bx != 34 || by != 44 {
		t.Fatalf("exact boundary bounds = (%d,%d), want (34,44)", bx, by)
	}
	bx2, by2, _, _ := hudOverlayBounds(10, 20, 10+405, 20+83, 96, false, false)
	if bx2 != 11 || by2 != 21 {
		t.Fatalf("boundary+1 bounds = (%d,%d), want (11,21)", bx2, by2)
	}
	ax, ay, aw, ah := hudAnchorResize(1500, 1000, 10, 20, 1920, 1032, 96, false, false)
	if ax != 1500 || ay != 942 || aw != 380 || ah != 58 {
		t.Fatalf("anchor collapse = (%d,%d,%d,%d)", ax, ay, aw, ah)
	}
	axAct, ayAct, awAct, ahAct := hudAnchorResize(1500, 1000, 10, 20, 1920, 1032, 96, false, true)
	if axAct != 1500 || ayAct != 892 || awAct != 380 || ahAct != 108 {
		t.Fatalf("anchor acting = (%d,%d,%d,%d)", axAct, ayAct, awAct, ahAct)
	}
	ax2, ay2, aw2, ah2 := hudAnchorResize(2000, 2000, 10, 20, 1920, 1032, 144, false, false)
	if ax2 != 1350 || ay2 != 945 || aw2 != 570 || ah2 != 87 {
		t.Fatalf("144dpi anchor clamp = (%d,%d,%d,%d)", ax2, ay2, aw2, ah2)
	}
	if clampHUDCoord(5, 10, 5) != 10 || clampHUDCoord(5, 10, 10) != 10 || clampHUDCoord(5, 10, 20) != 10 ||
		clampHUDCoord(10, 10, 20) != 10 || clampHUDCoord(15, 10, 20) != 15 || clampHUDCoord(20, 10, 20) != 20 || clampHUDCoord(25, 10, 20) != 20 {
		t.Fatal("clampHUDCoord boundary mismatch")
	}
	if _, ok := hudBorderStrips(8, 1080, 96); ok {
		t.Fatal("hudBorderStrips(8, 1080) = ok, want false")
	}
	if _, ok := hudBorderStrips(1920, 8, 96); ok {
		t.Fatal("hudBorderStrips(1920, 8) = ok, want false")
	}
	strips, ok := hudBorderStrips(1920, 1080, 96)
	if !ok ||
		strips[0] != (HudRect{X: 0, Y: 0, W: 1920, H: 4}) ||
		strips[1] != (HudRect{X: 0, Y: 1076, W: 1920, H: 4}) ||
		strips[2] != (HudRect{X: 0, Y: 4, W: 4, H: 1072}) ||
		strips[3] != (HudRect{X: 1916, Y: 4, W: 4, H: 1072}) {
		t.Fatalf("hudBorderStrips(1920, 1080, 96) = (%+v, %v)", strips, ok)
	}
	stripsHi, ok := hudBorderStrips(2560, 1440, 144)
	if !ok || stripsHi[0].H != 6 || stripsHi[2].W != 6 || stripsHi[3].X != 2554 {
		t.Fatalf("hudBorderStrips(2560, 1440, 144) = (%+v, %v)", stripsHi, ok)
	}
}

func TestResolveWebView2DLL(t *testing.T) {
	t.Parallel()
	if webview2ArchDir("arm64") != "arm64" || webview2ArchDir("386") != "x86" || webview2ArchDir("amd64") != "x64" {
		t.Fatal("webview2ArchDir mismatch")
	}
	if compareDotVersions("131.0.2903.112", "120.0.2210.91") <= 0 ||
		compareDotVersions("1.0", "1.2") != -1 ||
		compareDotVersions("1.bad", "1.0") != -1 ||
		compareDotVersions("120.0.1", "120.0") <= 0 ||
		compareDotVersions("120.0", "120.0.0") != 0 ||
		compareDotVersions("bad", "1.0") >= 0 {
		t.Fatal("compareDotVersions mismatch")
	}

	regHit := filepath.Join("C:\\WebView", "EBWebView", "x64", "EmbeddedBrowserWebView.dll")
	gotReg := resolveWebView2DLL(
		[]string{" ", "C:\\WebView"},
		nil,
		"amd64",
		nil,
		func(p string) bool { return p == regHit },
	)
	if gotReg != regHit {
		t.Fatalf("reg hit = %q, want %q", gotReg, regHit)
	}

	vNew := filepath.Join("/roots/edge", "131.0.2", "EBWebView", "arm64", "EmbeddedBrowserWebView.dll")
	vOld := filepath.Join("/roots/edge", "129.0.1", "EBWebView", "arm64", "EmbeddedBrowserWebView.dll")
	gotRoot := resolveWebView2DLL(
		nil,
		[]string{"", "/roots/missing", "/roots/empty", "/roots/edge"},
		"arm64",
		func(dir string) ([]string, error) {
			switch dir {
			case "/roots/missing":
				return nil, errors.New("missing")
			case "/roots/empty":
				return nil, nil
			default:
				return []string{"129.0.1", "131.0.2"}, nil
			}
		},
		func(p string) bool { return p == vNew || p == vOld },
	)
	if gotRoot != vNew {
		t.Fatalf("root sorted hit = %q, want %q", gotRoot, vNew)
	}
	if resolveWebView2DLL(nil, nil, "amd64", nil, nil) != "" {
		t.Fatal("nil isFile must return empty")
	}

	if lookupEnvAny(nil, "LOCALAPPDATA") != "" {
		t.Fatal("lookupEnvAny(nil) must return empty")
	}
	upperEnv := func(k string) (string, bool) {
		switch k {
		case "PROGRAMFILES(X86)":
			return " /pf86 ", true
		case "PROGRAMFILES":
			return "/pf", true
		case "LOCALAPPDATA":
			return "/local", true
		default:
			return "", false
		}
	}
	if got := lookupEnvAny(upperEnv, "MISSING", "LOCALAPPDATA", "LocalAppData"); got != "/local" {
		t.Fatalf("lookupEnvAny(upper) = %q, want /local", got)
	}
	mixedEnv := func(k string) (string, bool) {
		switch k {
		case "LOCALAPPDATA":
			return "   ", true
		case "LocalAppData":
			return "/mixed-local", true
		case "ProgramFiles(x86)":
			return "/mixed-pf86", true
		case "ProgramFiles":
			return "/mixed-pf", true
		default:
			return "", false
		}
	}
	if got := lookupEnvAny(mixedEnv, "LOCALAPPDATA", "LocalAppData"); got != "/mixed-local" {
		t.Fatalf("lookupEnvAny(mixed fallback) = %q, want /mixed-local", got)
	}
	rootsUpper := webview2AppRoots(upperEnv)
	rootsMixed := webview2AppRoots(mixedEnv)
	if len(rootsUpper) != 9 || rootsUpper[0] != filepath.Join("/pf86", "Microsoft", "EdgeWebView", "Application") ||
		rootsUpper[3] != filepath.Join("/pf", "Microsoft", "EdgeWebView", "Application") ||
		rootsUpper[6] != filepath.Join("/local", "Microsoft", "EdgeWebView", "Application") {
		t.Fatalf("webview2AppRoots(upper) = %v", rootsUpper)
	}
	if len(rootsMixed) != 9 || rootsMixed[0] != filepath.Join("/mixed-pf86", "Microsoft", "EdgeWebView", "Application") ||
		rootsMixed[3] != filepath.Join("/mixed-pf", "Microsoft", "EdgeWebView", "Application") ||
		rootsMixed[6] != filepath.Join("/mixed-local", "Microsoft", "EdgeWebView", "Application") {
		t.Fatalf("webview2AppRoots(mixed) = %v", rootsMixed)
	}
	if len(webview2AppRoots(nil)) != 0 {
		t.Fatal("webview2AppRoots(nil) must be empty")
	}
}

func TestTrayDuckPNG(t *testing.T) {
	t.Parallel()
	activeBytes := trayDuckPNG(false)
	mutedBytes := trayDuckPNG(true)
	if len(activeBytes) == 0 || len(mutedBytes) == 0 {
		t.Fatal("embedded PNG bytes must not be empty")
	}
	activeImg, err := png.Decode(bytes.NewReader(activeBytes))
	if err != nil {
		t.Fatal(err)
	}
	mutedImg, err := png.Decode(bytes.NewReader(mutedBytes))
	if err != nil {
		t.Fatal(err)
	}
	if b := activeImg.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Fatalf("bounds = %v, want 32x32", b)
	}
	if _, _, _, a := activeImg.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("corner (0,0) alpha = %d, want 0", a)
	}
	activeBody := color.NRGBAModel.Convert(activeImg.At(15, 20))
	mutedBody := color.NRGBAModel.Convert(mutedImg.At(15, 20))
	ab, ok1 := activeBody.(color.NRGBA)
	mb, ok2 := mutedBody.(color.NRGBA)
	if !ok1 || !ok2 || ab.R != 0xFF || ab.A != 0xFF || mb.A != 0x6B {
		t.Fatalf("body colors = (active=%+v, muted=%+v)", activeBody, mutedBody)
	}
	activeDot := color.NRGBAModel.Convert(activeImg.At(24, 24))
	mutedDot := color.NRGBAModel.Convert(mutedImg.At(24, 24))
	ad, ok3 := activeDot.(color.NRGBA)
	md, ok4 := mutedDot.(color.NRGBA)
	if !ok3 || !ok4 || ad.G <= ad.R || md.R <= md.G {
		t.Fatalf("badge dot colors = (active=%+v, muted=%+v)", activeDot, mutedDot)
	}
}
