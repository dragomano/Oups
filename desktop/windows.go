package main

import (
	"context"

	"net/url"
	"runtime"
	"strings"
	"time"

	"github.com/dragomano/oups-go/internal/reminders"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const modalWidth = 820
const popupWidth = 440
const popupHeight = 310
const popupFrameHeight = 32
const popupMargin = 24
const popupMaxShare = 2.0 / 3.0
const stackStep = 36
const readyTimeout = 10 * time.Second

func callerWindow(ctx context.Context) application.Window {
	win, _ := ctx.Value(application.WindowKey).(application.Window)
	return win
}

func windowOptions(name, title string) application.WebviewWindowOptions {
	query := url.Values{"window": {name}}
	if runtime.GOOS == "linux" && (name == "editor" || name == "settings") {
		query.Set("native-frame", "")
	}
	return application.WebviewWindowOptions{
		Name: name, Title: title, URL: "/?" + query.Encode(),
		Hidden: true, DefaultContextMenuDisabled: true,
	}
}

func (s *Service) pointerScreen() *application.Screen {
	if point, ok := cursorPosition(); ok {
		if screen := s.app.Screen.ScreenNearestPhysicalPoint(point); screen != nil {
			return screen
		}
	}
	if focused := s.app.Window.Current(); focused != nil {
		if screen, err := focused.GetScreen(); err == nil && screen != nil {
			return screen
		}
	}
	return s.app.Screen.GetPrimary()
}

func (s *Service) fallbackReveal(win application.Window) {
	id := win.ID()
	timer := time.AfterFunc(readyTimeout, func() {
		if s.app.Context().Err() != nil {
			return
		}
		application.InvokeSync(func() {
			if _, pending := s.revealTimers.LoadAndDelete(id); pending {
				if existing, ok := s.app.Window.GetByID(id); ok && !existing.IsVisible() {
					s.reveal(existing)
				}
			}
		})
	})
	s.revealTimers.Store(id, timer)
}

func (s *Service) stopRevealTimer(id uint) {
	if timer, pending := s.revealTimers.LoadAndDelete(id); pending {
		timer.(*time.Timer).Stop()
	}
}

func (s *Service) reveal(win application.Window) {
	s.stopRevealTimer(win.ID())
	if !win.IsVisible() {
		if runtime.GOOS == "darwin" && (win.Name() == "editor" || win.Name() == "settings") {
			if owner, ok := s.app.Window.Get("main"); ok && owner.IsVisible() {
				ownModal(owner, win)
				return
			}
		}
		win.Show()
		// Windows can consume the first ShowWindow call with the launcher state.
		if runtime.GOOS == "windows" && !win.IsVisible() {
			win.Show()
		}
	}
}

func (s *Service) closeWindow(name string) {
	application.InvokeSync(func() {
		if w, ok := s.app.Window.Get(name); ok {
			w.Close()
		}
	})
}

func (s *Service) focusModal() bool {
	for _, name := range []string{"editor", "settings"} {
		if w, ok := s.app.Window.Get(name); ok {
			if w.IsVisible() {
				w.Focus()
			}
			return true
		}
	}
	return false
}

func (s *Service) OpenEditor(draft *reminders.Reminder, duplicate bool) {
	application.InvokeSync(func() {
		if s.focusModal() {
			return
		}
		dict := s.paths.locale(s.settingsSnapshot().Language)
		title := "editor.new_title"
		if duplicate && draft != nil {
			draft.ID, draft.CreatedAt, draft.UpdatedAt = "", "", ""
			draft.NextDue, draft.FiredCount = nil, 0
			draft.Enabled, draft.Completed = true, false
			draft.Title += " " + translate(dict, "list.copy_suffix")
		}
		if draft != nil && draft.ID != "" {
			title = "editor.edit_title"
		}
		s.mu.Lock()
		s.draft = draft
		s.mu.Unlock()
		s.openModal("editor", translate(dict, title), modalWidth)
	})
}

func (s *Service) GetEditorReminder() *reminders.Reminder {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.draft
}

func (s *Service) OpenSettings() {
	application.InvokeSync(func() {
		if !s.focusModal() {
			dict := s.paths.locale(s.settingsSnapshot().Language)
			s.openModal("settings", translate(dict, "settings.title"), modalWidth)
		}
	})
}

func (s *Service) openModal(name, title string, width int) {
	owner, _ := s.app.Window.Get("main")
	opts := windowOptions(name, title)
	if owner != nil {
		opts.Screen, _ = owner.GetScreen()
	}
	if opts.Screen == nil {
		opts.Screen = s.pointerScreen()
	}
	opts.InitialPosition = application.WindowCentered
	opts.Width, opts.Height = width, 600
	if opts.Screen != nil {
		opts.Width = min(width, max(1, opts.Screen.WorkArea.Width-32))
	}
	opts.Frameless = runtime.GOOS != "linux"
	opts.DisableResize = true
	opts.MaximiseButtonState, opts.MinimiseButtonState = application.ButtonDisabled, application.ButtonDisabled
	opts.Windows.HiddenOnTaskbar = true
	win := s.app.Window.NewWithOptions(opts)
	if owner != nil {
		if runtime.GOOS != "darwin" {
			ownModal(owner, win)
			owner.SetEnabled(false)
		}
		win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
			owner.SetEnabled(true)
			owner.Focus()
		})
	}
	s.fallbackReveal(win)
}

