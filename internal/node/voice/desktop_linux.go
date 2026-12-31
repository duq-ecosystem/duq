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
typedef void (*fn_win_pos)(void*, int*, int*);
typedef void (*fn_dev_pos)(void*, void*, int*, int*);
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
typedef int (*fn_css_load)(void*, const char*, long, void**);
typedef void (*fn_style_add)(void*, void*, unsigned int);
typedef int (*fn_screen_int)(void*);
typedef void (*fn_screen_rect)(void*, int, void*);
typedef void* (*fn_dpy_mon)(void*, int);
typedef void (*fn_mon_rect)(void*, void*);

typedef struct {
	int x;
	int y;
	int w;
	int h;
} duq_gdk_rect;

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
	void* wv;
	void* ind;
	void* border[4];
	void* border_css;
	int screen_w;
	int screen_h;
	int win_x;
	int win_y;
	int cur_h;
	int expanded;
	int visible;
	int acting;
	int shift_up;
	int drag_sx;
	int drag_sy;
	int drag_wx;
	int drag_wy;

	fn_init_check gtk_init_check;
	fn_void gtk_main;
	fn_void gtk_main_quit;
	fn_window_new gtk_window_new;
	fn_set_str gtk_window_set_title;
	fn_set_bool gtk_window_set_decorated;
	fn_set_bool gtk_window_set_keep_above;
	fn_set_bool gtk_window_set_type_hint;
	fn_set_bool gtk_window_set_skip_taskbar_hint;
	fn_set_bool gtk_window_set_skip_pager_hint;
	fn_set_bool gtk_window_set_accept_focus;
	fn_set_bool gtk_window_set_focus_on_map;
	fn_set_int2 gtk_window_set_default_size;
	fn_set_int2 gtk_window_resize;
	fn_win_move gtk_window_move;
	fn_win_pos gtk_window_get_position;
	fn_win_one gtk_window_stick;
	fn_win_one gtk_window_present;
	fn_container_add gtk_container_add;
	fn_set_bool gtk_widget_set_app_paintable;
	fn_widget_get_screen gtk_widget_get_screen;
	fn_widget_set_visual gtk_widget_set_visual;
	fn_win_one gtk_widget_grab_focus;
	fn_void gtk_widget_show_all;
	fn_void gtk_widget_hide;
	fn_void gtk_widget_destroy;
	fn_screen_get_rgba gdk_screen_get_rgba_visual;
	fn_screen_dim gdk_screen_get_width;
	fn_screen_dim gdk_screen_get_height;
	fn_ptr0 gdk_display_get_default;
	fn_widget_get_screen gdk_display_get_default_seat;
	fn_widget_get_screen gdk_seat_get_pointer;
	fn_dev_pos gdk_device_get_position;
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
	fn_ptr0 gtk_css_provider_new;
	fn_css_load gtk_css_provider_load_from_data;
	fn_widget_get_screen gtk_widget_get_style_context;
	fn_style_add gtk_style_context_add_provider;
	fn_widget_set_visual gtk_widget_input_shape_combine_region;
	fn_ptr0 cairo_region_create;
	fn_win_one cairo_region_destroy;
	fn_widget_get_screen gdk_display_get_primary_monitor;
	fn_dpy_mon gdk_display_get_monitor;
	fn_mon_rect gdk_monitor_get_workarea;
	fn_screen_int gdk_screen_get_primary_monitor;
	fn_screen_rect gdk_screen_get_monitor_workarea;
} duq_hud_syms;

typedef struct {
	duq_hud_syms* s;
	int cmd;
	int x;
	int y;
} duq_idle_req;

static void duq_sync_pos(duq_hud_syms* s) {
	if (s && s->win && s->gtk_window_get_position) {
		s->gtk_window_get_position(s->win, &s->win_x, &s->win_y);
	}
}

static int duq_root_pointer(duq_hud_syms* s, int* rx, int* ry) {
	if (!s || !s->gdk_display_get_default || !s->gdk_display_get_default_seat || !s->gdk_seat_get_pointer || !s->gdk_device_get_position) {
		return 0;
	}
	void* dpy = s->gdk_display_get_default();
	if (!dpy) return 0;
	void* seat = s->gdk_display_get_default_seat(dpy);
	if (!seat) return 0;
	void* ptr = s->gdk_seat_get_pointer(seat);
	if (!ptr) return 0;
	s->gdk_device_get_position(ptr, NULL, rx, ry);
	return 1;
}

