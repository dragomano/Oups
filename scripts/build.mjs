import { execFileSync } from "node:child_process";
import { cpSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import path from "node:path";
import process from "node:process";

const desktopDir = "desktop";
const app = JSON.parse(readFileSync(path.join(desktopDir, "app.json"), "utf8"));
const target = execFileSync("go", ["env", "GOOS"], { cwd: desktopDir, encoding: "utf8" }).trim();
const arch = execFileSync("go", ["env", "GOARCH"], { cwd: desktopDir, encoding: "utf8" }).trim();
const production = !process.argv.includes("dev");
const windows = target === "windows";
const exe = windows ? `${app.name}.exe` : app.name;
const tags = production ? ["production"] : [];
const flags = production || windows ? ["-s", "-w", "-buildid="] : [];

mkdirSync("bin", { recursive: true });
const buildDir = windows ? mkdtempSync(path.resolve("bin", ".build-")) : "bin";
const output = path.resolve(buildDir, exe);

if (target === "linux") tags.push("gtk3");
if (windows && production) flags.push("-H=windowsgui");
const goArgs = ["build", "-buildvcs=false", "-trimpath", "-o", output];
if (tags.length) goArgs.push("-tags", tags.join(","));
if (flags.length) goArgs.push("-ldflags", flags.join(" "));

let syso;
try {
  if (windows) {
    syso = path.join(desktopDir, `oups_windows_${arch}.syso`);
    mkdirSync("bin/metadata", { recursive: true });
    writeFileSync(
      "bin/metadata/windows.json",
      JSON.stringify({
        fixed: { file_version: app.version, product_version: app.version },
        info: {
          "0409": {
            ProductName: app.name,
            FileVersion: app.version,
            ProductVersion: app.version,
            CompanyName: app.author,
            LegalCopyright: app.copyright,
            FileDescription: app.name,
          },
        },
      }),
    );
    const manifest = readFileSync(path.join(desktopDir, "assets/windows.manifest"), "utf8")
      .replaceAll("APP_IDENTIFIER", app.identifier)
      .replaceAll("APP_VERSION", app.version);
    writeFileSync("bin/metadata/windows.manifest", manifest);
    execFileSync(
      "wails3",
      [
        "generate",
        "syso",
        "-arch",
        arch,
        "-icon",
        path.join(desktopDir, "assets/icon.ico"),
        "-manifest",
        "bin/metadata/windows.manifest",
        "-info",
        "bin/metadata/windows.json",
        "-out",
        syso,
      ],
      { stdio: "inherit" },
    );
  }
  execFileSync("go", goArgs, { cwd: desktopDir, stdio: "inherit" });
  if (windows) renameSync(output, path.join("bin", exe));
} finally {
  if (syso) rmSync(syso, { force: true });
  if (windows) rmSync(buildDir, { recursive: true, force: true });
}
cpSync(path.join(desktopDir, "locales"), "bin/locales", { recursive: true });
