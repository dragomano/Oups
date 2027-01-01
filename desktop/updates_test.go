package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dragomano/oups-go/internal/reminders"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

func TestUpdatePackages(t *testing.T) {
	dir := t.TempDir()
	mount := filepath.Join(dir, "mount")
	image := filepath.Join(dir, "Oups.AppImage")
	if err := os.WriteFile(image, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, platform, exe, image, appDir, format string
		install                                    bool
	}{
		{"portable", "windows", "Oups.exe", "", "", "windows.zip", true},
		{"bundle", "darwin", filepath.Join(dir, "Oups.app", "Contents", "MacOS", "Oups"), "", "", "zip", true},
		{"bare macOS binary", "darwin", "Oups", "", "", "dmg", false},
		{"AppImage", "linux", filepath.Join(mount, "usr", "bin", "Oups"), image, mount, "AppImage", true},
		{"Debian with inherited AppImage environment", "linux", filepath.Join(dir, "Oups"), image, mount, "deb", false},
		{"missing AppImage", "linux", filepath.Join(mount, "Oups"), image + ".missing", mount, "deb", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			format, install := updatePackage(tc.platform, tc.exe, tc.image, tc.appDir)
			if format != tc.format || install != tc.install {
				t.Fatalf("updatePackage = %q, %v; want %q, %v", format, install, tc.format, tc.install)
			}
		})
	}
}

func TestUpdateAssetMatcher(t *testing.T) {
	assets := []github.ReleaseAsset{
		{Name: "Oups_0.4.0_amd64_windows.zip"},
		{Name: "Oups-update-windows-amd64.zip"},
		{Name: "Oups_0.4.0_arm64_macos.dmg"},
		{Name: "Oups-update-darwin-arm64.zip"},
		{Name: "Oups_0.4.0_amd64.AppImage"},
		{Name: "oups_0.4.0_amd64.deb"},
	}
	for _, tc := range []struct {
		platform, arch, format string
		index                  int
	}{
		{"windows", "amd64", "windows.zip", 0},
		{"windows", "arm64", "windows.zip", -1},
		{"darwin", "arm64", "zip", 3},
		{"darwin", "amd64", "zip", -1},
		{"darwin", "arm64", "dmg", 2},
		{"linux", "amd64", "AppImage", 4},
		{"linux", "amd64", "deb", 5},
	} {
		t.Run(tc.platform+"/"+tc.arch+"/"+tc.format, func(t *testing.T) {
			match := updateAssetMatcher("Oups", tc.format)
			if index := match(updater.CheckRequest{Platform: tc.platform, Arch: tc.arch}, assets); index != tc.index {
				t.Fatalf("matched asset index %d, want %d", index, tc.index)
			}
		})
	}
}

func TestGitHubUpdateRequiresMatchingSHA256(t *testing.T) {
	const filename = "Oups_0.4.0_amd64_windows.zip"
	digest := sha256.Sum256([]byte("test artifact"))
	for _, tc := range []struct{ name, checksums string }{
		{"valid", fmt.Sprintf("%x  %s\n", digest, filename)},
		{"missing sidecar", ""},
		{"wrong file", fmt.Sprintf("%x  different.zip\n", digest)},
		{"truncated digest", "1234  " + filename},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/repos/dragomano/Oups/releases/latest":
					assetURL := "http://" + r.Host + "/repos/dragomano/Oups/releases/assets/"
					assets := []map[string]string{{"name": filename, "url": assetURL + "1"}}
					if tc.checksums != "" {
						assets = append(assets, map[string]string{
							"name": "SHA256SUMS", "url": assetURL + "2",
						})
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": "v0.4.0", "assets": assets})
				case "/repos/dragomano/Oups/releases/assets/2":
					_, _ = fmt.Fprint(w, tc.checksums)
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			githubProvider, err := github.New(github.Config{
				Repository: "dragomano/Oups", BaseURL: server.URL, ChecksumAsset: "SHA256SUMS",
				AssetMatcher: updateAssetMatcher("Oups", "windows.zip"),
			})
			if err != nil {
				t.Fatal(err)
			}
			provider := verifiedGitHubUpdates{githubProvider}
			req := updater.CheckRequest{Platform: "windows", Arch: "amd64", CurrentVersion: "0.4.0"}
			if release, err := provider.Check(t.Context(), req); release != nil || err != nil {
				t.Fatalf("current version: got %v, %v", release, err)
			}
			req.CurrentVersion = "0.3.0"
			release, err := provider.Check(t.Context(), req)
			if tc.name == "valid" {
				if err != nil || release == nil || release.Version != "0.4.0" {
					t.Fatalf("verified release: got %v, %v", release, err)
				}
			} else if release != nil || err == nil || !strings.Contains(err.Error(), "SHA-256") {
				t.Fatalf("invalid checksum: got %v, %v", release, err)
			}
		})
	}
}

func TestAutoUpdateSetting(t *testing.T) {
	store, err := reminders.Open(filepath.Join(t.TempDir(), "reminders.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Service{store: store}
	if err := s.loadSettings(); err != nil || s.settings.AutoUpdate {
		t.Fatalf("auto-update should start off in existing databases: %v", err)
	}
	if err := store.SaveSettings(map[string]string{"auto_update": "1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.loadSettings(); err != nil || !s.settings.AutoUpdate {
		t.Fatalf("auto-update should read the saved preference: %v", err)
	}
}
