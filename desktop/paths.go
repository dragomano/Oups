package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type paths struct {
	database   string
	localeDirs []string
	sound      string
}

func appPaths() (paths, error) {
	exe, err := os.Executable()
	if err != nil {
		return paths{}, err
	}
	dir := filepath.Dir(exe)
	out := paths{localeDirs: []string{filepath.Join(dir, "locales")}, sound: filepath.Join(dir, "oups.wav")}
	if os.Getenv("FRONTEND_DEVSERVER_URL") != "" {
		if cwd, err := os.Getwd(); err == nil {
			out.database = filepath.Join(cwd, "reminders.db")
			out.localeDirs = append(out.localeDirs, filepath.Join(cwd, "desktop", "locales"))
			out.sound = filepath.Join(cwd, "oups.wav")
			return out, nil
		}
	}
	if runtime.GOOS == "darwin" {
		out.localeDirs = append(out.localeDirs, filepath.Join(dir, "..", "Resources", "locales"))
	}
	if runtime.GOOS == "linux" {
		out.localeDirs = append(out.localeDirs, filepath.Join(dir, "..", "share", "oups", "locales"))
	}
	data := dir
	bundled := runtime.GOOS == "darwin" && strings.HasSuffix(filepath.Dir(filepath.Dir(dir)), ".app")
	appImage := runtime.GOOS == "linux" && os.Getenv("APPIMAGE") != ""
	if bundled || appImage || !writableDirectory(dir) {
		base, err := platformDataRoot()
		if err != nil {
			return paths{}, err
		}
		data = filepath.Join(base, appInfo.Name)
		if err := os.MkdirAll(data, 0700); err != nil {
			return paths{}, err
		}
	}
	out.database = filepath.Join(data, "reminders.db")
	return out, nil
}

func platformDataRoot() (string, error) {
	switch runtime.GOOS {
	case "windows":
		if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
			return dir, nil
		}
		return os.UserConfigDir()
	case "darwin":
		return os.UserConfigDir()
	default:
		if dir := os.Getenv("XDG_DATA_HOME"); dir != "" {
			return dir, nil
		}
		home, err := os.UserHomeDir()
		return filepath.Join(home, ".local", "share"), err
	}
}

func writableDirectory(dir string) bool {
	probe, err := os.CreateTemp(dir, ".oups-write-*")
	if err != nil {
		return false
	}
	_ = probe.Close()
	_ = os.Remove(probe.Name())
	return true
}
