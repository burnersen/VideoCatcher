// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The end to end test: a real browser with the real extension, the real
// helper and queue, the real yt-dlp and FFmpeg, against the pages of
// site.mjs. What counts is the film at the end, looked at with ffprobe.
//
//   node e2e/run.mjs [name ...]        only these cases
//
// Needs: playwright with its Chromium, yt-dlp (YTDLP=path), FFmpeg, Go; on
// Windows VideoCatcher.exe instead of the last three (E2E_EXE=path, built with testbuild.mjs), see
// program.mjs. Works in a folder of its own (E2E_DIR, or a new one in the
// temp folder). E2E_NODE_MODULES: a folder with playwright installed.
import { execFileSync, spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { makeMedia } from "./media.mjs";
import { startLogic, startWindow } from "./program.mjs";
import { startSite } from "./site.mjs";

const require = createRequire(path.join(process.env.E2E_NODE_MODULES || path.dirname(fileURLToPath(import.meta.url)), "x.js"));
const { chromium } = require("playwright");
const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const work = process.env.E2E_DIR ? path.resolve(process.env.E2E_DIR) : fs.mkdtempSync(path.join(os.tmpdir(), "vc-e2e-"));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const run = path.join(work, "run");
fs.rmSync(run, { recursive: true, force: true });
const out = path.join(run, "out"), profile = path.join(run, "profile");
for (const d of [out, profile]) fs.mkdirSync(d, { recursive: true });

const windowed = !!process.env.E2E_EXE;
let windowPage = null;
const shot = async (name) => { if (windowPage) await windowPage.screenshot({ path: path.join(run, name + ".png") }).catch((e) => console.log("no picture:", e.message)); };
const program = await (windowed ? startWindow({ exe: process.env.E2E_EXE, run, out, chromium, onWindow: (p) => { windowPage = p; } }).catch(async (e) => { await shot("window-start"); throw e; }) : startLogic({ root, run, out, profile }));
const jobs = program.jobs;
if (windowed) process.env.PATH = program.bin + path.delimiter + process.env.PATH; // its FFmpeg makes and checks the films
const media = path.join(work, "media");
makeMedia(media);

const site = await startSite(media);
execFileSync("node", [path.join(root, "extension", "build.js"), "0.0.1", path.join(run, "extension")], { stdio: "ignore" });
const ext = path.join(run, "extension", "chromium");
// German: in English the browser would send the very language yt-dlp makes up when it plays one.
const context = await chromium.launchPersistentContext(profile, { channel: "chromium", headless: true, locale: "de-DE",
  args: [`--disable-extensions-except=${ext}`, `--load-extension=${ext}`, "--autoplay-policy=no-user-gesture-required"] });
const worker = context.serviceWorkers()[0] || await context.waitForEvent("serviceworker");
// The worker is there before its script has run: a page opened in between
// would be loaded without the extension seeing the requests.
for (let i = 0; i < 50 && !(await worker.evaluate(() => typeof chrome !== "undefined" && !!chrome.webRequest && chrome.webRequest.onHeadersReceived.hasListeners()).catch(() => false)); i++) await sleep(100);

function look(file) {
  const j = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", file], { encoding: "utf8" }));
  const v = j.streams.find((s) => s.codec_type === "video"), a = j.streams.find((s) => s.codec_type === "audio");
  // Decoded to the end: a file that only looks right does not count.
  const d = spawnSync("ffmpeg", ["-v", "error", "-i", file, "-f", "null", "-"], { encoding: "utf8" });
  const broken = d.error ? String(d.error) : d.stderr.split("\n").slice(0, 5).join("\n").trim();
  return { seconds: Number(j.format.duration), height: v ? v.height : 0, sound: !!a, broken };
}

const only = process.argv.slice(2);
const list = site.cases.filter((c) => only.length === 0 || only.includes(c.name));
const results = [];
// The whole run ends after E2E_MAX seconds; what is not done by then has failed.
const lastCall = Date.now() + (Number(process.env.E2E_MAX) || 600) * 1000;

async function one(c) {
  if (Date.now() > lastCall) return { name: c.name, ok: false, why: "no time left" };
  const before = new Set(jobs().map((j) => j.id));
  const newJob = () => jobs().find((j) => !before.has(j.id) && [j.pageUrl, j.url, j.referer].some((u) => (u || "") === c.url || (u || "").startsWith(c.url + "?")));
  const fail = (why) => ({ name: c.name, ok: false, why });
  let tab = null, items = [], state = {};
  if (c.send === "page") {
    await program.add(c.url);
  } else {
    tab = await context.newPage();
    await tab.goto(c.url);
    const id = await worker.evaluate(async (url) => (await chrome.tabs.query({})).find((t) => (t.url || "").startsWith(url)).id, c.url);
    const read = () => worker.evaluate(async (k) => (await chrome.storage.session.get(k))[k] || { items: [] }, "tab:" + id);
    const until = Date.now() + 9000;
    do { await sleep(500); state = await read(); items = state.items.filter((x) => x.kind !== "embed"); } while (items.length === 0 && Date.now() < until);
    await sleep(2500);
    state = await read();
    items = state.items;
    if (c.send === "none") {
      const real = items.filter((x) => x.kind !== "embed");
      await tab.close();
      return real.length === 0 && state.locked === true ? { name: c.name, ok: true } : fail(`listed ${JSON.stringify(real)}, locked ${state.locked}`);
    }
    if (c.send === "record") {
      const real = items.filter((x) => x.kind !== "embed");
      if (real.length > 0) return fail("found something, nothing to record: " + JSON.stringify(real.map((x) => x.url)));
      if (!(await worker.evaluate(() => typeof globalThis.vcRecord === "function"))) return fail("no recording in this extension");
      const got = await worker.evaluate((t) => globalThis.vcRecord(t), id);
      if (!got || !got.ok) return fail("recording refused: " + JSON.stringify(got));
    } else {
      if (items.length === 0) return fail("the extension found nothing");
      if (items[0].kind === "embed") return fail("only a player, no video: " + items[0].url);
      const reply = await worker.evaluate(async (id) => {
        const tab = await chrome.tabs.get(id);
        const t = (await chrome.storage.session.get("tab:" + id))["tab:" + id];
        return globalThis.vc.sendToApp(await globalThis.vc.messageFor(tab, t.items[0], false));
      }, id);
      if (!reply.ok) return fail("the helper said no: " + JSON.stringify(reply));
    }
  }
  const end = Math.min(lastCall, Date.now() + 90000);
  let j, stopped = false;
  for (;;) {
    j = newJob();
    if (j && ["done", "failed", "cancelled"].includes(j.status)) break;
    if (c.live && j && j.status === "running" && !stopped && Date.now() - Date.parse(j.started) > 14000) { await program.cancel(j.id); stopped = true; }
    if (Date.now() > end) { if (tab) await tab.close(); return fail("not done in time: " + (j ? j.status + " " + j.stage : "no job")); }
    await sleep(300);
  }
  if (tab) await tab.close();
  if (j.status !== "done" || !j.files || j.files.length === 0) return fail(`${j.status}: ${(j.error || j.stage).split("\n")[0]} | ${(j.details || []).slice(-3).join(" | ").slice(0, 300)}`);
  const f = look(j.files[0]);
  const wrong = [];
  if (f.seconds < c.min || f.seconds > (c.live ? 80 : 40)) wrong.push(`${f.seconds} s`);
  if (f.height !== c.height) wrong.push(`${f.height} lines`);
  if (c.sound && !f.sound) wrong.push("no sound");
  // A live stream is cut off in the middle of a picture.
  if (f.broken && !c.live) wrong.push("broken: " + f.broken.slice(0, 200));
  if (c.file && !c.file.test(path.basename(j.files[0]))) wrong.push("wrong name");
  if (j.files.length > 1) wrong.push(j.files.length + " files");
  if (wrong.length) return fail(wrong.join(", ") + " " + path.basename(j.files[0]));
  return { name: c.name, ok: true, why: `${f.seconds.toFixed(1)} s, ${f.height} lines${f.sound ? ", sound" : ""}, ${path.basename(j.files[0])}` };
}

// Every click in the extension starts VideoCatcher.exe once more, which hands
// its link to the open window: many at once must neither be lost nor stop
// the window. On Linux the links come one after the other; the names and
// files are tested all the same.
async function crowd() {
  const links = Array.from({ length: 12 }, (_, i) => `${site.A}/m/movie.mp4?crowd=${i}`);
  program.crowd(links);
  const mine = () => jobs().filter((j) => links.includes(j.url));
  const end = Date.now() + 90000;
  while (Date.now() < end && !(mine().length >= links.length && mine().every((j) => ["done", "failed"].includes(j.status)))) await sleep(500);
  const got = mine(), done = got.filter((j) => j.status === "done").length, answers = await program.answers();
  // All twelve have the same name; each must end as a film of its own.
  const films = new Set(got.flatMap((j) => j.files || []).filter((f) => fs.existsSync(f) && !look(f).broken));
  return { name: "crowd", ok: got.length === links.length && done === links.length && films.size === links.length && answers === true,
    why: `${links.length} starts at once: ${got.length} in the list, ${done} done, ${films.size} films, the window ${answers ? "answers" : "stands still"}` };
}

try {
  // A few at a time: they mostly wait.
  const waiting = [...list];
  await Promise.all([1, 2, 3, 4].map(async () => {
    for (let c; (c = waiting.shift());) {
      const t = Date.now();
      let r;
      try { r = await one(c); } catch (e) { r = { name: c.name, ok: false, why: "test broke: " + (e && e.stack || e) }; }
      r.what = c.what;
      results.push(r);
      console.log(`${r.ok ? "ok    " : "FAIL  "}${c.name.padEnd(18)} ${((Date.now() - t) / 1000).toFixed(0).padStart(3)} s  ${r.why || ""}`);
    }
  }));
  if (only.length === 0 || only.includes("crowd")) {
    const t = Date.now(), r = await crowd().catch((e) => ({ name: "crowd", ok: false, why: "test broke: " + (e && e.stack || e) }));
    results.push(r);
    console.log(`${r.ok ? "ok    " : "FAIL  "}${r.name.padEnd(18)} ${((Date.now() - t) / 1000).toFixed(0).padStart(3)} s  ${r.why}`);
  }
} finally {
  await context.close();
  await shot("window");
  await program.stop();
  site.close();
}
const bad = results.filter((r) => !r.ok);
console.log(`\n${results.length - bad.length} of ${results.length} ok` + (bad.length ? `, not ok: ${bad.map((r) => r.name).join(", ")}` : "") + `\nfiles and logs: ${run}`);
process.exit(bad.length ? 1 : 0);
