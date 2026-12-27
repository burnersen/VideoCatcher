// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The window for the end to end test on Windows is built like a release,
// but its web view has a debugging port (9333, this computer only): that is
// how the test sees and clicks in it. Nothing outside can open such a port
// in a released window (the library around WebView2 empties the variables
// that could), so it goes into a copy of that library which only this build
// uses; the module cache stays as it is, and no code of VideoCatcher-v2 knows
// about it. The answer is a go.mod that names the copy; the workflow puts it
// in place in its throwaway checkout (wails passes GOFLAGS=-modfile on to
// calls outside the module, which fail on it). Never commit that go.mod.
//
//   cp "$(node e2e/testbuild.mjs <new folder>)" go.mod && wails build ...
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const to = path.resolve(process.argv[2]), copy = path.join(to, "go-webview2"), mod = path.join(to, "go.mod");
const name = "github.com/wailsapp/go-webview2";
const go = (...args) => execFileSync("go", args, { cwd: root, encoding: "utf8", stdio: ["ignore", "pipe", "inherit"] }).trim();

go("mod", "download", name);
fs.cpSync(go("list", "-m", "-f", "{{.Dir}}", name), copy, { recursive: true });
const file = path.join(copy, "pkg", "edge", "create_env_go.go");
const text = fs.readFileSync(file, "utf8");
const place = "webviewloader.WithAdditionalBrowserArguments(additionalBrowserArgs)";
if (text.split(place).length !== 2) throw new Error("go-webview2 has changed: look for the browser's arguments in " + file);
fs.chmodSync(file, 0o644); // files of the module cache are read only
fs.writeFileSync(file, text.replace(place, 'webviewloader.WithAdditionalBrowserArguments(additionalBrowserArgs + " --remote-debugging-port=9333")'));
for (const f of ["go.mod", "go.sum"]) fs.copyFileSync(path.join(root, f), path.join(to, f));
go("mod", "edit", `-replace=${name}=${copy.replaceAll("\\", "/")}`, mod);
process.stdout.write(mod.replaceAll("\\", "/"));
