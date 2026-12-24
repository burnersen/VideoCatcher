// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Runs next to every page and every frame (in the extension's own world,
// the page cannot reach it) and tells background.js what the requests alone
// do not show:
//
//   - the streams page.js found in the answers the player got, and a list
//     the player built in memory, which has no link,
//   - the videos the page names in its markup (<video>, <audio>, <source>),
//     also before they are loaded or when they came from the cache,
//   - that a video plays from memory (blob), so the popup can say why
//     there is nothing to list,
//   - that this frame holds a player: its address is worth a try,
//   - what page.js noted about how the player gets its video, for the
//     report a user can copy when nothing is found.
//
// While the user records a tab, it also hands on the pieces of the video
// page.js copies.
//
// It reads the page and changes nothing on it, with one exception the user
// asks for: a recording can play the video faster, without sound.
(() => {
  "use strict";

  const api = globalThis.browser || globalThis.chrome;
  const eventName = "videocatcher-found";
  const againAfterMs = 15000;
  const minSeconds = 20; // shorter clips are previews and ads
  const minWidth = 300; // a video drawn smaller is a preview tile
  const maxListChars = 3 * 1024 * 1024; // a list from memory, as JSON text

  let isTop = true;
  try {
    isTop = window.top === window;
  } catch (e) {
    isTop = false;
  }
  const webFrame = /^https?:/i.test(location.href);

  const told = new Map(); // link -> when it was last reported
  const watched = new WeakSet(); // media inside shadow trees that have listeners
  let items = [];
  let notes = [];
  let lists = [];
  let texts = [];
  let locked = false;
  let blob = false;
  let embed = false;
  let blobTold = false;
  let embedTold = false;
  let timer = null;

  function flush() {
    timer = null;
    const message = { type: "vc-found", items, notes, lists, texts, blob: blob && !blobTold, embed: embed && !embedTold, locked };
    items = [];
    notes = [];
    lists = [];
    texts = [];
    locked = false;
    if (message.items.length === 0 && message.notes.length === 0 && message.lists.length === 0 && message.texts.length === 0 &&
      !message.blob && !message.embed && !message.locked) return;
    blobTold = blobTold || blob;
    embedTold = embedTold || embed;
    try {
      const sent = api.runtime.sendMessage(message);
      if (sent && sent.catch) sent.catch(() => {}); // nobody answers, and nobody has to
    } catch (e) {
      // The extension was reloaded or removed while the page stayed open.
    }
  }

  function later() {
    if (timer === null) timer = setTimeout(flush, 300);
  }

  function add(item) {
    const now = Date.now();
    // Once more when the size of the picture has become known.
    const key = item.via + (item.height ? "+ " : " ") + item.url;
    if (now - (told.get(key) || 0) < againAfterMs || items.length >= 20) return;
    if (told.size > 500) told.clear();
    told.set(key, now);
    items.push(item);
    later();
  }

  // What page.js found. The event comes out of the page's world: only a
  // short text is read, and background.js checks every field again.
  document.addEventListener(eventName, (e) => {
    let d;
    try {
      if (typeof e.detail !== "string") return;
      // Short, except for the text of a list and the links in the page's data.
      if (e.detail.length > 8192 && !(e.detail.length <= maxListChars && /^\{"(list|text|links)":/.test(e.detail))) return;
      d = JSON.parse(e.detail);
    } catch (err) {
      return;
    }
    if (!d || typeof d !== "object") return;
    if (typeof d.list === "string") {
      // A list without a link (background.js checks it again). The newest
      // counts: a player that starts over builds a new one.
      lists = [{ text: d.list, master: d.master === true, duration: d.duration }];
      later();
    } else if (typeof d.text === "string" && typeof d.url === "string") {
      // The player's copy of a list that has a link.
      if (texts.length < 20) texts.push({ url: d.url, text: d.text });
      later();
    } else if (Array.isArray(d.links)) {
      // Links from the page's data, which nobody has opened yet.
      for (const l of d.links.slice(0, 16)) {
        if (l && typeof l.url === "string" && l.url.length <= 4096) add({ url: l.url, kind: l.kind, height: l.height, set: l.set, via: "named" });
      }
    } else if (d.locked === true) {
      locked = true;
      later();
    } else if (typeof d.note === "string") {
      // For the report only (background.js checks it again).
      if (notes.length < 10 && d.note.length <= 200) notes.push(d.note);
      later();
    } else if (d.blob === true) {
      blob = true;
      later();
    } else if (typeof d.url === "string") {
      add({ url: d.url, kind: d.kind, master: d.master, duration: d.duration, live: d.live, tracks: d.tracks, qualities: d.qualities,
        width: d.width, height: d.height, via: "sniff" });
    }
  });

  // worth says whether a video or audio element is the thing a visitor came
  // for: long enough when its length is known, else big enough or playing.
  function worth(el, isVideo) {
    const d = el.duration;
    if (Number.isFinite(d)) return d >= minSeconds;
    if (d === Infinity) return true; // a live stream
    if (!el.paused) return true;
    return isVideo ? el.clientWidth >= minWidth : el.controls;
  }

  function look(el) {
    if (!el || (el.tagName !== "VIDEO" && el.tagName !== "AUDIO")) return;
    const isVideo = el.tagName === "VIDEO";
    if (!worth(el, isVideo)) return;
    const links = new Set([el.currentSrc, el.src]);
    for (const s of el.querySelectorAll("source[src]")) links.add(s.src);
    for (const link of links) {
      if (!link) continue;
      if (/^https?:/i.test(link)) {
        const item = { url: link, kind: isVideo ? "video" : "audio", via: "dom" };
        // What plays right now shows how big and how long it is.
        if (link === el.currentSrc && Number.isFinite(el.duration)) item.duration = el.duration;
        if (link === el.currentSrc && el.videoHeight > 0) Object.assign(item, { width: el.videoWidth, height: el.videoHeight });
        add(item);
      }
      else if (/^(blob|mediastream):/i.test(link) && isVideo) blob = true;
    }
    if (isVideo && !isTop && webFrame) embed = true;
    if ((blob && !blobTold) || (embed && !embedTold)) later();
  }

  // Media events do not bubble, but they can be caught on the way down.
  const mediaEvents = ["loadedmetadata", "durationchange", "playing"];
  for (const name of mediaEvents) document.addEventListener(name, (e) => look(e.target), true);

  // shadowOf opens the tree of a web component, also one the page keeps to
  // itself (closed): extensions may look inside.
  function shadowOf(el) {
    if (el.shadowRoot) return el.shadowRoot;
    if (!/-/.test(el.tagName) && !/^(DIV|SPAN|SECTION|ARTICLE|MAIN|BODY)$/.test(el.tagName)) return null;
    try {
      if (api.dom && api.dom.openOrClosedShadowRoot) return api.dom.openOrClosedShadowRoot(el); // Chrome, Edge
      return el.openOrClosedShadowRoot || null; // Firefox
    } catch (e) {
      return null;
    }
  }

  // scan looks at every video and audio element, also inside shadow trees
  // (players built as web components), whose events do not come out.
  function scan(root, depth) {
    for (const el of root.querySelectorAll("video, audio")) {
      if (depth > 0 && !watched.has(el)) {
        watched.add(el);
        for (const name of mediaEvents) el.addEventListener(name, () => look(el));
      }
      look(el);
    }
    if (depth >= 3) return;
    let seen = 0;
    for (const el of root.querySelectorAll("*")) {
      if (++seen > 20000) break;
      const inside = shadowOf(el);
      if (inside) scan(inside, depth + 1);
    }
  }

  function scanPage() {
    try {
      scan(document, 0);
    } catch (e) {
      // A page that is going away while it is read.
    }
  }

  // Players are built late: when the page is read, when it is loaded, and
  // twice after that.
  document.addEventListener("DOMContentLoaded", scanPage);
  window.addEventListener("load", () => {
    scanPage();
    setTimeout(scanPage, 2000);
    setTimeout(scanPage, 6000);
  });

  // --- recording ---

  // page.js copies what the player feeds to the browser, this passes it on
  // to background.js (recorder.js). The way between the two is a channel
  // only they hold; page.js takes its end before any script of the page
  // runs. Whether this tab is being recorded at all, background.js knows.
  function toText(bytes) {
    if (typeof bytes.toBase64 === "function") return bytes.toBase64();
    let s = "";
    for (let i = 0; i < bytes.length; i += 0x8000) s += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
    return btoa(s);
  }

  // bytesOf gives the bytes of a piece, or null. In Firefox a piece still
  // belongs to the page's world: it is no ArrayBuffer of this script and
  // must not be read, only a copy of it may.
  function bytesOf(data) {
    if (data instanceof ArrayBuffer) return new Uint8Array(data);
    if (Object.prototype.toString.call(data) !== "[object ArrayBuffer]") return null;
    return new Uint8Array(structuredClone(data));
  }

  const step = 1536 * 1024; // what one message to Video-Catcher may hold
  function record(channel, fast) {
    const out = api.runtime.connect({ name: "vc-record" });
    let open = true;
    let best = null; // the longest video of this frame: the film, not an advert
    let late = 0; // bytes that are not written yet
    let fed = false; // a player feeds the video piece by piece
    let raw = false; // pieces the program cannot put in order (mediaparts.go)
    let held = null; // the player says it is done, but a part was left out
    let heldAt = 0;
    let hurried = null; // the video that plays faster because of us
    const ahead = globalThis.vcAhead.make();
    out.onDisconnect.addListener(() => {
      open = false;
      channel.postMessage({ record: false });
    });
    out.onMessage.addListener((m) => {
      if (!m) return;
      if (m.wrote > 0) late -= m.wrote;
      if (m.taken) channel.postMessage({ taken: true });
    });
    channel.onmessage = (e) => {
      const m = e.data;
      if (!open || !m || typeof m !== "object") return;
      const bytes = bytesOf(m.data);
      if (m.what === "track" && m.file !== true) {
        fed = true;
        raw = raw || !/^(video|audio)\/(mp4|webm)\b/i.test(m.mime);
      }
      if (fast && m.what === "end" && m.file !== true && best && Math.abs(m.seconds - best.duration) < 6 && !ahead.whole(best.duration)) {
        held = m;
        heldAt = Date.now();
        return;
      }
      if (!bytes) {
        out.postMessage({ what: m.what, source: m.source, track: m.track, mime: m.mime, seconds: m.seconds, file: m.file === true });
        return;
      }
      late += bytes.length;
      for (let i = 0; i < bytes.length; i += step) {
        out.postMessage({ what: "data", source: m.source, track: m.track, cut: m.cut === true && i === 0, offset: m.offset, length: m.length,
          wait: m.wait === true && i + step >= bytes.length, data: toText(bytes.subarray(i, i + step)) });
      }
    };
    channel.postMessage({ record: true });

    // faster gets through the film as fast as it loads (ahead.js); what is
    // too short for that, or does not go along, plays 4 times as fast.
    function faster() {
      const v = best;
      if (!v || !open) return;
      const now = Date.now();
      let act = null;
      if (fed && !/^https?:/i.test(v.currentSrc)) {
        const ranges = [];
        for (let i = 0; i < v.buffered.length; i++) ranges.push([v.buffered.start(i), v.buffered.end(i)]);
        act = ahead.next(now, { at: v.currentTime, length: v.duration, height: v.videoHeight, paused: v.paused, seeking: v.seeking, ranges, raw }, late);
      } else if (/^https?:/i.test(v.currentSrc) && Number.isFinite(v.duration)) {
        act = { play: true }; // a file: an advert, mostly
      } // else a player that knows the length before it has a part of the film
      if (act && act.drop) return void channel.postMessage({ drop: act.drop, length: v.duration });
      if (act && !v.paused) v.muted = true;
      if (act && act.play && !v.paused && v.playbackRate < 4) {
        v.playbackRate = 4;
        hurried = v;
      } else if (!(act && act.play) && hurried === v) {
        // Faster would only use up what the player has loaded.
        if (v.playbackRate === 4) v.playbackRate = 1;
        hurried = null;
      }
      if (act && "to" in act) v.currentTime = act.to;
      if (held && (ahead.whole(v.duration) || now - heldAt > 60000)) {
        out.postMessage({ what: "end", source: held.source, seconds: held.seconds, file: false });
        held = null;
      }
    }
    if (fast) {
      setInterval(faster, 250);
      // In a tab in the background timers are slow, the events of a video are not.
      for (const name of ["timeupdate", "progress", "seeked"]) document.addEventListener(name, (e) => { if (e.target === best) faster(); }, true);
    }

    // Where the video is, for the popup.
    setInterval(() => {
      const all = [];
      const collect = (root, depth) => {
        all.push(...root.querySelectorAll("video"));
        if (depth < 3) for (const el of [...root.querySelectorAll("*")].slice(0, 20000)) { const inside = shadowOf(el); if (inside) collect(inside, depth + 1); }
      };
      collect(document, 0);
      best = null;
      for (const v of all) if (!best || (v.duration || 0) > (best.duration || 0)) best = v;
      if (!best || !open) return;
      out.postMessage({ what: "time", at: (fast && ahead.loaded(best.duration)) || best.currentTime || 0, of: Number.isFinite(best.duration) ? best.duration : 0 });
    }, fast ? 1000 : 2000);
  }

  try {
    const { port1, port2 } = new MessageChannel();
    window.postMessage({ vc: "port" }, "*", [port2]);
    Promise.resolve(api.runtime.sendMessage({ type: "vc-recording" })).then((answer) => {
      if (answer && answer.record === true) record(port1, answer.fast === true);
      else port1.postMessage({ record: false });
    }).catch(() => port1.postMessage({ record: false })); // the extension was updated in between
  } catch (e) {
    // A window without channels, or an extension that is gone: no recording.
  }
})();
