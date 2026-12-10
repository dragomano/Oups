import "./no-motion";
import { mount } from "svelte";
import "../src/app.css";
import { t } from "../src/lib/i18n.svelte";
import UpdateWindow from "../src/UpdateWindow.svelte";
import { readParams } from "./runtime";
import { paint, ready, waitFor } from "./wait";

readParams();
mount(UpdateWindow, { target: document.getElementById("app") as HTMLElement });
await waitFor(".update [role=status]", "the update result");
if (document.querySelector(".update [role=status] p")?.textContent !== t("updates.check_failed")) {
  throw new Error("the update window should show the translated failure message");
}
await paint();
ready();
