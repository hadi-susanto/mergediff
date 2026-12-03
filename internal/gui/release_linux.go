//go:build linux && cgo && !gtk3 && !purego && !android && !server

package gui

/*
#cgo pkg-config: gtk4
#include <gtk/gtk.h>

// is_toplevel reports whether w is still in GTK's list of toplevel windows,
// i.e. not destroyed.
static gboolean is_toplevel(GtkWindow *w) {
	GListModel *tops = gtk_window_get_toplevels();
	guint n = g_list_model_get_n_items(tops);
	for (guint i = 0; i < n; i++) {
		gpointer item = g_list_model_get_item(tops, i);
		g_object_unref(item);
		if (item == (gpointer)w) {
			return TRUE;
		}
	}
	return FALSE;
}

// find_web_view returns the first WebKitWebView under widget, or NULL.
// The type is looked up by name, so no WebKit headers are needed.
static GtkWidget *find_web_view(GtkWidget *widget) {
	GType type = g_type_from_name("WebKitWebView");
	if (type == 0) {
		return NULL;
	}
	if (G_TYPE_CHECK_INSTANCE_TYPE(widget, type)) {
		return widget;
	}
	for (GtkWidget *c = gtk_widget_get_first_child(widget); c != NULL; c = gtk_widget_get_next_sibling(c)) {
		GtkWidget *found = find_web_view(c);
		if (found != NULL) {
			return found;
		}
	}
	return NULL;
}

// release_destroyed runs after the main-loop callback that destroyed the
// window has returned. A window that is still a toplevel was only
// unrealized; it is left alone. Otherwise the window lets go of its web
// view: its focus widget (a GtkWindow holds a reference to it), its default
// widget and its child. The web view is then disposed, which closes its
// page, and with our reference gone it is finalized, so WebKit ends the web
// process and its sandbox.
static gboolean release_destroyed(gpointer data) {
	GtkWindow *w = GTK_WINDOW(data);
	if (!is_toplevel(w)) {
		GtkWidget *child = gtk_window_get_child(w);
		GtkWidget *view = child != NULL ? find_web_view(child) : NULL;
		if (view != NULL) {
			g_object_ref(view);
		}
		gtk_window_set_focus(w, NULL);
		gtk_window_set_default_widget(w, NULL);
		gtk_window_set_child(w, NULL);
		if (view != NULL) {
			// The box holding it can outlive the window too.
			GtkWidget *parent = gtk_widget_get_parent(view);
			if (parent != NULL && GTK_IS_BOX(parent)) {
				gtk_box_remove(GTK_BOX(parent), view);
			} else if (parent != NULL) {
				gtk_widget_unparent(view);
			}
			g_object_run_dispose(G_OBJECT(view));
			g_object_unref(view);
		}
	}
	g_object_unref(w);
	return G_SOURCE_REMOVE;
}

static void on_unrealize(GtkWidget *w, gpointer user_data) {
	g_idle_add(release_destroyed, g_object_ref(w));
}

static void watch_window(void *w) {
	g_signal_connect(w, "unrealize", G_CALLBACK(on_unrealize), NULL);
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

// releaseOnClose makes a closed window free its web view, so WebKit ends
// the window's web process.
//
// Wails v3.1.0 takes a reference on every GtkWindow it creates
// (g_object_ref_sink in windowNew, on a window that is not floating) and
// never drops it, so gtk_window_destroy leaves the window alive, and with
// it the WebKitWebView (the window's child and focus widget) and the web
// process: WebKitWebProcess and xdg-dbus-proxy, each under two bwrap
// processes, until the application ends. Once the window is destroyed this
// makes it let go of the web view and disposes the view (see
// release_destroyed). The leaked GtkWindow itself is small. This does not
// depend on Wails' reference count, so it stays safe if Wails releases the
// window itself one day (we hold our own reference meanwhile).
//
// The window must exist (a child window, created while the application
// runs). The main window does not before the application runs, and needs
// nothing: closing it ends the process. It is left alone, also because
// waiting for the main thread before the main loop runs would deadlock.
func releaseOnClose(wv *application.WebviewWindow) {
	p := wv.NativeWindow()
	if p == nil {
		return
	}
	application.InvokeSync(func() { C.watch_window(p) })
}
