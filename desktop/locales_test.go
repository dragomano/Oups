package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocaleDiscoveryAndEnglishFallback(t *testing.T) {
	dir := t.TempDir()
	p := paths{localeDirs: []string{dir}}
	if len(p.listLocales()) != 1 || p.listLocales()[0].Code != "en" || translate(p.locale("missing"), "tray.open") != "Open" {
		t.Fatal("missing locales should fall back to embedded English")
	}
	for file, contents := range map[string]string{
		"ru.json": `{"meta":{"code":"ru","name":"Russian","dir":"ltr"},"tray":{"open":"Custom"}}`,
		"xx.json": `{"meta":{"code":"yy","name":"Wrong code"}}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	locales := p.listLocales()
	if len(locales) != 1 || matchLocale("RU_RU", locales) != "ru" {
		t.Fatalf("discovered locales = %v", locales)
	}
	russian := p.locale("ru")
	if translate(russian, "tray.open") != "Custom" || translate(russian, "tray.quit") != "Quit" {
		t.Fatalf("partial locale did not keep its translation and English fallback: %v", russian["tray"])
	}
}

func TestPopupOrigins(t *testing.T) {
	for _, tc := range []struct {
		corner      string
		index, x, y int
	}{
		{"bottom-right", 0, 1456, 674},
		{"top-left", 1, 60, 60},
		{"center", 1, 776, 385},
		{"center-bottom", 0, 740, 674},
	} {
		x, y := popupOrigin(tc.corner, tc.index, 1920, 1040, popupWidth, popupHeight+popupFrameHeight)
		if x != tc.x || y != tc.y {
			t.Errorf("%s index %d = (%d, %d), want (%d, %d)", tc.corner, tc.index, x, y, tc.x, tc.y)
		}
	}
}
