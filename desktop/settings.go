package main

import (
	"slices"
	"strings"
)

type Settings struct {
	Language    string `json:"language"`
	CloseToTray bool   `json:"closeToTray"`
	Theme       string `json:"theme"`
	Accent      string `json:"accent"`
	PopupCorner string `json:"popupCorner"`
}

type SettingsView struct {
	Settings
	AutostartEnabled bool `json:"autostartEnabled"`
}

var popupCorners = []string{"top-left", "center-top", "top-right", "center-left", "center", "center-right", "bottom-left", "center-bottom", "bottom-right"}

func (s *Service) validateSettings(settings Settings) Settings {
	locales := s.paths.listLocales()
	if !slices.ContainsFunc(locales, func(l LocaleInfo) bool { return l.Code == settings.Language }) {
		settings.Language = matchLocale(systemLocale(), locales)
	}
	if !slices.Contains([]string{"system", "dark", "light"}, settings.Theme) {
		settings.Theme = "system"
	}
	if !slices.Contains([]string{"red", "orange", "amber", "green", "teal", "cyan", "blue", "violet", "pink"}, settings.Accent) {
		settings.Accent = "blue"
	}
	if !slices.Contains(popupCorners, settings.PopupCorner) {
		settings.PopupCorner = "bottom-right"
	}
	return settings
}

func (s *Service) loadSettings() error {
	values, err := s.store.Settings()
	if err != nil {
		return err
	}
	s.settings = s.validateSettings(Settings{
		Language: values["language"], CloseToTray: values["close_to_tray"] != "0",
		Theme: values["theme"], Accent: values["accent"], PopupCorner: values["popup_corner"],
	})
	if values["language"] == "" {
		return s.store.SaveSettings(map[string]string{"language": s.settings.Language})
	}
	return nil
}

func (s *Service) settingsSnapshot() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

func (s *Service) GetSettings() SettingsView {
	enabled, _ := s.app.Autostart.IsEnabled()
	return SettingsView{Settings: s.settingsSnapshot(), AutostartEnabled: enabled}
}

func (s *Service) SetSettings(settings Settings) error {
	s.mu.Lock()
	settings = s.validateSettings(settings)
	if err := s.store.SaveSettings(map[string]string{
		"language": settings.Language, "close_to_tray": map[bool]string{true: "1", false: "0"}[settings.CloseToTray],
		"theme": settings.Theme, "accent": settings.Accent, "popup_corner": settings.PopupCorner,
	}); err != nil {
		s.mu.Unlock()
		return err
	}
	s.settings = settings
	s.mu.Unlock()
	s.rebuildTray()
	s.app.Event.Emit("settings-changed")
	return nil
}

func normaliseLocale(s string) string {
	s, _, _ = strings.Cut(s, ".")
	s, _, _ = strings.Cut(s, "@")
	return strings.ReplaceAll(s, "_", "-")
}
