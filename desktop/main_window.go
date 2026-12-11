package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

func (s *Service) makeMain() {
	opts := windowOptions("main", appInfo.Name)
	geometry := appInfo.Window
	opts.Width, opts.Height = geometry.Width, geometry.Height
	opts.MinWidth, opts.MinHeight = geometry.MinWidth, geometry.MinHeight
	opts.Frameless, opts.InitialPosition = true, application.WindowCentered
	if screen := s.pointerScreen(); screen != nil {
		opts.Screen = screen
		opts.Width, opts.Height = initialSize(screen.WorkArea.Width, screen.WorkArea.Height)
	}
	if supportsMica() {
		opts.BackgroundType = application.BackgroundTypeTranslucent
		opts.Windows.BackdropType = application.Mica
	}
	win := s.app.Window.NewWithOptions(opts)
	s.fallbackReveal(win)
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		s.stopRevealTimer(win.ID())
		if !s.settingsSnapshot().CloseToTray {
			e.Cancel()
			s.app.Quit()
		}
	})
}

func (s *Service) showMain() {
	application.InvokeSync(func() {
		if s.focusModal() {
			return
		}
		win, ok := s.app.Window.Get("main")
		if !ok {
			// The scheduler and tray run independently of the main WebView.
			s.makeMain()
			return
		}
		if _, preparing := s.revealTimers.Load(win.ID()); preparing {
			return
		}
		if win.IsMinimised() {
			win.UnMinimise()
		}
		s.reveal(win)
		win.Focus()
	})
}
