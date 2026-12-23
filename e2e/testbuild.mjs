// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The window for the end to end test on Windows is built like a release,
// with one line less in the library around WebView2: that line empties the
// variable WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS, so that nobody can open a
// debugging port into a released window. The test needs that port. The line
// goes only from a copy that is made here, the module cache stays as it is,
// and no code of VideoCatcher knows about it. The answer is a go.mod that
// names the copy; the workflow puts it in place in its throwaway checkout
// (wails passes GOFLAGS=-modfile on to calls outside the module, which
// fail on it). Never commit that go.mod.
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
const file = path.join(copy, "webviewloader", "env_create.go");
const text = fs.readFileSync(file, "utf8");
const line = 'os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", "")';
if (text.split(line).length !== 2) throw new Error("go-webview2 has changed: look at preventEnvAndRegistryOverrides in " + file);
fs.chmodSync(file, 0o644); // files of the module cache are read only
fs.writeFileSync(file, text.replace(line, ""));
for (const f of ["go.mod", "go.sum"]) fs.copyFileSync(path.join(root, f), path.join(to, f));
go("mod", "edit", `-replace=${name}=${copy.replaceAll("\\", "/")}`, mod);
process.stdout.write(mod.replaceAll("\\", "/"));
