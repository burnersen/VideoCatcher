// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The page for other devices in the end to end test: HTTPS in front of the
// program as Caddy does it on a real server (openDoor), and a video that the
// extension sends there instead of to the program on the same computer
// (sendToServer): signed in through the page, address, folder and target
// chosen in the window of the extension.
import { execFileSync } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import https from "node:https";
import net from "node:net";
import path from "node:path";

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
export const password = "ein gutes Wort";
export const farFolder = "Serien \u00dcbung";

const freePort = () => new Promise((ok) => {
  const s = net.createServer().listen(0, "127.0.0.1", () => { const { port } = s.address(); s.close(() => ok(port)); });
});

// openDoor gives the lines for the settings file and what is needed to go on.
export async function openDoor(run) {
  const inside = await freePort();
  const key = path.join(run, "key.pem"), cert = path.join(run, "cert.pem");
  execFileSync("openssl", ["req", "-x509", "-newkey", "ec", "-pkeyopt", "ec_paramgen_curve:prime256v1", "-nodes", "-days", "2", "-subj", "/CN=localhost",
    "-addext", "subjectAltName=DNS:localhost", "-keyout", key, "-out", cert], { stdio: "ignore" });
  const forwarded = (h) => ({ ...h, "x-forwarded-proto": "https", "x-forwarded-for": "127.0.0.1" });
  const front = https.createServer({ key: fs.readFileSync(key), cert: fs.readFileSync(cert) }, (req, res) => {
    const on = http.request({ host: "127.0.0.1", port: inside, method: req.method, path: req.url, headers: forwarded(req.headers) }, (r) => {
      res.writeHead(r.statusCode, r.headers);
      r.pipe(res);
    });
    on.on("error", () => res.destroy());
    res.on("close", () => on.destroy());
    req.pipe(on);
  });
  front.on("upgrade", (req, socket, head) => { // the events of the page
    const on = net.connect(inside, "127.0.0.1", () => {
      on.write(`GET ${req.url} HTTP/1.1\r\n` + Object.entries(forwarded(req.headers)).map(([k, v]) => `${k}: ${v}\r\n`).join("") + "\r\n");
      on.write(head);
      socket.pipe(on).pipe(socket);
    });
    for (const s of [on, socket]) s.on("error", () => { on.destroy(); socket.destroy(); });
  });
  await new Promise((ok) => front.listen(0, "127.0.0.1", ok));
  return {
    settings: `serverAddress = 127.0.0.1:${inside}\nserverHosts = localhost\n`,
    url: `https://localhost:${front.address().port}`,
    setPassword: (program, options) => execFileSync(program, ["password", "--password-stdin"], { ...options, input: password, stdio: ["pipe", "ignore", "inherit"] }),
    close: () => { front.close(); front.closeAllConnections(); },
  };
}

export async function sendToServer({ browser, program, site, look }) {
  const name = "to-server", fail = (why) => ({ name, ok: false, why });
  const until = async (what, ms) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(300)) { const got = await what(); if (got) return got; } return null; };
  const before = new Set(program.jobs().map((j) => j.id));
  const film = site.cases.find((c) => c.name === "file");
  const tab = await browser.open(film.url);
  let far = null;
  const see = () => tab.popup(`
    const el = (id) => document.getElementById(id);
    return { status: el("status").textContent, stop: el("no-server").hidden ? "" : el("no-server-text").textContent, helper: el("not-connected").hidden, target: !el("target").hidden,
      record: !el("record-part").hidden, folders: [...el("server-folder").options].map((o) => o.value), check: p.bestVideo ? p.bestVideo.state : "", cookies: el("with-cookies").checked,
      result: el("best-result").className, server: p.server };`);
  try {
    if (!await until(async () => (await tab.state()).items.some((x) => x.kind !== "embed"), 15000)) return fail("the extension found nothing");
    await tab.popup(`document.getElementById("server-address").value = args[1]; document.getElementById("server-form").requestSubmit();`, program.door.url.replace("https://", ""));
    // Nobody is signed in yet: it says so and sends nothing.
    const first = await until(async () => { const s = await see(); return s.stop ? s : null; }, 10000);
    if (!first || first.status || !first.helper || first.server !== program.door.url) return fail("not signed in, but the window says " + JSON.stringify(first || await see()));
    far = await browser.open(program.door.url + "/");
    await far.inPage(`document.getElementById("username").value = "test"; document.getElementById("password").value = ${JSON.stringify(password)}; document.getElementById("form").requestSubmit();`);
    if (!await until(() => far.inPage(`return !!document.getElementById("link") && document.title;`).catch(() => ""), 15000)) return fail("signing in does not lead to the page");
    await tab.popup(`document.getElementById("to-server").click();`);
    const now = await until(async () => { const s = await see(); return s.status && s.check === "yes" ? s : null; }, 60000);
    if (!now || now.stop || !now.target || now.record || now.cookies || !now.folders.includes(farFolder)) return fail("signed in, but the window says " + JSON.stringify(now || await see()));
    await tab.popup(`const s = document.getElementById("server-folder"); s.value = args[1]; s.dispatchEvent(new Event("change")); await new Promise((r) => setTimeout(r, 300)); document.getElementById("best").click();`, farFolder);
    if (!await until(async () => /ok/.test((await see()).result), 10000)) return fail("not sent: " + JSON.stringify(await see()));
    await tab.picture(path.join(program.run, "popup-to-server.png"));
    const job = await until(() => program.jobs().find((j) => !before.has(j.id) && j.pageUrl === film.url && ["done", "failed"].includes(j.status)), 60000);
    if (!job || job.status !== "done") return fail("the server did not load it: " + JSON.stringify(job));
    if (path.basename(path.dirname(job.files[0])) !== farFolder) return fail("in the wrong folder: " + job.files[0]);
    const f = look(job.files[0]);
    if (f.broken || f.height !== film.height) return fail("the film: " + JSON.stringify(f));
    // Back: the helper on this computer again.
    await tab.popup(`document.getElementById("to-pc").click();`);
    if (!await until(async () => { const s = await see(); return s.status && !s.server && s.record; }, 10000)) return fail("back to this computer: " + JSON.stringify(await see()));
    return { name, ok: true, why: "signed in, checked and loaded by the server, " + path.basename(job.files[0]) };
  } finally {
    await tab.popup(`await api.storage.local.remove(["server", "toServer", "serverFolder"]);`).catch(() => {}); // the browser may be gone
    if (far) await far.close();
    await tab.close();
  }
}

