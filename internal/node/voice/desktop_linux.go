//go:build linux && cgo

package voice

/*
#cgo LDFLAGS: -ldl
#include <dlfcn.h>
#include <stdint.h>
#include <stdlib.h>

typedef void (*fn_void)(void);
typedef int (*fn_init_check)(int*, char***);
typedef void* (*fn_ptr0)(void);
typedef void* (*fn_window_new)(int);
typedef void (*fn_set_str)(void*, const char*);
typedef void (*fn_set_bool)(void*, int);
typedef void (*fn_set_int2)(void*, int, int);
typedef void (*fn_container_add)(void*, void*);
typedef void* (*fn_widget_get_screen)(void*);
typedef void* (*fn_screen_get_rgba)(void*);
typedef void (*fn_widget_set_visual)(void*, void*);
typedef int (*fn_screen_dim)(void*);
typedef void (*fn_win_move)(void*, int, int);
typedef void (*fn_wv_load_uri)(void*, const char*);
typedef void (*fn_wv_set_bg)(void*, const double*);
typedef unsigned long (*fn_g_sig_connect)(void*, const char*, void*, void*, void*, int);
typedef unsigned int (*fn_g_idle_add)(int (*)(void*), void*);
typedef void* (*fn_ind_new)(const char*, const char*, int);
typedef void (*fn_ind_set_status)(void*, int);
typedef void (*fn_ind_set_menu)(void*, void*);
typedef void (*fn_ind_set_icon)(void*, const char*, const char*);
typedef void (*fn_win_one)(void*);
typedef void* (*fn_menu_item)(const char*);

extern void goDuqHudToggleVisible(void);
extern void goDuqHudPushToTalk(void);
extern void goDuqHudToggleMute(void);

typedef struct {
	void* h_gtk;
	void* h_gdk;
	void* h_gobj;
	void* h_glib;
	void* h_wk;
	void* h_ind;
	void* win;
	void* ind;

	fn_init_check gtk_init_check;
	fn_void gtk_main;
	fn_void gtk_main_quit;
	fn_window_new gtk_window_new;
	fn_set_str gtk_window_set_title;
	fn_set_bool gtk_window_set_decorated;
	fn_set_bool gtk_window_set_keep_above;
	fn_set_bool gtk_window_set_skip_taskbar_hint;
	fn_set_bool gtk_window_set_skip_pager_hint;
	fn_set_bool gtk_window_set_accept_focus;
	fn_set_bool gtk_window_set_focus_on_map;
	fn_set_int2 gtk_window_set_default_size;
	fn_set_int2 gtk_window_resize;
	fn_win_move gtk_window_move;
	fn_win_one gtk_window_stick;
	fn_container_add gtk_container_add;
	fn_set_bool gtk_widget_set_app_paintable;
	fn_widget_get_screen gtk_widget_get_screen;
	fn_widget_set_visual gtk_widget_set_visual;
	fn_void gtk_widget_show_all;
	fn_void gtk_widget_hide;
	fn_void gtk_widget_destroy;
	fn_screen_get_rgba gdk_screen_get_rgba_visual;
	fn_screen_dim gdk_screen_get_width;
	fn_screen_dim gdk_screen_get_height;
	fn_ptr0 webkit_web_view_new;
	fn_wv_load_uri webkit_web_view_load_uri;
	fn_wv_set_bg webkit_web_view_set_background_color;
	fn_g_sig_connect g_signal_connect_data;
	fn_g_idle_add g_idle_add;
	fn_ind_new app_indicator_new;
	fn_ind_set_status app_indicator_set_status;
	fn_ind_set_menu app_indicator_set_menu;
	fn_ind_set_icon app_indicator_set_icon_full;
	fn_set_str app_indicator_set_icon_theme_path;
	int has_custom_icons;
	fn_ptr0 gtk_menu_new;
	fn_menu_item gtk_menu_item_new_with_label;
	fn_container_add gtk_menu_shell_append;
} duq_hud_syms;

extern void goDuqHudToggleVisible(void);
extern void goDuqHudPushToTalk(void);
extern void goDuqHudToggleMute(void);

typedef struct {
	duq_hud_syms* s;
	int cmd;
} duq_idle_req;

static int duq_idle_dispatch(void* data) {
	duq_idle_req* r = (duq_idle_req*)data;
	if (!r || !r->s) {
		free(r);
		return 0;
	}
	duq_hud_syms* s = r->s;
	switch (r->cmd) {
	case 1:
		if (s->win) ((void(*)(void*))s->gtk_widget_show_all)(s->win);
		break;
	case 2:
		if (s->win) ((void(*)(void*))s->gtk_widget_hide)(s->win);
		break;
	case 3:
		if (s->win) s->gtk_window_resize(s->win, 360, 420);
		break;
	case 4:
		if (s->win) s->gtk_window_resize(s->win, 360, 76);
		break;
	case 5:
		if (s->ind && s->app_indicator_set_icon_full) {
			const char* ic = s->has_custom_icons ? "duq-tray-active" : "audio-input-microphone";
			s->app_indicator_set_icon_full(s->ind, ic, "Duq");
		}
		break;
	case 6:
		if (s->ind && s->app_indicator_set_icon_full) {
			const char* ic = s->has_custom_icons ? "duq-tray-muted" : "microphone-sensitivity-muted";
			s->app_indicator_set_icon_full(s->ind, ic, "Duq Muted");
		}
		break;
	case 7:
		if (s->win) ((void(*)(void*))s->gtk_widget_destroy)(s->win);
		if (s->gtk_main_quit) s->gtk_main_quit();
		break;
	}
	free(r);
	return 0;
}

static void duq_dispatch_now(duq_hud_syms* s, int cmd) {
	duq_idle_req* r = (duq_idle_req*)malloc(sizeof(duq_idle_req));
	if (!r) return;
	r->s = s;
	r->cmd = cmd;
	duq_idle_dispatch(r);
}

static void* duq_open_any(const char* a, const char* b) {
	void* h = dlopen(a, RTLD_LAZY | RTLD_GLOBAL);
	if (!h && b) h = dlopen(b, RTLD_LAZY | RTLD_GLOBAL);
	return h;
}

static void* duq_sym(void* primary, void* fallback, const char* name) {
	void* p = primary ? dlsym(primary, name) : NULL;
	if (!p && fallback) p = dlsym(fallback, name);
	return p;
}

static int duq_load_syms(duq_hud_syms* s, const char* gtk_lib) {
	s->h_gtk = dlopen(gtk_lib, RTLD_LAZY | RTLD_GLOBAL);
	if (!s->h_gtk) return 0;
	s->gtk_init_check = (fn_init_check)dlsym(s->h_gtk, "gtk_init_check");
	s->gtk_main = (fn_void)dlsym(s->h_gtk, "gtk_main");
	s->gtk_main_quit = (fn_void)dlsym(s->h_gtk, "gtk_main_quit");
	s->gtk_window_new = (fn_window_new)dlsym(s->h_gtk, "gtk_window_new");
	if (!s->gtk_init_check || !s->gtk_main || !s->gtk_main_quit || !s->gtk_window_new) return 0;

	if (dlsym(s->h_gtk, "webkit_web_view_new") == NULL) {
		// Prevent blank RGBA surface on Ubuntu 24.04 hybrid GPUs with WebKit2GTK DMA-BUF.
		setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1", 0);
		s->h_gdk = dlopen("libgdk-3.so.0", RTLD_LAZY | RTLD_GLOBAL);
		s->h_gobj = dlopen("libgobject-2.0.so.0", RTLD_LAZY | RTLD_GLOBAL);
		s->h_glib = dlopen("libglib-2.0.so.0", RTLD_LAZY | RTLD_GLOBAL);
		s->h_wk = duq_open_any("libwebkit2gtk-4.1.so.0", "libwebkit2gtk-4.0.so.37");
		s->h_ind = duq_open_any("libayatana-appindicator3.so.1", "libappindicator3.so.1");
		if (!s->h_gdk || !s->h_gobj || !s->h_glib || !s->h_wk) return 0;
	}

	s->gtk_window_set_title = (fn_set_str)dlsym(s->h_gtk, "gtk_window_set_title");
	s->gtk_window_set_decorated = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_decorated");
	s->gtk_window_set_keep_above = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_keep_above");
	s->gtk_window_set_skip_taskbar_hint = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_skip_taskbar_hint");
	s->gtk_window_set_skip_pager_hint = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_skip_pager_hint");
	s->gtk_window_set_accept_focus = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_accept_focus");
	s->gtk_window_set_focus_on_map = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_focus_on_map");
	s->gtk_window_set_default_size = (fn_set_int2)dlsym(s->h_gtk, "gtk_window_set_default_size");
	s->gtk_window_resize = (fn_set_int2)dlsym(s->h_gtk, "gtk_window_resize");
	s->gtk_window_move = (fn_win_move)dlsym(s->h_gtk, "gtk_window_move");
	s->gtk_window_stick = (fn_win_one)dlsym(s->h_gtk, "gtk_window_stick");
	s->gtk_container_add = (fn_container_add)dlsym(s->h_gtk, "gtk_container_add");
	s->gtk_widget_set_app_paintable = (fn_set_bool)dlsym(s->h_gtk, "gtk_widget_set_app_paintable");
	s->gtk_widget_get_screen = (fn_widget_get_screen)dlsym(s->h_gtk, "gtk_widget_get_screen");
	s->gtk_widget_set_visual = (fn_widget_set_visual)dlsym(s->h_gtk, "gtk_widget_set_visual");
	s->gtk_widget_show_all = (fn_void)dlsym(s->h_gtk, "gtk_widget_show_all");
	s->gtk_widget_hide = (fn_void)dlsym(s->h_gtk, "gtk_widget_hide");
	s->gtk_widget_destroy = (fn_void)dlsym(s->h_gtk, "gtk_widget_destroy");
	s->gdk_screen_get_rgba_visual = (fn_screen_get_rgba)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_rgba_visual");
	s->gdk_screen_get_width = (fn_screen_dim)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_width");
	s->gdk_screen_get_height = (fn_screen_dim)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_height");
	s->webkit_web_view_new = (fn_ptr0)duq_sym(s->h_wk, s->h_gtk, "webkit_web_view_new");
	s->webkit_web_view_load_uri = (fn_wv_load_uri)duq_sym(s->h_wk, s->h_gtk, "webkit_web_view_load_uri");
	s->webkit_web_view_set_background_color = (fn_wv_set_bg)duq_sym(s->h_wk, s->h_gtk, "webkit_web_view_set_background_color");
	s->g_signal_connect_data = (fn_g_sig_connect)duq_sym(s->h_gobj, s->h_gtk, "g_signal_connect_data");
	s->g_idle_add = (fn_g_idle_add)duq_sym(s->h_glib, s->h_gtk, "g_idle_add");
	s->app_indicator_new = (fn_ind_new)duq_sym(s->h_ind, s->h_gtk, "app_indicator_new");
	s->app_indicator_set_status = (fn_ind_set_status)duq_sym(s->h_ind, s->h_gtk, "app_indicator_set_status");
	s->app_indicator_set_menu = (fn_ind_set_menu)duq_sym(s->h_ind, s->h_gtk, "app_indicator_set_menu");
	s->app_indicator_set_icon_full = (fn_ind_set_icon)duq_sym(s->h_ind, s->h_gtk, "app_indicator_set_icon_full");
	s->app_indicator_set_icon_theme_path = (fn_set_str)duq_sym(s->h_ind, s->h_gtk, "app_indicator_set_icon_theme_path");
	s->gtk_menu_new = (fn_ptr0)dlsym(s->h_gtk, "gtk_menu_new");
	s->gtk_menu_item_new_with_label = (fn_menu_item)dlsym(s->h_gtk, "gtk_menu_item_new_with_label");
	s->gtk_menu_shell_append = (fn_container_add)dlsym(s->h_gtk, "gtk_menu_shell_append");
	return s->webkit_web_view_new && s->webkit_web_view_load_uri && s->g_idle_add;
}

static int duq_init_check(duq_hud_syms* s) {
	int argc = 0;
	char** argv = NULL;
	return s && s->gtk_init_check && s->gtk_init_check(&argc, &argv);
}

static void on_menu_toggle(void* w, void* d) { (void)w; (void)d; goDuqHudToggleVisible(); }
static void on_menu_ptt(void* w, void* d) { (void)w; (void)d; goDuqHudPushToTalk(); }
static void on_menu_mute(void* w, void* d) { (void)w; (void)d; goDuqHudToggleMute(); }

static void duq_post_idle(duq_hud_syms* s, int cmd) {
	if (!s || !s->g_idle_add) return;
	duq_idle_req* r = (duq_idle_req*)malloc(sizeof(duq_idle_req));
	if (!r) return;
	r->s = s;
	r->cmd = cmd;
	s->g_idle_add(duq_idle_dispatch, r);
}

static void duq_run_main(duq_hud_syms* s) {
	if (s && s->gtk_main) s->gtk_main();
}

static int duq_create_ui(duq_hud_syms* s, const char* url, const char* icon_dir) {
	if (!duq_init_check(s)) return 0;
	void* win = s->gtk_window_new(0);
	if (!win) return 0;
	s->gtk_window_set_title(win, "Duq HUD");
	s->gtk_window_set_decorated(win, 0);
	s->gtk_window_set_keep_above(win, 1);
	if (s->gtk_window_stick) s->gtk_window_stick(win);
	s->gtk_window_set_skip_taskbar_hint(win, 1);
	s->gtk_window_set_skip_pager_hint(win, 1);
	s->gtk_window_set_accept_focus(win, 0);
	s->gtk_window_set_focus_on_map(win, 0);
	s->gtk_window_set_default_size(win, 360, 76);
	s->gtk_widget_set_app_paintable(win, 1);

	void* scr = s->gtk_widget_get_screen(win);
	if (scr) {
		void* vis = s->gdk_screen_get_rgba_visual(scr);
		if (vis) s->gtk_widget_set_visual(win, vis);
		int w = s->gdk_screen_get_width(scr);
		int h = s->gdk_screen_get_height(scr);
		if (w > 380 && h > 120) s->gtk_window_move(win, w - 384, h - 130);
	}

	void* wv = s->webkit_web_view_new();
	if (!wv) return 0;
	if (s->webkit_web_view_set_background_color) {
		double rgba[4] = {0.0, 0.0, 0.0, 0.0};
		s->webkit_web_view_set_background_color(wv, rgba);
	}
	s->webkit_web_view_load_uri(wv, url);
	s->gtk_container_add(win, wv);
	((void(*)(void*))s->gtk_widget_show_all)(win);

	void* ind = NULL;
	if (s->app_indicator_new && s->gtk_menu_new && s->g_signal_connect_data) {
		const char* initial_icon = "audio-input-microphone";
		if (icon_dir && icon_dir[0] != '\0' && s->app_indicator_set_icon_theme_path) {
			s->has_custom_icons = 1;
			initial_icon = "duq-tray-active";
		}
		ind = s->app_indicator_new("duq-node-hud", initial_icon, 0);
		if (ind) {
			if (s->has_custom_icons) {
				s->app_indicator_set_icon_theme_path(ind, icon_dir);
				if (s->app_indicator_set_icon_full) s->app_indicator_set_icon_full(ind, "duq-tray-active", "Duq");
			}
			s->app_indicator_set_status(ind, 1);
			void* menu = s->gtk_menu_new();
			void* mi1 = s->gtk_menu_item_new_with_label("Показать / Скрыть Дака");
			void* mi2 = s->gtk_menu_item_new_with_label("Сказать Даку (Push-to-Talk)");
			void* mi3 = s->gtk_menu_item_new_with_label("Микрофон Вкл/Выкл");
			s->g_signal_connect_data(mi1, "activate", (void*)on_menu_toggle, NULL, NULL, 0);
			s->g_signal_connect_data(mi2, "activate", (void*)on_menu_ptt, NULL, NULL, 0);
			s->g_signal_connect_data(mi3, "activate", (void*)on_menu_mute, NULL, NULL, 0);
			s->gtk_menu_shell_append(menu, mi1);
			s->gtk_menu_shell_append(menu, mi2);
			s->gtk_menu_shell_append(menu, mi3);
			((void(*)(void*))s->gtk_widget_show_all)(menu);
			s->app_indicator_set_menu(ind, menu);
		}
	}
	s->win = win;
	s->ind = ind;
	return 1;
}

static void duq_close_syms(duq_hud_syms* s) {
	if (!s) return;
	// GLib/GObject/GTK register static GTypes that are unsafe to dlclose and re-dlopen.
	s->h_ind = s->h_wk = s->h_glib = s->h_gobj = s->h_gdk = s->h_gtk = NULL;
}
*/
import "C"

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"
)

