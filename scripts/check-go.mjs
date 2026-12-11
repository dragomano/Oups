import { execFileSync } from "node:child_process";
import process from "node:process";

const files = execFileSync("gofmt", ["-l", "desktop"], { encoding: "utf8" }).trim();
if (files) {
  console.error(files);
  process.exitCode = 1;
}
