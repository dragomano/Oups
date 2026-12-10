package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

type testPortableDownload struct {
	updater.Provider
	archive []byte
}

func (p testPortableDownload) Download(_ context.Context, _ *updater.Release, w io.Writer, _ func(int64, int64)) error {
	_, err := w.Write(p.archive)
	return err
}

func testPortableZIP(t *testing.T, extra string) []byte {
	t.Helper()
	files := map[string]string{
		"Oups.exe": "new executable", "LICENSE.txt": "new license", "oups.wav": "new sound",
		"locales/en.json": `{"meta":{"code":"en"},"updates":{"title":"New title"}}`,
		`locales\ru.json`: `{"meta":{"code":"ru"},"updates":{"title":"Новый заголовок"}}`,
	}
	if extra != "" {
		files[extra] = "unexpected file"
	}
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for name, content := range files {
		file, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(file, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestPortableUpdateReplacesResourcesAndRollsBack(t *testing.T) {
	for _, failLaunch := range []bool{false, true} {
		name := "install"
		if failLaunch {
			name = "rollback"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			target := filepath.Join(dir, "Renamed.exe")
			if err := os.Mkdir(filepath.Join(dir, "locales"), 0700); err != nil {
				t.Fatal(err)
			}
			oldFiles := map[string]string{
				"Renamed.exe": "old executable", "LICENSE.txt": "old license", "reminders.db": "user database",
				"reminders.db-wal": "user WAL", "oups.wav": "old sound",
				"locales/ru.json": "old Russian locale", "locales/custom.json": "custom locale",
			}
			for name, contents := range oldFiles {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
					t.Fatal(err)
				}
			}
			archive := testPortableZIP(t, "")
			digest := sha256.Sum256(archive)
			release := &updater.Release{Verification: &updater.Verification{Digest: digest[:]}}
			stage, err := stagePortableUpdate(t.Context(), testPortableDownload{archive: archive}, release, target, "Oups.exe")
			if err != nil {
				t.Fatal(err)
			}
			read := func(name string) string {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil {
					t.Fatal(err)
				}
				return string(data)
			}
			launchErr := errors.New("launch failed")
			restored, err := applyPortableUpdate(stage, target, "Oups.exe", func(exe string) error {
				if exe != target || read("Renamed.exe") != "new executable" || read("oups.wav") != "new sound" ||
					!strings.Contains(read("locales/ru.json"), "Новый заголовок") || read("LICENSE.txt") != "new license" {
					t.Fatal("the executable and its resources must all be updated before launch")
				}
				if failLaunch {
					return launchErr
				}
				return nil
			})
			if failLaunch {
				if !restored || !errors.Is(err, launchErr) {
					t.Fatalf("rollback after launch failure: %v, %v", restored, err)
				}
				for name, contents := range oldFiles {
					if read(name) != contents {
						t.Fatalf("rollback changed %s", name)
					}
				}
				if _, err := os.Stat(filepath.Join(dir, "locales/en.json")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("rollback should remove the added locale: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"reminders.db", "reminders.db-wal", "locales/custom.json"} {
				if read(name) != oldFiles[name] {
					t.Fatalf("update changed user data %s", name)
				}
			}
		})
	}
}

func TestPortableUpdateRejectsInvalidArchives(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
		badDigest   bool
	}{
		{name: "digest", badDigest: true},
		{name: "outside target", extra: "../escaped.txt"},
		{name: "database", extra: "reminders.db"},
		{name: "duplicate locale", extra: "locales/RU.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			archive := testPortableZIP(t, tc.extra)
			digest := sha256.Sum256(archive)
			if tc.badDigest {
				digest[0] ^= 0xff
			}
			release := &updater.Release{Verification: &updater.Verification{Digest: digest[:]}}
			stage, err := stagePortableUpdate(t.Context(), testPortableDownload{archive: archive}, release, filepath.Join(dir, "Oups.exe"), "Oups.exe")
			if stage != "" || err == nil {
				t.Fatalf("accepted invalid archive: %q, %v", stage, err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) > 0 {
				t.Fatalf("failed download left files in the installation directory: %v, %v", entries, err)
			}
		})
	}
}
