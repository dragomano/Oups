/**
 * Stubs for the Wails bridge. The components are the real ones — only `invoke`
 * is replaced, so the screenshots show the app and not a mock-up of it.
 */

import appInfo from "../../desktop/app.json";
import ar from "../../desktop/locales/ar.json";
import de from "../../desktop/locales/de.json";
import en from "../../desktop/locales/en.json";
import es from "../../desktop/locales/es.json";
import fr from "../../desktop/locales/fr.json";
import pl from "../../desktop/locales/pl.json";
import ru from "../../desktop/locales/ru.json";
import uk from "../../desktop/locales/uk.json";
import type { Reminder } from "../../src/lib/api";
import { activeReminders, inactiveReminders, popupReminders } from "../dataset";
import { runtime } from "../runtime";

const LOCALES: Record<string, Record<string, unknown>> = { ar, de, en, es, fr, pl, ru, uk };

/** The display name, from the same source the app reads it from. */
const APP_NAME = appInfo.name;

export const invoked: { command: string; args: unknown[] }[] = [];
const reminderListeners = new Set<() => void>();
let reminders: Reminder[] | undefined;

/** What `list_reminders` returns for the scene being captured. */
function rows() {
  reminders ??=
    runtime.scene === "empty" ? [] : [...activeReminders(runtime.lang), ...inactiveReminders(runtime.lang)];
  return reminders;
}

export async function call<T>(cmd: string, ...args: unknown[]): Promise<T> {
  // Match the IPC boundary: keep a serializable snapshot, not reactive proxies.
  invoked.push({ command: cmd, args: JSON.parse(JSON.stringify(args)) });
  switch (cmd) {
    case "GetUpdateStatus":
      return { state: "check_failed" } as T;
    case "SetAutostart":
      return Boolean(args[0]) as T;
    case "GetEditorReminder":
      if (new URLSearchParams(window.location.search).get("draft") === "new") return null as T;
      return structuredClone(rows().find((reminder) => reminder.recurrence.type === "monthly") ?? null) as T;
    case "ListReminders":
      return structuredClone(rows()) as T;
    case "SetEnabled": {
      const reminder = rows().find((row) => row.id === args[0]);
      if (!reminder) throw new Error(`Unknown reminder ${args[0]}`);
      reminder.enabled = Boolean(args[1]);
      for (const listener of reminderListeners) listener();
      return structuredClone(reminder) as T;
    }

    case "GetSettings":
      // Light theme with the default accent — what every screenshot shows.
      return {
        language: runtime.lang,
        closeToTray: true,
        autostartEnabled: false,
        autoUpdate: false,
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
      return undefined as T;
  }
}

export function listen(event: string, callback: () => void): () => void {
  if (event === "reminders-changed") reminderListeners.add(callback);
  return () => reminderListeners.delete(callback);
}

export const desktopWindow = {
  Close: async () => {
    window.dispatchEvent(new CustomEvent("shots-window-closed", { detail: invoked.at(-1) }));
  },
  Minimise: async () => {},
  ToggleMaximise: async () => {},
  IsMaximised: async () => false,
};
