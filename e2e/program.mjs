// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The program for the end to end test, in one of two forms with the same
// handles (add, cancel, crowd, answers, jobs, stop, bin):
//
//	startWindow  videocatcher-v2.exe itself on Windows (E2E_EXE), built like a
//	             release (testbuild.mjs). It fetches yt-dlp, FFmpeg and Deno on
//	             its own, the extension is allowed in its settings, and links
//	             and clicks go through its window (WebView2 answers to
//	             Playwright when it is told to at the start).
//	startLogic   everywhere else: the Go test program plays the window and
//	             the helper (e2e_test.go), with the yt-dlp and FFmpeg that
//	             are installed.
import { execFileSync, spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const hostName = "de.burnersen.videocatcher_v2";
const firefoxID = "videocatcher-v2@burnersen.de";
const chromeOrigin = "chrome-extension://nkaiggjbpiodjfgfnndjfdfjaebmknkl/";

function jobsIn(data) {
  try { return JSON.parse(fs.readFileSync(path.join(data, "queue.json"), "utf8")).jobs || []; } catch { return []; }
}

export async function startLogic({ root, run, out, profile }) {
  const which = (n) => execFileSync("sh", ["-c", `command -v "${n}"`], { encoding: "utf8" }).trim();
  const home = path.join(run, "home"), data = path.join(home, "data"), bin = path.join(data, "bin");
  for (const d of [bin, path.join(profile, "NativeMessagingHosts")]) fs.mkdirSync(d, { recursive: true });
  for (const [name, file] of [["yt-dlp", process.env.YTDLP || which("yt-dlp")], ["ffmpeg", which("ffmpeg")], ["ffprobe", which("ffprobe")]]) {
    fs.symlinkSync(file, path.join(bin, name));
  }
  const exe = path.join(run, "videocatcher");
  execFileSync("go", ["test", "-c", "-o", exe, "."], { cwd: root, stdio: "inherit" });
  const env = { ...process.env, VIDEOCATCHER_V2_HOME: home, VIDEOCATCHER_E2E_OUT: out, no_proxy: "127.0.0.1,localhost", NO_PROXY: "127.0.0.1,localhost" };
  const helper = path.join(run, "helper.sh");
  fs.writeFileSync(helper, `#!/bin/sh\nHOME='${process.env.HOME}' VIDEOCATCHER_E2E=host VIDEOCATCHER_V2_HOME='${home}' exec '${exe}' "$@"\n`, { mode: 0o755 });
  fs.writeFileSync(path.join(profile, "NativeMessagingHosts", hostName + ".json"), JSON.stringify({
    name: hostName, description: "test", path: helper, type: "stdio", allowed_origins: [chromeOrigin] }));
  // Firefox looks for its helpers in the home folder, so it gets one of its own.
  const browserHome = path.join(run, "firefox-home"), hosts = path.join(browserHome, ".mozilla", "native-messaging-hosts");
  fs.mkdirSync(hosts, { recursive: true });
  fs.writeFileSync(path.join(hosts, hostName + ".json"), JSON.stringify({
    name: hostName, description: "test", path: helper, type: "stdio", allowed_extensions: [firefoxID] }));
  const appLog = fs.createWriteStream(path.join(run, "app.log"));
  const app = spawn(exe, [], { env: { ...env, VIDEOCATCHER_E2E: "app" }, stdio: ["pipe", "pipe", "pipe"] });
  app.stdout.pipe(appLog, { end: false });
  app.stderr.pipe(appLog, { end: false });
  return {
    bin, browserHome,
    jobs: () => jobsIn(data),
    add: async (link) => { app.stdin.write(`add ${link}\n`); },
    cancel: async (id) => { app.stdin.write(`cancel ${id}\n`); },
    crowd: (links) => { for (const l of links) app.stdin.write(`add ${l}\n`); },
    answers: async () => app.exitCode === null,
    stop: async () => {
      app.stdin.end();
      await new Promise((ok) => { app.on("exit", ok); setTimeout(() => { app.kill(); ok(); }, 5000); });
    },
  };
}

export async function startWindow({ exe, run, out, chromium, onWindow }) {
  const home = path.join(run, "Video Catcher Übung"), data = path.join(home, "data"), port = 9333; // testbuild.mjs
  fs.mkdirSync(home, { recursive: true });
  const own = path.join(home, "videocatcher-v2.exe");
  fs.copyFileSync(exe, own);
  fs.writeFileSync(path.join(home, "portable.txt"), "");
  fs.writeFileSync(path.join(home, "VideoCatcher-v2.ini"), `downloadFolder = ${out}\r\nparallelDownloads = 4\r\nlanguage = en\r\n`);
  const app = spawn(own, [], { cwd: home, detached: true, stdio: "ignore" });
  let gone = false;
  app.on("exit", (code) => { gone = true; console.log("videocatcher-v2.exe ended:", code); });
  let browser;
  for (let i = 0; !browser; i++) {
    try { browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`); } catch (e) {
      if (i > 60 || gone) {
        // What the web view was really started with tells most.
        console.log(spawnSync("powershell", ["-NoProfile", "-Command", "Get-CimInstance Win32_Process -Filter \"Name='msedgewebview2.exe'\" | ForEach-Object CommandLine; " +
          "Get-NetTCPConnection -State Listen | Where-Object LocalPort -eq " + port + " | Format-List"], { encoding: "utf8" }).stdout);
        throw new Error("the window does not answer: " + e.message);
      }
      await sleep(1000);
    }
  }
  let page;
  for (let i = 0; !page && i < 60; i++) {
    page = browser.contexts().flatMap((c) => c.pages()).find((p) => /wails/.test(p.url()));
    if (!page) await sleep(500);
  }
  if (!page) throw new Error("no page in the window");
  if (onWindow) onWindow(page);

  // The first start fetches yt-dlp, FFmpeg and Deno by itself.
  const began = Date.now(), tools = () => page.evaluate(() => window.go.main.App.Initial()).then((s) => s.tools || []).catch(() => []);
  const bin = path.join(data, "bin");
  for (;;) {
    const have = ["yt-dlp.exe", "ffmpeg.exe", "ffprobe.exe", "deno.exe"].every((f) => fs.existsSync(path.join(bin, f)));
    if (have && await page.locator("#tools .tool.ready").count() === 3) break;
    if (Date.now() - began > 300000) throw new Error("the programs are not there after 5 minutes: " + JSON.stringify(await tools()));
    await sleep(1000);
  }
  console.log(`programs fetched in ${Math.round((Date.now() - began) / 1000)} s`);

  // The extension is allowed the way a user does it.
  await page.click("#open-settings");
  await page.waitForTimeout(500);
  await page.check("#set-browser-ext");
  await page.click("#set-save");
  await page.waitForFunction(() => !document.getElementById("settings").open, null, { timeout: 15000 });
  // The test browser is not one of those VideoCatcher-v2 tells: it looks at a key of its own.
  execFileSync("reg", ["add", `HKCU\\Software\\Google\\Chrome for Testing\\NativeMessagingHosts\\${hostName}`, "/ve", "/t", "REG_SZ", "/d",
    path.join(data, "native", hostName + ".chromium.json"), "/f"], { stdio: "ignore" });
  let adding = Promise.resolve();
  return {
    bin, page,
    jobs: () => jobsIn(data),
    // One link after the other, as with one pair of hands.
    add: (link) => (adding = adding.catch(() => {}).then(async () => {
      await page.fill("#link", link);
      await page.click("#add");
      await page.waitForFunction(() => document.getElementById("link").value === "" && !document.getElementById("add").disabled, null, { timeout: 15000 });
    })),
    cancel: async (id) => { await page.click(`#job-${id} button[data-action="cancel"]`); },
    // Many starts at the same moment, as from a few quick clicks in the browser.
    crowd: (links) => { for (const l of links) spawn(own, ["--add", l], { cwd: home, stdio: "ignore" }); },
    answers: () => Promise.race([page.evaluate(() => document.title.length >= 0), sleep(5000).then(() => false)]),
    stop: async () => {
      await browser.close().catch(() => {}); // only the connection; the window ends below
      try { execFileSync("taskkill", ["/PID", String(app.pid), "/T", "/F"], { stdio: "ignore" }); } catch { /* it has ended already */ }
      try { fs.copyFileSync(path.join(home, "logs", "videocatcher.log"), path.join(run, "app.log")); } catch { /* no log, nothing to keep */ }
    },
  };
}
