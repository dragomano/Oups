# AGENTS.md — Oups

Oups is a desktop reminders app built with Go 1.26+, Wails 3, Svelte 5 and
SQLite via `modernc.org/sqlite`. Windows releases are portable. Linux
packages are Debian and AppImage, and macOS packages are .app and .dmg.

## Project layout

- `desktop/internal/reminders/` owns the reminder model, SQLite store, scheduling
  calculations, and JSON/Wise Reminder import and export. Keep Wails
  integration outside this package.
- `desktop/` is the Go module. Its `main.go` configures Wails and `service.go`
  exposes commands and runs the scheduler. The window modules
  and platform files handle native windows and the tray. Vite builds into
  `desktop/web/dist/` for embedding.
- `src/` contains the Svelte views. Route calls to the Go service through
  `src/lib/api.ts`. Use the shared theme tokens, clock and form controls.
  The reminder list updates on `reminders-changed`.
- `desktop/app.json` holds the display name, version, identifier and reference main
  window size. Build metadata and screenshot tooling read it.
- `desktop/locales/` holds UI strings. Keep source text in English, preserve keys and
  placeholders across locales, and declare language metadata in the locale
  files. Discover languages from the files. Embedded English supplies the
  fallback, with external English and the selected locale overlaid in order.

## Behavior to preserve

- Keep the scheduler and tray running without a main window. Launch hidden
  autostart in the tray, close the main WebView when close to tray is enabled,
  and recreate the window on demand.
- Keep the SQLite schema and reminder JSON compatible with existing data.
  Accept legacy monthly rules with a single `day` as well as `days`.
  Preserve the four stored priority codes. Priority selects the matrix
  quadrant. The due time controls urgency and order within it.
- Timestamps are local wall-clock fields. Advance a repeated reminder from
  its fired slot and anchor a snoozed repeat to its schedule. When saving a
  reminder whose schedule is unchanged, preserve the stored next occurrence
  and firing count. Keep scheduler and editor writes transactional.
- Keep the popup's snooze amount, unit and snooze button in one row at the
  minimum popup width, with the close action on the following row. The editor
  uses two columns at wider widths with a footer that stays visible as the
  fields scroll. Delete reminders immediately.
- Keep native window dimensions in logical units and account for platform
  scaling at the window boundary. Use the small tray assets and regenerate the
  menu glyphs in `desktop/assets/menu/` with `pnpm tray-icons`.

## Checks and packaging

- Finish with `pnpm check:all`. Run standalone Go tests from the repository
  root with `go -C desktop test ./...`. Cover pure logic and regressions with
  Vitest or Go tests. Use `pnpm shots` to regenerate affected UI screenshots. The
  harness mounts the production Svelte views with a substitute bridge.
- Use `pnpm desktop:build` for the native release binary, `pnpm dist` for the
  Windows portable folder and ZIP, and `pnpm desktop:package` for macOS and
  Linux bundles. Every Windows build, including development builds, uses the
  Go linker to strip debug information and the symbol table. The portable
  package includes the resulting EXE in a compressed ZIP.
