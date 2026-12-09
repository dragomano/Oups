package main

import (
	"os"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

var (
	setOwnerPtr     = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowLongPtrW")
	setOwner32      = windows.NewLazySystemDLL("user32.dll").NewProc("SetWindowLongW")
	getCursorPos    = windows.NewLazySystemDLL("user32.dll").NewProc("GetCursorPos")
	getClientRect   = windows.NewLazySystemDLL("user32.dll").NewProc("GetClientRect")
	getDPIForWindow = windows.NewLazySystemDLL("user32.dll").NewProc("GetDpiForWindow")

	getLocaleName         = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultLocaleName")
	dwmSetWindowAttribute = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	playSoundW            = windows.NewLazySystemDLL("winmm.dll").NewProc("PlaySoundW")
)

func prepareDesktop() {}

func systemLocale() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(key); value != "" {
			return normaliseLocale(value)
		}
	}
	var buffer [85]uint16
	n, _, _ := getLocaleName.Call(uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	if n == 0 {
		return ""
	}
	return string(utf16.Decode(buffer[:n-1]))
}

func cursorPosition() (application.Point, bool) {
	var pt struct{ X, Y int32 }
	result, _, _ := getCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return application.Point{X: int(pt.X), Y: int(pt.Y)}, result != 0
}

// Wails uses the Windows frame size, while the WebView gets the client area.
func windowFrameSize(w application.Window) (width, height int) {
	hwnd := uintptr(w.NativeWindow())
	if hwnd == 0 || getDPIForWindow.Find() != nil {
		return 0, 0
	}
	dpi, _, _ := getDPIForWindow.Call(hwnd)
	var client struct{ left, top, right, bottom int32 }
	ok, _, _ := getClientRect.Call(hwnd, uintptr(unsafe.Pointer(&client)))
	if ok == 0 || dpi == 0 {
		return 0, 0
	}
	outerWidth, outerHeight := w.Size()
	return max(0, outerWidth-(int(client.right)*96+int(dpi)/2)/int(dpi)),
		max(0, outerHeight-(int(client.bottom)*96+int(dpi)/2)/int(dpi))
}

func supportsMica() bool { return windows.RtlGetVersion().BuildNumber >= 22621 }

func setBackdrop(w application.Window, dark bool) bool {
	if !supportsMica() || w.NativeWindow() == nil {
		return false
	}
	const immersiveDarkMode = 20
	const systemBackdropType = 38
	const mainWindowBackdrop = int32(2)
	var darkMode int32
	if dark {
		darkMode = 1
	}
	handle := uintptr(w.NativeWindow())
	dwmSetWindowAttribute.Call(handle, immersiveDarkMode, uintptr(unsafe.Pointer(&darkMode)), unsafe.Sizeof(darkMode))
	mica := mainWindowBackdrop
	result, _, _ := dwmSetWindowAttribute.Call(handle, systemBackdropType, uintptr(unsafe.Pointer(&mica)), unsafe.Sizeof(mica))
	return result == 0
}

func ownModal(owner, child application.Window) {
	parent, window := owner.NativeWindow(), child.NativeWindow()
	if parent == nil || window == nil {
		return
	}
	// Attach the owner without showing the window before the first layout.
	const gwlpHwndParent = -8
	index := int32(gwlpHwndParent)
	setOwner := setOwnerPtr
	if setOwner.Find() != nil {
		setOwner = setOwner32
	}
	setOwner.Call(uintptr(window), uintptr(index), uintptr(parent))
}

func playSound(path string) {
	if _, err := os.Stat(path); err != nil {
		return
	}
	sound, err := syscall.UTF16PtrFromString(path)
	if err == nil {
		const flags = 0x00020013 // SND_FILENAME | SND_NOSTOP | SND_NODEFAULT | SND_ASYNC
		playSoundW.Call(uintptr(unsafe.Pointer(sound)), 0, flags)
	}
}
