package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/updater"
	"github.com/wailsapp/wails/v3/pkg/updater/providers/github"
)

const updateCheckInterval = 24 * time.Hour

type appUpdates struct {
	provider    updater.Provider
	install     bool
	portable    bool
	executable  string
	interactive chan struct{}
	restart     chan struct{}
	view        UpdateStatus
	stage       string
}

type UpdateStatus struct {
	State      string `json:"state"`
	Version    string `json:"version,omitempty"`
	ReleaseURL string `json:"releaseURL,omitempty"`
}

type verifiedGitHubUpdates struct{ *github.Provider }

func (p verifiedGitHubUpdates) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	release, err := p.Provider.Check(ctx, req)
	if err != nil || release == nil {
		return release, err
	}
	verification := release.Verification
	if verification == nil || verification.DigestAlgo != "sha256" || len(verification.Digest) != sha256.Size {
		return nil, fmt.Errorf("release %s has no valid SHA-256 checksum for %s", release.Version, release.Artifact.Filename)
	}
	return release, nil
}

func updatePackage(platform, executable, image, appDir string) (format string, install bool) {
	switch platform {
	case "windows":
		return "windows.zip", true
	case "darwin":
		bundle := filepath.Dir(filepath.Dir(filepath.Dir(executable)))
		if filepath.Ext(bundle) == ".app" {
			return "zip", true
		}
		return "dmg", false
	case "linux":
		// Match the Wails updater's AppImage detection so the swap targets the image.
		if appDir != "" && strings.HasPrefix(executable, filepath.Clean(appDir)+string(filepath.Separator)) {
			if info, err := os.Stat(image); err == nil && info.Mode().IsRegular() {
				return "AppImage", true
			}
		}
		return "deb", false
	default:
		return "", false
	}
}

func updateAssetMatcher(name, format string) github.AssetMatcher {
	return func(req updater.CheckRequest, assets []github.ReleaseAsset) int {
		if format == "zip" {
			filename := fmt.Sprintf("%s-update-%s-%s.zip", name, req.Platform, req.Arch)
			return slices.IndexFunc(assets, func(asset github.ReleaseAsset) bool { return asset.Name == filename })
		}
		prefix, suffix := name+"_", "_"+req.Arch+"."+format
		if format == "deb" {
			prefix = strings.ToLower(prefix)
		} else if format == "dmg" {
			suffix = "_" + req.Arch + "_macos.dmg"
		} else if format == "windows.zip" {
			suffix = "_" + req.Arch + "_windows.zip"
		}
		return slices.IndexFunc(assets, func(asset github.ReleaseAsset) bool {
			return strings.HasPrefix(asset.Name, prefix) && strings.HasSuffix(asset.Name, suffix)
		})
	}
}

func (s *Service) initUpdates() error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	format, install := updatePackage(runtime.GOOS, executable, os.Getenv("APPIMAGE"), os.Getenv("APPDIR"))
	if format == "" {
		return nil
	}
	repository, err := url.Parse(appInfo.Repository)
	if err != nil {
		return err
	}
	config := github.Config{
		Repository:   strings.Trim(repository.Path, "/"),
		AssetMatcher: updateAssetMatcher(appInfo.Name, format),
	}
	if install {
		config.ChecksumAsset = "SHA256SUMS"
	}
	githubProvider, err := github.New(config)
	if err != nil {
		return err
	}
	var provider updater.Provider = githubProvider
	portable := format == "windows.zip"
	if install {
		provider = verifiedGitHubUpdates{githubProvider}
	}
	if install && !portable {
		if err := s.app.Updater.Init(updater.Config{
			CurrentVersion: appInfo.Version,
			Providers:      []updater.Provider{provider},
			Window:         updater.WindowNone,
		}); err != nil {
			return err
		}
	}
	s.updates = &appUpdates{
		provider:    provider,
		install:     install,
		portable:    portable,
		executable:  executable,
		interactive: make(chan struct{}, 1),
		restart:     make(chan struct{}, 1),
		view:        UpdateStatus{State: "checking"},
	}
	return nil
}

func requestUpdateCheck(queue chan<- struct{}) {
	select {
	case queue <- struct{}{}:
	default:
	}
}

func (s *Service) runUpdateChecks(restartFailed bool) {
	ctx := s.app.Context()
	ticker := time.NewTicker(updateCheckInterval)
	defer ticker.Stop()
	defer func() {
		if s.updates.stage != "" {
			_ = os.RemoveAll(s.updates.stage)
		}
	}()
	if restartFailed {
		s.publishUpdateStatus(UpdateStatus{State: "apply_failed"})
		s.showUpdateWindow()
	} else {
		s.checkForUpdates(ctx, false)
	}
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-s.updates.interactive:
			s.checkForUpdates(ctx, true)
		case <-s.updates.restart:
			s.restartWithUpdate(ctx)
		case <-ticker.C:
			s.checkForUpdates(ctx, false)
		}
	}
}

