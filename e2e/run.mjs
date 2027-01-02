// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The end to end test: a real browser with the real extension, the real
// helper and queue, the real yt-dlp and FFmpeg, against the pages of
// site.mjs. What counts is the film at the end, looked at with ffprobe.
//
//   node e2e/run.mjs [name ...]        only these cases
//   E2E_PART=1/2 node e2e/run.mjs      the 1st, 3rd, 5th ... case (all parts
//                                      together are every case, each once)
//
// Needs: playwright with its Chromium, and Go or the finished program
// (E2E_EXE=path); yt-dlp and FFmpeg the program fetches itself (program.mjs).
// E2E_FIREFOX=path does it with that Firefox instead (Linux; no Playwright
// needed), without the cases the extension has no part in. Works in a folder
// of its own (E2E_DIR, or a new one in the temp folder; the programs are kept
// there for the next run). E2E_NODE_MODULES: a folder with playwright installed.
import { execFileSync, spawnSync } from "node:child_process";
import { createRequire } from "node:module";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { makeMedia } from "./media.mjs";
import { startChromium, startFirefox } from "./browser.mjs";
import { startProgram } from "./program.mjs";
import { sendToServer, throughButton } from "./server.mjs";
import { startSite } from "./site.mjs";

const require = createRequire(path.join(process.env.E2E_NODE_MODULES || path.dirname(fileURLToPath(import.meta.url)), "x.js"));
const firefox = process.env.E2E_FIREFOX;
const chromium = firefox ? null : require("playwright").chromium;
const root = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
const work = process.env.E2E_DIR ? path.resolve(process.env.E2E_DIR) : fs.mkdtempSync(path.join(os.tmpdir(), "vc-e2e-"));
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

const run = path.join(work, "run");
fs.rmSync(run, { recursive: true, force: true });
const out = path.join(run, "out"), profile = path.join(run, "profile");
for (const d of [out, profile]) fs.mkdirSync(d, { recursive: true });

let page = null;
const shot = async (name) => { if (page) await page.screenshot({ path: path.join(run, name + ".png") }).catch((e) => console.log("no picture:", e.message)); };
const program = await startProgram({ root, work, run, out, profile, chromium, onPage: (p) => { page = p; } }).catch(async (e) => { await shot("page-start"); throw e; });
const jobs = program.jobs;
process.env.PATH = program.bin + path.delimiter + process.env.PATH; // its FFmpeg makes and checks the films
const media = path.join(work, "media");
makeMedia(media);

const site = await startSite(media);
execFileSync("node", [path.join(root, "extension", "build.js"), "0.0.1", path.join(run, "extension")], { stdio: "ignore" });
const ext = (kind) => path.join(run, "extension", kind);
// Nobody waits a minute and a half here for a player that hangs.
for (const kind of ["chromium", "firefox"]) {
  const file = path.join(ext(kind), "ahead.js");
  let text = fs.readFileSync(file, "utf8");
  for (const [name, ms] of [["hangs", 9000], ["pauses", 4000], ["starts", 2000]]) {
    const line = new RegExp(`const ${name} = \\d+;`);
    if (!line.test(text)) throw new Error("ahead.js has no " + name);
    text = text.replace(line, `const ${name} = ${ms};`);
  }
  fs.writeFileSync(file, text);
}
const browser = await (firefox ? startFirefox({ exe: firefox, ext: ext("firefox"), profile, home: program.browserHome }) : startChromium({ chromium, ext: ext("chromium"), profile }));

