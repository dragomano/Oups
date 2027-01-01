# Oups

[![Built with Wails](https://wails.io/img/wails-button-dark.svg)](https://wails.io)
![Stack](https://skillicons.dev/icons?i=go,svelte,ts,vite)

![Downloads](https://img.shields.io/github/downloads/dragomano/oups/total)

**English** | [Русский](README.ru.md)

Oups is a reminders app for Windows, macOS and Linux built with Go, Wails 3
and Svelte 5. Reminders pop up once or on a schedule. Windows ships as a
portable folder, macOS as .app and .dmg, and Linux as .deb and AppImage.

## Features

- Create, edit and duplicate reminders with a date, time, title, note and one
  of four priorities. Disable a reminder in the editor and enable it again
  from the Disabled group under Inactive. Deletion takes effect immediately.
  Links in notes open in the default browser or mail app.
- Schedule a reminder once, daily, on selected weekdays or dates of the
  month, yearly, or at a custom interval from minutes to years. Repeats can
  run indefinitely, end after a set number of occurrences, or stop after
  an inclusive end date.
- Snooze from the always-on-top popup for 1–9999 minutes, hours, days, weeks
  or calendar months. The default is five minutes. After a snooze, recurring
  reminders return to their original schedule.
- Pick one of nine popup positions. Simultaneous popups appear slightly offset
  so you can see the stack. On Linux, Oups prefers X11 or XWayland for popup
  placement. In a native Wayland session, the compositor positions the windows.
- Catch up on reminders that became due while Oups was closed. On startup
  they appear in a single list, with actions to dismiss them individually or
  to snooze or dismiss them all.
- Switch between Active, Inactive and Matrix, and search by title or note.
  In the Eisenhower matrix, priority determines the quadrant, and dragging
  a card changes its priority. Due time determines urgency and sorting within
  each quadrant.
- Import and export reminders as JSON. Import existing data from Wise Reminder
  1.x (`.dat`) and 2.x (`.wrm`).
- Open the editor and settings in separate windows that fit the screen. The
  main window opens centered in the monitor's work area. Choose the system,
  light or dark theme and one of eighteen accent colors. On Windows 11 the main
  window uses the Mica backdrop when available. An optional `oups.wav`
  beside the Windows EXE plays when a reminder fires.
- Open the main window, create a reminder or open settings from the tray.
  With close to tray enabled, closing the main window releases its webview
  while scheduling continues. Open the window again from the tray or by
  launching Oups. Optional sign-in startup runs in the tray. After moving the
  program, turn autostart off and back on in Settings to update its path.
- Choose English, German, Spanish, French, Polish, Russian, Ukrainian or Arabic.
  On first launch, Oups selects the system language if available. The app
  reads translations from `locales/` and has an embedded English fallback.

## Screenshots

Every screen below is captured with the English interface — click a thumbnail
for the full-size file. The Russian equivalents are in
[README.ru.md](README.ru.md).

| Area | |
| --- | --- |
| Reminder list | [![Reminder list](screenshots/01-list.en.png)](screenshots/01-list.en.png) |
| Inactive | [![Inactive](screenshots/02-completed.en.png)](screenshots/02-completed.en.png) |
| Eisenhower matrix | [![Eisenhower matrix](screenshots/03-matrix.en.png)](screenshots/03-matrix.en.png) |
| Reminder editor | [![Reminder editor](screenshots/04-editor.en.png)](screenshots/04-editor.en.png) |
| Settings | [![Settings](screenshots/05-settings.en.png)](screenshots/05-settings.en.png) |
| Reminder popup | [![Reminder popup](screenshots/07-popup.en.png)](screenshots/07-popup.en.png) |
| Missed reminders | [![Missed reminders](screenshots/08-popup-missed.en.png)](screenshots/08-popup-missed.en.png) |

The demo data in the screenshots is made up, not taken from a real database.

## Updates

**Enable automatic updates** in Settings checks at startup, when enabled, and
every 24 hours while Oups is running. It is off by default.

The Windows portable app, macOS app bundle, and Linux AppImage download and
verify the update with SHA-256, then apply it when you confirm the restart.
Windows uses the regular portable ZIP and updates its bundled files, including
the external locale files in the package. The reminders database and extra
locale files stay in the portable folder.
Debian installations open the release page for a manual package update.

## Data storage

By default, the Windows portable build creates `reminders.db` (SQLite in WAL
mode) next to `Oups.exe`. If that folder is read-only, the database goes to
`%LOCALAPPDATA%\Oups`. A macOS bundle stores it in
`~/Library/Application Support/Oups`. The AppImage and standard Debian
installation store it in `$XDG_DATA_HOME/Oups` or, by default,
`~/.local/share/Oups`.

The portable folder includes `locales/*.json`, and the macOS and Linux packages
supply locales as resources. In development (`pnpm desktop:dev`), Oups uses the
project root for the database and reads source translations from
`desktop/locales/`.

To reuse a database from an earlier Oups version, close that app and copy
`reminders.db` to the Go version's data folder. If a `reminders.db-wal` file
remains, copy it alongside the database.

## Development

Use Go 1.26+, Node.js 22.12+ or 24+, pnpm, and the Wails 3.2.0 CLI (`wails3` on PATH). Windows uses WebView2. macOS needs the Xcode command-line tools. On Debian/Ubuntu, the Linux build uses `build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`.

```sh
pnpm install --frozen-lockfile
pnpm desktop:dev       # run native windows with Vite hot reload
pnpm check:all         # Biome, Svelte, Vitest, gofmt, go vet, and Go tests
pnpm desktop:build     # native binary in bin/
pnpm dist              # Windows portable folder and ZIP in dist/
pnpm desktop:package   # macOS .app/.dmg or Linux .deb/AppImage
pnpm demo              # regenerate the importable demonstration data
pnpm shots             # regenerate screenshots with Edge
```

The package task targets the platform it runs on. Building an AppImage
requires `appimagetool`. Running it requires GTK 3 and WebKitGTK 4.1 on the
host. The Debian package uses XZ, and the AppImage uses Zstandard. The macOS
bundle uses an ad-hoc signature.

A `v` tag matching the version in `desktop/app.json` publishes the packages,
the macOS updater ZIP, and `SHA256SUMS` to GitHub Releases.

Every Windows build, including the development build, uses the Go linker to
strip debug information and the symbol table. The Windows distribution puts
the resulting EXE in a compressed ZIP.

## Source layout

- `desktop/` contains the Go module, the Wails entry point, and the embedded
  frontend build and resources.
- `desktop/internal/reminders/` implements SQLite storage, recurrence, snooze,
  and import/export.
- `desktop/app.json` defines the name, version, identifier and reference
  window size. `desktop/locales/` supplies translations. English is embedded
  as a fallback.
- `src/` contains the Svelte interface and the Wails bridge.
