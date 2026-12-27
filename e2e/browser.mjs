// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The browser for the end to end test, with the extension in it. Two kinds
// with the same handles: open(url) gives a tab with state (what the
// extension found), send (the first entry of its list, as a click in the
// popup does), inPage (a script in the page itself), popup (the window of the extension for this tab, a function
// that runs a script in it), record and close; stop ends the browser.
//
//	startChromium  through Playwright
//	startFirefox   a Firefox that is installed (Playwright cannot load
//	               extensions there), through Marionette, the remote control
//	               built into Firefox: a socket that speaks JSON. Without a
//	               window. The extension is loaded for this one run, so it
//	               need not be signed.
import { spawn } from "node:child_process";
import fs from "node:fs";
import net from "node:net";
import path from "node:path";

// The window of the extension opened as a page: it is told which tab it is for.
const popupFor = `
  const p = w.vcPopup, id = args[0];
  if (!p.tab || p.tab.id !== id) {
    p.tab = await api.tabs.get(id);
    for (const m of [p.picked, p.sent, p.asked]) m.clear();
    await p.checkConnection();
    await p.showItems();
  }`;

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const firefoxID = "videocatcher-v2@burnersen.de";

export async function startChromium({ chromium, ext, profile }) {
  // German: in English the browser would send the very language yt-dlp makes up when it plays one.
  const context = await chromium.launchPersistentContext(profile, { channel: "chromium", headless: true, locale: "de-DE",
    args: [`--disable-extensions-except=${ext}`, `--load-extension=${ext}`, "--autoplay-policy=no-user-gesture-required", "--ignore-certificate-errors"] });
  const worker = context.serviceWorkers()[0] || await context.waitForEvent("serviceworker");
  // The worker is there before its script has run: a page opened in between
  // would be loaded without the extension seeing the requests.
  const ready = () => worker.evaluate(() => typeof chrome !== "undefined" && !!chrome.webRequest && chrome.webRequest.onHeadersReceived.hasListeners()).catch(() => false);
  for (let i = 0; i < 50 && !(await ready()); i++) await new Promise((r) => setTimeout(r, 100));
  return {
    open: async (url) => {
      const tab = await context.newPage();
      await tab.goto(url);
      let window = null;
      const id = await worker.evaluate(async (url) => (await chrome.tabs.query({})).find((t) => (t.url || "").startsWith(url)).id, url);
      return {
        state: () => worker.evaluate(async (k) => (await chrome.storage.session.get(k))[k] || { items: [] }, "tab:" + id),
        send: () => worker.evaluate(async (id) => {
          const tab = await chrome.tabs.get(id);
          const t = (await chrome.storage.session.get("tab:" + id))["tab:" + id];
          return globalThis.vc.sendToApp(await globalThis.vc.messageFor(tab, t.items[0], false));
        }, id),
        popup: async (script, ...more) => {
          if (!window) {
            window = await context.newPage();
            await window.goto(worker.url().replace(/[^/]+$/, "popup.html"));
          }
          return window.evaluate(`(async (args) => { const api = chrome, w = window; ${popupFor} ${script} })(${JSON.stringify([id, ...more])})`);
        },
        inPage: (script) => tab.evaluate(`(() => { ${script} })()`),
        picture: (file) => window.screenshot({ path: file, fullPage: true }),
        record: (options) => worker.evaluate(([id, options]) => globalThis.vcRecord(id, options), [id, options]),
        endRecord: () => worker.evaluate((id) => globalThis.vcRecorder.stop(id), id),
        recording: () => worker.evaluate(async (k) => (await chrome.storage.session.get(k))[k], "rec:" + id),
        close: async () => { if (window) await window.close(); await tab.close(); },
      };
    },
    stop: () => context.close(),
  };
}

// marionette speaks to Firefox: every message is its length, a colon and
// JSON; a command is [0, id, name, params], its answer [1, id, error, result].
async function marionette(port, gone) {
  let socket;
  for (const until = Date.now() + 40000; !socket;) {
    if (gone()) throw new Error("Firefox ended at the start");
    if (Date.now() > until) throw new Error("Firefox does not answer");
    socket = await new Promise((ok) => {
      const s = net.connect(port, "127.0.0.1");
      s.once("connect", () => ok(s));
      s.once("error", () => ok(null));
    });
    if (!socket) await sleep(300);
  }
  const waiting = new Map();
  let have = Buffer.alloc(0), last = 0;
  socket.on("data", (d) => {
    have = Buffer.concat([have, d]);
    for (;;) {
      const colon = have.indexOf(":"), size = Number(have.subarray(0, Math.max(colon, 0)).toString());
      if (colon < 0 || have.length < colon + 1 + size) return;
      const m = JSON.parse(have.subarray(colon + 1, colon + 1 + size).toString());
      have = have.subarray(colon + 1 + size);
      if (!Array.isArray(m)) continue; // its greeting
      const w = waiting.get(m[1]);
      waiting.delete(m[1]);
      if (w) (m[2] ? w.bad(new Error(m[2].error + ": " + m[2].message)) : w.ok(m[3]));
    }
  });
  const end = () => { for (const w of waiting.values()) w.bad(new Error("Firefox is gone")); waiting.clear(); };
  socket.on("close", end);
  socket.on("error", end);
  return (name, params = {}) => new Promise((ok, bad) => {
    const text = Buffer.from(JSON.stringify([0, ++last, name, params]));
    waiting.set(last, { ok, bad });
    socket.write(Buffer.concat([Buffer.from(text.length + ":"), text]));
  });
}