function look(file, order) {
  const j = JSON.parse(execFileSync("ffprobe", ["-v", "error", "-show_streams", "-show_format", "-of", "json", file], { encoding: "utf8" }));
  const v = j.streams.find((s) => s.codec_type === "video"), a = j.streams.find((s) => s.codec_type === "audio");
  // Decoded to the end: a file that only looks right does not count.
  const d = spawnSync("ffmpeg", ["-v", "error", "-i", file, "-f", "null", "-"], { encoding: "utf8" });
  // (FFmpeg's filter for the order gives the very last picture a wrong time.)
  const broken = d.error ? String(d.error) : d.stderr.split("\n").filter((l) => !(order && /non monotonically/.test(l))).slice(0, 5).join("\n").trim();
  return { seconds: Number(j.format.duration), height: v ? v.height : 0, sound: !!a, broken };
}

const only = process.argv.slice(2);
const [, part, parts] = (process.env.E2E_PART || "1/1").match(/^([1-9])\/([1-9])$/).map(Number);
if (part > parts) throw new Error("no such part: " + process.env.E2E_PART);
const list = site.cases.filter((c) => (only.length === 0 && !(firefox && c.send === "page")) || only.includes(c.name)).filter((c, i) => i % parts === part - 1);
const results = [];
// The whole run ends after E2E_MAX seconds; what is not done by then has failed.
const lastCall = Date.now() + (Number(process.env.E2E_MAX) || 600) * 1000;

// throughPopup does what a user does in the window of the extension: looks
// what it says about the first video, chooses the quality, clicks.
async function throughPopup(tab, c) {
  const see = () => tab.popup(`
    const v = p.bestVideo || w.vcQuality.videos((await api.storage.session.get("tab:" + id))["tab:" + id].items, [], p.checks)[0];
    const row = document.querySelector("#items .item");
    return { state: v.state, why: v.check && v.check.why, lines: v.qualities.map((q) => q.lines), links: v.links.length, best: !document.getElementById("best-part").hidden, text: row ? row.innerText || row.textContent : "" };`);
  let now = await see();
  const until = Date.now() + 50000;
  while (c.says && !["yes", "no"].includes(now.state) && Date.now() < until) { await sleep(500); now = await see(); }
  if (!c.says) await sleep(4000); // long enough for a check that should not be
  now = await see();
  await tab.picture(path.join(run, "popup-" + c.name + ".png"));
  if (now.state !== c.says || c.why && now.why !== c.why) return "the window says " + JSON.stringify(now);
  if (c.qualities && now.lines.join() !== c.qualities.join()) return "qualities " + JSON.stringify(now);
  if (c.links && now.links !== c.links) return "links " + JSON.stringify(now);
  if (now.best !== (c.says !== "no")) return "the big button " + JSON.stringify(now);
  if (c.untouched && site.log.some((l) => c.untouched.test(l))) return "a link was opened before the click";
  if (c.says === "no") return "";
  const sent = await tab.popup(`
    if (args[1]) { const s = document.querySelector("#items select"); s.value = String(args[1]); s.dispatchEvent(new Event("change")); await new Promise((r) => setTimeout(r, 300)); }
    await p.sendVideo(p.bestVideo, document.getElementById("best"), document.getElementById("best-result"));
    return document.getElementById("best-result").className;`, c.pick || 0);
  return sent === "result ok" ? "" : "not sent: " + sent;
}

