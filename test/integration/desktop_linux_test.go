//go:build linux && cgo

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/duq-ecosystem/duq/internal/node/voice"
)

const fakeGTKSource = `
#define _POSIX_C_SOURCE 200809L
#include <pthread.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static pthread_mutex_t mu = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t cv = PTHREAD_COND_INITIALIZER;
static int running = 1;

typedef struct idle_node {
	int (*fn)(void*);
	void* data;
	struct idle_node* next;
} idle_node;

static idle_node* q_head = NULL;
static idle_node* q_tail = NULL;
static void (*cb_toggle)(void*, void*) = NULL;
static void (*cb_ptt)(void*, void*) = NULL;
static void (*cb_mute)(void*, void*) = NULL;
static int (*cb_btn)(void*, void*, void*) = NULL;
static void* cb_btn_data = NULL;
static int sig_idx = 0;

static void log_line(const char* fmt, const char* s, int a, int b) {
	const char* path = getenv("DUQ_FAKE_GTK_LOG");
	if (!path) return;
	FILE* f = fopen(path, "a");
	if (!f) return;
	fprintf(f, fmt, s ? s : "", a, b);
	fclose(f);
}

int gtk_init_check(int* argc, char*** argv) { (void)argc; (void)argv; return 1; }
void* gtk_window_new(int t) { (void)t; return (void*)0x1; }
void gtk_window_set_title(void* w, const char* t) { (void)w; log_line("title:%s\n", t, 0, 0); }
void gtk_window_set_decorated(void* w, int v) { (void)w; log_line("decorated:%s%d\n", "", v, 0); }
void gtk_window_set_keep_above(void* w, int v) { (void)w; log_line("keep_above:%s%d\n", "", v, 0); }
void gtk_window_set_type_hint(void* w, int v) { (void)w; log_line("type_hint:%s%d\n", "", v, 0); }
void gtk_window_set_skip_taskbar_hint(void* w, int v) { (void)w; (void)v; }
void gtk_window_set_skip_pager_hint(void* w, int v) { (void)w; (void)v; }
void gtk_window_set_accept_focus(void* w, int v) { (void)w; log_line("accept_focus:%s%d\n", "", v, 0); }
void gtk_window_set_focus_on_map(void* w, int v) { (void)w; (void)v; }
void gtk_window_set_default_size(void* w, int x, int y) { (void)w; (void)x; (void)y; }
void gtk_window_resize(void* w, int x, int y) { (void)w; log_line("resize:%s%dx%d\n", "", x, y); }
static int cur_wx = 1516, cur_wy = 974;
void gtk_window_move(void* w, int x, int y) { (void)w; cur_wx = x; cur_wy = y; log_line("move:%s%d,%d\n", "", x, y); }
void gtk_window_get_position(void* w, int* x, int* y) { (void)w; if (x) *x = cur_wx; if (y) *y = cur_wy; }
void gtk_window_stick(void* w) { (void)w; log_line("stick%s\n", "", 0, 0); }
void gtk_window_present(void* w) { (void)w; log_line("present%s\n", "", 0, 0); }
void gtk_widget_grab_focus(void* w) { (void)w; log_line("grab_focus%s\n", "", 0, 0); }
void gtk_container_add(void* a, void* b) { (void)a; (void)b; }
void gtk_widget_set_app_paintable(void* w, int v) { (void)w; (void)v; }
void* gtk_widget_get_screen(void* w) { (void)w; return (void*)0x2; }
void* gdk_screen_get_rgba_visual(void* s) { (void)s; return (void*)0x3; }
void gtk_widget_set_visual(void* w, void* v) { (void)w; (void)v; }
int gdk_screen_get_width(void* s) { (void)s; return 1920; }
int gdk_screen_get_height(void* s) { (void)s; return 1080; }
void gtk_widget_show_all(void* w) { (void)w; log_line("show%s\n", "", 0, 0); }
void gtk_widget_hide(void* w) { (void)w; log_line("hide%s\n", "", 0, 0); }
void gtk_widget_destroy(void* w) { (void)w; log_line("destroy%s\n", "", 0, 0); }
void* webkit_web_view_new(void) { return (void*)0x4; }
void webkit_web_view_load_uri(void* w, const char* u) { (void)w; log_line("uri:%s\n", u, 0, 0); }
void webkit_web_view_set_background_color(void* w, const double* c) { (void)w; (void)c; }
void* app_indicator_new(const char* id, const char* ic, int cat) {
	(void)ic; (void)cat;
	log_line("indicator:%s\n", id, 0, 0);
	return (void*)0x5;
}
void app_indicator_set_status(void* i, int s) { (void)i; (void)s; }
void app_indicator_set_icon_theme_path(void* i, const char* p) { (void)i; log_line("icon_theme:%s\n", p, 0, 0); }
void app_indicator_set_icon_full(void* i, const char* ic, const char* d) { (void)i; (void)d; log_line("icon:%s\n", ic, 0, 0); }
void* gtk_menu_new(void) { return (void*)0x6; }
void* gtk_menu_item_new_with_label(const char* l) { log_line("menu:%s\n", l, 0, 0); return (void*)0x7; }
void gtk_menu_shell_append(void* m, void* i) { (void)m; (void)i; }

unsigned long g_signal_connect_data(void* inst, const char* sig, void* fn, void* d, void* n, int f) {
	(void)inst; (void)n; (void)f;
	if (sig && strcmp(sig, "button-press-event") == 0) {
		cb_btn = (int(*)(void*, void*, void*))fn;
		cb_btn_data = d;
		return 100;
	}
	if (sig_idx == 0) cb_toggle = (void(*)(void*, void*))fn;
	if (sig_idx == 1) cb_ptt = (void(*)(void*, void*))fn;
	if (sig_idx == 2) cb_mute = (void(*)(void*, void*))fn;
	sig_idx++;
	return (unsigned long)sig_idx;
}

void app_indicator_set_menu(void* i, void* m) {
	(void)i; (void)m;
	if (cb_toggle) cb_toggle(NULL, NULL);
	if (cb_ptt) cb_ptt(NULL, NULL);
	if (cb_mute) cb_mute(NULL, NULL);
}

unsigned int g_idle_add(int (*fn)(void*), void* data) {
	idle_node* n = (idle_node*)malloc(sizeof(idle_node));
	n->fn = fn;
	n->data = data;
	n->next = NULL;
	pthread_mutex_lock(&mu);
	if (q_tail) q_tail->next = n; else q_head = n;
	q_tail = n;
	pthread_cond_signal(&cv);
	pthread_mutex_unlock(&mu);
	return 1;
}

void gtk_main_quit(void) {
	pthread_mutex_lock(&mu);
	running = 0;
	log_line("quit%s\n", "", 0, 0);
	pthread_cond_signal(&cv);
	pthread_mutex_unlock(&mu);
}

void gtk_main(void) {
	for (;;) {
		pthread_mutex_lock(&mu);
		while (!q_head && running) {
			pthread_cond_wait(&cv, &mu);
		}
		idle_node* n = q_head;
		if (n) {
			q_head = n->next;
			if (!q_head) q_tail = NULL;
		}
		int done = !running && !q_head;
		pthread_mutex_unlock(&mu);
		if (n) {
			n->fn(n->data);
			if (running && cb_btn) cb_btn((void*)0x4, NULL, cb_btn_data);
			free(n);
		}
		if (done) break;
	}
}
`