const (
	cmdShow        = 1
	cmdHide        = 2
	cmdExpand      = 3
	cmdCollapse    = 4
	cmdStatusOpen  = 5
	cmdStatusMuted = 6
	cmdQuit        = 7
)

type gtkRunner interface {
	Start(gtkLib, url, iconDir string) bool
	RunMain()
	PostCmd(cmd int)
	Unload()
}

var (
	//nolint:gochecknoglobals // Single active desktop callback slot for C GTK/AppIndicator signals.
	hudCBMu sync.Mutex
	//nolint:gochecknoglobals // Single active desktop callback slot for C GTK/AppIndicator signals.
	hudCB DesktopCallbacks
)

func setDesktopCallbacks(cb DesktopCallbacks) {
	hudCBMu.Lock()
	hudCB = cb
	hudCBMu.Unlock()
}

//export goDuqHudToggleVisible
func goDuqHudToggleVisible() {
	hudCBMu.Lock()
	fn := hudCB.OnToggleVisible
	hudCBMu.Unlock()
	if fn != nil {
		fn()
	}
}

//export goDuqHudPushToTalk
func goDuqHudPushToTalk() {
	hudCBMu.Lock()
	fn := hudCB.OnPushToTalk
	hudCBMu.Unlock()
	if fn != nil {
		fn()
	}
}

