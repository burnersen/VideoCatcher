// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Asks VideoCatcher whether it can load what was found, before the user
// sends it: the helper (check.go) loads the first piece of a video the way
// a download would, and says yes, no and why, or that it cannot tell. The
// popup asks for it (vc-check); it runs here, because the popup closes with
// the next click.
//
// One helper per check, two at a time. The answers are kept with the tab's
// list in the session storage, under a name of their own.
(() => {
  "use strict";

  const { api, nativeHost, messageFor, checkKey, targetServer, sendToServer } = globalThis.vc;
  const atOnce = 2;
  const patience = 70 * 1000; // the helper gives up after 45 s and has to answer by then

  const waiting = []; // { tabId, item, cookies, stopped }
  const running = new Map(); // tabId + url -> what ends that check
  const nameOf = (tabId, url) => tabId + " " + url;

  // Writes to one tab's answers go one after the other.
  let turn = Promise.resolve();
  function note(tabId, url, result) {
    turn = turn.then(async () => {
      const key = checkKey(tabId);
      const all = (await api.storage.session.get(key))[key] || {};
      if (result) all[url] = { ...result, at: Date.now() };
      else delete all[url];
      await api.storage.session.set({ [key]: all });
    }).catch(() => {}); // no room or no session any more: the video stays unchecked
    return turn;
  }

  // ask starts one helper for one question. Closing the port ends the
  // helper, and with it the download it tries.
  function ask(name, message) {
    return new Promise((ok) => {
      let port;
      try {
        port = api.runtime.connectNative(nativeHost);
      } catch (e) {
        return ok({ ok: false, code: "not-connected" });
      }
      const timer = setTimeout(() => done({ ok: false, code: "slow" }), patience);
      function done(reply) {
        clearTimeout(timer);
        running.delete(name);
        try {
          port.disconnect();
        } catch (e) {
          // Already gone.
        }
        ok(reply);
      }
      running.set(name, () => done({ ok: false, code: "stopped" }));
      port.onMessage.addListener((m) => done(m || { ok: false, code: "bad-reply" }));
      port.onDisconnect.addListener(() => {
        void api.runtime.lastError; // read, or Chrome writes it into the log
        done({ ok: false, code: "not-connected" });
      });
      port.postMessage(message);
    });
  }

  // askServer is the same question to a server of one's own.
  async function askServer(server, name, message) {
    const ending = new AbortController();
    let code = "";
    const end = (why) => { code = code || why; ending.abort(); };
    const timer = setTimeout(() => end("slow"), patience);
    running.set(name, () => end("stopped"));
    const reply = await sendToServer(server, message, ending.signal);
    clearTimeout(timer);
    running.delete(name);
    return code ? { ok: false, code } : reply;
  }

  async function one(job) {
    const { tabId, item, cookies } = job;
    const name = nameOf(tabId, item.url);
    let result = null;
    try {
      const tab = await api.tabs.get(tabId);
      const message = { ...(await messageFor(tab, item, cookies)), type: "check" };
      const server = await targetServer();
      const reply = job.stopped ? { ok: false, code: "stopped" } : await (server ? askServer(server, name, message) : ask(name, message));
      if (reply.ok && reply.check) {
        const c = reply.check;
        // "again": the player had opened this link before, and it opened once more.
        result = { state: ["yes", "no"].includes(c.state) ? c.state : "maybe", why: c.why || "", error: String(c.error || "").slice(0, 300), by: c.by || "", again: globalThis.vcQuality.opened(item),
          qualities: c.qualities || null, duration: c.duration || 0, live: c.live === true };
      } else if (reply.code === "slow") {
        result = { state: "maybe", why: "slow" };
      }
    } catch (e) {
      // The tab is gone, or the browser would not say: no answer.
    }
    running.delete(name);
    await note(tabId, item.url, result);
  }

  function next() {
    while (running.size < atOnce && waiting.length > 0) {
      const job = waiting.shift();
      running.set(nameOf(job.tabId, job.item.url), () => { job.stopped = true; });
      one(job).then(next, next);
    }
  }

  // start puts videos of a tab in the line; those in it already stay.
  async function start(tabId, items, cookies) {
    for (const item of items) {
      const name = nameOf(tabId, item.url);
      if (running.has(name) || waiting.some((w) => nameOf(w.tabId, w.item.url) === name)) continue;
      waiting.push({ tabId, item, cookies });
      note(tabId, item.url, { state: "running" });
    }
    next();
    await turn;
  }

  // stop ends the checks of a tab: it is gone, shows another page, or is
  // being recorded, and then the video needs the whole line.
  function stop(tabId) {
    for (let i = waiting.length - 1; i >= 0; i--) {
      if (waiting[i].tabId !== tabId) continue;
      note(tabId, waiting[i].item.url, null);
      waiting.splice(i, 1);
    }
    for (const [name, end] of [...running]) if (name.startsWith(tabId + " ")) end();
  }

  globalThis.vcChecks = { start, stop };
})();