// inTwoParts ends a recording in the middle, waits for the film of the first
// part and records the rest.
async function inTwoParts(tab, c, newJob) {
  const until = async (what, ms) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(200)) { const got = await what(); if (got) return got; } return null; };
  const began = Date.now(), seen = []; // how it went, for a failure: seconds, and how far the film was
  const at = async () => { const r = (await tab.recording()) || {}; seen.push(`${((Date.now() - began) / 1000).toFixed(1)}: ${Math.round(r.at || 0)}`); return r.at; };
  if (!await until(async () => await at() >= c.stopAt, 40000)) return "the first part does not come: " + JSON.stringify(await tab.recording());
  await tab.endRecord();
  const rec = await tab.recording();
  if (!rec || rec.state !== "done" || !rec.recording || !(rec.at < rec.of - 6)) return "nothing to go on with: " + JSON.stringify(rec) + " | " + seen.slice(-12).join(", ") + `, stopped after ${((Date.now() - began) / 1000).toFixed(1)}`;
  const first = await until(() => { const j = newJob(); return j && j.status === "done" ? j : null; }, 30000);
  if (!first) return "no film of the first part: " + JSON.stringify(newJob());
  const seconds = look(first.files[0]).seconds;
  if (seconds < c.stopAt - 5 || seconds > c.min - 5) return `the first part has ${seconds} s`;
  const more = await until(async () => { const r = await tab.record({ more: true, limit: c.limit || 0 }); return r.ok || r.code !== "busy" ? r : null; }, 10000);
  if (!more || !more.ok) return "going on refused: " + JSON.stringify(more);
  if (!await until(() => { const j = newJob(); return j && j.id !== first.id; }, 60000)) return "the rest does not come: " + JSON.stringify(await tab.recording());
  if (fs.readdirSync(path.dirname(first.files[0])).filter((f) => f.startsWith(path.basename(first.files[0]).replace(/\.[^.]+$/, ""))).length !== 1) return "more than one film";
  return "";
}

