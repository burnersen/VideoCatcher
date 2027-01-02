// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Checks of the page logic, without a browser: node app_check.js
"use strict";
const fs = require("fs");
const path = require("path");
const { loadPage, check, done, dist, target } = require("./check_harness");

const html = fs.readFileSync(path.join(dist, "index.html"), "utf8");
const js = ["icons.js", "app.js", "jobs.js", "list.js", "settings.js", "repair.js", "picker.js", "links.js", "device.js", "passkey.js", "account.js", "tries.js", "wireguard.js", "send.js"].map((f) => fs.readFileSync(path.join(dist, f), "utf8")).join("\n");
const css = fs.readFileSync(path.join(dist, "style.css"), "utf8");
const appGo = fs.readFileSync(path.join(__dirname, "..", "app.go"), "utf8") + fs.readFileSync(path.join(__dirname, "..", "page.go"), "utf8");

const choices = {
  quality: ["best", "2160", "1440", "1080", "720", "480", "360", "audio"],
  container: ["auto", "mp4", "mkv", "webm"], audioFormat: ["best", "mp3"], audioQuality: ["best", "192"],
  subMode: ["none", "embed", "file", "both"], playlist: ["single", "all"],
  sponsorBlock: ["off", "mark", "remove"], cookies: ["none", "firefox"],
  afterAll: ["none", "quit", "sleep", "hibernate", "shutdown"],
};
const defaults = {
  quality: "best", formatId: "", container: "auto", audioFormat: "best", audioQuality: "best",
  subLangs: "de,en", subMode: "none", autoSubs: false, outputDir: "D:\\Videos\\VideoCatcher",
  template: "%(title)s [%(id)s].%(ext)s", playlist: "single", playlistItems: "", embedThumbnail: false,
  embedMetadata: true, embedChapters: true, sponsorBlock: "off", rateLimit: "", fragments: 4, cookies: "none",
  cleanNames: true,
};
const job = (over) => Object.assign({ id: "j1", url: "https://www.youtube.com/watch?v=abc", title: "A video",
  status: "running", stage: "downloading", percent: 42.7, done: 1048576, total: 10485760, speed: 524288,
  eta: 18, files: [], details: [], added: "2026-11-07T14:00:00Z" }, over || {});

function backend(over) {
  const calls = [];
  const b = {
    calls,
    Initial: async () => ({ version: "1.2.3", settings: { defaults, downloadDir: "", parallel: 2, checkUpdates: true, language: "auto", watchClipboard: false },
      defaultDir: defaults.outputDir, choices, tools: [{ tool: "yt-dlp", state: "ready", version: "2026.10.26", purpose: "downloads" }], jobs: [],
      speed: { percent: 100, rate: 0, limit: 0, peak: 0, active: true }, afterAll: { action: "none", seconds: 0, waiting: false }, update: { version: "", can: true, busy: false, percent: 0 }, address: "http://127.0.0.1:47924/", browsers: [{ id: "firefox", name: "Firefox" }], title: "VideoCatcher", seq: 7, remote: false, canWatch: true, space: { free: 0, total: 0 } }),
    Probe: async (link, pl, ck) => { calls.push(["Probe", link, pl, ck]); return { url: link, title: "Found <b>it</b>", uploader: "Someone", site: "Youtube", duration: 212,
      thumbnail: "https://i.ytimg.com/x.jpg", heights: [1080, 720], formats: [{ id: "137", ext: "mp4", height: 1080, hasVideo: true, hasAudio: false, size: 1000 }],
      subtitles: ["de"], autoSubs: ["en-orig"], probeId: "p1" }; },
    Preview: async () => "D:\\Videos\\VideoCatcher\\Found it [abc].mp4",
    Add: async (link, o, title) => { calls.push(["Add", link, o, title]); return job({ id: "j9", url: link, title, status: "waiting", percent: 0 }); },
    Cancel: async (id) => { calls.push(["Cancel", id]); },
    Retry: async (id) => { calls.push(["Retry", id]); },
    Confirm: async (id) => { calls.push(["Confirm", id]); },
    Remove: async (id) => { calls.push(["Remove", id]); },
    ShowFile: async (id, i) => { calls.push(["ShowFile", id, i]); },
    ClearFinished: async () => [],
    BrowserLinks: async () => false,
    BrowserExtension: async () => false,
    Pause: async (id) => { calls.push(["Pause", id]); },
    Resume: async (id) => { calls.push(["Resume", id]); },
    PauseAll: async () => { calls.push(["PauseAll"]); },
    ResumeAll: async () => { calls.push(["ResumeAll"]); },
    SetSpeed: async (pct) => { calls.push(["SetSpeed", pct]); return { percent: pct, rate: 0, limit: pct < 100 ? 1048576 * pct : 0, peak: 104857600, active: true }; },
    SetAfterAll: async (a) => { calls.push(["SetAfterAll", a]); return { action: a, seconds: 0, waiting: true }; },
    AbortAfterAll: async () => { calls.push(["AbortAfterAll"]); return { action: "none", seconds: 0, waiting: false }; },
    SetTrayTexts: async (x) => { calls.push(["SetTrayTexts", x]); },
    AddList: async (links) => { calls.push(["AddList", links]); return { added: links.length, failed: 0, error: "" }; },
    Known: async (link) => { calls.push(["Known", link]); return ""; },
    StartNext: async (id) => { calls.push(["StartNext", id]); },
    RetryFailed: async () => { calls.push(["RetryFailed"]); return 1; },
    OpenFile: async (id, i) => { calls.push(["OpenFile", id, i]); },
    JobReport: async (id) => { calls.push(["JobReport", id]); return "report of " + id; },
    Logins: async () => [{ site: "exa<mple.org", cookies: 3, saved: 1766800000, expired: false }],
    SaveLogins: async (text, site) => { calls.push(["SaveLogins", text, site]); return site || !text.startsWith("sid=") ? { logins: [{ site: "example.org", cookies: 1, saved: 1, expired: false }], needSite: false } : { logins: null, needSite: true }; },
    DeleteLogin: async (site) => { calls.push(["DeleteLogin", site]); return []; },
    Autostart: async () => false,
    SetAutostart: async (on) => { calls.push(["SetAutostart", on]); },
    OldSettings: async () => true,
    FileLink: async (id, i, play) => { calls.push(["FileLink", id, i, play]); return "/file/abc/x.mp4" + (play ? "?play" : ""); },
    DeleteFiles: async (id) => { calls.push(["DeleteFiles", id]); },
    Send: async (sent, q) => { calls.push(["Send", sent, q]); return job({ id: "s1", url: sent.page, status: "waiting" }); },
    Browse: async (dir, videos) => { calls.push(["Browse", dir, videos]); return { path: dir || "/home/me", parent: "/home", folders: [{ name: "A <b>", path: "/home/me/A <b>" }],
      files: videos ? [{ name: "x.mp4", path: "/home/me/x.mp4", size: 1048576 }] : [], places: [{ name: "/home/me", path: "/home/me" }] }; },
    MakeFolder: async (parent, name) => { calls.push(["MakeFolder", parent, name]); return { path: parent + "/" + name, parent, folders: [], files: [], places: [] }; },
    RepairList: async () => [],
    RepairAdd: async (paths) => { calls.push(["RepairAdd", paths]); return []; },
    RepairStart: async (ids, word) => { calls.push(["RepairStart", ids, word]); return []; },
    RepairStop: async () => { calls.push(["RepairStop"]); return []; },
    RepairClear: async () => { calls.push(["RepairClear"]); return []; },
    RepairShow: async (id) => { calls.push(["RepairShow", id]); },
  };
  return Object.assign(b, over || {});
}