static void duq_workarea(duq_hud_syms* s, duq_gdk_rect* out) {
	out->x = 0;
	out->y = 0;
	out->w = s ? s->screen_w : 0;
	out->h = s ? s->screen_h : 0;
	if (!s) return;
	if (s->gdk_display_get_default && s->gdk_monitor_get_workarea) {
		void* dpy = s->gdk_display_get_default();
		void* mon = NULL;
		if (dpy && s->gdk_display_get_primary_monitor) {
			mon = s->gdk_display_get_primary_monitor(dpy);
		}
		if (!mon && dpy && s->gdk_display_get_monitor) {
			mon = s->gdk_display_get_monitor(dpy, 0);
		}
		if (mon) {
			duq_gdk_rect wa = {0, 0, 0, 0};
			s->gdk_monitor_get_workarea(mon, &wa);
			if (wa.w > 64 && wa.h > 64) {
				*out = wa;
				return;
			}
		}
	}
	if (s->win && s->gtk_widget_get_screen && s->gdk_screen_get_monitor_workarea) {
		void* scr = s->gtk_widget_get_screen(s->win);
		if (scr) {
			int idx = s->gdk_screen_get_primary_monitor ? s->gdk_screen_get_primary_monitor(scr) : 0;
			duq_gdk_rect wa = {0, 0, 0, 0};
			s->gdk_screen_get_monitor_workarea(scr, idx, &wa);
			if (wa.w > 64 && wa.h > 64) {
				*out = wa;
			}
		}
	}
}

static void duq_border_rect(duq_hud_syms* s, int idx, int* x, int* y, int* w, int* h) {
	const int t = 6;
	duq_gdk_rect wa;
	duq_workarea(s, &wa);
	switch (idx) {
	case 0:
		*x = wa.x; *y = wa.y; *w = wa.w; *h = t;
		break;
	case 1:
		*x = wa.x; *y = wa.y + wa.h - t; *w = wa.w; *h = t;
		break;
	case 2:
		*x = wa.x; *y = wa.y + t; *w = t; *h = wa.h - 2 * t;
		break;
	default:
		*x = wa.x + wa.w - t; *y = wa.y + t; *w = t; *h = wa.h - 2 * t;
		break;
	}
}

static void duq_apply_click_through(duq_hud_syms* s, void* w) {
	if (!s || !w || !s->gtk_widget_input_shape_combine_region || !s->cairo_region_create || !s->cairo_region_destroy) {
		return;
	}
	void* empty = s->cairo_region_create();
	if (empty) {
		s->gtk_widget_input_shape_combine_region(w, empty);
		s->cairo_region_destroy(empty);
	}
}

static void duq_sync_borders(duq_hud_syms* s) {
	if (!s) return;
	int show = (s->visible && s->acting) ? 1 : 0;
	for (int i = 0; i < 4; i++) {
		if (!s->border[i]) continue;
		if (show) {
			int bx = 0, by = 0, bw = 0, bh = 0;
			duq_border_rect(s, i, &bx, &by, &bw, &bh);
			if (s->gtk_window_resize) s->gtk_window_resize(s->border[i], bw, bh);
			if (s->gtk_window_move) s->gtk_window_move(s->border[i], bx, by);
			((void(*)(void*))s->gtk_widget_show_all)(s->border[i]);
			duq_apply_click_through(s, s->border[i]);
		} else {
			((void(*)(void*))s->gtk_widget_hide)(s->border[i]);
		}
	}
}

