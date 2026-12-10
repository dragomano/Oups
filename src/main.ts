import { mount } from "svelte";
import "./app.css";
import { disableContextMenu } from "./lib/context-menu";
import { roleForLabel } from "./lib/window-role";

const target = document.getElementById("app");
if (!target) {
  throw new Error("#app mount point not found");
}

disableContextMenu();

const role = roleForLabel(new URLSearchParams(location.search).get("window") ?? "main");

// Dynamic imports keep one chunk per role, so a popup webview never parses
// the list, editor or settings code — the split the per-page entries used to
// provide.
const loaders = {
  main: () => import("./App.svelte"),
  popup: () => import("./Popup.svelte"),
  editor: () => import("./EditorWindow.svelte"),
  settings: () => import("./SettingsWindow.svelte"),
  update: () => import("./UpdateWindow.svelte"),
} as const;

void loaders[role]().then(({ default: Component }) => {
  mount(Component, { target });
});
