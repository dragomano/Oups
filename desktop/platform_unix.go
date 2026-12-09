//go:build !windows

package main

import (
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func prepareDesktop() {
	if runtime.GOOS != "linux" {
		return
	}
	if _, exists := os.LookupEnv("GDK_BACKEND"); !exists {
		_ = os.Setenv("GDK_BACKEND", "x11,wayland")
	}
	if _, exists := os.LookupEnv("WEBKIT_DISABLE_COMPOSITING_MODE"); !exists {
		_ = os.Setenv("WEBKIT_DISABLE_COMPOSITING_MODE", "1")
	}
}

func systemLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" {
			return normaliseLocale(value)
		}
	}
	if runtime.GOOS == "darwin" {
		if output, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLocale").Output(); err == nil {
			return normaliseLocale(strings.TrimSpace(string(output)))
		}
	}
	return ""
}

func supportsMica() bool { return false }

func setBackdrop(application.Window, bool) bool { return false }

func playSound(string) {}

func windowFrameSize(application.Window) (int, int) { return 0, 0 }
