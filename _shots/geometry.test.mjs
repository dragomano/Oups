import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { POPUP_H, POPUP_MARGIN, POPUP_MAX_SHARE, POPUP_W } from "./geometry.mjs";

const go = readFileSync(new URL("../desktop/windows.go", import.meta.url), "utf8");
const geometry = { POPUP_W, POPUP_H, POPUP_MARGIN, POPUP_MAX_SHARE };
const shared = {
  POPUP_W: "popupWidth",
  POPUP_H: "popupHeight",
  POPUP_MARGIN: "popupMargin",
  POPUP_MAX_SHARE: "popupMaxShare",
};

describe("screenshot harness geometry", () => {
  it.each(Object.entries(shared))("%s matches %s in the Go window options", (js, name) => {
    const match = go.match(new RegExp(`^const ${name} = (.+)$`, "m"));
    expect(match).not.toBeNull();
    const [numerator, denominator = 1] = match[1].split("/").map(Number);
    expect(geometry[js]).toBe(numerator / denominator);
  });
});