//export goDuqHudToggleMute
func goDuqHudToggleMute() {
	hudCBMu.Lock()
	fn := hudCB.OnToggleMute
	hudCBMu.Unlock()
	if fn != nil {
		fn()
	}
}

type cGTKRunner struct {
	syms *C.duq_hud_syms
}

func newCGTKRunner() gtkRunner {
	return &cGTKRunner{syms: (*C.duq_hud_syms)(C.calloc(1, C.sizeof_duq_hud_syms))}
}

func (r *cGTKRunner) loadSyms(gtkLib string) bool {
	cLib := C.CString(gtkLib)
	defer C.free(unsafe.Pointer(cLib))
	return C.duq_load_syms(r.syms, cLib) != 0
}

func (r *cGTKRunner) hasWebKit() bool {
	return r.syms != nil && r.syms.webkit_web_view_new != nil && r.syms.webkit_web_view_load_uri != nil
}

func (r *cGTKRunner) dispatchIdle(cmd int) {
	C.duq_dispatch_now(r.syms, C.int(cmd))
}

func (r *cGTKRunner) createUI(url, iconDir string) bool {
	cURL := C.CString(url)
	defer C.free(unsafe.Pointer(cURL))
	cIconDir := C.CString(iconDir)
	defer C.free(unsafe.Pointer(cIconDir))
	return C.duq_create_ui(r.syms, cURL, cIconDir) != 0
}