func (s *Service) showPopup(name, title string) {
	application.InvokeSync(func() {
		if win, ok := s.app.Window.Get(name); ok {
			if win.IsVisible() {
				win.Focus()
			}
			return
		}
		opts := windowOptions(name, title)
		opts.Width, opts.Height = popupWidth, popupHeight
		opts.MinWidth, opts.MinHeight = 340, 220
		opts.AlwaysOnTop = true
		opts.DisableResize = runtime.GOOS == "linux"
		opts.MaximiseButtonState = application.ButtonDisabled
		opts.InitialPosition = application.WindowCentered
		opts.Screen = s.pointerScreen()
		index := 0
		corner := s.settingsSnapshot().PopupCorner
		if opts.Screen != nil {
			for _, w := range s.app.Window.GetAll() {
				if w.Name() == missedLabel || strings.HasPrefix(w.Name(), popupPrefix) {
					index++
				}
			}
			area := opts.Screen.WorkArea
			opts.X, opts.Y = popupOrigin(corner, index, area.Width, area.Height, popupWidth, popupHeight+popupFrameHeight)
			opts.InitialPosition = application.WindowXY
		}
		win := s.app.Window.NewWithOptions(opts)
		if name == missedLabel {
			win.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) { s.clearMissed() })
		}
		s.fallbackReveal(win)
	})
}

func (s *Service) WindowReady(ctx context.Context) {
	if w := callerWindow(ctx); w != nil {
		application.InvokeSync(func() {
			if active, ok := s.app.Window.GetByID(w.ID()); ok {
				s.reveal(active)
			}
		})
	}
}

func (s *Service) WindowBackdrop(ctx context.Context) bool {
	w := callerWindow(ctx)
	if w == nil || w.Name() != "main" {
		return false
	}
	dark := s.settingsSnapshot().Theme
	return application.InvokeSyncWithResult(func() bool {
		return setBackdrop(w, dark == "dark" || (dark == "system" && s.app.Env.IsDarkMode()))
	})
}

const trayAboutIcon = "32x32.png"

func (s *Service) trayMenu() *application.Menu {
	dict := s.paths.locale(s.settingsSnapshot().Language)
	menu := s.app.Menu.New()
	add := func(label, asset string, action func()) {
		icon, _ := assets.ReadFile("assets/" + asset)
		menu.Add(label).SetBitmap(icon).OnClick(func(*application.Context) { action() })
	}
	add(translate(dict, "tray.about"), trayAboutIcon, s.showAbout)
	menu.AddSeparator()
	add(translate(dict, "tray.open"), "menu/app-window.png", s.showMain)
	add(translate(dict, "tray.new"), "menu/bell-plus.png", func() { s.showMain(); s.OpenEditor(nil, false) })
	add(translate(dict, "toolbar.settings"), "menu/settings.png", func() { s.showMain(); s.OpenSettings() })
	menu.AddSeparator()
	add(translate(dict, "tray.quit"), "menu/power.png", s.app.Quit)
	return menu
}

// showAbout opens the Wails about dialog with the app icon, name, version and
// description. A native message box cannot hold a clickable link, so the
// GitHub page opens from its own button.
func (s *Service) showAbout() {
	dict := s.paths.locale(s.settingsSnapshot().Language)
	icon, _ := assets.ReadFile("assets/icon.png")
	dialog := s.app.Dialog.Question()
	dialog.SetTitle(translate(dict, "tray.about"))
	dialog.SetMessage(appInfo.Name + " " + appInfo.Version + "\n\n" + translate(dict, "distribution.summary"))
	dialog.SetIcon(icon)
	dialog.AddButton("GitHub").OnClick(func() { _ = s.OpenExternal(appInfo.Repository) })
	dialog.AddButton(translate(dict, "window.close")).SetAsDefault().SetAsCancel()
	dialog.Show()
}

func (s *Service) rebuildTray() {
	application.InvokeSync(func() { s.tray.SetMenu(s.trayMenu()) })
}