// throughButton is the way of an iPhone: no extension, but the script of the
// server (userscript.go) in every page and frame, as the app Userscripts puts
// it there. Its button is tapped, and the page of the server loads the film.
export async function throughButton({ chromium, program, site, look }) {
  const name = "safari-button", fail = (why) => ({ name, ok: false, why });
  const until = async (what, ms) => { for (const end = Date.now() + ms; Date.now() < end; await sleep(300)) { const got = await what(); if (got) return got; } return null; };
  const chrome = await chromium.launch({ channel: "chromium", args: ["--autoplay-policy=no-user-gesture-required"] });
  try {
    const phone = await chrome.newContext({ ignoreHTTPSErrors: true, locale: "de-DE", viewport: { width: 393, height: 700 }, hasTouch: true });
    const got = await phone.request.get(program.door.url + "/videocatcher.user.js");
    const script = await got.text();
    if (!got.ok() || !script.startsWith("// ==UserScript==") || !script.includes(JSON.stringify(program.door.url + "/"))) return fail("no script without the sign-in: " + got.status());
    const home = await phone.newPage();
    await home.goto(program.door.url + "/");
    await home.fill("#username", "test");
    await home.fill("#password", password);
    await home.click("#go");
    await home.waitForSelector("#link");
    await home.close();
    await phone.addInitScript(script);
    // A list in the page, a player of another site in a frame that wants that
    // site as referer, links in JSON before any click, and a page without a video.
    for (const which of ["hls", "embed", "json-config", ""]) {
      const film = site.cases.find((c) => c.name === which);
      const tab = await phone.newPage();
      await tab.goto(film ? film.url : new URL("/nothing-here", site.cases[0].url).href);
      const box = () => tab.evaluate(() => { const b = [...document.documentElement.children].find((e) => e.style.zIndex === "2147483647"); const r = b && b.getBoundingClientRect(); return r && [r.left, r.top, r.right, r.bottom, innerWidth, innerHeight]; });
      if (!film) {
        await sleep(3000);
        if (await box()) return fail("a button on a page without a video");
        continue;
      }
      const at = await until(box, 15000);
      if (!at || at[0] < 0 || at[2] > at[4] || at[3] > at[5]) return fail(which + ": the button is not in view: " + at);
      await sleep(2500); // the user looks at the video first
      const before = new Set(program.jobs().map((j) => j.id));
      const opened = phone.waitForEvent("page", { timeout: 10000 });
      // Many sites catch every tap for themselves (to open adverts): the
      // button must work without hearing of its own.
      await tab.evaluate(() => { for (const n of ["touchstart", "pointerdown", "click"]) window.addEventListener(n, (e) => e.stopImmediatePropagation(), true); });
      await tab.touchscreen.tap(at[0] + 20, at[1] + 18);
      const there = await opened;
      await there.waitForSelector("#send[open]", { timeout: 15000 });
      if (program.jobs().some((j) => !before.has(j.id))) return fail(which + ": loaded before anybody said yes");
      await there.click("#send-yes");
      // The cases before left films of these names: the phone asks as well,
      // and its button for keeping both is tapped.
      const mine = (...states) => program.jobs().find((j) => !before.has(j.id) && states.includes(j.status));
      let job = await until(() => mine("done", "failed", "confirm"), 60000);
      if (job && job.status === "confirm" && job.there) {
        await there.tap(`[data-action="there-both"][data-id="${job.id}"]`, { timeout: 10000 });
        job = await until(() => mine("done", "failed"), 60000);
      }
      if (!job || job.status !== "done") return fail(which + ": the server did not load it: " + JSON.stringify(job));
      const f = look(job.files[0]);
      if (f.broken || f.height !== film.height || f.seconds < film.min) return fail(which + ": the film: " + JSON.stringify(f));
      const closed = there.waitForEvent("close", { timeout: 5000 }).then(() => true, () => false);
      await there.click("#sent-back");
      if (!await closed) return fail(which + ": the way back to the video does not close the tab");
      await tab.close();
    }
    return { name, ok: true, why: "" };
  } finally {
    await chrome.close();
  }
}