func (r *cGTKRunner) Start(gtkLib, url, iconDir string) bool {
	if !r.loadSyms(gtkLib) {
		return false
	}
	return r.createUI(url, iconDir)
}

func (r *cGTKRunner) RunMain()        { C.duq_run_main(r.syms) }
func (r *cGTKRunner) PostCmd(cmd int) { C.duq_post_idle(r.syms, C.int(cmd)) }
func (r *cGTKRunner) Unload() {
	if r.syms != nil {
		C.duq_close_syms(r.syms)
		C.free(unsafe.Pointer(r.syms))
		r.syms = nil
	}
}

type linuxDesktop struct {
	mu     sync.Mutex
	runner gtkRunner
	closed bool
	done   chan struct{}
}

// OpenDesktop opens the GTK3/WebKit2GTK HUD overlay and Ayatana AppIndicator tray on Linux.
// Returns nil cleanly in headless environments or when required shared libraries are unavailable.
func OpenDesktop(env func(string) (string, bool), url string, cb DesktopCallbacks) Desktop {
	return openDesktopWith(env, url, cb, newCGTKRunner)
}

func openDesktopWith(env func(string) (string, bool), url string, cb DesktopCallbacks, newRunner func() gtkRunner) Desktop {
	if !desktopAllowed(env) {
		return nil
	}
	gtkLib := "libgtk-3.so.0"
	if v, _ := env("DUQ_NODE_GTK_LIB"); v != "" {
		gtkLib = v
	}
	setDesktopCallbacks(cb)

	iconDir := prepareTrayIcons(env)
	d := &linuxDesktop{runner: newRunner(), done: make(chan struct{})}
	ready := make(chan bool, 1)
	go d.runLoop(gtkLib, url, iconDir, ready)
	if !<-ready {
		return nil
	}
	return d
}

