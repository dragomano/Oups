package main

import (
	"image/png"
	"testing"
)

func TestTrayMenuBitmapDimensions(t *testing.T) {
	for _, name := range []string{
		trayAboutIcon, "menu/app-window.png", "menu/bell-plus.png", "menu/settings.png", "menu/power.png",
	} {
		file, err := assets.Open("assets/" + name)
		if err != nil {
			t.Fatal(err)
		}
		size, err := png.DecodeConfig(file)
		_ = file.Close()
		if err != nil || size.Width != 32 || size.Height != 32 {
			t.Errorf("tray bitmap %s: got %dx%d, want 32x32 (%v)", name, size.Width, size.Height, err)
		}
	}
}

func TestContentScale(t *testing.T) {
	for _, tc := range []struct{ pixels, dpi, want float64 }{
		{2.4, 2, 1.2}, {1.25, 1.25, 1}, {2, 0, 1}, {0, 2, 1},
	} {
		if got := contentScale(tc.pixels, tc.dpi); got != tc.want {
			t.Errorf("content scale for %.2f/%.2f = %.2f, want %.2f", tc.pixels, tc.dpi, got, tc.want)
		}
	}
}
