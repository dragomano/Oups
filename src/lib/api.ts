import { call, desktopWindow } from "./desktop";

export type Priority = "low" | "normal" | "high" | "critical";
/** Main-window view tabs. */
export type View = "active" | "inactive" | "matrix";
export type IntervalUnit = "minutes" | "hours" | "days" | "weeks" | "months" | "years";
export type SnoozeUnit = Exclude<IntervalUnit, "years">;

export type Recurrence =
  | { type: "once" }
  | { type: "daily" }
  | { type: "weekly"; weekdays: number[] }
  | { type: "monthly"; days: number[] }
  | { type: "yearly"; month: number; day: number }
  | { type: "interval"; unit: IntervalUnit; n: number };

export type EndMode = { type: "never" } | { type: "afterCount"; n: number } | { type: "until"; date: string };

export interface Reminder {
  id: string;
  title: string;
  note: string;
  priority: Priority;
  /** Local wall-clock time of the first occurrence, "YYYY-MM-DDTHH:MM:SS". */
  startAt: string;
  recurrence: Recurrence;
  endMode: EndMode;
  firedCount: number;
  nextDue: string | null;
  enabled: boolean;
  completed: boolean;
  createdAt: string;
  updatedAt: string;
}

export interface SettingsView {
  language: string;
  closeToTray: boolean;
  autostartEnabled: boolean;
  autoUpdate: boolean;
  theme: string;
  accent: string;
  popupCorner: string;
}

export type PopupData = { kind: "single"; reminder: Reminder } | { kind: "missed"; reminders: Reminder[] };
/** Caption button actions for the frameless main window. */
export type WindowControl = "minimize" | "toggle-maximize" | "close";

export interface LocaleInfo {
  code: string;
  name: string;
}

export interface UpdateStatus {
  state:
    | "checking"
    | "current"
    | "available"
    | "downloading"
    | "ready"
    | "restarting"
    | "check_failed"
    | "download_failed"
    | "restart_failed"
    | "apply_failed";
  version?: string;
  releaseURL?: string;
}

export const api = {
  prepareWindow: () => call<void>("PrepareWindow", window.devicePixelRatio),
  mainWindowReady: () => call<void>("WindowReady"),
  popupWindowReady: () => call<void>("WindowReady"),
  fitPopupWindow: (height: number) => call<void>("FitWindow", height, window.devicePixelRatio),
  windowControl: (action: WindowControl) => {
    switch (action) {
      case "minimize":
        return desktopWindow.Minimise();
      case "toggle-maximize":
        return desktopWindow.ToggleMaximise();
      case "close":
        return desktopWindow.Close();
    }
  },
  windowMaximized: () => desktopWindow.IsMaximised(),
  windowBackdrop: () => call<boolean>("WindowBackdrop"),
  appName: () => call<string>("AppName"),
  openExternal: (url: string) => call<void>("OpenExternal", url),
  openSettings: () => call<void>("OpenSettings"),
  fitSettingsWindow: (height: number) => call<void>("FitWindow", height, window.devicePixelRatio),
  openEditor: (reminder: Reminder | null = null, duplicate = false) =>
    call<void>("OpenEditor", reminder, duplicate),
  getEditorReminder: () => call<Reminder | null>("GetEditorReminder"),
  fitEditorWindow: (height: number) => call<void>("FitWindow", height, window.devicePixelRatio),
  listReminders: () => call<Reminder[]>("ListReminders"),
  upsertReminder: (reminder: Reminder) => call<Reminder>("UpsertReminder", reminder),
  deleteReminder: (id: string) => call<void>("DeleteReminder", id),
  setEnabled: (id: string, enabled: boolean) => call<Reminder>("SetEnabled", id, enabled),
  setCompleted: (id: string, completed: boolean) => call<Reminder>("SetCompleted", id, completed),
  snooze: (id: string, count: number, unit: SnoozeUnit) => call<void>("Snooze", id, count, unit),
  snoozeMissedAll: (count: number, unit: SnoozeUnit) => call<void>("SnoozeMissedAll", count, unit),
  getPopupData: () => call<PopupData>("GetPopupData"),
  dismissMissed: () => call<void>("DismissMissed"),
  dismissMissedOne: (id: string) => call<void>("DismissMissedOne", id),
  getSettings: () => call<SettingsView>("GetSettings"),
  setSettings: (settings: Omit<SettingsView, "autostartEnabled">) => call<void>("SetSettings", settings),
  setAutostart: (enabled: boolean) => call<boolean>("SetAutostart", enabled),
  getUpdateStatus: () => call<UpdateStatus>("GetUpdateStatus"),
  updateAction: (action: "retry" | "restart") => call<void>("UpdateAction", action),
  getLocale: (lang: string) => call<Record<string, unknown>>("GetLocale", lang),
  listLocales: () => call<LocaleInfo[]>("ListLocales"),
  exportReminders: () => call<number | null>("ExportReminders"),
  importReminders: () => call<number | null>("ImportReminders"),
};
