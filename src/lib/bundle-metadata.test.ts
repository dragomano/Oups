import { execFileSync } from "node:child_process";
import { cpSync, existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import { afterAll, describe, expect, it } from "vitest";

const root = fileURLToPath(new URL("../../", import.meta.url));
const fixture = mkdtempSync(join(tmpdir(), "oups-metadata-"));
for (const file of ["desktop/locales", "screenshots", "desktop/assets", "desktop/app.json", "LICENSE"]) {
  cpSync(join(root, file), join(fixture, file), { recursive: true });
}
const config = JSON.parse(readFileSync(join(root, "desktop/app.json"), "utf8"));
const output = join(fixture, "bin/metadata");
const read = (file: string) => readFileSync(join(output, file), "utf8");

writeFileSync(
  join(fixture, "desktop/app.json"),
  JSON.stringify({
    ...config,
    name: "Fixture & Friends",
    version: "9.8.7",
    author: "Alice & Bob",
  }),
);
execFileSync(process.execPath, [join(root, "scripts/bundle-metadata.mjs")], {
  cwd: fixture,
  env: { ...process.env, SOURCE_DATE_EPOCH: "1794096000" },
});

afterAll(() => rmSync(fixture, { recursive: true, force: true }));

describe("package metadata", () => {
  const xml = read(`${config.identifier}.metainfo.xml`);

  it("derives identity and release metadata from the sources and escapes XML", () => {
    expect(xml).toContain("<name>Fixture &amp; Friends</name>");
    expect(xml).toContain("<name>Alice &amp; Bob</name>");
    expect(xml).toContain('<release version="9.8.7" date="2026-11-08"/>');
    expect(xml).toContain(`<id>${config.identifier}</id>`);
    expect(xml).toContain("<project_license>MIT</project_license>");
    expect(xml).not.toContain("undefined");
  });

  it("links AppStream to the desktop file, binary and installed stock icon", () => {
    expect(xml).toContain('<launchable type="desktop-id">Fixture &amp; Friends.desktop</launchable>');
    expect(xml).toContain('<icon type="stock">Fixture &amp; Friends</icon>');
    expect(xml).toContain("<binary>Fixture &amp; Friends</binary>");
  });

  it("uses the real screenshot dimensions and only existing language variants", () => {
    expect(xml.match(/<screenshot[ >]/g)).toHaveLength(3);
    expect(xml.match(/<image /g)).toHaveLength(6);
    expect(xml).toContain('<image type="source" width="1194" height="834">');
    expect(xml).toContain('xml:lang="ru"');
    for (const match of xml.matchAll(/https:\/\/raw\.githubusercontent\.com\/[^<]+\/screenshots\/([^<]+)/g)) {
      expect(existsSync(join(root, "screenshots", match[1]))).toBe(true);
    }
  });

  it("ships translated metadata and macOS credits for every locale", () => {
    for (const file of readdirSync(join(root, "desktop/locales")).filter((name) => name.endsWith(".json"))) {
      const locale = JSON.parse(readFileSync(join(root, "desktop/locales", file), "utf8"));
      const html = read(`macos/${locale.meta.code}.lproj/Credits.html`);
      expect(html).toContain(`dir="${locale.meta.dir}"`);
      expect(html).toContain("Fixture &amp; Friends 9.8.7");
      expect(html).toContain("Alice &amp; Bob");
      expect(html).toContain(">MIT</a>");
      expect(read("Info.plist")).toContain(`<string>${locale.meta.code}</string>`);
      for (const match of html.matchAll(/(?:src|href)="(\.\.\/[^"#]+)"/g)) {
        expect(existsSync(join(output, "macos", `${locale.meta.code}.lproj`, match[1]))).toBe(true);
      }
    }
    expect(read("macos/Credits.html")).not.toContain('src="../');
    expect(read("macos/LICENSE.txt")).toBe(readFileSync(join(root, "LICENSE"), "utf8"));
  });

  it("uses the same macOS bundle identity and version as the executable", () => {
    const plist = read("Info.plist");
    expect(plist).toContain(`<key>CFBundleIdentifier</key><string>${config.identifier}</string>`);
    expect(plist).toContain("<key>CFBundleShortVersionString</key><string>9.8.7</string>");
    expect(plist).toContain("<key>CFBundleExecutable</key><string>Fixture &amp; Friends</string>");
  });
});
