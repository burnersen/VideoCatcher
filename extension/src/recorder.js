// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The last way to a video whose player cannot be asked from outside: while
// the user records a tab, page.js copies every piece the player hands to
// the browser, content.js passes the pieces on, and this file sends them to
// the helper of VideoCatcher (nativehost.go), which writes them to disk.
// When the video is complete, the helper gives the recording to
// VideoCatcher, which makes one film of it (record.go).
//
// When the page is loaded anew in the middle (by the user, or here because
// its player hangs), the recording goes on: the films it knows go back to
// content.js, which moves the new player to their place. What ends without
// the whole film can be gone on with later (start with an earlier one).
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

  const samePage = (a, b) => String(a || "").split("#")[0] === String(b || "").split("#")[0];
  const patience = 600000; // ms a page that was loaded anew has to feed the film again
  const maxReloads = 4; // without getting any further
  const noPage = 45000; // ms after which a page that was loaded anew should have said something

  // filmsOf checks what content.js says is there of the films.
  function filmsOf(list) {
    const out = [];
    for (const f of Array.isArray(list) ? list.slice(0, 4) : []) {
      if (!f || !(number(f.length, 1e7) > 0) || !Array.isArray(f.loaded)) continue;
      out.push({ length: number(f.length, 1e7), height: Math.max(0, number(f.height, 1e5)),
        loaded: f.loaded.slice(0, 50).filter((r) => Array.isArray(r) && r.length === 2).map((r) => [Math.max(0, number(r[0], 1e7)), Math.max(0, number(r[1], 1e7))]) });
    }
    return out;
  }
  const canGoOn = (rec) => rec.films.length > 0 && !rec.file;
  const lacks = (rec) => rec.of > 0 && rec.at < rec.of - 6;

  function show(rec, state, more) {
    rec.shown = Date.now();
    const info = { state, bytes: rec.bytes, at: rec.at, of: rec.of, title: rec.title, page: rec.page, ...more };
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

  // options: limit (how many times faster than the film; 1: as it is, 0: as
  // fast as it loads), earlier (what show said at the end of a recording that
  // lacks a part and is to go on).
  async function start(tab, options) {
    if (recordings.has(tab.id)) return { ok: false, code: "running" };
    if (!/^https?:/i.test(tab.url || "")) return { ok: false, code: "bad-link" };
    const rec = { tabId: tab.id, title: tab.title || "", replies: [], sources: new Map(), bytes: 0, at: 0, of: 0,
      frames: 0, timeFrame: 0, request: "", timer: null, gone: null, ending: null, limit: (options && options.limit) || 0,
      page: tab.url, films: [], file: false, reloads: 0, before: 0 };
    const earlier = options && options.earlier;
    if (earlier) Object.assign(rec, { bytes: earlier.bytes, at: earlier.at, of: earlier.of, films: filmsOf(earlier.films), before: earlier.at });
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
    const reply = await ask(rec, { type: "record", url: tab.url, pageUrl: tab.url, title: rec.title, fileName: rec.title, ...(earlier ? { continue: earlier.recording } : {}) });
    if (!reply.ok) {
      recordings.delete(tab.id);
      rec.port.disconnect();
      // A VideoCatcher that does not know the word yet.
      return reply.code === "bad-message" ? { ...reply, code: "old-app" } : reply;
    }
    show(rec, earlier ? "again" : "waiting");
    changed(tab.id);
    return { ok: true };
  }

  // end closes a recording: "stop" and "complete" keep it, "locked" throws
  // it away.
  function end(rec, why) {
    if (rec.ending) return rec.ending;
    clearTimeout(rec.timer);
    clearTimeout(rec.pageTimer);
    rec.ending = (async () => {
      const reply = why === "gone" ? rec.gone : await ask(rec, why === "locked" ? { type: "record-cancel" } : { type: "record-end", partial: canGoOn(rec) && lacks(rec) });
      recordings.delete(rec.tabId);
      try {
        rec.port.disconnect();
      } catch (e) {
        // Already gone.
      }
      if (why === "locked") show(rec, "failed", { code: "locked" });
      else if (reply.ok || (reply.code === "empty" && reply.recording)) show(rec, "done", reply.recording ? { recording: reply.recording, films: rec.films } : {});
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

  // anew loads the page once more, so the recording can go on.
  function anew(rec) {
    if (rec.at > rec.before + 10) rec.reloads = 0;
    rec.before = rec.at;
    if (++rec.reloads > maxReloads) return void end(rec, "stop"); // the rest can be recorded later
    api.tabs.reload(rec.tabId).catch(() => {}); // the tab is gone: so is the recording
  }

  // onPiece takes one message of content.js. It comes out of a web page:
  // only what the helper knows is passed on, checked and with numbers of
  // its own for the players of the different frames.
  function onPiece(rec, frame, port, m) {
    if (!m || typeof m !== "object" || rec.ending) return;
    if (m.what === "time") {
      // Adverts and previews in other frames play too: the longest counts.
      if (frame !== rec.timeFrame && number(m.of, 1e7) < rec.of - 6) return;
      rec.timeFrame = frame;
      rec.at = number(m.at, 1e7);
      rec.of = number(m.of, 1e7);
      const films = filmsOf(m.films);
      if (films.length > 0) rec.films = films;
      // Some sites change the address while the film plays.
      api.tabs.get(rec.tabId).then((t) => { if (t && t.url && t.status !== "loading") rec.page = t.url; }, () => {}); // the tab is gone: so is the recording
      if (rec.bytes > 0 && Date.now() - rec.shown > 1000) show(rec, "running");
      return;
    }
    if (m.what === "locked") return void end(rec, "locked");
    if (m.what === "hangs") {
      if (canGoOn(rec)) anew(rec);
      return;
    }
    const key = frame + ":" + whole(m.source);
    if (!rec.sources.has(key)) {
      if (rec.sources.size >= 200) return;
      rec.sources.set(key, rec.sources.size + 1);
    }
    const source = rec.sources.get(key);
    const track = whole(m.track);
    if (!track && m.what !== "end") return;
    if (m.what === "track") {
      rec.file = rec.file || m.file === true;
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
    // about is what a page that starts is told.
    about(tabId) {
      const rec = recordings.get(tabId);
      return rec && !rec.ending ? { record: true, fast: rec.limit !== 1, limit: rec.limit, films: rec.films, reloads: rec.reloads } : { record: false };
    },
    stop: async (tabId) => (recordings.has(tabId) ? end(recordings.get(tabId), "stop") : { ok: false, code: "not-running" }),
    locked: (tabId) => { if (recordings.has(tabId)) end(recordings.get(tabId), "locked"); },
    // newPage is told about every page a tab loads. The first is the one
    // the recording itself asked for; until something is recorded, loading
    // it again changes nothing. After that the same page may go on with the
    // film; any other ends the recording.
    newPage(tabId, request, url) {
      const rec = recordings.get(tabId);
      if (!rec || rec.request === request) return;
      if (rec.bytes === 0) rec.request = request;
      else if (canGoOn(rec) && samePage(url, rec.page)) {
        rec.request = request;
        rec.timeFrame = 0;
        clearTimeout(rec.timer);
        rec.timer = setTimeout(() => end(rec, "stop"), patience);
        show(rec, "again");
        // The line may be gone for a while: then there is no page that could
        // say that it hangs.
        const frames = rec.frames;
        clearTimeout(rec.pageTimer);
        rec.pageTimer = setTimeout(() => { if (!rec.ending && rec.frames === frames) anew(rec); }, noPage * 2 ** Math.min(rec.reloads, maxReloads));
      } else end(rec, "stop");
    },
  };
  globalThis.vcRecorder = recorder;
})();