async function one(c) {
  if (Date.now() > lastCall) return { name: c.name, ok: false, why: "no time left" };
  const began = Date.now();
  const before = new Set(jobs().map((j) => j.id));
  const newJob = () => jobs().find((j) => !before.has(j.id) && [j.pageUrl, j.url, j.referer].some((u) => (u || "") === c.url || (u || "").startsWith(c.url + "?")));
  const fail = (why) => ({ name: c.name, ok: false, why });
  let tab = null, items = [], state = {};
  if (c.send === "page") {
    await program.add(c.url);
  } else {
    tab = await browser.open(c.url);
    const until = Date.now() + 9000;
    do { await sleep(500); state = await tab.state(); items = state.items.filter((x) => x.kind !== "embed"); } while (!(items.length > 0 && (!c.first || c.first.test(items[0].url))) && Date.now() < until);
    await sleep(2500);
    state = await tab.state();
    items = state.items;
    if (c.send === "popup") {
      const wrong = await throughPopup(tab, c);
      if (wrong || c.says === "no") {
        await tab.close();
        return wrong ? fail(wrong) : { name: c.name, ok: true, why: "said so" };
      }
    } else if (c.send === "none") {
      const real = items.filter((x) => x.kind !== "embed");
      await tab.close();
      return real.length === 0 && state.locked === true ? { name: c.name, ok: true } : fail(`listed ${JSON.stringify(real)}, locked ${state.locked}`);
    } else if (c.send === "record") {
      const real = items.filter((x) => x.kind !== "embed");
      if (real.length > 0) return fail("found something, nothing to record: " + JSON.stringify(real.map((x) => x.url)));
      const got = await tab.record({ limit: c.limit || 0 });
      if (!got || !got.ok) return fail("recording refused: " + JSON.stringify(got));
      if (c.stopAt) {
        const wrong = await inTwoParts(tab, c, newJob);
        if (wrong) return fail(wrong);
      }
    } else {
      if (items.length === 0) return fail("the extension found nothing");
      if (items[0].kind === "embed") return fail("only a player, no video: " + items[0].url);
      const reply = await tab.send();
      if (!reply.ok) return fail("the helper said no: " + JSON.stringify(reply));
    }
  }
  const end = Math.min(lastCall, Date.now() + 130000); // "within" says what is too slow
  let j, stopped = false, recorded = 0;
  for (;;) {
    j = newJob();
    if (j && ["done", "failed", "cancelled"].includes(j.status)) break;
    if (c.live && j && j.status === "running" && !stopped) {
      // Not by the clock: on a busy computer yt-dlp needs a while to begin,
      // and before that there is nothing to save. Some seconds of recording,
      // then the user stops it.
      const now = await program.now(j.id);
      if (now && now.live && now.done > 0) recorded = recorded || Date.now();
      if (recorded && Date.now() - recorded > 9000) { await program.cancel(j.id); stopped = true; }
    }
    if (Date.now() > end) {
      // For a recording that hangs: what the extension and the page say.
      let how = "";
      if (tab && c.send === "record" && !j) {
        how = " " + JSON.stringify([await tab.recording().catch(String), await tab.inPage(`return { hidden: document.hidden, buttons: document.querySelectorAll("button").length,
          videos: [...document.querySelectorAll("video")].map((v) => ({ at: v.currentTime, of: v.duration, paused: v.paused, ended: v.ended, rate: v.playbackRate, ready: v.readyState, error: v.error && v.error.message, waits: v.dataset.waits,
            ranges: [...Array(v.buffered.length).keys()].map((i) => [v.buffered.start(i), v.buffered.end(i)]) })) };`).catch(String)]);
      }
      if (tab) await tab.close();
      return fail("not done in time: " + (j ? j.status + " " + j.stage : "no job") + how);
    }
    await sleep(300);
  }
  // Where the picture waited, and how many seconds of film were loaded after it.
  const waits = tab && c.send === "record" ? await tab.inPage("const v = document.querySelector('[data-waits]'); return v ? v.dataset.waits.trim() : '';").catch(() => "") : "";
  if (tab) await tab.close();
  if (c.live && j.status !== "done") console.log(program.logOf(j.id)); // what happened, seen without the files of the run
  if (j.status !== "done" || !j.files || j.files.length === 0) return fail(`${j.status}: ${(j.error || j.stage).split("\n")[0]} | ${(j.details || []).slice(-3).join(" | ").slice(0, 300)}`);
  const f = look(j.files[0], c.order);
  const wrong = [];
  if (f.seconds < c.min || f.seconds > (c.max || (c.live ? 80 : 40))) wrong.push(`${f.seconds} s`);
  if (f.height !== c.height) wrong.push(`${f.height} lines`);
  if (c.sound && !f.sound) wrong.push("no sound");
  // A live stream is cut off in the middle of a picture.
  if (f.broken && !c.live) wrong.push("broken: " + f.broken.slice(0, 200));
  if (c.order) {
    const at = execFileSync("ffprobe", ["-v", "error", "-select_streams", "v:0", "-show_entries", "frame=pts_time", "-of", "csv=p=0", j.files[0]], { encoding: "utf8" })
      .split("\n").map(parseFloat).filter((t) => t >= 0);
    const back = at.filter((t, i) => i > 0 && t < at[i - 1]).length;
    if (at.length < 500 || back > 2) wrong.push(`${back} of ${at.length} pictures in the wrong order`);
  }
  if (c.even) {
    const kinds = new Set(execFileSync("ffprobe", ["-v", "error", "-select_streams", "v:0", "-show_entries", "frame=height", "-of", "csv=p=0", j.files[0]], { encoding: "utf8" }).split("\n").map((l) => parseInt(l, 10)).filter(Boolean));
    if (kinds.size !== 1) wrong.push("pictures of " + [...kinds].join(" and ") + " lines");
  }
  if (c.file && !c.file.test(path.basename(j.files[0]))) wrong.push("wrong name");
  const took = Math.round((Date.now() - began) / 1000);
  if (c.within && took > c.within) wrong.push(`took ${took} s`);
  if (j.files.length > 1) wrong.push(j.files.length + " files");
  if (wrong.length) return fail(wrong.join(", ") + " " + path.basename(j.files[0]));
  return { name: c.name, ok: true, why: `${f.seconds.toFixed(1)} s, ${f.height} lines${f.sound ? ", sound" : ""}, ${path.basename(j.files[0])}${waits ? ", waited at " + waits : ""}` };
}

