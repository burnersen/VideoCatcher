// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The program for the end to end test: the real one, as a user has it. It
// fetches yt-dlp, FFmpeg and Deno on its own, the extension is allowed in
// its settings, and links and clicks go through its page in a browser of
// its own (not the one with the videos).
//
// E2E_EXE is the program to test. Without it, it is built here (as a Go test
// program, the only difference: it tries again after a second instead of
// minutes, e2e_test.go). On Linux it runs as on a server (--service), so no
// desktop is needed.
import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { farFolder, openDoor } from "./server.mjs";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const hostName = "de.burnersen.videocatcher";
const windows = process.platform === "win32";
const dot = windows ? ".exe" : "";

// File by file: fs.cpSync ends Node on Windows without a word when a folder
// has a letter like the \u00dc (Node 22).
function copyPrograms(from, to) {
  if (!fs.existsSync(path.join(from, "tools.json"))) return;
  fs.mkdirSync(path.join(to, "bin"), { recursive: true });
  for (const f of ["tools.json", ...fs.readdirSync(path.join(from, "bin")).map((n) => path.join("bin", n))]) fs.copyFileSync(path.join(from, f), path.join(to, f));
}

export async function startProgram({ root, work, run, out, profile, chromium, onPage }) {
  const home = path.join(run, "Video Catcher \u00dcbung"), data = path.join(home, "data"), bin = path.join(data, "bin");
  fs.mkdirSync(bin, { recursive: true });
  const own = path.join(home, "videocatcher" + dot);
  if (process.env.E2E_EXE) fs.copyFileSync(process.env.E2E_EXE, own);
  else execFileSync("go", ["test", "-c", "-o", own, "."], { cwd: root, stdio: "inherit" });
  fs.chmodSync(own, 0o755);
  // On Linux also as a server for other devices (server.mjs).
  const door = windows ? null : await openDoor(run);
  fs.mkdirSync(path.join(out, farFolder), { recursive: true });
  fs.writeFileSync(path.join(home, "VideoCatcher.ini"), `downloadFolder = ${out}\nparallelDownloads = 4\nlanguage = en\n${door ? door.settings : ""}`);
  // What was fetched is kept for the next run in the same folder; the
  // program checks it as its own.
  const kept = path.join(work, "programs");
  copyPrograms(kept, data);

  // The browsers start the helper with what they were started with themselves.
  process.env.VIDEOCATCHER_HOME = home;
  process.env.VIDEOCATCHER_E2E = "1";
  process.env.NO_PROXY = process.env.no_proxy = "127.0.0.1,localhost";
  if (!windows && !/utf-?8/i.test(process.env.LC_ALL || process.env.LANG || "")) process.env.LC_ALL = "C.UTF-8"; // as on every desktop; else Chromium cannot read the \u00dc
  // The program tells the browsers of this user where the helper is: here a user of its own.
  const browserHome = path.join(run, "user");
  fs.mkdirSync(path.join(browserHome, ".config", "google-chrome"), { recursive: true });
  const env = { ...process.env };
  if (!windows) {
    env.HOME = browserHome;
    delete env.XDG_CONFIG_HOME;
  }
  if (door) door.setPassword(own, { cwd: home, env });
  const log = fs.openSync(path.join(run, "app.log"), "a");
  const app = spawn(own, windows ? [] : ["--service"], { cwd: home, env, stdio: ["ignore", log, log] });
  let gone = false;
  app.on("exit", (code) => { gone = true; console.log("the program ended:", code); });

  // A second start is answered with the address of the page.
  async function address() {
    for (let i = 0; i < 120 && !gone; i++) {
      try {
        const in_ = JSON.parse(fs.readFileSync(path.join(data, "instance.json"), "utf8"));
        const r = await fetch(`http://127.0.0.1:${in_.port}/start`, { method: "POST", headers: { "X-Start-Key": in_.key }, body: "[]" });
        return (await r.json()).open;
      } catch { await sleep(500); }
    }
    throw new Error("the program does not answer");
  }

  let call, browser = null, page = null;
  const openPage = async () => {
    page = await browser.newPage({ viewport: { width: 1280, height: 860 } });
    page.on("pageerror", (e) => console.log("error on the page:", e.message));
    await page.goto(await address());
    await page.waitForFunction(() => window.kitUI && window.kitUI.init);
    if (onPage) onPage(page);
  };
  if (chromium) {
    browser = await chromium.launch();
    await openPage();
    call = (name, ...args) => page.evaluate(([name, args]) => window.go.main.App[name](...args), [name, args]);
  } else {
    // Without Playwright (Firefox) the same calls as the page makes.
    const url = new URL(await address());
    const door = await fetch(url, { redirect: "manual" });
    const cookie = door.headers.get("set-cookie").split(";")[0];
    call = async (name, ...args) => {
      const r = await fetch(`${url.origin}/api/call/${name}`, { method: "POST", headers: { Cookie: cookie, Origin: url.origin, "Content-Type": "application/json" }, body: JSON.stringify(args) });
      const body = await r.json();
      if (!r.ok) throw new Error(body.error);
      return body.value;
    };
  }

  const began = Date.now();
  for (;;) {
    const tools = (await call("Initial")).tools || [];
    if (tools.length === 3 && tools.every((t) => t.state === "ready")) break;
    if (gone || Date.now() - began > 300000) throw new Error("the programs are not there: " + JSON.stringify(tools));
    await sleep(1000);
  }
  console.log(`programs ready after ${Math.round((Date.now() - began) / 1000)} s`);
  copyPrograms(data, kept);

  // A phone, upright and on its side, and a tablet: nothing of the page may
  // be cut off (on its side a phone had no room for the list of downloads).
  if (page) {
    for (const [width, height] of [[393, 852], [852, 393], [667, 375], [768, 1024]]) {
      await page.setViewportSize({ width, height });
      const cut = await page.evaluate(() => [...document.querySelectorAll(".catch, .table")].filter((e) => e.scrollHeight > e.clientHeight + 1).map((e) => e.className)
        .concat(document.documentElement.scrollWidth > innerWidth ? ["wider than the screen"] : [])
        .concat(document.querySelector(".tempo").getBoundingClientRect().bottom > innerHeight + 1 ? ["the bar with the speed is out of view"] : []));
      // The list of links, longer than any of these screens: its button stays in view.
      await page.evaluate(() => window.kitUI.openLinks(Array.from({ length: 40 }, (_, i) => "https://example.org/" + i + ".mp4")));
      const go = await page.locator("#ll-go").boundingBox();
      if (!go || go.y + go.height > height || go.x < 0 || go.x + go.width > width) cut.push("the button of the list of links is out of view");
      await page.click("#ll-cancel");
      if (cut.length > 0) throw new Error(`the page at ${width} x ${height}: ${cut.join(", ")}`);
    }
    await page.setViewportSize({ width: 1280, height: 860 });
  }

  // The extension is allowed the way a user does it.
  if (page) {
    await page.click("#open-settings");
    await page.click("#cat-general");
    await page.waitForTimeout(500);
    await page.check("#set-browser-ext"); // counts at once
    await page.waitForFunction(() => document.getElementById("set-says").textContent !== "", null, { timeout: 15000 });
    await page.click("#set-close");
  } else {
    await call("SetBrowserExtension", true);
  }
  // The test browser is not one of those VideoCatcher tells: it looks at a place of its own.
  if (windows) {
    execFileSync("reg", ["add", `HKCU\\Software\\Google\\Chrome for Testing\\NativeMessagingHosts\\${hostName}`, "/ve", "/t", "REG_SZ", "/d",
      path.join(data, "native", hostName + ".chromium.json"), "/f"], { stdio: "ignore" });
  } else {
    fs.mkdirSync(path.join(profile, "NativeMessagingHosts"), { recursive: true });
    fs.copyFileSync(path.join(browserHome, ".config", "google-chrome", "NativeMessagingHosts", hostName + ".json"), path.join(profile, "NativeMessagingHosts", hostName + ".json"));
  }

  let adding = Promise.resolve();
  return {
    door, run, bin, browserHome, env, exe: own,
    jobs: () => { try { return JSON.parse(fs.readFileSync(path.join(data, "queue.json"), "utf8")).jobs || []; } catch { return []; } },
    // What the program knows of a job this moment; queue.json is a little behind.
    now: async (id) => ((await call("Jobs")) || []).find((j) => j.id === id),
    keepBoth: (id) => call("AnswerThere", id, "keep"),
    logOf: (id) => {
      try { return fs.readFileSync(path.join(home, "logs", "videocatcher.log"), "utf8").split("\n").filter((l) => l.includes(id)).slice(-25).join("\n"); } catch (e) { return String(e); }
    },
    // One link after the other, as with one pair of hands.
    add: (link) => (adding = adding.catch(() => {}).then(async () => {
      if (!page) return call("Add", link, (await call("Initial")).settings.defaults, "");
      await page.fill("#link", link);
      await page.click("#add");
      await page.waitForFunction(() => document.getElementById("link").value === "" && !document.getElementById("add").disabled, null, { timeout: 15000 });
    })),
    // A live stream has its own button for it, everything else has it behind "...".
    cancel: async (id) => {
      if (!page) return call("Cancel", id);
      const own = page.locator(`#job-${id} .actions > button[data-action="cancel"]`);
      if (await own.count() > 0) return own.click();
      await page.click(`#job-${id} .dots`);
      return page.click(`#job-${id}-more button[data-action="cancel"]`);
    },
    // Many starts at the same moment, as from a few quick clicks in the browser.
    crowd: (links) => { for (const l of links) spawn(own, ["--add", l], { cwd: home, env, stdio: "ignore" }); },
    answers: () => Promise.race([call("Jobs").then((l) => Array.isArray(l)), sleep(5000).then(() => false)]),
    // The browser with the page goes, as when it crashes; the program must not care.
    losePage: async () => { await browser.close(); browser = await chromium.launch(); },
    newPage: openPage,
    seen: (id) => page.locator("#job-" + id).innerText(),
    stop: async () => {
      if (!gone) {
        const ended = new Promise((ok) => { app.on("exit", () => ok(true)); setTimeout(() => ok(false), 20000); });
        await call("Quit").catch(() => {});
        if (!await ended) {
          console.log("the program did not end by itself");
          app.kill();
        }
      }
      if (browser) await browser.close();
      if (door) door.close();
      fs.closeSync(log);
      try { fs.appendFileSync(path.join(run, "app.log"), fs.readFileSync(path.join(home, "logs", "videocatcher.log"))); } catch { /* no log, nothing to keep */ }
    },
  };
}
