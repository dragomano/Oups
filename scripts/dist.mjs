import { execFileSync } from "node:child_process";
import {
  chmodSync,
  cpSync,
  existsSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import process from "node:process";

const desktopDir = "desktop";
const localeDir = path.join(desktopDir, "locales");
const app = JSON.parse(readFileSync(path.join(desktopDir, "app.json"), "utf8"));
const english = JSON.parse(readFileSync(path.join(localeDir, "en.json"), "utf8"));
const arch = execFileSync("go", ["env", "GOARCH"], { cwd: desktopDir, encoding: "utf8" }).trim();
const suffix = `${app.name}_${app.version}_${process.argv[3] ?? arch}`;
const output = path.resolve("dist");
const metadata = path.resolve("bin/metadata");
const copy = (from, to) => cpSync(from, to, { recursive: true });

function run(command, args, options = {}) {
  execFileSync(command, args, { stdio: "inherit", ...options });
}

function portable() {
  const staging = path.join(output, app.name);
  const exe = `${app.name}.exe`;
  mkdirSync(staging, { recursive: true });
  copy(`bin/${exe}`, path.join(staging, exe));
  copy(localeDir, path.join(staging, "locales"));
  copy("LICENSE", path.join(staging, "LICENSE.txt"));
  const files = [exe, "locales", "LICENSE.txt"];
  if (existsSync("oups.wav")) {
    copy("oups.wav", path.join(staging, "oups.wav"));
    files.push("oups.wav");
  }
  run(
    "powershell.exe",
    [
      "-NoProfile",
      "-Command",
      "Compress-Archive -LiteralPath ($env:OUPS_ZIP_FILES -split '\\|') -DestinationPath $env:OUPS_ZIP_TARGET -Force",
    ],
    {
      cwd: staging,
      env: {
        ...process.env,
        OUPS_ZIP_FILES: files.join("|"),
        OUPS_ZIP_TARGET: path.join(output, `${suffix}_windows.zip`),
      },
    },
  );
}

function packageMac() {
  const bundle = path.join(output, `${app.name}.app`);
  const contents = path.join(bundle, "Contents");
  const macOS = path.join(contents, "MacOS");
  const resources = path.join(contents, "Resources");
  mkdirSync(macOS, { recursive: true });
  mkdirSync(resources, { recursive: true });
  copy(`bin/${app.name}`, path.join(macOS, app.name));
  copy(path.join(metadata, "Info.plist"), path.join(contents, "Info.plist"));
  copy(path.join(metadata, "macos"), resources);
  copy(localeDir, path.join(resources, "locales"));
  copy(path.join(desktopDir, "assets/icon.icns"), path.join(resources, "icon.icns"));
  const image = path.join(output, `${suffix}_macos.dmg`);
  if (process.platform === "darwin") {
    run("codesign", ["--force", "--sign", "-", bundle]);
    const archive = path.join(output, `${app.name}-update-darwin-${arch}.zip`);
    rmSync(archive, { force: true });
    run("ditto", ["-c", "-k", "--norsrc", "--keepParent", bundle, archive]);
    run("hdiutil", ["create", "-ov", "-format", "UDZO", "-volname", app.name, "-srcfolder", bundle, image]);
  } else {
    run("rcodesign", ["sign", bundle]);
    const staging = mkdtempSync(path.join(tmpdir(), "oups-dmg-"));
    try {
      copy(bundle, path.join(staging, path.basename(bundle)));
      run("go", [
        "run",
        "github.com/leaanthony/dmg/examples/purego-dmg@v0.0.0-20260731074841-5c28840cf819",
        staging,
        image,
        app.name,
      ]);
    } finally {
      rmSync(staging, { recursive: true, force: true });
    }
  }
}

function packageLinux() {
  const slug = app.name.toLowerCase();
  const appDir = path.join(output, `${app.name}.AppDir`);
  const usr = path.join(appDir, "usr");
  const desktop = `${app.name}.desktop`;
  const metainfo = `${app.identifier}.metainfo.xml`;
  const files = [
    [`bin/${app.name}`, `bin/${app.name}`],
    [path.join(desktopDir, "assets/128x128.png"), `share/icons/hicolor/128x128/apps/${app.name}.png`],
    [path.join(metadata, desktop), `share/applications/${desktop}`],
    [path.join(metadata, metainfo), `share/metainfo/${metainfo}`],
    ["LICENSE", `share/doc/${slug}/copyright`],
    ...readdirSync(localeDir)
      .filter((name) => name.endsWith(".json"))
      .map((name) => [path.join(localeDir, name), `share/${slug}/locales/${name}`]),
  ];
  writeFileSync(
    path.join(metadata, desktop),
    [
      "[Desktop Entry]",
      "Type=Application",
      `Name=${app.name}`,
      `Exec=${app.name}`,
      `Icon=${app.name}`,
      `Comment=${english.distribution.summary}`,
      "Categories=Office;",
      "Terminal=false",
      "",
    ].join("\n"),
  );
  const nfpm = path.join(metadata, "nfpm.json");
  writeFileSync(
    nfpm,
    JSON.stringify({
      name: slug,
      arch,
      platform: "linux",
      version: app.version,
      maintainer: app.author,
      description: english.distribution.summary,
      homepage: app.repository,
      license: app.license,
      section: "utils",
      priority: "optional",
      deb: { compression: "xz" },
      depends: ["libgtk-3-0", "libwebkit2gtk-4.1-0"],
      contents: files.map(([src, dst]) => ({ src, dst: `/usr/${dst}` })),
    }),
  );
  run("wails3", [
    "tool",
    "package",
    "-format",
    "deb",
    "-name",
    `${slug}_${app.version}_${arch}`,
    "-config",
    nfpm,
    "-out",
    output,
  ]);

  for (const [src, dst] of files) {
    const destination = path.join(usr, dst);
    mkdirSync(path.dirname(destination), { recursive: true });
    copy(src, destination);
  }
  copy(path.join(metadata, desktop), path.join(appDir, desktop));
  copy(path.join(desktopDir, "assets/128x128.png"), path.join(appDir, `${app.name}.png`));
  const launcher = path.join(appDir, "AppRun");
  writeFileSync(
    launcher,
    `#!/bin/sh
exec "$(dirname "$0")/usr/bin/${app.name}" "$@"
`,
  );
  chmodSync(launcher, 0o755);
  const imageArgs = ["--comp", "zstd", "--mksquashfs-opt=-Xcompression-level", "--mksquashfs-opt=19"];
  if (process.env.APPIMAGE_RUNTIME_FILE) imageArgs.push("--runtime-file", process.env.APPIMAGE_RUNTIME_FILE);
  run("appimagetool", [...imageArgs, appDir, path.join(output, `${suffix}.AppImage`)], {
    env: { ...process.env, ARCH: { amd64: "x86_64", arm64: "aarch64" }[arch] ?? arch },
  });
}

mkdirSync(output, { recursive: true });
if (process.argv[2] === "portable" && process.platform === "win32") {
  portable();
} else if (
  (process.argv[2] === "package" && process.platform === "darwin") ||
  process.argv[2] === "package-macos"
) {
  packageMac();
} else if (process.argv[2] === "package" && process.platform === "linux") {
  packageLinux();
} else {
  throw new Error("Use the portable task on Windows or the package task on macOS or Linux.");
}
