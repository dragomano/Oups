/**
 * Stubs for the Wails bridge. The components are the real ones — only `invoke`
 * is replaced, so the screenshots show the app and not a mock-up of it.
 */

import appInfo from "../../desktop/app.json";
import ar from "../../desktop/locales/ar.json";
import de from "../../desktop/locales/de.json";
import en from "../../desktop/locales/en.json";
import es from "../../desktop/locales/es.json";
import pl from "../../desktop/locales/pl.json";
import ru from "../../desktop/locales/ru.json";
import uk from "../../desktop/locales/uk.json";
import { activeReminders, completedReminders, popupReminders } from "../dataset";
import { runtime } from "../runtime";

const LOCALES: Record<string, Record<string, unknown>> = { ar, de, en, es, pl, ru, uk };

/** The display name, from the same source the app reads it from. */
const APP_NAME = appInfo.name;

export const invoked: { command: string; args: unknown[] }[] = [];

/** What `list_reminders` returns for the scene being captured. */
function rows() {
  if (runtime.scene === "empty") return [];

  return [...activeReminders(runtime.lang), ...completedReminders(runtime.lang)];
}

export async function call<T>(cmd: string, ...args: unknown[]): Promise<T> {
  // Match the IPC boundary: keep a serializable snapshot, not reactive proxies.
  invoked.push({ command: cmd, args: JSON.parse(JSON.stringify(args)) });
  switch (cmd) {
    case "SetAutostart":
      return Boolean(args[0]) as T;
    case "GetEditorReminder":
      if (new URLSearchParams(window.location.search).get("draft") === "new") return null as T;
      return (activeReminders(runtime.lang).find((reminder) => reminder.recurrence.type === "monthly") ??
        null) as T;
    case "ListReminders":
      return rows() as T;

    case "GetSettings":
      // Light theme with the default accent — what every screenshot shows.
      return {
        language: runtime.lang,
        closeToTray: true,
        autostartEnabled: false,
        theme: "light",
        accent: "blue",
        popupCorner: "bottom-right",
      } as T;

    case "GetLocale":
      return (LOCALES[String(args[0])] ?? en) as T;

    case "ListLocales":
      // The real list is derived from the folder and sorted by code.
      return Object.keys(LOCALES)
        .sort()
        .map((code) => ({ code, name: (LOCALES[code].meta as { name: string }).name })) as T;

    case "GetPopupData":
      return (
        runtime.popup === "missed"
          ? { kind: "missed", reminders: popupReminders(runtime.lang, "missed") }
          : { kind: "single", reminder: popupReminders(runtime.lang, "single")[0] }
      ) as T;

    case "FitWindow":
      if (runtime.popup !== "missed") return undefined as T;
      // The real command resizes the window; here the shell owns the popup's
      // frame and answers once it has applied the height.
      return new Promise<T>((resolve) => {
        const fitted = (event: MessageEvent) => {
          if (event.data?.type !== "popup-fitted") return;
          window.removeEventListener("message", fitted);
          resolve(undefined as T);
        };
        window.addEventListener("message", fitted);
        window.parent.postMessage({ type: "fit-popup", height: args[0] }, "*");
      });

    case "window_maximized":
      // The captured window is never maximized, so the caption shows maximize.
      return false as T;

    case "WindowBackdrop":
      // A browser has no system material behind it, so the app keeps its
      // solid layers in the screenshots.
      return false as T;

    case "AppName":
      // The name is not translatable: it comes from app.json, never from a
      // locale file.
      return APP_NAME as T;

    default:
      // Nothing the screenshots take mutates the dataset, so every write is a no-op.
      return undefined as T;
  }
}

export function listen(): () => void {
  return () => {};
}

export const desktopWindow = {
  Close: async () => {},
  Minimise: async () => {},
  ToggleMaximise: async () => {},
  IsMaximised: async () => false,
};