// Every click in the extension starts the program once more, which hands its
// link to the running one: many at once must neither be lost nor stop it.
async function crowd() {
  const links = Array.from({ length: 12 }, (_, i) => `${site.A}/m/movie.mp4?crowd=${i}`);
  program.crowd(links);
  const mine = () => jobs().filter((j) => links.includes(j.url));
  const end = Date.now() + 90000;
  // Whoever comes after the first film is there is asked what to do.
  const asked = new Set();
  const keepBoth = async () => {
    for (const j of mine().filter((x) => x.status === "confirm" && x.there && !asked.has(x.id))) { asked.add(j.id); await program.keepBoth(j.id); }
  };
  while (Date.now() < end && !(mine().length >= links.length && mine().every((j) => ["done", "failed"].includes(j.status)))) { await keepBoth(); await sleep(500); }
  const got = mine(), done = got.filter((j) => j.status === "done").length, answers = await program.answers();
  // All twelve have the same name; each must end as a film of its own, and
  // not one is loaded beside a film that is there without a question.
  const films = new Set(got.flatMap((j) => j.files || []).filter((f) => fs.existsSync(f) && !look(f).broken));
  return { name: "crowd", ok: got.length === links.length && done === links.length && films.size === links.length && asked.size > 0 && answers === true,
    why: `${links.length} starts at once: ${got.length} in the list, ${done} done, ${films.size} films, ${asked.size} asked first, the program ${answers ? "answers" : "stands still"}` };
}

// The browser with the page crashes in the middle of a download: the
// download goes on, and a new page shows it.
async function lostPage() {
  const link = `${site.A}/slow/movie.mp4`;
  await program.add(link);
  const mine = () => jobs().find((j) => j.url === link);
  const until = async (ok, ms) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(200)) if (await ok()) return true; return false; };
  // How far it is only the program knows: queue.json is written when a job
  // changes its state, so there it stays at nothing loaded.
  const now = async () => mine() && program.now(mine().id);
  // "crowd" may have left films of this name: the page asks, and both are kept.
  if (await until(async () => { const j = await now(); return j && (j.status === "running" && j.done > 0 || j.there); }, 20000) && (await now()).there) await program.keepBoth(mine().id);
  if (!await until(async () => { const j = await now(); return j && j.status === "running"; }, 20000)) return { name: "lost-page", ok: false, why: "does not start" };
  await sleep(1500);
  await program.losePage();
  const went = mine().status === "running";
  const done = await until(() => ["done", "failed"].includes(mine().status), 60000) && mine().status === "done" && !look(mine().files[0]).broken;
  await program.newPage();
  const text = await program.seen(mine().id);
  return { name: "lost-page", ok: went && done && /Done/.test(text), why: `running when the browser went: ${went}, film whole: ${done}, new page says: ${text.split("\n").slice(0, 3).join(" ")}` };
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
  for (const [i, [name, test]] of [["to-server", () => sendToServer({ browser, program, site, look })], ["safari-button", () => throughButton({ chromium, program, site, look })], ["crowd", crowd], ["lost-page", lostPage]].entries()) {
    if (name === "to-server" ? !program.door : firefox || (name === "safari-button" && !program.door)) continue;
    if (only.length > 0 ? !only.includes(name) : i % parts !== part - 1) continue;
    const t = Date.now(), r = await test().catch((e) => ({ name, ok: false, why: "test broke: " + (e && e.stack || e) }));
    results.push(r);
    console.log(`${r.ok ? "ok    " : "FAIL  "}${r.name.padEnd(18)} ${((Date.now() - t) / 1000).toFixed(0).padStart(3)} s  ${r.why}`);
  }
} finally {
  await browser.stop();
  await shot("page");
  await program.stop();
  site.close();
}
const bad = results.filter((r) => !r.ok);
console.log(`\n${results.length - bad.length} of ${results.length} ok` + (bad.length ? `, not ok: ${bad.map((r) => r.name).join(", ")}` : "") + `\nfiles and logs: ${run}`);
process.exit(bad.length ? 1 : 0);
