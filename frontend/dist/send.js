// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Videos sent from an iPhone (send.go). Its browsers have no extension for
// this, but a bookmark can be a small script: it looks at the page with the
// video and opens this page with what it found behind the "#". The Shortcuts
// app runs the same script from the share menu, with a symbol of its own. The
// button in Safari (extension/safari/button.js) comes here the same way.
"use strict";

/* global t, ui, hostOf */

// bookmarkScript runs inside the page with the video. It is turned into
// text, so it may use nothing from outside itself but its arguments. A
// Shortcut gives done, takes the address and opens it itself.
function bookmarkScript(home, done) {
  const links = [];
  const frames = [];
  const video = /\.(m3u8|mpd|mp4|m4v|mov|webm)(\?|#|$)/i;
  const add = (list, link) => {
    try {
      link = new URL(link, location.href).href;
    } catch (_) {
      return;
    }
    if (/^https?:/.test(link) && link.length < 3000 && list.length < 8 && !list.includes(link)) list.push(link);
  };
  const look = (win) => {
    const doc = win.document;
    // What plays now comes first, then streams, then files.
    const players = Array.from(doc.querySelectorAll("video")).sort((a, b) => a.paused - b.paused || b.duration - a.duration);
    for (const v of players) {
      add(links, v.currentSrc || v.src);
      for (const s of v.querySelectorAll("source")) add(links, s.src);
    }
    const seen = win.performance.getEntriesByType("resource").map((e) => e.name).filter((n) => video.test(n));
    for (const n of seen) if (/\.(m3u8|mpd)/i.test(n)) add(links, n);
    for (const n of seen) add(links, n);
    for (const f of doc.querySelectorAll("iframe")) {
      try {
        look(f.contentWindow);
      } catch (_) { // a player of another site: only its address can be seen
        if (f.offsetWidth > 200 && f.offsetHeight > 110) add(frames, f.src);
      }
    }
  };
  try {
    look(window);
  } catch (_) {
    // the address of the page is still worth sending
  }
  const lang = navigator.language || "";
  // The Shortcuts app looks for the address in a text, and may end it at a
  // bracket or an apostrophe (every browser's name has brackets).
  const strict = (text) => encodeURIComponent(text).replace(/[!'()*~]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase());
  const address = home + "#send=" + strict(JSON.stringify({
    page: location.href, title: document.title.slice(0, 250), links, frames, agent: navigator.userAgent,
    language: lang.includes("-") ? lang + "," + lang.split("-")[0] + ";q=0.9" : lang,
  }));
  if (done) done(address);
  else location.href = address;
}

const scriptText = () => "(" + bookmarkScript.toString().replace(/\s*\/\/ .*$/gm, "").replace(/\n\s*/g, "\n") + ")";

function bookmarkText(home) {
  return "javascript:" + encodeURIComponent(scriptText() + "(" + JSON.stringify(home) + ")");
}

// shortcutText is for the action "Run JavaScript on Webpage": it has to call
// completion, and what it gives there goes to the next action.
function shortcutText(home) {
  return scriptText() + "(" + JSON.stringify(home) + ", completion);";
}

// readSent: what stands behind the "#", or null. "#link=" is for a Shortcut
// in the share menu of any app, which knows only the address. It puts it
// there as it is, so its own %-signs must stay.
function readSent(hash) {
  const m = /^#(send|link)=(.+)$/s.exec(String(hash || ""));
  if (!m) return null;
  try {
    const text = m[1] === "link" && /^https?:\/\//i.test(m[2]) ? m[2] : decodeURIComponent(m[2]);
    const s = m[1] === "link" ? { page: (/https?:\/\/\S+/.exec(text) || [""])[0] } : JSON.parse(text);
    const list = (x) => (Array.isArray(x) ? x.filter((l) => typeof l === "string").slice(0, 8) : []);
    const word = (x) => (typeof x === "string" ? x : "");
    const out = { page: word(s.page), title: word(s.title), links: list(s.links), refs: list(s.refs), frames: list(s.frames), agent: word(s.agent), language: word(s.language) };
    return /^https?:\/\//i.test(out.page) ? out : null;
  } catch (_) {
    return null;
  }
}

Object.assign(ui, {
  sent: null,
  sentJob: "", // the download that came of it, until the page is left

  wireSend(on) {
    on("send-yes", "click", () => this.sendNow());
    on("send-no", "click", () => { this.sent = null; this.el("send").close(); });
    on("sent-back", "click", () => this.backToVideo());
    on("sent-save", "click", () => this.toDevice(this.sentJob, 0).catch((err) => this.showError(err)));
    on("bookmark-copy", "click", () => this.copyText(bookmarkText(location.origin + "/"), this.el("bookmark-copy")));
    on("shortcut-copy", "click", () => this.copyText(shortcutText(location.origin + "/"), this.el("shortcut-copy")));
    on("shared-copy", "click", () => this.copyText(location.origin + "/#link=", this.el("shared-copy")));
    // The page on the home screen has no extensions, only Safari itself has.
    if (navigator.standalone === true) this.el("script-open").href = "x-safari-" + location.origin + "/videocatcher.user.js";
    window.addEventListener("hashchange", () => this.takeSent());
  },

  // takeSent shows what came with the address and takes it out of it, so a
  // reload does not ask again.
  takeSent() {
    const s = readSent(location.hash);
    if (!s) return;
    history.replaceState(null, "", location.pathname);
    this.sent = s;
    this.clearError("send-error");
    this.el("send-title").textContent = s.title || s.page;
    this.el("send-host").textContent = hostOf(s.page);
    this.el("send-found").textContent = t(s.links.length > 0 ? "send.found" : s.frames.length > 0 ? "send.frame" : "send.page");
    this.fillSelect("send-quality", this.init.choices.quality, (v) => t("q." + v));
    this.el("send-quality").value = this.init.settings.defaults.quality;
    if (!this.el("send").open) this.el("send").showModal();
  },

  async sendNow() {
    if (!this.sent) return;
    this.clearError("send-error");
    this.el("send-yes").disabled = true;
    try {
      const job = await this.backend().Send(this.sent, this.el("send-quality").value);
      this.sent = null;
      this.sentJob = job.id;
      this.el("send").close();
      if (!this.jobs.has(job.id)) this.upsertJob(job); // else the list knows it better already
      this.showSent();
      this.el("sent-box").scrollIntoView({ block: "start" });
    } catch (err) {
      this.showError(err, "send-error");
    } finally {
      this.el("send-yes").disabled = false;
    }
  },

  // backToVideo: the bookmark came here in the tab of the video, the button
  // and a Shortcut opened a tab of their own.
  backToVideo() {
    if (history.length > 1) return void history.back();
    window.close();
    setTimeout(() => { this.el("sent-back").hidden = true; }, 500); // the browser keeps the tab
  },

  // showSent keeps the sent video in view above the list: the user stays
  // here, and saves it on the phone as soon as it is finished.
  showSent() {
    const j = this.jobs.get(this.sentJob);
    this.el("sent-box").hidden = !j;
    if (!j) return;
    const failed = j.status === "failed" || j.status === "cancelled";
    this.el("sent-text").textContent = t(j.status === "done" ? "sent.done" : failed ? "sent.failed" : j.status === "confirm" && j.there ? "sent.there" : "sent.loads");
    this.el("sent-save").hidden = j.status !== "done" || (j.files || []).length !== 1;
  },
});

globalThis.vcBookmarkText = bookmarkText;
globalThis.vcShortcutText = shortcutText;
globalThis.vcReadSent = readSent;