static void duq_set_layout(duq_hud_syms* s, int exp, int acting) {
	if (!s || !s->win) return;
	int was_exp = s->expanded;
	int was_acting = s->acting;
	s->acting = acting ? 1 : 0;
	duq_sync_borders(s);
	int target_h = exp ? 460 : (acting ? 108 : 58);
	if (s->win_x == 0 && s->win_y == 0) {
		duq_sync_pos(s);
	}
	int base_y = s->win_y + s->shift_up;
	s->shift_up = 0;
	int ny = base_y;
	if (target_h > 58 && s->screen_h > target_h + 24 && base_y + target_h > s->screen_h - 24) {
		ny = base_y - (target_h - 58);
		if (ny < 24) ny = 24;
		s->shift_up = base_y - ny;
	}
	s->win_y = ny;
	s->cur_h = target_h;
	s->expanded = exp ? 1 : 0;
	if (exp) {
		s->gtk_window_resize(s->win, 380, target_h);
		if (s->gtk_window_move) s->gtk_window_move(s->win, s->win_x, s->win_y);
		if (acting) {
			if (s->gtk_window_set_accept_focus) s->gtk_window_set_accept_focus(s->win, 0);
		} else {
			if (s->gtk_window_set_accept_focus) s->gtk_window_set_accept_focus(s->win, 1);
			if (!was_exp) {
				if (s->gtk_window_present) s->gtk_window_present(s->win);
				if (s->wv && s->gtk_widget_grab_focus) s->gtk_widget_grab_focus(s->wv);
			} else if (was_acting && s->wv && s->gtk_widget_grab_focus) {
				s->gtk_widget_grab_focus(s->wv);
			}
		}
		return;
	}
	if (s->gtk_window_set_accept_focus) s->gtk_window_set_accept_focus(s->win, 0);
	s->gtk_window_resize(s->win, 380, target_h);
	if (s->gtk_window_move) s->gtk_window_move(s->win, s->win_x, s->win_y);
}

