// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The button "To my server" in Safari on an iPhone, which takes no extension
// from outside the App Store. The free app Userscripts runs this script in
// every page and frame, together with page.js of the extension, which finds
// what a player loads (userscript.go puts the two into one file, with the
// address of the server as vcHome).
//
// Frames tell the page around them what they found. That page shows one
// button as soon as there is a video. A tap opens the page of the server in
// a new tab with what was found behind the "#" (send.js), and that page asks
// before it downloads. There is no key in here: the script runs inside pages
// of others, which can read it.
(() => {
  "use strict";

  const mark = "videocatcher-button";
  const minSeconds = 20; // shorter clips are previews and ads
  const maxLinks = 8;
  // Sites yt-dlp reads best by the address of the page. What their players
  // load are pieces nobody can put together.
  const byPage = /(^|\.)(youtube(-nocookie)?\.com|youtu\.be|vimeo\.com|dailymotion\.com|twitch\.tv|tiktok\.com|instagram\.com|facebook\.com|x\.com|twitter\.com|reddit\.com|ardmediathek\.de|zdf\.de|arte\.tv)$/i;
  const isWeb = (l) => typeof l === "string" && l.length < 3000 && /^https?:\/\//i.test(l);

  let isTop = true;
  try {
    isTop = window.top === window;
  } catch (e) {
    isTop = false;
  }
  if (location.origin === new URL(vcHome).origin) return;

  let found = new Map(); // link -> { url, from, rank, time }
  let players = new Set(); // frames of this page that hold a video
  let memory = false; // a video fed piece by piece: files the player loads are its pieces
  let video = false; // this frame shows a video worth the button
  let locked = false; // copy protected
  let address = location.href;
  let since = 0; // when the page changed its address, on the clock of performance

  // The lower the rank, the likelier it is what the user watches.
  function rankOf(d) {
    if (d.kind === "dash" || d.kind === "ism" || (d.kind === "hls" && d.master)) return 1;
    if (d.kind === "hls") return d.live || !(d.duration > 0 && d.duration < minSeconds) ? 2 : 0;
    return d.kind === "file" && /v|^$/.test(d.tracks || "") && !(d.duration > 0 && d.duration < minSeconds) ? 3 : 0;
  }

  function add(url, rank) {
    const old = found.get(url);
    if (!isWeb(url) || !rank || (old && old.rank <= rank)) return;
    if (!old && found.size >= 60) return;
    found.set(url, { url, from: isWeb(location.href) ? location.href : "", rank, time: Date.now() });
    later();
  }

  // What page.js says. It comes out of the page's world, so it is only ever a
  // link in a list the user is asked about.
  document.addEventListener("videocatcher-found", (e) => {
    let d;
    try {
      d = JSON.parse(e.detail);
    } catch (err) {
      return;
    }
    if (!d || typeof d !== "object") return;
    if (d.locked === true) locked = true;
    if (d.blob === true || typeof d.list === "string") memory = true;
    if (Array.isArray(d.links)) for (const l of d.links.slice(0, 16)) {
      // One film in several qualities: the best first.
      if (l) add(l.url, (l.kind === "video" ? 5 : 4) - (l.height > 0 && l.height < 5000 ? l.height / 10000 : 0));
    }
    else if (typeof d.url === "string" && d.kind) add(d.url, rankOf(d));
    later();
  });

  // look reads the videos of this frame: what plays now comes first.
  function look() {
    try {
      video = false;
      for (const v of document.querySelectorAll("video")) {
        const long = Number.isFinite(v.duration) ? v.duration >= minSeconds : v.duration === Infinity || !v.paused || v.clientWidth >= 250;
        if (!long) continue;
        video = true;
        if (/^blob:/i.test(v.currentSrc)) memory = true;
        else add(v.currentSrc || v.src, v.paused ? 2 : 0.5);
        if (!v.currentSrc) for (const s of v.querySelectorAll("source")) add(s.src, 3);
      }
      // Where the site lets page.js not in, the names of what was loaded are left.
      // The list of the qualities is loaded before the lists it names.
      for (const r of performance.getEntriesByType("resource")) {
        if (r.startTime >= since && /\.(m3u8|mpd)(\?|$)/i.test(r.name)) add(r.name, 2.5 + r.startTime / 1e9);
      }
    } catch (e) {
      // A page that is going away while it is read.
    }
  }

  // usable leaves out the pieces of a video that is fed from memory.
  const usable = () => [...found.values()].filter((f) => !(memory && f.rank === 3));

  let timer = 0;
  function later() {
    if (!timer) timer = setTimeout(() => { timer = 0; tell(); }, 300);
  }
  function tell() {
    if (isTop) return void show();
    if (locked || (!video && found.size === 0)) return;
    const links = byPage.test(location.hostname) ? [] : usable().slice(-20); // there the address of the player says it all
    window.top.postMessage({ [mark]: 1, page: isWeb(location.href) ? location.href : "", links }, "*");
  }

  // --- the page: gathers, and shows the button ---

  // best gives the links to send, the likeliest first. Of two alike the newer
  // one counts: a page can show one video after the other.
  function best() {
    if (byPage.test(location.hostname)) return [];
    return usable().sort((a, b) => a.rank - b.rank || b.time - a.time).slice(0, maxLinks);
  }

  function frames() {
    const out = [...players];
    for (const f of document.querySelectorAll("iframe")) {
      if (f.offsetWidth > 200 && f.offsetHeight > 110 && isWeb(f.src) && !out.includes(f.src)) out.push(f.src);
    }
    return out.slice(0, maxLinks);
  }

  function target() {
    look();
    const links = best();
    const lang = navigator.language || "";
    return vcHome + "#send=" + encodeURIComponent(JSON.stringify({
      page: location.href, title: document.title.slice(0, 250), links: links.map((l) => l.url), refs: links.map((l) => l.from),
      frames: byPage.test(location.hostname) ? [] : frames(), agent: navigator.userAgent,
      language: lang.includes("-") ? lang + "," + lang.split("-")[0] + ";q=0.9" : lang,
    }));
  }

  let box = null;
  let go = null; // the link of the button
  let closed = false; // by the user, until the page is loaded again
  function show() {
    const yes = !closed && !locked && (video || players.size > 0 || usable().length > 0);
    if (box && (!yes || !box.isConnected)) {
      box.remove();
      box = null;
    }
    if (yes && !box && document.documentElement) build();
    aim();
  }

  // aim: the link says all it has to at any time, not only once it is tapped.
  // Many sites catch every tap for their adverts, and the button never hears
  // of its own; the browser still opens the link as it stands there.
  function aim() {
    if (!box) return;
    let to;
    try {
      to = target();
    } catch (e) {
      to = vcHome + "#link=" + location.href; // the page alone is still worth sending
    }
    if (go.href !== to) go.href = to;
  }

  // The button lives in a tree of its own, so no rule of the page reaches it.
  // Styles are set one by one: many sites forbid style elements.
  function build() {
    const make = (tag, text, style) => {
      const el = document.createElement(tag);
      el.textContent = text;
      Object.assign(el.style, { font: "500 14px/1 -apple-system, system-ui, sans-serif", color: "#fff", background: "none", border: "0", margin: "0",
        height: "36px", cursor: "pointer", touchAction: "manipulation", textDecoration: "none", ...style });
      return el;
    };
    const de = /^de\b/i.test(navigator.language || "");
    box = document.createElement("div");
    const s = box.style;
    for (const [k, v] of Object.entries({ all: "initial", position: "fixed", "z-index": "2147483647", right: "calc(12px + env(safe-area-inset-right, 0px))",
      bottom: "calc(16px + env(safe-area-inset-bottom, 0px))", display: "flex", "align-items": "center", background: "rgba(20,40,48,.5)",
      "border-radius": "18px", "backdrop-filter": "blur(6px)", "-webkit-backdrop-filter": "blur(6px)" })) s.setProperty(k, v, "important");
    // Small and half transparent (the user's wish): it lies on other people's pages.
    go = make("a", "\u2193", { width: "40px", fontSize: "20px", display: "flex", alignItems: "center", justifyContent: "center" });
    go.setAttribute("aria-label", de ? "An meinen Server" : "To my server");
    go.target = "_blank";
    go.rel = "noopener noreferrer"; // the site gets no hold of the new tab
    go.addEventListener("click", (e) => { e.stopPropagation(); aim(); });
    const no = make("button", "\u00d7", { width: "30px", padding: "0 6px 0 0", fontSize: "17px", opacity: ".7" });
    no.setAttribute("aria-label", de ? "Ausblenden" : "Hide");
    no.addEventListener("click", (e) => { e.stopPropagation(); closed = true; show(); });
    box.attachShadow({ mode: "closed" }).append(go, no);
    document.documentElement.append(box);
  }

  if (isTop) {
    window.addEventListener("message", (e) => {
      const d = e.data;
      if (!d || typeof d !== "object" || d[mark] !== 1 || !Array.isArray(d.links)) return;
      e.stopImmediatePropagation(); // not meant for the page
      if (isWeb(d.page) && players.size < 20) players.add(d.page);
      for (const l of d.links.slice(0, 20)) {
        if (!l || !isWeb(l.url) || !(l.rank > 0) || (found.size >= 60 && !found.has(l.url))) continue;
        found.set(l.url, { url: l.url, from: isWeb(l.from) ? l.from : "", rank: Number(l.rank), time: Number(l.time) || 0 });
      }
      later();
    }, true);
  }

  for (const name of ["loadedmetadata", "durationchange", "playing"]) document.addEventListener(name, () => { look(); later(); }, true);
  document.addEventListener("DOMContentLoaded", () => { look(); later(); });
  window.addEventListener("load", () => { look(); later(); });
  setInterval(() => {
    // Many sites change the address without loading a page: what was found
    // before belongs to the video before.
    const now = location.href.split("#")[0];
    if (now !== address.split("#")[0]) {
      const before = Date.now() - 3000;
      since = performance.now() - 3000;
      found = new Map([...found].filter(([, f]) => f.time > before));
      players = new Set();
      locked = closed = false;
    }
    address = location.href;
    look();
    tell();
  }, 1500);

  // page.js keeps pieces for a recording until it hears that there is none.
  const channel = new MessageChannel();
  window.postMessage({ vc: "port" }, "*", [channel.port2]);
  channel.port1.postMessage({ record: false });
})();
