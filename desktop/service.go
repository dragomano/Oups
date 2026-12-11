package main

import (
	"context"
	"errors"
	"log"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dragomano/oups-go/internal/reminders"
	"github.com/wailsapp/wails/v3/pkg/application"
)

const missedLabel = "missed"
const popupPrefix = "reminder-"

type Service struct {
	app          *application.App
	store        *reminders.Store
	paths        paths
	tray         *application.SystemTray
	updates      *appUpdates
	revealTimers sync.Map // window ID to startup timer

	mu       sync.Mutex
	settings Settings
	draft    *reminders.Reminder
	missed   []reminders.Reminder
}

func (s *Service) changed() { s.app.Event.Emit("reminders-changed") }

func (s *Service) AppName() string { return appInfo.Name }

func (s *Service) ListReminders() ([]reminders.Reminder, error) { return s.store.List() }

func (s *Service) UpsertReminder(r reminders.Reminder) (reminders.Reminder, error) {
	result, err := s.store.Save(r, reminders.Now())
	if err == nil {
		s.changed()
	}
	return result, err
}

func (s *Service) DeleteReminder(id string) error {
	if err := s.store.Delete(id); err != nil {
		return err
	}
	s.removeMissed(id)
	s.closeWindow(popupPrefix + id)
	s.changed()
	return nil
}

func (s *Service) SetEnabled(id string, enabled bool) (reminders.Reminder, error) {
	r, err := s.store.SetStatus(id, &enabled, nil, reminders.Now())
	if err == nil {
		s.changed()
	}
	return r, err
}

func (s *Service) SetCompleted(id string, completed bool) (reminders.Reminder, error) {
	r, err := s.store.SetStatus(id, nil, &completed, reminders.Now())
	if err == nil {
		s.changed()
	}
	return r, err
}

func (s *Service) Snooze(id string, count uint32, unit string) error {
	if err := s.store.Snooze([]string{id}, reminders.Now(), count, unit); err != nil {
		return err
	}
	s.removeMissed(id)
	s.closeWindow(popupPrefix + id)
	s.changed()
	return nil
}

func (s *Service) SnoozeMissedAll(count uint32, unit string) error {
	s.mu.Lock()
	ids := make([]string, 0, len(s.missed))
	for _, r := range s.missed {
		ids = append(ids, r.ID)
	}
	if err := s.store.Snooze(ids, reminders.Now(), count, unit); err != nil {
		s.mu.Unlock()
		return err
	}
	s.missed = nil
	s.mu.Unlock()
	for _, id := range ids {
		s.closeWindow(popupPrefix + id)
	}
	s.closeWindow(missedLabel)
	s.changed()
	return nil
}

func (s *Service) clearMissed() {
	s.mu.Lock()
	s.missed = nil
	s.mu.Unlock()
}

func (s *Service) removeMissed(id string) {
	s.mu.Lock()
	count := len(s.missed)
	s.missed = slices.DeleteFunc(s.missed, func(r reminders.Reminder) bool { return r.ID == id })
	empty := len(s.missed) == 0
	s.mu.Unlock()
	if empty && count > 0 {
		s.closeWindow(missedLabel)
	}
}

func (s *Service) DismissMissed() {
	s.clearMissed()
	s.closeWindow(missedLabel)
}

func (s *Service) DismissMissedOne(id string) { s.removeMissed(id) }

type PopupData struct {
	Kind      string                `json:"kind"`
	Reminder  *reminders.Reminder   `json:"reminder,omitempty"`
	Reminders *[]reminders.Reminder `json:"reminders,omitempty"`
}

func (s *Service) GetPopupData(ctx context.Context) (PopupData, error) {
	win := callerWindow(ctx)
	if win == nil {
		return PopupData{}, errors.New("window is unavailable")
	}
	if id, ok := strings.CutPrefix(win.Name(), popupPrefix); ok {
		r, err := s.store.Get(id)
		return PopupData{Kind: "single", Reminder: &r}, err
	}
	if win.Name() == missedLabel {
		s.mu.Lock()
		defer s.mu.Unlock()
		rows := append([]reminders.Reminder{}, s.missed...)
		return PopupData{Kind: "missed", Reminders: &rows}, nil
	}
	return PopupData{}, errors.New("window is not a reminder popup")
}

func (s *Service) GetLocale(lang string) dictionary { return s.paths.locale(lang) }

func (s *Service) ListLocales() []LocaleInfo { return s.paths.listLocales() }

func (s *Service) SetAutostart(enabled bool) (bool, error) {
	var err error
	if enabled {
		err = s.app.Autostart.EnableWithOptions(application.AutostartOptions{Arguments: []string{"--autostart"}})
	} else {
		err = s.app.Autostart.Disable()
	}
	if err != nil {
		return false, err
	}
	return s.app.Autostart.IsEnabled()
}

func (s *Service) OpenExternal(raw string) error {
	target, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch strings.ToLower(target.Scheme) {
	case "http", "https":
		if target.Host == "" {
			return errors.New("link has no host")
		}
	case "mailto":
	default:
		return errors.New("unsupported link scheme")
	}
	return s.app.Browser.OpenURL(target.String())
}

func (s *Service) ImportReminders(ctx context.Context) (*int, error) {
	dict := s.paths.locale(s.settingsSnapshot().Language)
	path, err := s.app.Dialog.OpenFile().AttachToWindow(callerWindow(ctx)).
		AddFilter(translate(dict, "msg.import_filter_json"), "*.json").
		AddFilter(translate(dict, "msg.import_filter_wise"), "*.dat").
		AddFilter(translate(dict, "msg.import_filter_wrm"), "*.wrm").PromptForSingleSelection()
	if dialogCancelled(err) || path == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n, err := s.store.Import(path, reminders.Now(), translate(dict, "msg.wise_missing_date"))
	if err == nil {
		s.changed()
	}
	return &n, err
}

func (s *Service) ExportReminders(ctx context.Context) (*int, error) {
	path, err := s.app.Dialog.SaveFile().AttachToWindow(callerWindow(ctx)).
		SetFilename("reminders.json").AddFilter("JSON", "*.json").PromptForSingleSelection()
	if dialogCancelled(err) || path == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	n, err := s.store.Export(path, reminders.Now())
	return &n, err
}

// dialogCancelled reports whether the user closed a native file dialog without
// a selection. Wails returns a plain error for this case and exports no
// sentinel, so match its text.
func dialogCancelled(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "cancelled by user") || strings.Contains(msg, "canceled by user")
}

func (s *Service) runScheduler() {
	s.fireDue(true)
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.app.Context().Done():
			return
		case <-ticker.C:
			s.fireDue(false)
		}
	}
}

func (s *Service) fireDue(startup bool) {
	due, err := s.store.Fire(reminders.Now())
	if err != nil {
		log.Printf("scheduler: %v", err)
		return
	}
	if len(due) == 0 {
		return
	}
	if startup {
		dict := s.paths.locale(s.settingsSnapshot().Language)
		s.mu.Lock()
		s.missed = due
		s.mu.Unlock()
		s.showPopup(missedLabel, translate(dict, "popup.missed_title"))
	} else {
		for _, r := range due {
			s.showPopup(popupPrefix+r.ID, r.Title)
		}
		playSound(s.paths.sound)
	}
	s.changed()
}