export async function startFirefox({ exe, ext, profile, home, port = 2829 }) {
  const prefs = { "marionette.port": port,
    "media.autoplay.default": 0, "media.autoplay.blocking_policy": 0, "media.block-autoplay-until-in-foreground": false,
    "browser.shell.checkDefaultBrowser": false, "datareporting.policy.dataSubmissionEnabled": false, "app.update.auto": false,
    "browser.aboutwelcome.enabled": false, "termsofuse.bypassNotification": true, "network.proxy.type": 0,
    "intl.accept_languages": "de-DE, de" }; // as in Chromium: English would hide a language that is not passed on
  fs.writeFileSync(path.join(profile, "user.js"), Object.entries(prefs).map(([k, v]) => `user_pref(${JSON.stringify(k)}, ${JSON.stringify(v)});\n`).join(""));
  let gone = false;
  // Opening a page of the extension needs "system access": older versions
  // want it as an argument, newer ones in the environment.
  const app = spawn(exe, ["-marionette", "-remote-allow-system-access", "-headless", "-no-remote", "-profile", profile, "about:blank"], {
    env: { ...process.env, HOME: home, MOZ_REMOTE_ALLOW_SYSTEM_ACCESS: "1" }, stdio: ["ignore", "ignore", fs.openSync(path.join(profile, "..", "firefox.log"), "w")] });
  app.on("exit", () => { gone = true; });
  app.on("error", () => { gone = true; });
  try {
    return await driveFirefox({ port, ext, app, gone: () => gone });
  } catch (e) {
    app.kill(); // or it would go on running after a failed start
    throw e;
  }
}

async function driveFirefox({ port, ext, app, gone }) {
  const ask = await marionette(port, gone);
  await ask("WebDriver:NewSession", { capabilities: { alwaysMatch: { pageLoadStrategy: "eager", acceptInsecureCerts: true } } });
  await ask("WebDriver:SetTimeouts", { script: 30000, pageLoad: 30000 });
  await ask("Addon:Install", { path: ext, temporary: true });

  // One page of the extension stays open: from there its background is asked.
  // Only the browser itself may open it.
  const before = await ask("WebDriver:GetWindowHandles");
  await ask("Marionette:SetContext", { value: "chrome" });
  await ask("WebDriver:ExecuteScript", { args: [firefoxID], script: `
    const { extension } = WebExtensionPolicy.getByID(arguments[0]);
    gBrowser.addTab(extension.baseURI.resolve("popup.html"), { triggeringPrincipal: extension.principal });` });
  await ask("Marionette:SetContext", { value: "content" });
  let control;
  for (const until = Date.now() + 15000; !control;) {
    if (Date.now() > until) throw new Error("the page of the extension does not open");
    await sleep(200);
    control = (await ask("WebDriver:GetWindowHandles")).find((h) => !before.includes(h));
  }
  // Commands go to the tab that was chosen last, so one after the other.
  let turn = Promise.resolve();
  const alone = (fn) => (turn = turn.then(fn, fn));
  const run = async (script, args) => {
    await ask("WebDriver:SwitchToWindow", { handle: control, focus: false });
    const { value } = await ask("WebDriver:ExecuteAsyncScript", { args, script: `
      const done = arguments[arguments.length - 1], args = [...arguments].slice(0, -1);
      const api = (window.wrappedJSObject || window).browser;
      (async () => { ${script} })().then((v) => done(JSON.stringify({ v })), (e) => done(JSON.stringify({ e: String(e) })));` });
    const got = JSON.parse(value);
    if (got.e) throw new Error(got.e);
    return got.v;
  };
  const background = "const bg = await api.runtime.getBackgroundPage(); const tab = await api.tabs.get(args[0]);";
  return {
    open: (url) => alone(async () => {
      const { handle } = await ask("WebDriver:NewWindow", { type: "tab", focus: false });
      await ask("WebDriver:SwitchToWindow", { handle, focus: true });
      await ask("WebDriver:Navigate", { url });
      const id = await run(`return (await api.tabs.query({})).find((t) => (t.url || "").startsWith(args[0])).id;`, [url]);
      return {
        state: () => alone(() => run(`const k = "tab:" + args[0]; return (await api.storage.session.get(k))[k] || { items: [] };`, [id])),
        send: () => alone(() => run(`${background} const k = "tab:" + args[0]; const t = (await api.storage.session.get(k))[k];
          return bg.vc.sendToApp(await bg.vc.messageFor(tab, t.items[0], false));`, [id])),
        // One page for all tabs here: everything a test does in it is one script.
        popup: (script, ...more) => alone(() => run(`const w = window.wrappedJSObject || window; ${popupFor} ${script}`, [id, ...more])),
        inPage: (script) => alone(async () => {
          await ask("WebDriver:SwitchToWindow", { handle, focus: false });
          return (await ask("WebDriver:ExecuteScript", { script, args: [] })).value;
        }),
        picture: async () => {},
        record: (options) => alone(() => run(`${background} return bg.vcRecord(tab.id, bg.JSON.parse(args[1]));`, [id, JSON.stringify(options)])),
        endRecord: () => alone(() => run(`${background} return bg.vcRecorder.stop(tab.id);`, [id])),
        recording: () => alone(() => run(`const k = "rec:" + args[0]; return (await api.storage.session.get(k))[k] || null;`, [id])),
        close: () => alone(async () => {
          await ask("WebDriver:SwitchToWindow", { handle, focus: false });
          await ask("WebDriver:CloseWindow");
          await ask("WebDriver:SwitchToWindow", { handle: control, focus: false }); // a closed tab takes no command
        }),
      };
    }),
    stop: async () => {
      await Promise.race([ask("Marionette:Quit", { flags: ["eForceQuit"] }).catch(() => {}), sleep(5000)]); // it may be gone already
      if (!gone()) app.kill();
    },
  };
}
