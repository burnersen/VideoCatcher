// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Videos sent from an iPhone (send.go). Its browsers have no extension for
// this, but a bookmark can be a small script: it looks at the page with the
// video and opens this page with what it found behind the "#".
"use strict";

/* global t, ui, hostOf */

// bookmarkScript runs inside the page with the video. It is turned into
// text, so it may use nothing from outside itself but its argument.
function bookmarkScript(home) {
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
  location.href = home + "#send=" + encodeURIComponent(JSON.stringify({
    page: location.href, title: document.title.slice(0, 250), links, frames, agent: navigator.userAgent,
    language: lang.includes("-") ? lang + "," + lang.split("-")[0] + ";q=0.9" : lang,
  }));
}

function bookmarkText(home) {
  return "javascript:" + encodeURIComponent("(" + bookmarkScript.toString().replace(/\s*\/\/ .*$/gm, "").replace(/\n\s*/g, "\n") + ")(" + JSON.stringify(home) + ")");
}

// readSent: what stands behind the "#", or null. "#link=" is for a Shortcut
// in the share menu, which knows only the address.
function readSent(hash) {
  const m = /^#(send|link)=(.+)$/s.exec(String(hash || ""));
  if (!m) return null;
  try {
    const text = decodeURIComponent(m[2]);
    const s = m[1] === "link" ? { page: (/https?:\/\/\S+/.exec(text) || [""])[0] } : JSON.parse(text);
    const list = (x) => (Array.isArray(x) ? x.filter((l) => typeof l === "string").slice(0, 8) : []);
    const word = (x) => (typeof x === "string" ? x : "");
    const out = { page: word(s.page), title: word(s.title), links: list(s.links), frames: list(s.frames), agent: word(s.agent), language: word(s.language) };
    return /^https?:\/\//i.test(out.page) ? out : null;
  } catch (_) {
    return null;
  }
}

Object.assign(ui, {
  sent: null,

  wireSend(on) {
    on("send-yes", "click", () => this.sendNow());
    on("send-no", "click", () => { this.sent = null; this.el("send").close(); });
    on("send-back", "click", () => history.back());
    on("bookmark-copy", "click", () => this.copyText(bookmarkText(location.origin + "/"), this.el("bookmark-copy")));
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
    this.el("send-ask").hidden = false;
    this.el("send-done").hidden = true;
    if (!this.el("send").open) this.el("send").showModal();
  },

  async sendNow() {
    if (!this.sent) return;
    this.clearError("send-error");
    this.el("send-yes").disabled = true;
    try {
      this.upsertJob(await this.backend().Send(this.sent, this.el("send-quality").value));
      this.sent = null;
      this.el("send-ask").hidden = true;
      this.el("send-done").hidden = false;
    } catch (err) {
      this.showError(err, "send-error");
    } finally {
      this.el("send-yes").disabled = false;
    }
  },
});

globalThis.vcBookmarkText = bookmarkText;
globalThis.vcReadSent = readSent;
