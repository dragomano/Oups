//go:build linux && gtk3 && !server

package main

/*
#cgo pkg-config: gtk+-3.0
#include <gtk/gtk.h>
#include <gdk/gdkx.h>

static int oups_cursor(int *x, int *y) {
	GdkDisplay *display = gdk_display_get_default();
	if (!display || !GDK_IS_X11_DISPLAY(display)) return 0;
	GdkSeat *seat = gdk_display_get_default_seat(display);
	GdkDevice *pointer = seat ? gdk_seat_get_pointer(seat) : NULL;
	if (!pointer) return 0;
	gdk_device_get_position(pointer, NULL, x, y);
	return 1;
}

static void oups_own_window(void *owner, void *child) {
	gtk_window_set_transient_for(GTK_WINDOW(child), GTK_WINDOW(owner));
	gtk_window_set_modal(GTK_WINDOW(child), TRUE);
}
*/
import "C"

import "github.com/wailsapp/wails/v3/pkg/application"

func cursorPosition() (application.Point, bool) {
	var x, y C.int
	ok := C.oups_cursor(&x, &y) != 0
	return application.Point{X: int(x), Y: int(y)}, ok
}

func ownModal(owner, child application.Window) {
	if parent, window := owner.NativeWindow(), child.NativeWindow(); parent != nil && window != nil {
		C.oups_own_window(parent, window)
	}
}
