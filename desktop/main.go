package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"slices"

	"github.com/dragomano/oups-go/internal/reminders"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/updater"
)

//go:embed all:web locales/en.json assets/icon.png assets/32x32.png assets/menu/*.png app.json
var assets embed.FS

var appInfo struct {
	Name       string
	Version    string
	Identifier string
	Repository string
	Window     struct {
		Width, Height, MinWidth, MinHeight int
	}
}

func run() error {
	updater.HandleHelperMode()
	restartFailed := portableUpdateStartup()
	info, err := assets.ReadFile("app.json")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(info, &appInfo); err != nil {
		return err
	}
	if _, err := assets.Open("web/dist/index.html"); err != nil && os.Getenv("FRONTEND_DEVSERVER_URL") == "" {
		return errors.New("frontend is missing: run pnpm build before building Oups")
	}
	frontend, err := fs.Sub(assets, "web/dist")
	if err != nil {
		return err
	}
	prepareDesktop()
	paths, err := appPaths()
	if err != nil {
		return err
	}
	store, err := reminders.Open(paths.database)
	if err != nil {
		return err
	}
	defer store.Close()
	autostart := slices.Contains(os.Args[1:], "--autostart")
	s := &Service{store: store, paths: paths}
	if err := s.loadSettings(); err != nil {
		return err
	}
	icon, _ := assets.ReadFile("assets/icon.png")
	s.app = application.New(application.Options{
		Name: appInfo.Name, Description: "Reminders with recurring schedules, snooze and priorities",
		Icon:     icon,
		Assets:   application.AssetOptions{Handler: application.AssetFileServerFS(frontend)},
		Services: []application.Service{application.NewService(s)},
		Windows:  application.WindowsOptions{DisableQuitOnLastWindowClosed: true},
		Linux:    application.LinuxOptions{DisableQuitOnLastWindowClosed: true, ProgramName: appInfo.Name},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appInfo.Identifier,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				if !slices.Contains(data.Args, "--autostart") {
					s.showMain()
				}
			},
		},
	})
	if os.Getenv("FRONTEND_DEVSERVER_URL") == "" {
		if err := s.initUpdates(); err != nil {
			s.app.Logger.Error("initialise updates", "error", err)
		}
	}
	if !autostart {
		s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			s.showMain()
		})
	}
	s.tray = s.app.SystemTray.New()
	s.tray.SetIcon(icon)
	s.tray.SetTooltip(appInfo.Name)
	s.tray.OnClick(s.showMain)
	s.tray.SetMenu(s.trayMenu())
	s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if s.updates != nil {
			go s.runUpdateChecks(restartFailed)
		}
		s.runScheduler()
	})
	return s.app.Run()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