func TestLinuxDesktopOpenWindowWebViewTrayAndResize(t *testing.T) {
	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "fakegtk.c")
	soPath := filepath.Join(tmp, "libfakegtk.so")
	logPath := filepath.Join(tmp, "calls.log")
	if err := os.WriteFile(srcPath, []byte(fakeGTKSource), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "cc", "-shared", "-fPIC", srcPath, "-o", soPath, "-lpthread") //nolint:gosec // G204: test compiles its own fake GTK C source in TempDir.
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile fakegtk: %v\n%s", err, out)
	}
	t.Setenv("DUQ_FAKE_GTK_LOG", logPath)

	var vis, ptt, mute atomic.Int32
	env := func(k string) (string, bool) {
		switch k {
		case "DISPLAY":
			return ":99", true
		case "DUQ_NODE_GTK_LIB":
			return soPath, true
		default:
			return "", false
		}
	}
	d := voice.OpenDesktop(env, "http://127.0.0.1:45123/tok/", voice.DesktopCallbacks{
		OnToggleVisible: func() { vis.Add(1) },
		OnPushToTalk:    func() { ptt.Add(1) },
		OnToggleMute:    func() { mute.Add(1) },
	})
	if d == nil {
		t.Fatal("OpenDesktop(fakegtk) = nil")
	}
	d.SetLayout(true, false)
	d.SetLayout(true, true)
	d.SetLayout(true, false)
	d.SetLayout(false, true)
	d.SetLayout(false, false)
	d.SetVisible(false)
	d.SetVisible(true)
	d.SetStatus("listening", true)
	d.SetStatus("idle", false)
	d.Drag(true, 1550, 990)
	d.Drag(false, 1350, 790)
	if err := d.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if vis.Load() != 1 || ptt.Load() != 1 || mute.Load() != 1 {
		t.Fatalf("menu callbacks = (%d,%d,%d), want (1,1,1)", vis.Load(), ptt.Load(), mute.Load())
	}
	raw, err := os.ReadFile(filepath.Clean(logPath))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	got := string(raw)
	for _, want := range []string{
		"title:Duq HUD",
		"keep_above:1",
		"type_hint:5",
		"stick",
		"accept_focus:0",
		"uri:http://127.0.0.1:45123/tok/",
		"indicator:duq-node-hud",
		"icon_theme:",
		"menu:Show / Hide Duq",
		"menu:Push to Talk",
		"menu:Mute / Unmute Mic",
		"resize:380x460",
		"move:1516,572",
		"present",
		"grab_focus",
		"resize:380x108",
		"move:1516,924",
		"resize:380x58",
		"move:1516,974",
		"move:1316,774",
		"icon:duq-tray-muted",
		"icon:duq-tray-active",
		"destroy",
		"quit",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("fakegtk log missing %q:\n%s", want, got)
		}
	}
}