func (s *Service) checkForUpdates(ctx context.Context, interactive bool) {
	if ctx.Err() != nil || !s.settingsSnapshot().AutoUpdate {
		return
	}
	if state := s.GetUpdateStatus().State; state == "ready" || state == "restart_failed" || state == "restarting" {
		if interactive {
			s.showUpdateWindow()
		}
		return
	}
	if interactive {
		s.publishUpdateStatus(UpdateStatus{State: "checking"})
		s.showUpdateWindow()
	}
	var release *updater.Release
	var err error
	if s.updates.install && !s.updates.portable {
		release, err = s.app.Updater.Check(ctx)
	} else {
		release, err = s.updates.provider.Check(ctx, updater.CheckRequest{
			CurrentVersion: appInfo.Version, Platform: runtime.GOOS, Arch: runtime.GOARCH,
		})
	}
	if ctx.Err() != nil {
		return
	}
	if !s.settingsSnapshot().AutoUpdate {
		if interactive {
			s.closeWindow("update")
		}
		return
	}
	if err != nil {
		s.app.Logger.Error("check for updates", "error", err)
		if interactive {
			s.publishUpdateStatus(UpdateStatus{State: "check_failed"})
		}
		return
	}
	if release == nil {
		if interactive {
			s.publishUpdateStatus(UpdateStatus{State: "current"})
		}
		return
	}

	tag, _ := release.Metadata["github.release.tag"].(string)
	status := UpdateStatus{
		State: "available", Version: release.Version,
		ReleaseURL: strings.TrimRight(appInfo.Repository, "/") + "/releases/tag/" + url.PathEscape(tag),
	}
	if s.updates.install {
		status.State = "downloading"
	}
	s.publishUpdateStatus(status)
	s.showUpdateWindow()
	if !s.updates.install {
		return
	}
	if s.updates.portable {
		s.updates.stage, err = stagePortableUpdate(ctx, s.updates.provider, release, s.updates.executable, appInfo.Name+".exe")
	} else {
		err = s.app.Updater.DownloadAndInstall(ctx)
	}
	if ctx.Err() != nil {
		return
	}
	status.State = "ready"
	if err != nil {
		s.app.Logger.Error("prepare update", "error", err)
		status.State = "download_failed"
	}
	s.publishUpdateStatus(status)
}

func (s *Service) restartWithUpdate(ctx context.Context) {
	status := s.GetUpdateStatus()
	if status.State != "ready" && status.State != "restart_failed" {
		return
	}
	status.State = "restarting"
	s.publishUpdateStatus(status)
	var err error
	if s.updates.portable {
		err = startPortableUpdate(s.updates.stage, appInfo.Name+".exe")
		if err == nil {
			s.updates.stage = "" // the helper owns it from this point
			s.app.Quit()
		}
	} else {
		err = s.app.Updater.Restart(ctx)
	}
	if err != nil {
		s.app.Logger.Error("restart with update", "error", err)
		status.State = "restart_failed"
		s.publishUpdateStatus(status)
	}
}

func (s *Service) GetUpdateStatus() UpdateStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.updates == nil {
		return UpdateStatus{State: "check_failed"}
	}
	return s.updates.view
}

func (s *Service) UpdateAction(ctx context.Context, action string) {
	if w := callerWindow(ctx); w == nil || w.Name() != "update" || s.updates == nil {
		return
	}
	switch action {
	case "retry":
		requestUpdateCheck(s.updates.interactive)
	case "restart":
		requestUpdateCheck(s.updates.restart)
	}
}

func (s *Service) publishUpdateStatus(status UpdateStatus) {
	s.mu.Lock()
	s.updates.view = status
	s.mu.Unlock()
	s.app.Event.Emit("update-status-changed")
}

func (s *Service) showUpdateWindow() {
	application.InvokeSync(func() {
		if win, ok := s.app.Window.Get("update"); ok {
			if win.IsVisible() {
				win.Focus()
			}
			return
		}
		dict := s.paths.locale(s.settingsSnapshot().Language)
		opts := windowOptions("update", translate(dict, "updates.title"))
		opts.Width, opts.Height = 440, 264
		opts.InitialPosition, opts.Screen = application.WindowCentered, s.pointerScreen()
		opts.DisableResize = true
		opts.MaximiseButtonState = application.ButtonDisabled
		s.fallbackReveal(s.app.Window.NewWithOptions(opts))
	})
}
