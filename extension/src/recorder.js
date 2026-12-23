// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The last way to a video whose player cannot be asked from outside: while
// the user records a tab, page.js copies every piece the player hands to
// the browser, content.js passes the pieces on, and this file sends them to
// the helper of Video-Catcher (nativehost.go), which writes them to disk.
// When the video is complete, the helper gives the recording to
// Video-Catcher, which makes one film of it (record.go).
//
// Loaded next to background.js, between common.js and it. A film with copy
// protection (EME) is never recorded: the first sign of it ends the
// recording and throws away what was written.
(() => {
  "use strict";

  const { api, nativeHost, recKey } = globalThis.vc;
  const recordings = new Map(); // tabId -> recording

  const number = (n, max) => (Number.isFinite(Number(n)) ? Math.min(Math.max(Number(n), -max), max) : 0);
  const whole = (n) => (Number.isInteger(n) && n > 0 && n < 1000 ? n : 0);

  function show(rec, state, more) {
    rec.shown = Date.now();
    const info = { state, bytes: rec.bytes, at: rec.at, of: rec.of, title: rec.title, ...more };
    api.storage.session.set({ [recKey(rec.tabId)]: info }).catch(() => {}); // only a display
  }

  // ask sends one message to the helper and waits for its reply. The helper
  // answers every message, in order.
  function ask(rec, message) {
    return new Promise((ok) => {
      if (rec.gone) return ok(rec.gone);
      rec.replies.push(ok);
      rec.port.postMessage(message);
    });
  }

  async function start(tab, options) {
    if (recordings.has(tab.id)) return { ok: false, code: "running" };
    if (!/^https?:/i.test(tab.url || "")) return { ok: false, code: "bad-link" };
    const rec = { tabId: tab.id, title: tab.title || "", replies: [], sources: new Map(), bytes: 0, at: 0, of: 0,
      frames: 0, timeFrame: 0, request: "", timer: null, gone: null, ending: null, fast: !!(options && options.fast) };
    try {
      rec.port = api.runtime.connectNative(nativeHost);
    } catch (e) {
      return { ok: false, code: "not-connected", error: String(e) };
    }
    rec.port.onMessage.addListener((m) => {
      const next = rec.replies.shift();
      if (next) next(m || { ok: false, code: "bad-reply" });
    });
    rec.port.onDisconnect.addListener(() => {
      const why = api.runtime.lastError || rec.port.error;
      rec.gone = { ok: false, code: "not-connected", error: String((why && why.message) || "") };
      for (const next of rec.replies.splice(0)) next(rec.gone);
      // The helper takes what it has when the browser closes the way to it;
      // here it is the helper that went first.
      if (recordings.get(tab.id) === rec && !rec.ending) end(rec, "gone");
    });
    recordings.set(tab.id, rec);
    const reply = await ask(rec, { type: "record", url: tab.url, pageUrl: tab.url, title: rec.title, fileName: rec.title });
    if (!reply.ok) {
      recordings.delete(tab.id);
      rec.port.disconnect();
      // A Video-Catcher that does not know the word yet.
      return reply.code === "bad-message" ? { ...reply, code: "old-app" } : reply;
    }
    show(rec, "waiting");
    changed(tab.id);
    return { ok: true };
  }

  // end closes a recording: "stop" and "complete" keep it, "locked" throws
  // it away.
  function end(rec, why) {
    if (rec.ending) return rec.ending;
    clearTimeout(rec.timer);
    rec.ending = (async () => {
      const reply = why === "gone" ? rec.gone : await ask(rec, { type: why === "locked" ? "record-cancel" : "record-end" });
      recordings.delete(rec.tabId);
      try {
        rec.port.disconnect();
      } catch (e) {
        // Already gone.
      }
      if (why === "locked") show(rec, "failed", { code: "locked" });
      else if (reply.ok) show(rec, "done");
      else show(rec, "failed", { code: reply.code || "", error: reply.error || "" });
      changed(rec.tabId);
      return why === "locked" ? { ok: false, code: "locked" } : reply;
    })();
    return rec.ending;
  }

  function changed(tabId) {
    if (recorder.onChange) recorder.onChange(tabId);
  }

  function told(port, message) {
    try {
      port.postMessage(message);
    } catch (e) {
      // The page is gone; its pieces are written all the same.
    }
  }

  // onPiece takes one message of content.js. It comes out of a web page:
  // only what the helper knows is passed on, checked and with numbers of
  // its own for the players of the different frames.
  function onPiece(rec, frame, port, m) {
    if (!m || typeof m !== "object" || rec.ending) return;
    if (m.what === "time") {
      // Adverts and previews in other frames play too: the longest counts.
      if (frame !== rec.timeFrame && number(m.of, 1e7) < rec.of) return;
      rec.timeFrame = frame;
      rec.at = number(m.at, 1e7);
      rec.of = number(m.of, 1e7);
      if (rec.bytes > 0 && Date.now() - rec.shown > 1000) show(rec, "running");
      return;
    }
    if (m.what === "locked") return void end(rec, "locked");
    const key = frame + ":" + whole(m.source);
    if (!rec.sources.has(key)) {
      if (rec.sources.size >= 200) return;
      rec.sources.set(key, rec.sources.size + 1);
    }
    const source = rec.sources.get(key);
    const track = whole(m.track);
    if (!track && m.what !== "end") return;
    if (m.what === "track") {
      ask(rec, { type: "record-track", source, track, mime: String(m.mime || "").slice(0, 200), file: m.file === true });
    } else if (m.what === "data" && typeof m.data === "string") {
      clearTimeout(rec.timer);
      rec.bytes += Math.floor(m.data.length * 3 / 4);
      ask(rec, { type: "record-data", source, track, cut: m.cut === true, offset: number(m.offset, 1e9), length: Math.max(0, number(m.length, 1e7)), data: m.data }).then((reply) => {
        if (!reply.ok) end(rec, "stop"); // the disk is full: keep what is there
        else told(port, { wrote: Math.floor(m.data.length / 4) * 3, taken: m.wait === true });
      });
      if (Date.now() - (rec.shown || 0) > 1000) show(rec, "running");
    } else if (m.what === "end" && rec.bytes > 0) {
      // The player has everything. A long video is the film; after a short
      // one (an ad) the film may still come.
      const seconds = number(m.seconds, 1e7);
      clearTimeout(rec.timer);
      rec.timer = setTimeout(() => end(rec, "complete"), m.file || seconds >= 90 ? 6000 : 6000 + Math.max(seconds, 0) * 1000);
    }
  }

  api.runtime.onConnect.addListener((port) => {
    const tab = port.sender && port.sender.tab;
    if (port.name !== "vc-record" || !tab || port.sender.id !== api.runtime.id) return;
    const rec = recordings.get(tab.id);
    if (!rec || rec.ending) return void port.disconnect();
    const frame = ++rec.frames;
    port.onMessage.addListener((m) => onPiece(rec, frame, port, m));
  });

  const recorder = {
    onChange: null, // called with the tab when a recording starts or ends
    start,
    has: (tabId) => recordings.has(tabId),
    isFast: (tabId) => recordings.has(tabId) && recordings.get(tabId).fast,
    stop: async (tabId) => (recordings.has(tabId) ? end(recordings.get(tabId), "stop") : { ok: false, code: "not-running" }),
    locked: (tabId) => { if (recordings.has(tabId)) end(recordings.get(tabId), "locked"); },
    // newPage is told about every page a tab loads. The first is the one
    // the recording itself asked for; until something is recorded, loading
    // it again changes nothing.
    newPage(tabId, request) {
      const rec = recordings.get(tabId);
      if (!rec || rec.request === request) return;
      if (rec.bytes === 0) rec.request = request;
      else end(rec, "stop");
    },
  };
  globalThis.vcRecorder = recorder;
})();