const (
	trayActiveSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><circle cx="32" cy="34" r="24" fill="#FACC15"/><path d="M48 31l11 4-11 4z" fill="#F59E0B"/><circle cx="39" cy="27" r="4" fill="#09090B"/><circle cx="40.5" cy="25.5" r="1.4" fill="#FFFFFF"/></svg>`
	trayMutedSVG  = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64"><circle cx="32" cy="34" r="24" fill="#8E8E98"/><path d="M48 31l11 4-11 4z" fill="#6B7280"/><circle cx="39" cy="27" r="4" fill="#09090B"/><line x1="12" y1="52" x2="52" y2="12" stroke="#F87171" stroke-width="6" stroke-linecap="round"/></svg>`
)

func prepareTrayIcons(env func(string) (string, bool)) string {
	var dir string
	if env != nil {
		if xdg, _ := env("XDG_RUNTIME_DIR"); filepath.IsAbs(xdg) {
			dir = filepath.Join(xdg, "duq-node-hud")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				dir = ""
			}
		}
	}
	if dir == "" {
		tmp, err := os.MkdirTemp("", "duq-hud-icons-*")
		if err != nil {
			return ""
		}
		dir = tmp
	}
	if err := os.WriteFile(filepath.Join(dir, "duq-tray-active.svg"), []byte(trayActiveSVG), 0o600); err != nil {
		return ""
	}
	if err := os.WriteFile(filepath.Join(dir, "duq-tray-muted.svg"), []byte(trayMutedSVG), 0o600); err != nil {
		return ""
	}
	return dir
}