(async () => {
  // Wiring: every element the script asks for exists in index.html, and
  // index.html loads the scripts and the style sheet. A renamed id would
  // otherwise only show up as a dead button in the real window.
  const used = [...js.matchAll(/(?:\bel|\bon)\("([^"]+)"/g)].map((m) => m[1]).filter((id) => !id.endsWith("-")); // "job-" + id is built
  check("the script asks for elements at all", used.length > 20);
  for (const id of new Set(used)) {
    check(`index.html has id="${id}"`, html.includes(`id="${id}"`));
  }
  for (const box of ["error", "set-error"]) {
    check(`error box ${box} is complete`, ["", "-msg", "-hint"].every((s) => html.includes(`id="${box}${s}"`)));
  }
  check("index.html loads i18n.js before app.js", html.indexOf('src="i18n.js"') > 0 && html.indexOf('src="i18n.js"') < html.indexOf('src="app.js"'));
  check("index.html loads jobs.js after app.js", html.indexOf('src="app.js"') > 0 && html.indexOf('src="app.js"') < html.indexOf('src="jobs.js"'));
  check("index.html loads style.css", html.includes('href="style.css"'));
  check("no inline script in index.html", !/<script>[\s\S]*?<\/script>/.test(html));

  // Texts: both languages have the same keys, and every key the page uses exists.
  const p0 = loadPage(null);
  const en = Object.keys(p0.texts.en).sort();
  const de = Object.keys(p0.texts.de).sort();
  check("English and German have the same keys", JSON.stringify(en) === JSON.stringify(de),
    en.filter((k) => !de.includes(k)).concat(de.filter((k) => !en.includes(k))));
  const htmlKeys = [...html.matchAll(/data-i18n(?:-ph)?="([^"]+)"/g)].map((m) => m[1]);
  const jsKeys = [...js.matchAll(/\bt\("([^"]+)"/g)].map((m) => m[1]).filter((k) => !k.endsWith(".")); // prefixes: checked below
  for (const k of new Set([...htmlKeys, ...jsKeys])) check(`text "${k}" exists`, en.includes(k));
  for (const prefix of ["q.", "s.", "p.", "sb.", "job.", "tools."]) {
    const need = { "q.": choices.quality, "s.": choices.subMode, "p.": choices.playlist, "sb.": choices.sponsorBlock,
      "job.": ["waiting", "confirm", "running", "done", "failed", "cancelled", "paused"],
      "tools.": ["missing", "downloading", "ready", "failed"] }[prefix];
    for (const v of need) check(`text "${prefix}${v}" exists`, en.includes(prefix + v));
  }

  // Helpers.
  check("formatSize MB", p0.formatSize(1.5 * 1024 * 1024) === "1.5 MB");
  check("formatSize GB", p0.formatSize(20 * 1024 ** 3) === "20 GB");
  check("formatDuration", p0.formatDuration(212) === "3:32" && p0.formatDuration(3723) === "1:02:03");
  check("esc", p0.esc(`<img src=x onerror="go()">`) === "&lt;img src=x onerror=&quot;go()&quot;&gt;");

  // Start: version, menus, tools.
  const b = backend();
  const p = loadPage(b);
  await p.docListeners.DOMContentLoaded();
  check("version shown", p.el("version").textContent === "1.2.3");
  check("quality menu filled", p.el("quality").innerHTML.includes('value="1080"') && p.el("quality").innerHTML.includes("Audio only"));
  check("defaults in the form", p.el("template").value === defaults.template && p.el("folder").value === defaults.outputDir);
  check("tools shown", p.el("tools").innerHTML.includes("2026.10.26"));
  check("events subscribed", ["tools", "job", "log", "clipboard"].every((e) => typeof p.events[e] === "function"));
  check("buttons wired", (p.el("lookup").listeners.click || []).length === 1 && (p.el("add").listeners.click || []).length === 1);

  // Look up: info shown, title as text, preview asked, button back.
  p.el("link").value = "https://www.youtube.com/watch?v=abc";
  await p.el("lookup").click();
  check("looked up with the form's settings", JSON.stringify(b.calls.find((c) => c[0] === "Probe")) === JSON.stringify(["Probe", "https://www.youtube.com/watch?v=abc", "single", "none"]));
  check("info shown", p.el("info").hidden === false && p.el("info-title").textContent === "Found <b>it</b>");
  check("available heights marked", p.el("quality").innerHTML.includes("1080p, available"));
  check("format list escapes and lists", p.el("formats").innerHTML.includes('value="137"'));
  check("lookup button enabled again", p.el("lookup").disabled === false);
  await p.runTimers();
  check("file name preview shown", p.el("preview").textContent.endsWith("Found it [abc].mp4"));

  // A name of your own: the field starts with the pattern's name, and only a
  // changed name goes to Go.
  check("own name field shown for a single video", p.el("opt-own-name").hidden === false);
  check("own name starts with the pattern's name", p.el("own-name").value === "Found it [abc]", p.el("own-name").value);
  check("untouched own name is not sent", p.ui.options().fileName === "");
  p.el("own-name").value = "  Holiday 2026 ";
  await p.el("own-name").fire("input");
  check("typed own name is sent, trimmed", p.ui.options().fileName === "Holiday 2026");
  await p.runTimers();
  check("typed name stays while the preview updates", p.el("own-name").value === "  Holiday 2026 ");
  await p.el("own-name-reset").click();
  check("reset brings the pattern back", p.el("own-name").value === "Found it [abc]" && p.ui.options().fileName === "");
  p.el("own-name").value = "Holiday 2026";
  await p.el("own-name").fire("input");
  p.el("playlist").value = "all";
  p.ui.updateVisibility();
  check("no own name for a whole playlist", p.el("opt-own-name").hidden === true && p.ui.options().fileName === "");
  p.el("playlist").value = "single";
  p.ui.updateVisibility();

  // A video stream without sound gets the best sound.
  p.ui.chooseFormat("137", true, false);
  check("video-only format gets audio", p.ui.options().formatId === "137+ba/137");
  p.ui.chooseFormat("", false, false);

  // Add: the title from the look-up goes with it, the row appears.
  await p.el("add").click();
  const add = b.calls.find((c) => c[0] === "Add");
  check("added with title and options", add && add[3] === "Found <b>it</b>" && add[2].template === defaults.template);
  check("added with the own name", add && add[2].fileName === "Holiday 2026");
  check("own name gone after adding", p.el("opt-own-name").hidden === true && p.el("own-name").value === "" && p.ui.ownNameEdited === false);
  check("row in the list", p.el("jobs").innerHTML.includes('id="job-j9"'));
  check("titles from sites are escaped in the list", p.el("jobs").innerHTML.includes("Found &lt;b&gt;it&lt;/b&gt;") && !p.el("jobs").innerHTML.includes("<b>it</b>"));
  check("empty text hidden", p.el("jobs-empty").hidden === true);

  // Rows for every state have the right buttons.
  const row = (j) => p.ui.jobRow(job(j));
  check("running: stop, no remove", row({}).includes('data-action="cancel"') && !row({}).includes('data-action="remove"'));
  check("running: big percent and speed", row({}).includes(">42%<") && row({}).includes("512 KB/s"));
  check("confirm: download button and the link", row({ status: "confirm" }).includes('data-action="confirm"') && row({ status: "confirm" }).includes("web page"));
  const failed = row({ status: "failed", error: "The video is not available\nIt may have been deleted.", details: ["Error: <script>"] });
  const noLogin = row({ status: "failed", error: "The site only shows this video to logged-in users\nLog in.", loginSite: "example.org" });
  check("no login: names the site and leads to the logins", noLogin.includes("example.org: The site only shows") && noLogin.includes('data-action="login"') && !failed.includes('data-action="login"'));
  check("failed: message, hint, retry, escaped details", failed.includes("The video is not available") && failed.includes('data-action="retry"') && failed.includes("&lt;script&gt;"));
  check("done: show in folder", row({ status: "done", percent: 100, files: ["C:\\a.mp4"] }).includes('data-action="show"'));

  // Clicks in the list call Go with the job's id.
  await p.ui.onJobsClick({ target: target({ action: "cancel", id: "j9" }) });
  await p.ui.onJobsClick({ target: target({ action: "show", id: "j9", index: "0" }) });
  check("stop calls Cancel", b.calls.some((c) => c[0] === "Cancel" && c[1] === "j9"));
  check("show calls ShowFile", b.calls.some((c) => c[0] === "ShowFile" && c[1] === "j9" && c[2] === 0));
  await p.ui.onJobsClick({ target: target({ action: "remove", id: "j9" }) });
  check("remove takes the row away", !p.el("jobs").innerHTML.includes("job-j9"));

  // Progress events change only the numbers and the bar of the row (a new
  // row four times a second would swallow clicks on "Stop").
  p.events.job(job({ id: "j5" }));
  check("new job: row with a bar", p.el("jobs").innerHTML.includes('id="job-j5-fill" class="fill" style="width:42.7%"'));
  p.el("job-j5").outerHTML = "untouched";
  p.events.job(job({ id: "j5", percent: 80, speed: 1048576 }));
  check("progress: number and bar change", p.el("job-j5-pct").textContent === "80%" && p.el("job-j5-fill").style.width === "80%");
  check("progress: meta changes", p.el("job-j5-meta").innerHTML.includes("1.0 MB/s"));
  check("progress: the row itself stays", p.el("job-j5").outerHTML === "untouched");

  // The bar can show at all: the fill is a span and needs a block box, and
  // every part of a row has its own grid column (0.1.0 had neither).
  const rule = (sel) => (new RegExp("(^|\\n)" + sel.replace(/[.*]/g, "\\$&") + " \\{([^}]*)\\}").exec(css) || [])[2] || "";
  check("fill is a block", /display:\s*block/.test(rule(".fill")), rule(".fill"));
  check("track is a block", /display:\s*block/.test(rule(".track")), rule(".track"));
  check("title in column 2", /grid-column:\s*2;/.test(rule(".job .name")));
  // A long link must not make the page wider than the window (0.2.0: the
  // buttons ended up far to the right). A plain 1fr column is never
  // narrower than its longest word.
  check("job grid column can shrink", /minmax\(0, 1fr\)/.test(rule(".job, .table-head")), rule(".job, .table-head"));
  check("layout column can shrink", /minmax\(0, 1fr\)/.test(rule(".layout")), rule(".layout"));
  check("page column can shrink", /grid-template-columns:\s*minmax\(0, 1fr\)/.test(rule("body")), rule("body"));
  for (const sel of [".job .sub", ".job .error-text", ".job .confirm-text", ".log-list li"]) {
    check(`${sel} breaks long words`, /overflow-wrap:\s*anywhere/.test(rule(sel)), rule(sel));
  }
  const longLink = "https://example.org/" + "a".repeat(500);
  check("long links are clipped for display", p.clipLong(longLink).length < 120 && p.clipLong(longLink).startsWith("https://example.org/aaa"));
  check("short text is not clipped", p.clipLong("Link received: https://x.org/v") === "Link received: https://x.org/v");
  check("confirm row shows a clipped link", !/<p class="confirm-text">[^<]*a{200}/.test(row({ status: "confirm", url: longLink })));
  check("buttons in the last column", /grid-column:\s*9;/.test(rule(".job .actions")));
  check("tabs with their numbers, only those that have any", /data-tab="run"[^>]*>Loading <span class="num">1</.test(p.el("tabs").innerHTML) && !p.el("tabs").innerHTML.includes('data-tab="wait"'), p.el("tabs").innerHTML);
  p.events.job(job({ id: "j5", status: "done", percent: 100, files: ["C:\\a.mp4"] }));
  check("finished: drawn again, with its menu", /popovertarget="job-j5-more"[^]*id="job-j5-more"[^>]* popover>[^]*data-action="show"/.test(p.el("jobs").innerHTML));
  {
    const q = loadPage(null, "en-US");
    q.ui.wire();
    q.ui.renderJobs();
    q.ui.upsertJob(job({ id: "a", status: "waiting", added: "2026-12-27T10:00:00Z" }));
    q.ui.upsertJob(job({ id: "b", status: "done", added: "2026-12-27T11:00:00Z" }));
    const html = q.el("jobs").innerHTML;
    const at = [">Waiting in line<", 'id="job-a"', ">Finished, the newest on top<", 'id="job-b"'].map((x) => html.indexOf(x));
    check("what still loads stands above what is finished", at.every((x, i) => x >= 0 && (i === 0 || x > at[i - 1])), at);
    // The order the user asked for: the first that began stays on top,
    // whatever is added, paused or tried again; the newest finished one first.
    const order = () => [...q.el("jobs").innerHTML.matchAll(/<li id="job-([^"]+)"/g)].map((m) => m[1]).join(" ");
    const at2 = (m) => `2026-12-30T10:${String(m).padStart(2, "0")}:00Z`;
    for (const j of [{ id: "a", status: "running", began: at2(5), started: at2(30), added: at2(1) }, { id: "b", status: "done", ended: at2(1), title: "Zebra", size: 5 }, { id: "c", status: "running", began: at2(4), started: at2(20), added: at2(3) },
      { id: "d", status: "done", ended: at2(9), title: "Apple", size: 3 }, { id: "e", status: "waiting", added: at2(6) }, { id: "f", status: "waiting", added: at2(7), next: true },
      { id: "g", status: "paused", added: at2(8) }, { id: "h", status: "failed", ended: at2(5), title: "Middle", size: 0 }]) q.ui.upsertJob(job(j));
    check("order: loading, yours, waiting, finished", order() === "c a g f e d h b", order());
    const head = target({ sort: "size" });
    const clickHead = () => q.el("table-head").fire("click", { target: head, currentTarget: q.el("table-head") });
    await clickHead();
    check("sorted by size, what loads stays on top", order() === "c a g f e b d h", order());
    await clickHead();
    check("a second click turns it round", order() === "c a g f e h d b", order());
    q.ui.sortBy("name", false);
    check("sorted by name", order() === "c a g f e d h b", order());
    q.ui.sortBy("date", false);
    await q.el("tabs").fire("click", { target: target({ tab: "wait" }) });
    check("a tab shows its part", order() === "g f e", order());
    q.ui.upsertJob(job({ id: "z", status: "running", began: at2(50) }));
    check("another part does not get into it", order() === "g f e", order());
    for (const id of ["e", "f", "g"]) q.ui.upsertJob(job({ id, status: "done", ended: at2(20) }));
    check("an empty tab leads back to all", q.ui.tab === "all" && order().startsWith("c a z"), order());
    // Marks: one click one, Ctrl one more, Shift all in between.
    q.ui.markRow("c"); q.ui.markRow("z", false, true);
    check("marks with Shift", q.ui.markedJobs().map((j) => j.id).join(" ") === "c a z" && q.el("tb-pause").disabled === false && q.el("tb-resume").disabled === true);
    q.ui.markRow("a", true);
    check("one mark away with Ctrl", q.ui.markedJobs().map((j) => j.id).join(" ") === "c z");
    q.ui.upsertJob(job({ id: "c", status: "done", ended: at2(55) }));
    check("a mark stays when its row moves", q.el("jobs").innerHTML.includes('class="job done marked" data-id="c"'));
    q.ui.tab = "run"; q.ui.renderJobs();
    check("what is out of view is not marked", q.ui.markedJobs().map((j) => j.id).join(" ") === "z");
  }
  {
    const q = loadPage(null, "en-US");
    const now = new Date();
    check("today is said as today", q.formatWhen(now.toISOString()).startsWith("Today, "), q.formatWhen(now.toISOString()));
  }

  // Log lines are text, never markup.
  p.events.log({ level: "warn", text: "<i>x</i>", time: "14:00:00" });
  check("log escaped", p.el("log").innerHTML.includes("&lt;i&gt;x&lt;/i&gt;"));
  check("log level class does not clash with .info", p.el("log").innerHTML.includes('class="lvl-warn"'));

  // Every stage Go reports has a text in both languages.
  const goSrc = ["queue.go", "progress.go", "ways.go", "mend.go"].map((f) => fs.readFileSync(path.join(__dirname, "..", f), "utf8")).join("\n");
  const stages = new Set();
  for (const line of goSrc.split("\n")) {
    const m = /(?:Stage\b[^=\n]*=[^"\n]*|Stage:\s*|setStage\(id, |way\{)"([^"]+)"/.exec(line);
    if (m) stages.add(m[1]);
  }
  const labels = /func postStepLabel[\s\S]*?\n}/.exec(goSrc)[0];
  for (const m of labels.matchAll(/return "([^"]+)"/g)) stages.add(m[1]);
  check("stages found in Go", stages.size > 15, [...stages]);
  for (const st of stages) check(`stage "${st}" has a text`, en.includes("st." + st));
  {
    const g = loadPage(backend(), "de-DE");
    await g.docListeners.DOMContentLoaded();
    check("stage in German", g.ui.jobRow(job({ stage: "joining picture and sound" })).includes("Bild und Ton zusammenfügen"));
    check("unknown stage as it is", g.ui.jobRow(job({ stage: "something new" })).includes("something new"));
  }

  // Log lines from Go with a key show in the page's language.
  for (const m of appGo.matchAll(/uiLogKey\("[a-z]+", "([^"]+)"/g)) check(`log text "${m[1]}" exists`, en.includes(m[1]));
  {
    const g = loadPage(backend({ SaveSettings: async () => {}, SetBrowserLinks: async () => {} }), "de-DE");
    await g.docListeners.DOMContentLoaded();
    g.events.log({ level: "info", text: "Link received: https://x.org/v", key: "log.received", vars: { url: "https://x.org/v" }, time: "14:00:00" });
    check("log line in German", g.el("log").innerHTML.includes("Link angekommen: https://x.org/v"), g.el("log").innerHTML);
    g.events.log({ level: "info", text: "Something new", key: "log.unknownKey", time: "14:00:01" });
    check("unknown key: the English text", g.el("log").innerHTML.includes("Something new"));
    g.ui.setLanguage("en");
    check("log follows a language switch", g.el("log").innerHTML.includes("Link received: https://x.org/v"));
    g.ui.init.settings.language = "auto";
    check("the newest line on top", g.el("log").innerHTML.indexOf("14:00:01") < g.el("log").innerHTML.indexOf("14:00:00"));
    let cleared = 0;
    g.ui.backend().ClearLog = async () => { cleared++; g.events.logcleared(); };
    const del = g.el("clear-log");
    await del.click();
    check("deleting the log asks first", cleared === 0 && del.textContent === "Really delete?");
    await del.click();
    check("the second click deletes it", cleared === 1 && g.el("log").innerHTML === "" && g.el("log-empty").hidden === false && del.hidden === true);
  }

  // Errors from Go: message and hint on separate lines, button back.
  {
    const q = loadPage(backend({ Probe: async () => { throw "yt-dlp does not know this site or this kind of link\nCheck the link."; } }));
    await q.docListeners.DOMContentLoaded();
    q.el("link").value = "https://x.org";
    await q.el("lookup").click();
    check("error message", q.el("error-msg").textContent === "yt-dlp does not know this site or this kind of link");
    check("error hint", q.el("error-hint").textContent === "Check the link.");
    check("info hidden after an error", q.el("info").hidden === true);
    check("button enabled after an error", q.el("lookup").disabled === false);
  }

  // The next link need not wait: while a site takes its time to answer for
  // one link, that one is added and another one looked up. The late answer
  // counts for nothing.
  {
    const answers = [], added = [];
    const q = loadPage(backend({
      Probe: (link) => new Promise((ok) => answers.push(() => ok({ probeId: link, url: link, title: "Film of " + link, heights: [], formats: [] }))),
      Add: async (link, o, title) => { added.push([link, title, o.formatId]); return { id: "j" + added.length, url: link, title, status: "waiting", stage: "waiting", files: [], added: "2026-11-07T19:00:0" + added.length + "Z" }; },
    }));
    await q.docListeners.DOMContentLoaded();
    q.el("link").value = "https://x.org/one";
    const first = q.el("lookup").click();
    check("one look at a time", q.el("lookup").disabled === true);
    await q.el("add").click();
    check("a link is added while it is looked up", added.length === 1 && q.el("link").value === "" && q.el("lookup").disabled === false);
    q.el("link").value = "https://x.org/two";
    const second = q.el("lookup").click();
    answers[1]();
    await second;
    answers[0]();
    await first;
    check("a late answer does not replace the newer one", q.el("info-title").textContent === "Film of https://x.org/two", q.el("info-title").textContent);
    q.ui.formatId = "137";
    q.el("link").value = "https://x.org/three";
    await q.el("add").click();
    check("a link of its own gets nothing from the video shown before", added[1].join("|") === "https://x.org/three||", added[1].join("|"));
    q.ui.init.settings.parallel = 2;
    for (const id of ["r1", "r2"]) q.events.job({ id, url: "https://x.org/" + id, title: id, status: "running", stage: "", files: [], added: "2026-11-07T18:00:00Z" });
    q.el("link").value = "https://x.org/four";
    await q.el("add").click();
    check("added, but waits: said", /2 (running|laufenden)/.test(q.el("add-status").textContent), q.el("add-status").textContent);
  }

  // Settings: the browser extension is turned on through Go.
  {
    const calls = [];
    const x = loadPage(backend({ SaveSettings: async () => {}, SetBrowserExtension: async (on) => { calls.push(on); } }));
    await x.docListeners.DOMContentLoaded();
    x.ui.openSettings();
    await new Promise((r) => setImmediate(r));
    check("extension switch off at first", x.el("set-browser-ext").checked === false);
    x.el("set-browser-ext").checked = true;
    await x.el("set-browser-ext").fire("change");
    check("extension switch calls Go at once, and only it", JSON.stringify(calls) === "[true]" && x.el("set-says").textContent === "Saved", calls);
  }

  // Every change in the settings counts at once and leaves the rest alone.
  {
    const saved = [];
    let refuse = "";
    const b = backend({ SaveSettings: async (v) => { if (refuse) throw refuse; saved.push(v); } });
    const x = loadPage(b, "de-DE");
    await x.docListeners.DOMContentLoaded();
    x.ui.openSettings();
    check("settings: one page at a time", x.el("page-downloads").hidden === false && x.el("page-log").hidden === true && x.el("set-heading").textContent === "Downloads");
    check("settings: what is not for this page is not there", x.el("cat-phone").hidden === true && x.el("cat-account").hidden === true);
    await Promise.all([x.el("set-more").click(), x.el("set-more").click()]);
    check("settings: two quick changes are both kept", saved.length === 2 && saved[1].parallel === 4 && saved[1].checkUpdates === true && saved[1].defaults.quality === "best", saved.map((s) => s.parallel));
    x.el("set-check-updates").checked = false;
    await x.el("set-check-updates").fire("change");
    check("settings: the switch keeps the number", saved[2].checkUpdates === false && saved[2].parallel === 4);
    x.el("quality").value = "720";
    x.ui.info = { title: "x" }; x.ui.formatId = "137";
    await x.el("opt-keep").click();
    check("options: the usual ones are kept, without the format of one video", saved[3].defaults.quality === "720" && saved[3].defaults.formatId === "" && x.el("opt-says").textContent !== "");
    x.ui.info = null; x.ui.formatId = "";
    check("settings: say the usual options", x.el("set-defaults").textContent.startsWith("720p"), x.el("set-defaults").textContent);
    refuse = "The link for the top bar is not a web address\nFor example https://server.example.org";
    x.el("set-link-to").value = "nonsense";
    await x.el("set-link-to").fire("change");
    check("settings: an error is said, what was typed stays", x.el("set-error").hidden === false && x.el("set-link-to").value === "nonsense" && !x.ui.init.settings.linkTo);
    refuse = "";
    x.el("set-language").value = "en";
    await x.el("set-language").fire("change");
    check("settings: another language at once", x.t("menu") === "Menu" && x.ui.init.settings.language === "en" && x.el("set-parallel").value === 4);
    await x.el("open-history").click();
    check("the log has its button", x.el("page-log").hidden === false && x.ui.page === "log");

    // Look for updates: says that it looks, and how it ended.
    b.CheckUpdates = async () => { b.calls.push(["CheckUpdates"]); };
    await x.el("check-updates").click();
    check("updates: it says that it looks", x.el("check-updates").disabled === true && x.el("upd-says").textContent === "Checking ...");
    x.events.log({ level: "ok", key: "log.ready", text: "", time: "10:00:00" });
    check("updates: up to date", x.el("check-updates").disabled === false && x.el("upd-says").textContent === "Everything is up to date.");
    x.events.update({ version: "9.9.9", can: true, busy: false, percent: 0 });
    check("updates: a newer one with its button", x.el("upd-now").hidden === false && x.el("upd-says").textContent.includes("9.9.9"));
  }

  // The preview is there before anything is looked up.
  {
    let asked = 0;
    const v = loadPage(backend({ Preview: async () => { asked++; return "D:\\Videos\\%(title)s.%(ext)s"; } }));
    await v.docListeners.DOMContentLoaded();
    await v.runTimers();
    check("preview on start", asked === 1 && v.el("preview").textContent.includes("%(title)s"));
    check("no own name without a looked-up video", v.el("opt-own-name").hidden === true);
  }
  check("baseName", p.baseName("D:\\V\\sub/Holiday [abc].mp4") === "Holiday [abc]" && p.baseName("noext") === "noext");

  // Audio only shows the audio fields and hides the container.
  p.el("quality").value = "audio";
  p.ui.updateVisibility();
  check("audio fields", p.el("opt-audio-format").hidden === false && p.el("opt-container").hidden === true);

  // German.
  {
    const g = loadPage(backend(), "de-DE");
    await g.docListeners.DOMContentLoaded();
    check("German texts", g.el("quality").innerHTML.includes("Nur Ton"));
  }

  // Choices from Go have texts: "when all are done" comes
  // from the list in afterall.go.
  {
    const goList = (file, name) => {
      const src = fs.readFileSync(path.join(__dirname, "..", file), "utf8");
      const m = new RegExp(name + "\\s*=\\s*\\[\\]string\\{([^}]*)\\}").exec(src);
      return m ? [...m[1].matchAll(/"([^"]+)"/g)].map((x) => x[1]) : [];
    };
    const after = goList("afterall.go", "afterAllChoices");
    check("after-all choices found in Go", after.length === 5, after);
    for (const v of after) check(`text "after.${v}" exists`, en.includes("after." + v));
    for (const v of after.filter((x) => x !== "none")) check(`text "after.count.${v}" exists`, en.includes("after.count." + v));
  }

  // Pause and continue: the buttons per state, the calls, the counts.
  {
    const b2 = backend();
    const x = loadPage(b2, "de-DE");
    await x.docListeners.DOMContentLoaded();
    const r2 = (j) => x.ui.jobRow(job(j));
    check("running: pause and stop", r2({}).includes('data-action="pause"') && r2({}).includes('data-action="cancel"'));
    check("waiting: pause", r2({ status: "waiting" }).includes('data-action="pause"'));
    const paused = r2({ status: "paused", percent: 63 });
    check("paused: continue, stop, remove, keeps its percent", paused.includes('data-action="resume"') && paused.includes('data-action="cancel"') &&
      paused.includes('data-action="remove"') && paused.includes(">63%<") && paused.includes("Pausiert"), paused);
    await x.ui.onJobsClick({ target: target({ action: "pause", id: "j1" }) });
    await x.ui.onJobsClick({ target: target({ action: "resume", id: "j1" }) });
    check("pause and continue call Go", b2.calls.some((c) => c[0] === "Pause" && c[1] === "j1") && b2.calls.some((c) => c[0] === "Resume" && c[1] === "j1"));
    await x.el("pause-all").click();
    await x.el("resume-all").click();
    check("pause all and continue all call Go", b2.calls.some((c) => c[0] === "PauseAll") && b2.calls.some((c) => c[0] === "ResumeAll"));
    x.events.job(job({ id: "p1", status: "paused" }));
    x.events.job(job({ id: "p2", status: "running" }));
check("counts with paused", x.el("tabs").innerHTML.includes('Lädt <span class="num">1<') && x.el("tabs").innerHTML.includes('Wartet <span class="num">1<'), x.el("tabs").innerHTML);
    check("stage continuing in German", x.ui.jobRow(job({ stage: "continuing" })).includes("macht weiter"));

    // Tidy names: in the form and in what goes to Go; a change asks for a new preview.
    check("tidy names checked from the defaults", x.el("clean-names").checked === true && x.ui.options().cleanNames === true);
    x.el("clean-names").checked = false;
    check("tidy names off goes to Go", x.ui.options().cleanNames === false);
    check("tidy names change updates the preview", (x.el("clean-names").listeners.change || []).length === 1);

    // Tray words in the page's language.
    const tray = b2.calls.find((c) => c[0] === "SetTrayTexts");
    check("tray texts sent in German", tray && tray[1].quit === "Beenden" && tray[1].running.includes("{n}"), tray);

    // Speed slider: Go's numbers shown; moving it calls Go while moving and at the end.
    check("speed slider from Go", x.el("speed").value === 100 && x.el("speed-pct").textContent === "100 %", x.el("speed").value);
    x.el("speed").value = "40";
    await x.el("speed").fire("input");
    check("moving shows the new value at once", x.el("speed-pct").textContent === "40 %");
    x.events.speed({ percent: 100, rate: 2097152, limit: 0, peak: 0, active: true });
    check("Go's number does not jump the moving slider back", x.el("speed").value === "40");
    await x.runTimers();
    check("moving calls Go", b2.calls.some((c) => c[0] === "SetSpeed" && c[1] === 40));
    x.el("speed").value = "25";
    await x.el("speed").fire("change");
    check("letting go calls Go", b2.calls.some((c) => c[0] === "SetSpeed" && c[1] === 25));
    check("limit and 100 % shown", x.el("speed-info").textContent.includes("Grenze 25 MB/s") && x.el("speed-info").textContent.includes("100 % = 100 MB/s"), x.el("speed-info").textContent);
    x.events.speed({ percent: 50, rate: 0, limit: 0, peak: 0, active: true });
    check("not measured yet is said", x.el("speed-info").textContent.includes("gemessen"));
    x.events.speed({ percent: 50, rate: 0, limit: 0, peak: 0, active: false });
    check("slider off without the relay", x.el("speed").disabled === true);

    // When all are done: choice, waiting hint, countdown, cancel.
    check("after-all menu filled", x.el("after-all").innerHTML.includes("PC herunterfahren"));
    x.el("after-all").value = "shutdown";
    await x.el("after-all").fire("change");
    check("choice goes to Go", b2.calls.some((c) => c[0] === "SetAfterAll" && c[1] === "shutdown"));
    check("waiting hint shown", x.el("after-waiting").hidden === false);
    x.events.afterall({ action: "shutdown", seconds: 3, waiting: false });
    check("countdown shown", x.el("after-banner").hidden === false && x.el("after-text").textContent.includes("fährt in 3 s herunter"), x.el("after-text").textContent);
    await x.runTimers();
    check("countdown counts down", x.el("after-text").textContent.includes("in 0 s"), x.el("after-text").textContent);
    await x.el("after-abort").click();
    check("cancel calls Go and hides the banner", b2.calls.some((c) => c[0] === "AbortAfterAll") && x.el("after-banner").hidden === true && x.el("after-all").value === "none");
  }

  // Repair videos: what is ticked by itself, what is shown, what goes to Go.
  {
    const film = (id, state, findings, over) => Object.assign({ id, path: "D:\\V\\" + id + ".mp4", name: id + "<b>.mp4", size: 1048576, state, findings, percent: 0, result: "", error: "" }, over);
    const list = [film("order", "faulty", [{ fault: "order", sure: true }]), film("maybe", "faulty", [{ fault: "speed", sure: false, from: 30, to: 23.976 }]),
      film("late", "faulty", [{ fault: "index", sure: true, slight: true }]), film("twice", "faulty", [{ fault: "doubled", sure: true, convert: true, cycle: 5 }]),
      film("gone", "faulty", [{ fault: "missing", sure: false, hopeless: true }]), film("good", "sound", []), film("junk", "unreadable", [])];
    const r = backend({ RepairAdd: async (paths) => { r.calls.push(["RepairAdd", paths]); return list; } });
    const x = loadPage(r, "de-DE");
    await x.docListeners.DOMContentLoaded();
    await x.el("open-repair").click();
    check("repair opens", x.el("repair").open === true && x.el("rp-start").disabled === true);
    const asked = x.el("rp-files").click();
    await new Promise((f) => setImmediate(f));
    check("repair: the picker shows videos", x.el("picker").open === true && x.el("pk-list").innerHTML.includes("x.mp4") && x.el("pk-files").disabled === true);
    x.el("pk-list").found = [{ value: "/home/me/x.mp4" }];
    await x.el("pk-list").fire("change");
    check("repair: the picker counts", x.el("pk-files").textContent === "1 ausgewählte nehmen" && x.el("pk-files").disabled === false);
    await x.el("pk-files").click();
    await asked;
    check("repair: the chosen videos go to Go", JSON.stringify(r.calls.find((c) => c[0] === "RepairAdd")) === JSON.stringify(["RepairAdd", ["/home/me/x.mp4"]]));
    const html2 = x.el("rp-list").innerHTML;
    const row = (id) => html2.split("<li").find((l) => l.includes(`data-id="${id}"`)) || "";
    check("repair: names are text", html2.includes("order&lt;b&gt;.mp4") && !html2.includes("order<b>"));
    check("repair: only a proved fault is ticked", row("order").includes(" checked") && !row("maybe").includes(" checked") && !row("late").includes(" checked"), html2);
    check("repair: what cannot be repaired has no tick", !row("twice").includes("checkbox") && !row("gone").includes("checkbox") && !row("good").includes("checkbox") && !row("junk").includes("checkbox"));
    check("repair: faults in words", row("order").includes("falscher Reihenfolge") && row("maybe").includes("vermutlich") && row("maybe").includes("30 statt 23,976") && row("twice").includes("Jedes 5. Bild"), row("maybe"));
    check("repair: only what can be repaired says so", row("order").includes("ohne Verlust") && !row("twice").includes("ohne Verlust") && !html2.includes("rp."), row("twice"));
    check("repair: counts", x.el("rp-counts").textContent === "7 Videos, 5 mit Fehler", x.el("rp-counts").textContent);
    check("repair: button says how many", x.el("rp-start").textContent === "1 reparieren" && x.el("rp-start").disabled === false, x.el("rp-start").textContent);
    const tick = target({ id: "maybe" });
    tick.type = "checkbox"; tick.checked = true;
    await x.el("rp-list").fire("change", { target: tick });
    await x.el("rp-start").click();
    check("repair: the ticked ones go to Go", JSON.stringify(r.calls.find((c) => c[0] === "RepairStart")) === JSON.stringify(["RepairStart", ["order", "maybe"], "repariert"]), r.calls);
    x.ui.repairShow(list);
    x.events.repair(film("order", "repairing", list[0].findings, { percent: 40 }));
    check("repair: progress shown, stop offered", x.el("rp-order").outerHTML.includes("40 %") && x.el("rp-stop").hidden === false);
    x.events.repair(film("order", "done", list[0].findings, { percent: 100, result: "order (repariert).mp4" }));
    check("repair: the new name shown", x.el("rp-order").outerHTML.includes("repariert: order (repariert).mp4") && x.el("rp-stop").hidden === true);
    x.events.repair(film("fast", "sound", [], { rev: 9 }));
    x.ui.repairShow([film("fast", "looking", [], { rev: 8 })]);
    check("repair: an event before the answer is not lost", x.el("rp-list").innerHTML.includes("in Ordnung") && x.el("rp-stop").hidden === true);
    const goStates = [...fs.readFileSync(path.join(__dirname, "..", "repairs.go"), "utf8").matchAll(/^\trepair[A-Z]\w+ += "([a-z]+)"/gm)].map((m) => m[1]);
    check("repair states found in Go", goStates.length === 11, goStates);
    for (const st of goStates) check(`text "rp.st.${st}" exists`, en.includes("rp.st." + st));
    const goFaults = [...fs.readFileSync(path.join(__dirname, "..", "repair", "repair.go"), "utf8").matchAll(/^\t[A-Z]\w+ Fault = "([a-z]+)"/gm)].map((m) => m[1]);
    check("faults found in Go", goFaults.length === 9, goFaults);
    for (const f of goFaults) check(`text "rp.f.${f}" exists`, en.includes("rp.f." + f));
  }

  // Links dropped on the window: one is looked up, several are added, none is said.
  {
    const b3 = backend();
    const d = loadPage(b3);
    await d.docListeners.DOMContentLoaded();
    const dt = (data, files) => ({ getData: (type) => data[type] || "", files: files || [] });
    let prevented = 0;
    await d.docListeners.dragover({ preventDefault: () => prevented++, dataTransfer: {} });
    check("dragover is taken by the page", prevented === 1);
    await d.docListeners.drop({ preventDefault: () => prevented++, dataTransfer: dt({ "text/uri-list": "https://example.org/one" }) });
    check("one dropped link is looked up", prevented === 2 && d.el("link").value === "https://example.org/one" && b3.calls.some((c) => c[0] === "Probe" && c[1] === "https://example.org/one"));
    await d.ui.onDrop(dt({ "text/plain": "see https://a.org/1 and https://b.org/2, also https://a.org/1" }));
    check("several dropped links are shown first, once each", d.el("links").open && d.ui.links.map((l) => l.link).join() === "https://a.org/1,https://b.org/2" && !b3.calls.some((c) => c[0].startsWith("Add")), d.ui.links);
    await d.el("ll-go").click();
    check("then added in one go", JSON.stringify(b3.calls.filter((c) => c[0] === "AddList")) === JSON.stringify([["AddList", ["https://a.org/1", "https://b.org/2"]]]));
    check("added count shown", d.el("add-status").textContent === "Links added: 2" && d.el("links").open === false);
    await d.ui.onDrop(dt({}, [{ name: "Shortcut.url", size: 60, text: async () => "[InternetShortcut]\nURL=https://c.org/3\n" }]));
    check("an Internet shortcut file works", d.el("link").value === "https://c.org/3");
    await d.ui.onDrop(dt({ "text/plain": "no link here" }));
    check("nothing to take is said", d.el("error").hidden === false && d.el("error-msg").textContent.includes("no link"));
    check("linksIn trims punctuation", JSON.stringify(d.linksIn("(https://x.org/v).")) === JSON.stringify(["https://x.org/v"]));
  }

  // The list: what a done download shows, the buttons of each state, the
  // search, and the note about a newer version.
  {
    const b4 = backend({ Known: async (link) => (link.endsWith("/twice") ? "waiting" : link.endsWith("/had") ? "done" : "") });
    const q = loadPage(b4);
    await q.docListeners.DOMContentLoaded();
    const html = () => q.el("jobs").innerHTML;
    const click = (dataset) => q.el("jobs").fire("click", { target: target(dataset) });

    q.events.job(job({ id: "d1", status: "done", stage: "done", percent: 100, title: "Holiday", files: ["D:\\V\\Holiday.mp4"],
      size: 1.5 * 1024 * 1024, elapsed: 192, ended: "2026-11-14T16:40:00Z" }));
    check("a done download shows its size and how long it took", html().includes("1.5 MB") && html().includes("in 3:12"), html());
    check("a done download shows when it ended", q.formatWhen("2026-11-14T16:40:00Z") !== "" && html().includes(q.esc(q.formatWhen("2026-11-14T16:40:00Z"))));
    check("no date gives no text", q.formatWhen("0001-01-01T00:00:00Z") === "" && q.formatWhen("") === "" && q.formatWhen("nonsense") === "");
    check("a done download can be played and shown", html().includes('data-action="open"') && html().includes('data-action="show"'));
    await click({ action: "open", id: "d1", index: "0" });
    check("Play asks Go for the file of the job", JSON.stringify(b4.calls.find((c) => c[0] === "OpenFile")) === JSON.stringify(["OpenFile", "d1", 0]));
    check("the site copies the link", html().includes('data-action="copy-link"') && html().includes(">youtube.com<"));
    const hostButton = target({ action: "copy-link", id: "d1" });
    hostButton.textContent = "youtube.com";
    await q.el("jobs").fire("click", { target: hostButton });
    check("copying the link is said on the button", q.copied[0] === "https://www.youtube.com/watch?v=abc" && hostButton.textContent === "Copied");
    await q.runTimers();
    check("the button gets its text back", hostButton.textContent === "youtube.com");

    // A playlist of which one video failed: done, the files listed, the reason shown.
    q.events.job(job({ id: "pl", status: "done", stage: "done, but not every video", percent: 100, title: "My list", added: "2026-11-07T15:00:00Z",
      files: ["D:\\V\\One <1>.mp4", "D:\\V\\Two.mp4"], skipped: 1, size: 4096,
      error: "The site only shows this video to logged-in users\nLog in to the site.", details: ["Error: [x] b: Private video"] }));
    check("a playlist with a failed video says how many are missing", html().includes("1 not downloaded") && html().includes("2 files"), html());
    check("its reason is shown", html().includes("only shows this video to logged-in users"));
    check("its files are listed, names as text", html().includes('data-index="1"') && html().includes("One &lt;1&gt;.mp4") && !html().includes("One <1>"));
    check("a playlist has no single Play button", (html().match(/data-action="open" data-id="pl"/g) || []).length === 2);
    check("its details can be copied", html().includes('data-action="copy-details" data-id="pl"'));

    // Failed: try again and copy details; waiting: next.
    q.events.job(job({ id: "f1", status: "failed", stage: "failed", title: "Broken", url: "https://vimeo.com/1", added: "2026-11-07T16:00:00Z", error: "The site refused the download\nTry later." }));
    check("a failed download offers its details for a report", html().includes('data-action="copy-details" data-id="f1"'));
    await click({ action: "copy-details", id: "f1" });
    check("Copy details asks Go", b4.calls.some((c) => c[0] === "JobReport" && c[1] === "f1") && q.copied.includes("report of f1"));
    check("the failed ones can be tried again together", q.el("retry-failed").hidden === false);
    await q.el("retry-failed").click();
    check("Try failed again asks Go", b4.calls.some((c) => c[0] === "RetryFailed"));
    q.events.job(job({ id: "w1", status: "waiting", stage: "waiting", percent: 0, title: "Later", added: "2026-11-07T17:00:00Z" }));
    check("a waiting download can go next", html().includes('data-action="next" data-id="w1"'));
    await click({ action: "next", id: "w1" });
    check("Next asks Go", b4.calls.some((c) => c[0] === "StartNext" && c[1] === "w1"));
    q.events.job(job({ id: "w1", status: "waiting", stage: "next", next: true, percent: 0, title: "Later", added: "2026-11-07T17:00:00Z" }));
    check("the one that is next says so and has no Next button", html().includes("next in line") && !html().includes('data-action="next" data-id="w1"'), html());
    q.events.job(job({ id: "w2", status: "waiting", stage: "site not reached, trying again soon", percent: 30, title: "Flaky", added: "2026-11-07T18:00:00Z" }));
    check("a download that tries again says why it waits", html().includes("site not reached, trying again soon"));
    q.events.job(job({ id: "f1", status: "done", stage: "done", percent: 100, title: "Broken", url: "https://vimeo.com/1", added: "2026-11-07T16:00:00Z", files: [] }));
    check("no failed download: the button goes", q.el("retry-failed").hidden === true);

    // Search: by title, site, state and file name; hidden rows stay hidden on updates.
    const search = async (text) => { q.el("jobs-search").value = text; await q.el("jobs-search").fire("input"); };
    await search("  HOLI ");
    check("search by title", html().includes('id="job-d1"') && !html().includes('id="job-pl"') && !html().includes('id="job-w1"'));
    q.events.job(job({ id: "w2", status: "running", stage: "downloading", percent: 55, title: "Flaky", added: "2026-11-07T18:00:00Z" }));
    check("an update of a hidden download does not bring it back", !html().includes('id="job-w2"'));
    check("the counts still know it", /Loading <span class="num">1</.test(q.el("tabs").innerHTML));
    await search("vimeo");
    check("search by site", html().includes('id="job-f1"') && !html().includes('id="job-d1"'));
    await search("two.mp4");
    check("search by file name", html().includes('id="job-pl"') && !html().includes('id="job-d1"'));
    await search("no such thing");
    check("nothing found is said", html() === "" && q.el("jobs-nomatch").hidden === false && q.el("jobs-empty").hidden === true);
    q.events.job(job({ id: "n1", status: "waiting", stage: "waiting", percent: 0, title: "No such thing at all", added: "2026-11-07T19:00:00Z" }));
    check("a new download that fits the search appears", html().includes('id="job-n1"') && q.el("jobs-nomatch").hidden === true);
    await search("");
    check("an empty search shows all", ["d1", "pl", "f1", "w1", "w2", "n1"].every((id) => html().includes(`id="job-${id}"`)));

    // A link that is in the list already: said once, added with the second click.
    const addsOf = () => b4.calls.filter((c) => c[0] === "Add").length;
    q.el("link").value = "https://example.org/twice";
    await q.el("add").click();
    check("a link that is in the list is not added at once", addsOf() === 0 && q.el("add-status").textContent.includes("already in the list"), q.el("add-status").textContent);
    check("the link stays in the field", q.el("link").value === "https://example.org/twice" && q.el("add").disabled === false);
    await q.el("add").click();
    check("the second click adds it", addsOf() === 1);
    q.el("link").value = "https://example.org/had";
    await q.el("add").click();
    check("a link that was downloaded is named as such", addsOf() === 1 && q.el("add-status").textContent.includes("already downloaded"));
    q.el("link").value = "https://example.org/new";
    await q.el("add").click();
    check("a new link is added at once", addsOf() === 2);

    // A newer version: a note at the top, in the page's language.
    check("no newer version: no note", q.el("update-banner").hidden === true);
    b4.InstallUpdate = async () => { b4.calls.push(["InstallUpdate"]); };
    const newer = (x) => Object.assign({ version: "1.3.0", can: true, busy: false, percent: 0 }, x);
    q.events.update(newer());
    check("a newer version is named", q.el("update-banner").hidden === false && q.el("update-text").textContent === "Version 1.3.0 is available");
    await q.el("update-now").click();
    check("a click installs it", b4.calls.some((c) => c[0] === "InstallUpdate") && !q.opened.length);
    q.events.update(newer({ busy: true, percent: 40 }));
    check("the download is shown, without the button", q.el("update-now").hidden === true && q.el("update-text").textContent.includes("40 %"));
    q.events.update(newer({ can: false }));
    await q.el("update-now").click();
    check("where it cannot be installed the button leads to the release", (q.opened.pop() || "").endsWith("/releases/tag/v1.3.0"));
    await q.el("update-notes").click();
    check("what is new: the release page", (q.opened[0] || "").endsWith("/releases/tag/v1.3.0"));
    q.ui.setLanguage("de");
    check("the note follows the language", q.el("update-text").textContent === "Version 1.3.0 ist da");
    const tray = b4.calls.filter((c) => c[0] === "SetTrayTexts").pop()[1];
    check("the tray gets the words for its news", tray.allDoneTitle === "Alle Downloads sind fertig" && tray.allDoneBad.includes("{f}") && tray.failedText === "{t}");
  }

  // Ctrl+V anywhere in the window: like a dropped link. Typing elsewhere stays typing.
  {
    const b5 = backend();
    const v = loadPage(b5, "en-US", { clipboard: "see https://example.org/v" });
    await v.docListeners.DOMContentLoaded();
    const clip = (text) => ({ getData: (type) => (type === "text/plain" ? text : "") });
    let prevented = 0;
    const paste = (text, targetEl) => v.docListeners.paste({ target: targetEl || { tagName: "BODY" }, clipboardData: clip(text), preventDefault: () => prevented++ });
    await paste("https://example.org/pasted");
    check("a pasted link is looked up", prevented === 1 && v.el("link").value === "https://example.org/pasted" && b5.calls.some((c) => c[0] === "Probe" && c[1] === "https://example.org/pasted"));
    await paste("https://a.org/1\nhttps://b.org/2");
    check("several pasted links are shown as a list", v.el("links").open && v.ui.links.length === 2);
    await paste("https://a.org/1/\nhttps://c.org/3");
    check("pasting into the open list adds to it", v.ui.links.length === 4 && v.el("link").value === "https://example.org/pasted", v.ui.links);
    v.el("links").close();
    prevented = 2;
    const before = b5.calls.length;
    await paste("just words");
    check("pasted text without a link is left alone", prevented === 2 && b5.calls.length === before && v.el("error").hidden !== false);
    await paste("https://example.org/name", { tagName: "INPUT", id: "own-name" });
    check("pasting into another field stays typing", prevented === 2 && b5.calls.length === before);
    await paste("https://example.org/field", { tagName: "INPUT", id: "link" });
    check("pasting into the link field looks the link up", prevented === 3 && b5.calls.some((c) => c[0] === "Probe" && c[1] === "https://example.org/field"));
    v.el("settings").open = true;
    const n = b5.calls.length;
    await paste("https://example.org/dialog");
    check("no paste behind the settings dialog", b5.calls.length === n);
    v.el("settings").open = false;
    await v.el("paste").click();
    check("the Paste button looks the link up too", b5.calls.some((c) => c[0] === "Probe" && c[1] === "https://example.org/v"));
  }

  // A link that got into the field in any way is looked up without a key.
  {
    const b = backend(), v = loadPage(b);
    await v.docListeners.DOMContentLoaded();
    await v.runTimers();
    const probes = () => b.calls.filter((c) => c[0] === "Probe").map((c) => c[1]).join();
    const type = (text) => { v.el("link").value = text; return v.el("link").fire("input"); };
    for (const s of ["h", "https://", "https://exam", "https://example."]) await type(s);
    await v.runTimers();
    check("half a link is not looked up", probes() === "");
    await type("https://example.org/a");
    await type("https://example.org/ab");
    await v.runTimers();
    check("a link in the field is looked up by itself, only the last one", probes() === "https://example.org/ab", probes());
    check("what was found opens the options", v.el("options-box").hidden === false);
    await type("https://example.org/ab");
    await v.runTimers();
    check("the same link is not looked up again", probes() === "https://example.org/ab");
    await v.el("add").click();
    check("after Download the options fold again", v.el("options-box").hidden === true && v.el("link").value === "");
    await type("https://example.org/quick");
    await v.el("add").click();
    await v.runTimers();
    check("Download right away: no look afterwards", probes() === "https://example.org/ab" && b.calls.filter((c) => c[0] === "Add").length === 2);
  }

  // The list of links: what is there already has no tick, all take the standard.
  {
    const b = backend({ AddList: async (links) => { b.calls.push(["AddList", links]); return { added: 1, failed: 1, error: "The link is too long\nPaste a link that starts with http:// or https://." }; } });
    const v = loadPage(b, "en-US", { clipboard: "https://a.org/one.mp4 https://b.org/watch?v=2\nhttps://c.org" });
    await v.docListeners.DOMContentLoaded();
    v.ui.upsertJob(job({ id: "d", url: "https://a.org/one.mp4", status: "done" }));
    v.ui.upsertJob(job({ id: "f", url: "https://c.org/", status: "failed" }));
    await v.el("open-links").click();
    check("links: empty at first", v.el("links").open && v.el("ll-text").hidden === false && v.el("ll-go").disabled === true);
    check("links: say the standard", v.el("ll-usual").textContent === "With your standard: " + v.ui.optionWords(defaults) + ", VideoCatcher", v.el("ll-usual").textContent);
    await v.el("ll-paste").click();
    check("links: one that was loaded has no tick, a failed one has", v.ui.links.map((l) => l.on).join() === "false,true,true", v.ui.links);
    const rows = v.el("ll-list").innerHTML;
    check("links: names that tell them apart", ["<b>one.mp4</b>", "<b>watch?v=2</b>", "<b>c.org</b>", "Downloaded already, a.org"].every((s) => rows.includes(s)), rows);
    check("links: the button counts", v.el("ll-go-text").textContent === "Download 2 links" && v.el("ll-go").disabled === false);
    await v.el("ll-list").fire("change", { target: { checked: false, dataset: { at: "2" } } });
    check("links: a tick taken away", v.el("ll-go-text").textContent === "Download 1 link");
    await v.el("ll-go").click();
    check("links: only the ticked ones are sent", JSON.stringify(b.calls.filter((c) => c[0] === "AddList")) === '[["AddList",["https://b.org/watch?v=2"]]]');
    check("links: what failed is said", v.el("error").hidden === false && v.el("error-msg").textContent === "Not added: 1" && v.el("error-hint").textContent.includes("too long"), v.el("error-msg").textContent);
    v.ui.openLinks(v.linksIn(Array.from({ length: 300 }, (_, i) => "https://x.org/" + i).join("\n")));
    check("links: too many are said", v.ui.links.length === 200 && v.el("ll-says").textContent.includes("200"));
    v.ui.openLinks(['https://x.org/<img src=x>"', "https://x.org/%zz"]);
    check("links: names are text, never markup", !v.el("ll-list").innerHTML.includes("<img") && v.el("ll-list").innerHTML.includes("%zz"));
    await v.el("links").close();
    v.el("ll-file").files = [{ size: 40, text: async () => "https://f.org/1\r\nhttps://f.org/2\r\n" }];
    await v.el("open-links").click();
    await v.el("ll-file").fire("change");
    check("links: from a text file", v.ui.links.map((l) => l.link).join() === "https://f.org/1,https://f.org/2");
  }

  // Clear up, right beside what is finished.
  {
    const b = backend(), v = loadPage(b);
    await v.docListeners.DOMContentLoaded();
    for (const [id, status] of [["r", "running"], ["d", "done"], ["f", "failed"]]) v.ui.upsertJob(job({ id, status }));
    v.ui.renderJobs();
    const heads = v.el("jobs").innerHTML.match(/<li class="group">.*?<\/li>/g);
    check("tidy: only beside what is finished", heads.length === 2 && !heads[0].includes("tidy") && heads[1].includes('data-action="tidy"'), heads);
    v.ui.tab = "done";
    await v.el("jobs").fire("click", { target: target({ action: "tidy" }) });
    check("tidy: in a tab only what is shown", JSON.stringify(b.calls.filter((c) => c[0] === "Remove")) === '[["Remove","d"]]' && v.ui.jobs.has("f") && v.ui.jobs.has("r"));
    v.ui.tab = "all";
    await v.el("jobs").fire("click", { target: target({ action: "tidy" }) });
    check("tidy: all that is finished", v.ui.jobs.size === 0); // ClearFinished of the test gives an empty list
  }

  // A live stream has no end: no percent, no pause, and stopping keeps it.
  // Parts that are missing get a word, although the download is done.
  {
    const w = loadPage(backend());
    await w.docListeners.DOMContentLoaded();
    const live = w.ui.jobRow(job({ status: "running", live: true, stage: "recording the live stream", done: 5 * 1024 * 1024, total: 0, percent: 0 }));
    check("live: how much is recorded, no percent", live.includes(">live<") && live.includes("5.0 MB"), live);
    check("live: stop saves, no pause", live.includes("Stop and save") && !live.includes('data-action="pause"'), live);
    const gaps = w.ui.jobRow(job({ status: "done", stage: "done, with gaps", missing: 2, percent: 100, files: ["C:\\\\a.mp4"], error: "Some parts are missing\nThe rest is there." }));
    check("gaps: said, and the file is there", gaps.includes("Some parts are missing") && gaps.includes('data-action="open"'), gaps);
    w.ui.setLanguage("de");
    check("live in German", w.ui.jobRow(job({ status: "running", live: true, stage: "recording the live stream" })).includes("Beenden und speichern"));
  }

  // A video whose name the folder has already: which file, and three answers.
  {
    const b = backend();
    b.AnswerThere = async (id, answer) => { b.calls.push(["AnswerThere", id, answer]); };
    const x = loadPage(b, "de-DE");
    await x.docListeners.DOMContentLoaded();
    const asks = job({ id: "t1", status: "confirm", there: "/v/Film <1>.mp4", thereSize: 3 * 1048576 });
    const html = x.ui.jobRow(asks);
    check("there already: the file and its size", html.includes("Film &lt;1&gt;.mp4</b> · 3") && !html.includes('data-action="confirm"'), html);
    check("there already: three answers", ["leave", "replace", "both"].every((a) => html.includes('data-action="there-' + a + '"')) && html.includes("Vorhandene behalten"));
    const other = x.ui.jobRow(job({ id: "t2", status: "confirm", own: "/v/Film.mp4", there: "/v/Alt/Film.720p.mp4", thereSize: 1048576, thereLines: 720, ownLines: 1080 }));
    check("another version: which one, where, and what the new one has", other.includes("anderen Fassung: <b>Alt/Film.720p.mp4</b> · 720p · 1") && other.includes("Die neue hat 1080p.") && other.includes('data-action="there-replace"'), other);
    x.ui.upsertJob(asks);
    const press = (action) => x.ui.onJobsClick({ target: { closest: (s) => (s.includes("data-action") ? { dataset: { action, id: "t1" }, closest: () => null } : null) } });
    await press("there-both");
    await press("there-replace");
    check("there already: the row stays while it loads", x.ui.jobs.has("t1"));
    await press("there-leave");
    check("there already: the answers arrive", JSON.stringify(b.calls.filter((c) => c[0] === "AnswerThere").map((c) => c[2])) === '["keep","replace","leave"]' && !x.ui.jobs.has("t1"), b.calls);
  }

  // Choosing a folder: names are text, a new folder, cancel changes nothing.
  {
    const b6 = backend();
    let full = false;
    b6.SaveSettings = async (v) => { if (full) throw "The settings could not be saved\nThe disk is full."; b6.calls.push(["SaveSettings", v]); };
    const x = loadPage(b6);
    await x.docListeners.DOMContentLoaded();
    const wait = () => new Promise((f) => setImmediate(f));
    let asked = x.el("choose-folder").click();
    await wait();
    check("picker opens where the folder is", JSON.stringify(b6.calls.find((c) => c[0] === "Browse")) === JSON.stringify(["Browse", defaults.outputDir, false]));
    check("picker: names are text", x.el("pk-list").innerHTML.includes("A &lt;b&gt;") && !x.el("pk-list").innerHTML.includes("A <b>"));
    await x.el("pk-cancel").click();
    await asked;
    check("picker: cancel keeps the folder", x.el("folder").value === defaults.outputDir && x.el("picker").open === false);
    asked = x.el("choose-folder").click();
    await wait();
    x.el("pk-new").value = "Films";
    await x.el("pk-make").click();
    await x.el("pk-take").click();
    await asked;
    check("picker: the new folder is taken", x.el("folder").value === defaults.outputDir + "/Films", x.el("folder").value);
    const kept = b6.calls.filter((c) => c[0] === "SaveSettings");
    check("picker: the new folder is kept, the rest of the settings too", kept.length === 1 && kept[0][1].downloadDir === defaults.outputDir + "/Films" &&
      kept[0][1].parallel === x.ui.init.settings.parallel && kept[0][1].linkTo === x.ui.init.settings.linkTo && x.ui.init.settings.defaults.outputDir === defaults.outputDir + "/Films");
    // It could not be kept: the page does not show a folder that does not count.
    full = true;
    asked = x.el("choose-folder").click();
    await wait();
    x.el("pk-new").value = "Music";
    await x.el("pk-make").click();
    await x.el("pk-take").click();
    await asked;
    check("picker: a folder that is not kept is not shown", x.el("folder").value === defaults.outputDir + "/Films" && x.el("error").hidden === false, x.el("folder").value);
    x.ui.clearError();
    full = false;
    // Another page chose another one: this page follows.
    const first6 = b6.Initial;
    b6.Initial = async () => { const i = await first6(); return Object.assign(i, { settings: Object.assign({}, i.settings, { defaults: Object.assign({}, i.settings.defaults, { outputDir: "/other" }) }) }); };
    await x.ui.newSettings();
    check("a folder chosen on another page shows here", x.el("folder").value === "/other", x.el("folder").value);
  }

  // The page on a server's own desktop: the program runs as a service and
  // cannot open anything there, the browser can.
  {
    const b = backend();
    const first = b.Initial;
    b.Initial = async () => { const i = await first(); return Object.assign(i, { service: true, settings: Object.assign({}, i.settings, { linkTo: "https://vault.example.org/" }) }); };
    b.OldSettings = b.Autostart = async () => false;
    b.Logins = async () => [];
    b.SaveSettings = async (v) => { b.calls.push(["SaveSettings", v]); };
    const x = loadPage(b);
    await x.docListeners.DOMContentLoaded();
    check("service: no folder, no end of the program", ["open-folder", "open-log", "opt-autostart", "quit"].every((id) => x.el(id).hidden === true));
    check("service: it can be started again", x.el("restart").hidden !== true);
    check("service: the settings of the computer stay", x.el("local-settings").hidden === false && x.el("sign-out").hidden === true);
    check("service: a done video opens in the browser", x.ui.jobRow(job({ status: "done", files: ["/v/a.mp4"] })).includes('data-action="play-here"'));
    check("the way to the other program", x.el("link-to").hidden === false && x.el("link-to").href === "https://vault.example.org/" && x.el("link-host").textContent === "vault.example.org" && x.el("link-short").textContent === "vault");
    x.ui.openSettings();
    check("service: no choice of a browser", x.el("opt-browser").hidden === true);
    check("the link is in the settings", x.el("set-link-to").value === "https://vault.example.org/");
    x.el("set-link-to").value = "";
    await x.el("set-link-to").fire("change");
    check("an empty link takes it away", x.el("link-to").hidden === true && b.calls.some((c) => c[0] === "SaveSettings" && c[1].linkTo === ""));
    x.ui.renderLinkTo("javascript:alert(1)");
    check("only a web address becomes a link", x.el("link-to").hidden === true);
  }

  // The page on another device: save there, play there, delete after asking.
  {
    const b7 = backend();
    const first = b7.Initial;
    b7.Initial = async () => Object.assign(await first(), { remote: true, canWatch: false, space: { free: 1073741824, total: 107374182400 }, choices: Object.assign({}, choices, { afterAll: ["none"] }) });
    const x = loadPage(b7);
    await x.docListeners.DOMContentLoaded();
    check("remote: what only works at the computer is hidden", ["open-folder", "open-log", "local-settings", "quit", "after-box", "tb-show"].every((id) => x.el(id).hidden === true));
    check("remote: sign out and the bookmark are there", x.el("sign-out").hidden === false && x.el("tb-device").hidden === false);
    check("remote: free space", x.el("space").textContent === "1.0 GB of 100 GB free", x.el("space").textContent);
    check("remote: no words for a tray icon", !b7.calls.some((c) => c[0] === "SetTrayTexts"));
    const done1 = x.ui.jobRow(job({ status: "done", percent: 100, files: ["/v/a.mp4"] }));
    check("remote: a done video can be saved, played, deleted", ["to-device", "play-here", "delete-files"].every((a) => done1.includes(`data-action="${a}"`)) && !done1.includes('data-action="show"') && !done1.includes('data-action="open"'));
    check("remote: files of a list are saved one by one", x.ui.jobRow(job({ status: "done", files: ["/v/a.mp4", "/v/b.mp4"] })).includes('data-action="to-device" data-id="j1" data-index="1"'));
    x.events.job(job({ id: "r1", status: "done", files: ["/v/a.mp4"] }));
    const notice = (over) => Object.assign({ wrong: 25, since: 1798000000, last: 1798009999, places: 3, own: false, until: 1798010000 }, over);
    const tries = (n, second) => { x.ui.showTries(n, second); return x.el("tries-title").textContent + " " + x.el("tries-text").textContent; };
    check("tries: many", /25 .*3 connections.*2FA/.test(tries(notice(), false)) && !x.el("tries-banner").hidden && !x.el("tries-account").hidden);
    check("tries: many, with the second step", /need not do anything/.test(tries(notice({ places: 1 }), true)) && x.el("tries-account").hidden);
    check("tries: one's own", /your own connection/.test(tries(notice({ own: true }), false)) && x.el("tries-account").hidden);
    check("tries: the right password", /right password.*change the password/.test(tries(notice({ coded: 1798009999 }), true)) && !x.el("tries-account").hidden);
    check("tries: somebody came in", /signed in after many/.test(tries(notice({ in: 1798009999, coded: 1798009999 }), true)));
    x.ui.showTries(undefined);
    check("tries: nothing to say", x.el("tries-banner").hidden === true);
    await x.ui.onJobsClick({ target: target({ action: "play-here", id: "r1", index: "0" }) });
    check("remote: played on the page", x.el("play").open === true && x.el("play-video").src === "/file/abc/x.mp4?play");
    x.el("play-close").click();
    check("remote: closing the player lets go of the file", x.el("play").open === false && !x.el("play-video").src);
    const del = target({ action: "delete-files", id: "r1" });
    del.textContent = "Delete the file"; del.classList = { add() {}, remove() {} };
    await x.ui.onJobsClick({ target: del });
    check("remote: deleting asks first", !b7.calls.some((c) => c[0] === "DeleteFiles") && del.textContent === "Really delete?");
    await x.ui.onJobsClick({ target: del });
    check("remote: the second click deletes", b7.calls.some((c) => c[0] === "DeleteFiles" && c[1] === "r1") && !x.ui.jobs.has("r1"));
    x.ui.openSettings();
    await new Promise((f) => setImmediate(f));
    check("logins: shown as text", x.el("login-list").innerHTML.includes("exa&lt;mple.org"));
    const nothing = { preventDefault() {} };
    x.el("login-from").hidden = true;
    x.el("login-text").value = "sid=1";
    await x.ui.pasteLogins(nothing);
    check("logins: asked for the site", x.el("login-from").hidden === false && x.el("login-text").value === "sid=1");
    x.el("login-site").value = " example.org ";
    await x.ui.pasteLogins(nothing);
    check("logins: kept with the site", JSON.stringify(b7.calls.filter((c) => c[0] === "SaveLogins").pop()) === '["SaveLogins","sid=1","example.org"]' &&
      x.el("login-from").hidden === true && x.el("login-text").value === "" && x.el("login-list").innerHTML.includes("example.org"));
    await x.el("bookmark-copy").click();
    check("bookmark copied", (x.copied[0] || "").startsWith("javascript:"));
  }

  // Name, password and second step: what is shown where.
  {
    for (const [where, extra, want] of [["another device", { remote: true, server: true, serverUser: "Jo" }, [false, false, false, true]],
      ["the server itself", { server: true, serverUser: "Jo" }, [false, true, true, false]], ["a computer without a server", {}, [true, true, false, true]]]) {
      const b = backend();
      const first = b.Initial;
      b.Initial = async () => Object.assign(await first(), extra);
      b.NewServerPassword = async (...a) => { b.calls.push(["NewServerPassword", ...a]); };
      const x = loadPage(b);
      await x.docListeners.DOMContentLoaded();
      x.ui.openSettings();
      check(`account, ${where}: what is shown`, JSON.stringify(["password-box", "second-box", "pw-old-box", "pw-off-box"].map((id) => !!x.el(id).hidden)) === JSON.stringify(want));
      if (!extra.server || extra.remote) continue;
      check("account: the name is shown", x.el("pw-user").value === "Jo");
      x.el("pw-new").value = "a new password"; x.el("pw-again").value = "another password";
      await x.ui.changePassword({ preventDefault() {} });
      check("account: two different ones are not taken", !b.calls.some((c) => c[0] === "NewServerPassword") && x.el("pw-says").textContent.includes("not the same"));
      x.el("pw-again").value = "a new password"; x.el("pw-off").checked = true;
      await x.ui.changePassword({ preventDefault() {} });
      check("account: set at the server without the old one", b.calls.some((c) => JSON.stringify(c) === JSON.stringify(["NewServerPassword", "Jo", "a new password", true])) && x.el("pw-new").value === "");
    }
  }

  // The second step: the QR code and its text at once, the user's own in its
  // place if wanted, and both ways end with the number of the app.
  {
    const x = loadPage(backend());
    await x.docListeners.DOMContentLoaded();
    const asked = [];
    x.ui.askServer = async (_, what) => {
      asked.push(what);
      if (what.secret === "bad") return { ok: false, code: "badkey", why: "no key" };
      return { ok: true, on: false, secret: what.what === "own" && what.secret ? "MINE" : "MADE" + asked.length, link: "otpauth://x", picture: "<svg/>", codes: ["1"] };
    };
    const go = () => x.ui.nextSecond({ preventDefault() {} });
    const shown = (id) => !x.el(id).hidden;
    await x.ui.showSecond("off", {});
    check("second step: only the password at first", shown("second-password-box") && !shown("second-scan") && !shown("second-own-box") && !shown("second-back"));
    await go();
    check("second step: the QR code and its text at once", asked.at(-1).what === "begin" && shown("second-scan") && shown("second-code-box") && x.el("second-secret").textContent === "MADE 1" && x.el("second-own-open").textContent === x.t("second.own"));
    x.el("second-own-open").click();
    check("second step: a code of one's own can be given", shown("second-own-box") && !shown("second-scan") && !shown("second-code-box"));
    x.el("second-own").value = "bad";
    await go();
    check("second step: a wrong text is said, and what was typed stays", x.el("second-says").textContent === "no key" && x.el("second-own").value === "bad");
    x.el("second-back").click();
    check("second step: back to the one from before", shown("second-scan") && x.el("second-secret").textContent === "MADE 1");
    x.el("second-own-open").click();
    x.el("second-own").value = " my own ";
    await go();
    check("second step: the own one is taken, its number is asked for", asked.at(-1).secret === "my own" && asked.at(-1).was === "MADE1" && shown("second-scan") && shown("second-code-box") && x.el("second-text").textContent === x.t("second.text.taken") && x.el("second-secret").textContent === "MINE");
    await x.el("second-own-open").click();
    check("second step: a new one after all", asked.at(-1).what === "own" && asked.at(-1).was === "MINE" && !asked.at(-1).secret && x.el("second-text").textContent === x.t("second.text.scan"));
    x.ui.smallPicture = async (f) => "small " + f;
    x.el("second-own-file").files = ["photo"];
    await x.ui.pickOwn();
    check("second step: a picture is sent, too", asked.at(-1).picture === "small photo" && x.el("second-text").textContent === x.t("second.text.taken"));
    x.el("second-code").value = "123456";
    await go();
    check("second step: on only with the number", asked.at(-1).what === "on" && asked.at(-1).code === "123456" && shown("second-spare"));
  }

  // A phone with the address of the server: made in the background, shown
  // once, and forgotten by the page when it is closed.
  {
    const b = backend();
    const first = b.Initial;
    b.Initial = async () => Object.assign(await first(), { remote: true, server: true });
    const x = loadPage(b);
    await x.docListeners.DOMContentLoaded();
    x.ui.openSettings();
    const asked = [];
    const phone = { name: "A <b>", key: "KEY=", last: 0 };
    x.ui.askServer = async (_, what) => {
      asked.push(what);
      if (what.what === "add") return what.password === "right" ? { ok: true, token: "T" } : { ok: false, code: "wrong", why: "" };
      if (what.what === "made") return asked.filter((a) => a.what === "made").length < 3 ? { ok: true, busy: true } : { ok: true, config: "CONFIG", picture: "<svg/>", key: "KEY=", address: "203.0.113.7", port: "51820" };
      if (what.what === "remove") return { ok: true, can: true, phones: [] };
      if (asked.filter((a) => a.what === "state").length > 2) phone.last = 1700000000;
      return { ok: true, can: true, phones: [phone] };
    };
    x.ui.pausePhones = async () => {};
    x.el("phones-password").value = "wrong";
    await x.ui.addPhone({ preventDefault() {} });
    check("phone: a wrong password is said", x.el("phones-says").textContent === x.t("wg.err.wrong") && x.el("phones-new").hidden);
    x.el("phones-password").value = "right";
    await x.ui.addPhone({ preventDefault() {} });
    check("phone: picture and port are shown", !x.el("phones-new").hidden && x.el("phones-picture").src.includes("svg") && x.el("phones-port").textContent.includes("51820") && x.el("phones-password").value === "");
    await x.el("phones-copy").click();
    check("phone: its text copied", x.copied.includes("CONFIG"));
    for (let i = 0; i < 20; i++) await Promise.resolve();
    await new Promise((go) => { setImmediate(go); });
    check("phone: connected is said with the address", x.el("phones-says").textContent.includes("203.0.113.7"));
    check("phone: names are shown as text", x.el("phones-list").innerHTML.includes("A &lt;b&gt;"));
    x.ui.clearPhone();
    check("phone: the key is gone from the page", x.ui.phoneNew === null && !x.el("phones-picture").src.includes("svg"));
    x.ui.askServer = async () => ({ ok: true, can: false });
    await x.ui.lookPhones();
    check("phone: a setup of before is said", x.el("phones-says").textContent === x.t("wg.old") && x.el("phones-form").hidden);
  }

  // After a break the page shows what Go has now and keeps the form.
  {
    let round = 0;
    const b8 = backend();
    const first = b8.Initial;
    b8.Initial = async () => { round++; return Object.assign(await first(), round > 1 ? { jobs: [job({ id: "new" })], title: "42 % \u00b7 VideoCatcher" } : {}); };
    const x = loadPage(b8);
    await x.docListeners.DOMContentLoaded();
    x.el("link").value = "https://half.typed/";
    x.el("ended").hidden = true; // as in index.html
    x.events.online(false);
    check("a break is said", x.el("offline").hidden === false);
    x.events.online(true);
    await x.events.refresh();
    check("after a break the list is new", x.ui.jobs.has("new") && x.el("offline").hidden === true && x.document.title.startsWith("42 %"));
    check("after a break the form is untouched", x.el("link").value === "https://half.typed/");
    // Started again by the user: asks while something loads, and says when it is back.
    const ends = [];
    b8.Quit = async () => { ends.push("Quit"); };
    b8.Restart = async () => { ends.push("Restart"); };
    x.ui.jobs.get("new").status = "running";
    await x.el("restart").fire("click");
    check("restart: asks while something loads", ends.length === 0 && /lädt|loading/.test(x.el("restart").textContent), x.el("restart").textContent);
    await x.el("quit").fire("click");
    check("the question of one button is not the answer of the other", ends.length === 0, ends);
    await x.el("restart").fire("click");
    await x.el("restart").fire("click");
    check("restart: goes on after the answer", ends.join() === "Restart" && x.el("restart-says").textContent !== "", ends);
    const waits = x.el("restart-says").textContent;
    await x.events.refresh();
    check("restart: says that it is back", x.el("restart-says").textContent !== waits && x.ui.restarts === false, x.el("restart-says").textContent);
    x.events.quit();
    check("the end is said", x.el("ended").hidden === false);
    x.events.online(true);
    check("a new start takes the note away", x.el("ended").hidden === true);
  }

  // "About VideoCatcher": the license wants the source of exactly this version
  // within reach of everybody who uses the page, from afar too.
  {
    const b = backend();
    const first = b.Initial;
    b.Initial = async () => Object.assign(await first(), { version: "1.2.3", remote: true, server: true });
    const x = loadPage(b);
    await x.docListeners.DOMContentLoaded();
    x.ui.openSettings("about");
    check("about: open, also from afar", x.el("page-about").hidden === false && x.el("cat-about").hidden !== true);
    check("about: the source of exactly this version", x.el("about-source").href === "https://github.com/burnersen/VideoCatcher/tree/v1.2.3", x.el("about-source").href);
    check("about: license and origin", /\/v1\.2\.3\/LICENSE$/.test(x.el("about-license").href) && /\/v1\.2\.3\/NOTICE\.md$/.test(x.el("about-notice").href));
    x.ui.init.version = "0.0.0-dev";
    x.ui.showAbout();
    check("about: a build of one's own leads to main", x.el("about-source").href.endsWith("/tree/main"), x.el("about-source").href);
  }

  // Videos sent by the bookmark: read from the address, shown, sent on a tap only.
  {
    const vm = require("vm");
    const code = decodeURIComponent(p0.bookmarkText("https://videos.example.org/").replace(/^javascript:/, ""));
    const el = (o) => Object.assign({ querySelectorAll: () => [] }, o);
    const inner = { document: { querySelectorAll: (s) => (s === "video" ? [el({ currentSrc: "https://cdn.example/in.m3u8?a=1&b=2", paused: false, duration: 60 })] : []) }, performance: { getEntriesByType: () => [] } };
    const frames = [{ contentWindow: inner }, { get contentWindow() { throw new Error("cross origin"); }, src: "https://player.example/e/1", offsetWidth: 640, offsetHeight: 360 }];
    const loc = { href: "https://site.example/w?v=\u00e4#x" };
    const win = { document: { title: "Film \"1\" & <2>", querySelectorAll: (s) => (s === "iframe" ? frames : s === "video" ? [el({ currentSrc: "blob:https://site.example/1", paused: false, duration: 60 })] : []) },
      performance: { getEntriesByType: () => [{ name: "https://cdn.example/a.mp4" }, { name: "https://cdn.example/master.m3u8" }, { name: "https://site.example/app.js" }] } };
    vm.runInNewContext(code, { window: win, document: win.document, location: loc, navigator: { language: "de-DE", userAgent: "Mozilla/5.0 (iPhone)" }, URL });
    const there = { href: "https://site.example/w?v=\u00e4#x" };
    let given = "";
    vm.runInNewContext(p0.shortcutText("https://videos.example.org/"), { window: win, document: win.document, location: there, navigator: { language: "de-DE", userAgent: "Mozilla/5.0 (iPhone)" }, URL, completion: (x) => { given = x; } });
    check("the shortcut hands over the same address and stays on the page", given === loc.href && there.href.startsWith("https://site.example/"), given);
    check("nothing in the address ends it early for the Shortcuts app", /^https:\/\/videos\.example\.org\/#send=[\w.%-]+$/.test(given), given);
    const sent = p0.readSent(loc.href.slice(loc.href.indexOf("#")));
    check("the bookmark goes to the page", loc.href.startsWith("https://videos.example.org/#send="), loc.href);
    check("streams come first, then files, then inner frames", JSON.stringify(sent.links) === JSON.stringify(["https://cdn.example/master.m3u8", "https://cdn.example/a.mp4", "https://cdn.example/in.m3u8?a=1&b=2"]), sent.links);
    check("a player of another site is named", JSON.stringify(sent.frames) === JSON.stringify(["https://player.example/e/1"]));
    check("page, title and browser arrive whole", sent.page === "https://site.example/w?v=\u00e4#x" && sent.title === 'Film "1" & <2>' && sent.language === "de-DE,de;q=0.9" && sent.agent.includes("iPhone"), sent);
    check("only web pages count", p0.readSent("#send=" + encodeURIComponent('{"page":"javascript:alert(1)"}')) === null && p0.readSent("#send=%") === null && p0.readSent("#x") === null);
    check("the frame of a link comes along", p0.readSent("#send=" + encodeURIComponent('{"page":"https://a.example/","links":["https://c.example/x"],"refs":["https://b.example/e"]}')).refs[0] === "https://b.example/e");
    check("a shared link stays as it is", p0.readSent("#link=https://x.example/w?u=a%26b&t=5%#z").page === "https://x.example/w?u=a%26b&t=5%#z");
    check("a shared text gives its link", p0.readSent("#link=" + encodeURIComponent("Look: https://youtu.be/abc")).page === "https://youtu.be/abc");
    const b9 = backend();
    const x = loadPage(b9, "en-US", { hash: loc.href.slice(loc.href.indexOf("#")) });
    await x.docListeners.DOMContentLoaded();
    check("sent: asked first", x.el("send").open === true && x.el("send-title").textContent.includes("<2>") && !b9.calls.some((c) => c[0] === "Send") && x.place.hash === "");
    x.el("send-quality").value = "720";
    await x.el("send-yes").click();
    const s1 = b9.calls.find((c) => c[0] === "Send");
    check("sent: the tap downloads it", s1 && s1[1].links.length === 3 && s1[2] === "720" && x.ui.jobs.has("s1") && x.el("send").open === false);
    check("sent: the page says that it loads", x.el("sent-box").hidden === false && x.el("sent-save").hidden === true);
    x.events.job({ ...x.ui.jobs.get("s1"), status: "done", files: ["/v/a.mp4"] });
    check("sent: finished, it is saved from here", x.el("sent-save").hidden === false);
  }

  // Outside the program (no Go side): a clear message, not a silent dead window.
  {
    const n = loadPage(null);
    await n.docListeners.DOMContentLoaded();
    check("no backend: error shown", n.el("error").hidden === false && n.el("error-msg").textContent.includes("does not answer"));
  }

  done();
})();