static int duq_idle_dispatch(void* data) {
	duq_idle_req* r = (duq_idle_req*)data;
	if (!r || !r->s) {
		free(r);
		return 0;
	}
	duq_hud_syms* s = r->s;
	switch (r->cmd) {
	case 1:
		s->visible = 1;
		if (s->win) ((void(*)(void*))s->gtk_widget_show_all)(s->win);
		duq_sync_borders(s);
		break;
	case 2:
		s->visible = 0;
		if (s->win) ((void(*)(void*))s->gtk_widget_hide)(s->win);
		duq_sync_borders(s);
		break;
	case 3:
		duq_set_layout(s, 1, r->x);
		break;
	case 4:
		duq_set_layout(s, 0, 0);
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
		for (int i = 0; i < 4; i++) {
			if (s->border[i]) {
				((void(*)(void*))s->gtk_widget_destroy)(s->border[i]);
				s->border[i] = NULL;
			}
		}
		if (s->win) {
			((void(*)(void*))s->gtk_widget_destroy)(s->win);
			s->win = NULL;
			s->wv = NULL;
		}
		if (s->gtk_main_quit) s->gtk_main_quit();
		break;
	case 8: {
		int px = r->x, py = r->y;
		duq_root_pointer(s, &px, &py);
		duq_sync_pos(s);
		s->drag_sx = px;
		s->drag_sy = py;
		s->drag_wx = s->win_x;
		s->drag_wy = s->win_y;
		break;
	}
	case 9:
		if (s->win && s->gtk_window_move) {
			int px = r->x, py = r->y;
			duq_root_pointer(s, &px, &py);
			int cur_h = s->cur_h > 0 ? s->cur_h : (s->expanded ? 460 : 58);
			int nx = s->drag_wx + (px - s->drag_sx);
			int ny = s->drag_wy + (py - s->drag_sy);
			if (nx < 0) nx = 0;
			if (ny < 0) ny = 0;
			if (s->screen_w > 380 && nx > s->screen_w - 380) nx = s->screen_w - 380;
			if (s->screen_h > cur_h && ny > s->screen_h - cur_h) ny = s->screen_h - cur_h;
			s->win_x = nx;
			s->win_y = ny;
			s->shift_up = 0;
			s->gtk_window_move(s->win, nx, ny);
		}
		break;
	case 10:
		duq_set_layout(s, 0, 1);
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
	s->gtk_window_set_type_hint = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_type_hint");
	s->gtk_window_set_skip_taskbar_hint = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_skip_taskbar_hint");
	s->gtk_window_set_skip_pager_hint = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_skip_pager_hint");
	s->gtk_window_set_accept_focus = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_accept_focus");
	s->gtk_window_set_focus_on_map = (fn_set_bool)dlsym(s->h_gtk, "gtk_window_set_focus_on_map");
	s->gtk_window_set_default_size = (fn_set_int2)dlsym(s->h_gtk, "gtk_window_set_default_size");
	s->gtk_window_resize = (fn_set_int2)dlsym(s->h_gtk, "gtk_window_resize");
	s->gtk_window_move = (fn_win_move)dlsym(s->h_gtk, "gtk_window_move");
	s->gtk_window_get_position = (fn_win_pos)dlsym(s->h_gtk, "gtk_window_get_position");
	s->gtk_window_stick = (fn_win_one)dlsym(s->h_gtk, "gtk_window_stick");
	s->gtk_window_present = (fn_win_one)dlsym(s->h_gtk, "gtk_window_present");
	s->gtk_container_add = (fn_container_add)dlsym(s->h_gtk, "gtk_container_add");
	s->gtk_widget_set_app_paintable = (fn_set_bool)dlsym(s->h_gtk, "gtk_widget_set_app_paintable");
	s->gtk_widget_get_screen = (fn_widget_get_screen)dlsym(s->h_gtk, "gtk_widget_get_screen");
	s->gtk_widget_set_visual = (fn_widget_set_visual)dlsym(s->h_gtk, "gtk_widget_set_visual");
	s->gtk_widget_grab_focus = (fn_win_one)dlsym(s->h_gtk, "gtk_widget_grab_focus");
	s->gtk_widget_show_all = (fn_void)dlsym(s->h_gtk, "gtk_widget_show_all");
	s->gtk_widget_hide = (fn_void)dlsym(s->h_gtk, "gtk_widget_hide");
	s->gtk_widget_destroy = (fn_void)dlsym(s->h_gtk, "gtk_widget_destroy");
	s->gdk_screen_get_rgba_visual = (fn_screen_get_rgba)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_rgba_visual");
	s->gdk_screen_get_width = (fn_screen_dim)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_width");
	s->gdk_screen_get_height = (fn_screen_dim)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_height");
	s->gdk_display_get_default = (fn_ptr0)duq_sym(s->h_gdk, s->h_gtk, "gdk_display_get_default");
	s->gdk_display_get_default_seat = (fn_widget_get_screen)duq_sym(s->h_gdk, s->h_gtk, "gdk_display_get_default_seat");
	s->gdk_seat_get_pointer = (fn_widget_get_screen)duq_sym(s->h_gdk, s->h_gtk, "gdk_seat_get_pointer");
	s->gdk_device_get_position = (fn_dev_pos)duq_sym(s->h_gdk, s->h_gtk, "gdk_device_get_position");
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
	s->gtk_css_provider_new = (fn_ptr0)dlsym(s->h_gtk, "gtk_css_provider_new");
	s->gtk_css_provider_load_from_data = (fn_css_load)dlsym(s->h_gtk, "gtk_css_provider_load_from_data");
	s->gtk_widget_get_style_context = (fn_widget_get_screen)dlsym(s->h_gtk, "gtk_widget_get_style_context");
	s->gtk_style_context_add_provider = (fn_style_add)dlsym(s->h_gtk, "gtk_style_context_add_provider");
	s->gtk_widget_input_shape_combine_region = (fn_widget_set_visual)dlsym(s->h_gtk, "gtk_widget_input_shape_combine_region");
	s->cairo_region_create = (fn_ptr0)duq_sym(s->h_gdk, s->h_gtk, "cairo_region_create");
	s->cairo_region_destroy = (fn_win_one)duq_sym(s->h_gdk, s->h_gtk, "cairo_region_destroy");
	s->gdk_display_get_primary_monitor = (fn_widget_get_screen)duq_sym(s->h_gdk, s->h_gtk, "gdk_display_get_primary_monitor");
	s->gdk_display_get_monitor = (fn_dpy_mon)duq_sym(s->h_gdk, s->h_gtk, "gdk_display_get_monitor");
	s->gdk_monitor_get_workarea = (fn_mon_rect)duq_sym(s->h_gdk, s->h_gtk, "gdk_monitor_get_workarea");
	s->gdk_screen_get_primary_monitor = (fn_screen_int)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_primary_monitor");
	s->gdk_screen_get_monitor_workarea = (fn_screen_rect)duq_sym(s->h_gdk, s->h_gtk, "gdk_screen_get_monitor_workarea");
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
static int on_hud_button_press(void* w, void* ev, void* data) {
	(void)w;
	(void)ev;
	duq_hud_syms* s = (duq_hud_syms*)data;
	if (s && s->win && s->expanded && !s->acting && s->gtk_window_present) {
		s->gtk_window_present(s->win);
	}
	return 0;
}

static void duq_post_idle(duq_hud_syms* s, int cmd, int x, int y) {
	if (!s || !s->g_idle_add) return;
	duq_idle_req* r = (duq_idle_req*)malloc(sizeof(duq_idle_req));
	if (!r) return;
	r->s = s;
	r->cmd = cmd;
	r->x = x;
	r->y = y;
	s->g_idle_add(duq_idle_dispatch, r);
}

static void duq_run_main(duq_hud_syms* s) {
	if (s && s->gtk_main) s->gtk_main();
}

static void duq_create_borders(duq_hud_syms* s) {
	if (!s || s->screen_w <= 16 || s->screen_h <= 16 || !s->gtk_css_provider_new || !s->gtk_css_provider_load_from_data || !s->gtk_widget_get_style_context || !s->gtk_style_context_add_provider) {
		return;
	}
	static const char* css = "window { background-color: #FACC15; }";
	s->border_css = s->gtk_css_provider_new();
	if (!s->border_css) return;
	s->gtk_css_provider_load_from_data(s->border_css, css, -1, NULL);
	for (int i = 0; i < 4; i++) {
		void* bw = s->gtk_window_new(1);
		if (!bw) continue;
		if (s->gtk_window_set_title) s->gtk_window_set_title(bw, "Duq Screen Frame");
		if (s->gtk_window_set_decorated) s->gtk_window_set_decorated(bw, 0);
		if (s->gtk_window_set_keep_above) s->gtk_window_set_keep_above(bw, 1);
		if (s->gtk_window_set_skip_taskbar_hint) s->gtk_window_set_skip_taskbar_hint(bw, 1);
		if (s->gtk_window_set_skip_pager_hint) s->gtk_window_set_skip_pager_hint(bw, 1);
		if (s->gtk_window_set_accept_focus) s->gtk_window_set_accept_focus(bw, 0);
		if (s->gtk_window_set_focus_on_map) s->gtk_window_set_focus_on_map(bw, 0);
		int rx = 0, ry = 0, rw = 0, rh = 0;
		duq_border_rect(s, i, &rx, &ry, &rw, &rh);
		if (s->gtk_window_set_default_size) s->gtk_window_set_default_size(bw, rw, rh);
		if (s->gtk_window_resize) s->gtk_window_resize(bw, rw, rh);
		if (s->gtk_window_move) s->gtk_window_move(bw, rx, ry);
		void* ctx = s->gtk_widget_get_style_context(bw);
		if (ctx) s->gtk_style_context_add_provider(ctx, s->border_css, 800);
		duq_apply_click_through(s, bw);
		s->border[i] = bw;
	}
}

static int duq_create_ui(duq_hud_syms* s, const char* url, const char* icon_dir) {
	if (!duq_init_check(s)) return 0;
	void* win = s->gtk_window_new(0);
	if (!win) return 0;
	s->gtk_window_set_title(win, "Duq HUD");
	s->gtk_window_set_decorated(win, 0);
	s->gtk_window_set_keep_above(win, 1);
	if (s->gtk_window_set_type_hint) s->gtk_window_set_type_hint(win, 5);
	if (s->gtk_window_stick) s->gtk_window_stick(win);
	s->gtk_window_set_skip_taskbar_hint(win, 1);
	s->gtk_window_set_skip_pager_hint(win, 1);
	s->gtk_window_set_accept_focus(win, 0);
	s->gtk_window_set_focus_on_map(win, 0);
	s->gtk_window_set_default_size(win, 380, 58);
	s->cur_h = 58;
	s->gtk_widget_set_app_paintable(win, 1);
	if (s->gtk_css_provider_new && s->gtk_css_provider_load_from_data && s->gtk_widget_get_style_context && s->gtk_style_context_add_provider) {
		static const char* win_css = "window, window.background, .background { background-color: transparent; background-image: none; border: none; box-shadow: none; }";
		void* wcss = s->gtk_css_provider_new();
		if (wcss) {
			s->gtk_css_provider_load_from_data(wcss, win_css, -1, NULL);
			void* wctx = s->gtk_widget_get_style_context(win);
			if (wctx) s->gtk_style_context_add_provider(wctx, wcss, 800);
		}
	}

	void* scr = s->gtk_widget_get_screen(win);
	if (scr) {
		void* vis = s->gdk_screen_get_rgba_visual(scr);
		if (vis) s->gtk_widget_set_visual(win, vis);
		int w = s->gdk_screen_get_width(scr);
		int h = s->gdk_screen_get_height(scr);
		s->screen_w = w;
		s->screen_h = h;
		if (w > 412 && h > 122) {
			s->win_x = w - 404;
			s->win_y = h - 106;
			s->gtk_window_move(win, s->win_x, s->win_y);
		}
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
			void* mi1 = s->gtk_menu_item_new_with_label("Show / Hide Duq");
			void* mi2 = s->gtk_menu_item_new_with_label("Push to Talk");
			void* mi3 = s->gtk_menu_item_new_with_label("Mute / Unmute Mic");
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
	s->wv = wv;
	s->ind = ind;
	s->visible = 1;
	s->acting = 0;
	if (s->g_signal_connect_data) {
		s->g_signal_connect_data(win, "button-press-event", (void*)on_hud_button_press, s, NULL, 0);
		s->g_signal_connect_data(wv, "button-press-event", (void*)on_hud_button_press, s, NULL, 0);
	}
	duq_create_borders(s);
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
	"strings"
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
	cmdDragStart   = 8
	cmdDragMove    = 9
	cmdActing      = 10
)

type gtkRunner interface {
	Start(gtkLib, url, iconDir string) bool
	RunMain()
	PostCmd(cmd, x, y int)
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

func (r *cGTKRunner) RunMain()              { C.duq_run_main(r.syms) }
func (r *cGTKRunner) PostCmd(cmd, x, y int) { C.duq_post_idle(r.syms, C.int(cmd), C.int(x), C.int(y)) }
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
	trayActiveSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#FFFFFF" fill-rule="evenodd" clip-rule="evenodd" d="M12.8 4.2c-2.3 0-4 1.6-4 3.7 0 .9.3 1.7.8 2.3-2.5.8-4.4 2.4-4.4 4.9 0 2.9 2.4 4.7 6.3 4.7h1.9c3.1 0 5.1-1.7 5.1-4.3 0-1.3-.5-2.4-1.4-3.3-.4-.4-.7-.9-.7-1.5V7.9c0-2.1-1.5-3.7-3.6-3.7Zm3.6 3.1 2.9.9-2.7 1.3V7.3Zm-2.6-.1a1 1 0 1 0 0 2 1 1 0 0 0 0-2Z"/><circle cx="18.5" cy="18.5" r="2.6" fill="#34D399" stroke="#111113" stroke-width="1.6"/></svg>`
	trayMutedSVG  = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#FFFFFF" fill-opacity="0.42" fill-rule="evenodd" clip-rule="evenodd" d="M12.8 4.2c-2.3 0-4 1.6-4 3.7 0 .9.3 1.7.8 2.3-2.5.8-4.4 2.4-4.4 4.9 0 2.9 2.4 4.7 6.3 4.7h1.9c3.1 0 5.1-1.7 5.1-4.3 0-1.3-.5-2.4-1.4-3.3-.4-.4-.7-.9-.7-1.5V7.9c0-2.1-1.5-3.7-3.6-3.7Zm3.6 3.1 2.9.9-2.7 1.3V7.3Zm-2.6-.1a1 1 0 1 0 0 2 1 1 0 0 0 0-2Z"/><circle cx="18.5" cy="18.5" r="2.6" fill="#F87171" stroke="#111113" stroke-width="1.6"/></svg>`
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
	if v, _ := env("DUQ_NODE_HUD"); strings.EqualFold(strings.TrimSpace(v), "off") {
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

func (d *linuxDesktop) postCmd(cmd, x, y int) {
	d.mu.Lock()
	closed := d.closed
	r := d.runner
	d.mu.Unlock()
	if !closed && r != nil {
		r.PostCmd(cmd, x, y)
	}
}

func (d *linuxDesktop) SetLayout(expanded, acting bool) {
	actFlag := 0
	if acting {
		actFlag = 1
	}
	if expanded {
		d.postCmd(cmdExpand, actFlag, 0)
		return
	}
	if acting {
		d.postCmd(cmdActing, 0, 0)
		return
	}
	d.postCmd(cmdCollapse, 0, 0)
}

func (d *linuxDesktop) SetVisible(visible bool) {
	if visible {
		d.postCmd(cmdShow, 0, 0)
		return
	}
	d.postCmd(cmdHide, 0, 0)
}

func (d *linuxDesktop) SetStatus(_ string, muted bool) {
	if muted {
		d.postCmd(cmdStatusMuted, 0, 0)
		return
	}
	d.postCmd(cmdStatusOpen, 0, 0)
}

func (d *linuxDesktop) Drag(start bool, screenX, screenY int) {
	if start {
		d.postCmd(cmdDragStart, screenX, screenY)
		return
	}
	d.postCmd(cmdDragMove, screenX, screenY)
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
		r.PostCmd(cmdQuit, 0, 0)
		<-d.done
	}
	return nil
}