func desktopAllowed(env func(string) (string, bool)) bool {
	if env == nil {
		return false
	}
	if v, _ := env("DUQ_NODE_HUD"); v == "off" {
		return false
	}
	disp, _ := env("DISPLAY")
	wayland, _ := env("WAYLAND_DISPLAY")
	return disp != "" || wayland != ""
}

func (d *linuxDesktop) runLoop(gtkLib, url, iconDir string, ready chan<- bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(d.done)

	if !d.runner.Start(gtkLib, url, iconDir) {
		d.runner.Unload()
		ready <- false
		return
	}
	ready <- true
	d.runner.RunMain()
	d.runner.Unload()
}

func (d *linuxDesktop) postCmd(cmd int) {
	d.mu.Lock()
	closed := d.closed
	r := d.runner
	d.mu.Unlock()
	if !closed && r != nil {
		r.PostCmd(cmd)
	}
}

func (d *linuxDesktop) SetExpanded(expanded bool) {
	if expanded {
		d.postCmd(cmdExpand)
		return
	}
	d.postCmd(cmdCollapse)
}

func (d *linuxDesktop) SetVisible(visible bool) {
	if visible {
		d.postCmd(cmdShow)
		return
	}
	d.postCmd(cmdHide)
}

func (d *linuxDesktop) SetStatus(_ string, muted bool) {
	if muted {
		d.postCmd(cmdStatusMuted)
		return
	}
	d.postCmd(cmdStatusOpen)
}

func (d *linuxDesktop) Close() error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	r := d.runner
	d.mu.Unlock()
	if r != nil {
		r.PostCmd(cmdQuit)
		<-d.done
	}
	return nil
}
