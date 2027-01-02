// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Runs inside the page itself (world "MAIN"), before the page's own
// scripts. background.js sees only links and headers; many sites hand their
// player a stream those say nothing about. This script looks at what comes
// back:
//
//   - an answer that begins like a list of a stream (HLS, DASH, Smooth
//     Streaming) is one, whatever its link and type say. The text of an HLS
//     list goes along: some links open only once, and then the player's
//     copy is all there is,
//   - an answer that begins like a video file is one,
//   - JSON and scripts, also the ones written into the page, name the
//     streams a player loads only after a click,
//   - a list the player builds in the page's memory has no link at all: the
//     list itself is passed on,
//   - workers a page starts from memory are watched the same way,
//   - copy protection (EME) is noted, so the user is told instead of left
//     searching,
//   - and while the user records a video (record.js), what the player
//     feeds to the browser is copied.
//
// It makes no request of its own and changes no answer; whatever goes
// wrong in here is swallowed, so a page never breaks because of it. The page
// can see this script and could send made-up events: that only puts a link
// into the list the user reads, and background.js checks what arrives.
(() => {
  "use strict";

  const eventName = "videocatcher-found";
  function tell(detail) {
    document.dispatchEvent(new CustomEvent(eventName, { detail: JSON.stringify(detail) }));
  }

  // core is everything that works in a page and in a worker alike. It is
  // also handed to workers as text, so it may use nothing from outside
  // itself. It returns what the page part below needs.
  function core(win, tell) {
    const headChars = 2048; // a manifest shows itself in its first lines
    const maxChars = 1024 * 1024; // no list of a stream and no player's settings are longer
    const maxList = 1536 * 1024; // but a list built in memory holds all its qualities in itself
    const againAfterMs = 15000;
    const told = new Map(); // link -> when it was last reported
    let budget = 32 * 1024 * 1024; // characters of other answers searched for links, for one page
    let looks = 60; // video answers looked into, for one page

    // inspect says what a text is: { kind, master, duration, live, qualities }
    // or null. "master" is an HLS list of qualities (the one worth
    // downloading); "duration" the length in seconds of a single quality that
    // has an end, or of a DASH or Smooth Streaming manifest; "qualities" are
    // those such a manifest names (an HLS list is passed on whole, quality.js
    // reads them there).
    function inspect(text) {
      const head = text.slice(0, headChars);
      if (/^\uFEFF?\s*#EXTM3U/.test(head)) {
        const master = /#EXT-X-STREAM-INF/.test(text);
        const ends = /#EXT-X-ENDLIST|#EXT-X-PLAYLIST-TYPE:\s*VOD/.test(text);
        let duration = 0;
        if (!master && ends) {
          for (const m of text.matchAll(/#EXTINF:\s*([\d.]+)/g)) duration += Number(m[1]) || 0;
        }
        return { kind: "hls", master, duration: Math.round(duration), live: !master && !ends };
      }
      if (/<MPD[\s>]/.test(head)) return { kind: "dash", ...ofDash(text) };
      if (/<SmoothStreamingMedia[\s>]/.test(head)) return { kind: "ism", ...ofSmooth(text) };
      return null;
    }

    // What a manifest in XML says about itself: [width, height, bit/s] of
    // each picture, how long it is, and whether it is still being made.
    const attr = (tag, name) => (new RegExp("\\s" + name + "=[\"']([^\"']*)[\"']", "i").exec(tag) || [])[1] || "";
    function sizesIn(text, group, one, w, h, rate) {
      const out = [];
      let around = "";
      for (const m of text.matchAll(new RegExp("<(" + group + "|" + one + ")(\\s[^>]*)>", "g"))) {
        if (m[1] === group) around = m[2];
        else {
          const size = [Number(attr(m[2], w) || attr(around, w)), Number(attr(m[2], h) || attr(around, h)), Number(attr(m[2], rate))];
          if (size[1] > 0 && out.length < 40) out.push(size.map((n) => (Number.isFinite(n) ? Math.round(n) : 0)));
        }
      }
      return out;
    }
    function ofDash(text) {
      const top = (/<MPD(\s[^>]*)>/.exec(text) || [])[1] || "";
      const d = /^P(?:(\d+)D)?T?(?:(\d+)H)?(?:(\d+)M)?(?:([\d.]+)S)?$/.exec(attr(top, "mediaPresentationDuration"));
      const seconds = d ? (Number(d[1]) || 0) * 86400 + (Number(d[2]) || 0) * 3600 + (Number(d[3]) || 0) * 60 + (Number(d[4]) || 0) : 0;
      return { duration: Math.round(seconds), live: attr(top, "type") === "dynamic", qualities: sizesIn(text, "AdaptationSet", "Representation", "width", "height", "bandwidth") };
    }
    function ofSmooth(text) {
      const top = (/<SmoothStreamingMedia(\s[^>]*)>/.exec(text) || [])[1] || "";
      const seconds = Number(attr(top, "Duration")) / (Number(attr(top, "TimeScale")) || 1e7);
      return { duration: Math.round(seconds) || 0, live: /^true$/i.test(attr(top, "IsLive")), qualities: sizesIn(text, "StreamIndex", "QualityLevel", "MaxWidth", "MaxHeight", "Bitrate") };
    }

    const textType = /json|text|javascript|ecmascript|html|xml|mpegurl|dash/;

    // worthReading says, from the first characters, whether more of an answer
    // has to be read: a manifest to its end (for the duration and the
    // qualities), other XML until a manifest's first element must have come,
    // and text that may name a stream while there is budget left for it.
    function worthReading(text, type) {
      if (/^\uFEFF?\s*#EXTM3U/.test(text)) return true;
      if (/^\uFEFF?\s*</.test(text) && (text.length < headChars || /<(MPD|SmoothStreamingMedia)[\s>]/.test(text.slice(0, headChars)))) return true;
      return budget > 0 && textType.test(type || "") && !/[\x00-\x08]/.test(text.slice(0, 200));
    }

    // --- video files, known by their first bytes ---

    // mediaFile says what a file is that starts with these bytes, and, as far
    // as its start tells: which tracks it has ("v", "a", "va" or ""), how big
    // the picture is and how long it all is.
    function mediaFile(bytes) {
      const at = (i, s) => { for (let k = 0; k < s.length; k++) if (bytes[i + k] !== s.charCodeAt(k)) return false; return true; };
      if (bytes.length < 16) return null;
      if (at(4, "ftyp")) {
        let v = false, a = false, width = 0, height = 0, duration = 0;
        const num = (i) => (i + 4 <= bytes.length ? bytes[i] * 16777216 + (bytes[i + 1] << 16) + (bytes[i + 2] << 8) + bytes[i + 3] : 0);
        const end = Math.min(bytes.length - 20, 256 * 1024);
        for (let i = 8; i < end; i++) {
          // "hdlr", then version, flags and four empty bytes, then the kind.
          if (bytes[i] === 0x68 && at(i, "hdlr")) {
            if (at(i + 12, "vide")) v = true;
            if (at(i + 12, "soun")) a = true;
          }
          // The head of a track ends with the size of its picture, 16 bits
          // before and 16 after the point; sound has none.
          if (bytes[i] === 0x74 && !height && at(i, "tkhd")) {
            const size = i + (bytes[i + 4] === 1 ? 92 : 80);
            width = num(size) >>> 16;
            height = num(size + 4) >>> 16;
          }
          if (bytes[i] === 0x6d && !duration && at(i, "mvhd")) {
            const long = bytes[i + 4] === 1;
            const scale = num(i + (long ? 24 : 16));
            const length = long ? num(i + 28) * 4294967296 + num(i + 32) : num(i + 20);
            if (scale > 0 && length < 4294967295) duration = Math.round(length / scale);
          }
        }
        return { ext: "mp4", tracks: (v ? "v" : "") + (a ? "a" : ""), width, height, duration };
      }
      if (bytes[0] === 0x1a && bytes[1] === 0x45 && bytes[2] === 0xdf && bytes[3] === 0xa3) return { ext: "webm", tracks: "" };
      if (at(0, "FLV")) return { ext: "flv", tracks: "" };
      return null;
    }

    // --- links in JSON and scripts ---

    const fileExts = "mp4|m4v|webm|mkv|mov|flv";
    // A link without "https:" must not follow a letter, and every link has an
    // end to its length: a picture written into JSON is full of "//".
    const fullLink = new RegExp("(?:https?:|(?<![\\w+/:]))//[^\\s\"'<>\\\\|^`{}]{1,2000}?\\.(m3u8|mpd|" + fileExts + ")(?:/?\\?[^\\s\"'<>\\\\|^`]*)?(?=$|[\\s\"'<>\\\\|^`,;)\\]}])", "gi");
    const shortLink = new RegExp("[\"']((?!(?:https?:)?//)[\\w%~@+/.-][^\\s\"'<>\\\\|^`{}()\\[\\]:]*?\\.(m3u8|mpd|" + fileExts + ")(?:\\?[^\\s\"'<>\\\\|^`]*)?)[\"']", "gi");
    // What players show on the time line, on hover or before the film.
    const notTheFilm = /(?:^|[/_.=-])(?:previews?|thumb(?:s|nails?)?|sprites?|storyboard|teaser|trailer|hover|poster|vast|vpaid|preroll|adverts?|ads?|banner|promo|placeholder|blank|loading|intro|silence|sample)(?:[/_.=0-9-]|$)/i;
    const heights = "2160|1440|1080|720|576|540|480|360|240|180|144";
    const inUrl = new RegExp("(?:^|[^0-9])(" + heights + ")p?(?![0-9])");
    const keyBefore = new RegExp("[\"']?(" + heights + ")p?[\"']?\\s*:\\s*[\"']?$");
    const labelNear = new RegExp("[\"']?(?:label|res|resolution|quality|height|size|title|name|type|format)[\"']?\\s*[:=]\\s*[\"']?[^\"',}]{0,16}?(" + heights + ")", "i");

    // heightOf reads how high the picture of a link is, from the link or
    // from the label next to it ({ label: "720p", file: "..." }).
    function heightOf(text, start, end, url) {
      const size = /(?:^|[^0-9])\d{3,4}x(\d{3,4})(?![0-9])/.exec(url);
      if (size) return Number(size[1]);
      const own = inUrl.exec(url.replace(/^(?:https?:)?\/\/[^/]*/i, ""));
      if (own) return Number(own[1]);
      const before = text.slice(Math.max(0, start - 120), start).split(/[{}[\]<>;]/).pop();
      const key = keyBefore.exec(before);
      if (key) return Number(key[1]);
      const label = labelNear.exec(before) || labelNear.exec(text.slice(end, end + 120).split(/[{}[\]<>;]/)[0]);
      return label ? Number(label[1]) : 0;
    }

    function linksIn(raw, base) {
      if (!/\.(?:m3u8|mpd|mp4|m4v|webm|mkv|mov|flv)/i.test(raw)) return [];
      const text = raw.replace(/\\\//g, "/").replace(/\\u002f/gi, "/").replace(/\\u0026/gi, "&").replace(/&quot;/g, "\"").replace(/&amp;/g, "&").replace(/\\"/g, "\"");
      const out = new Map();
      for (const [re, group] of [[fullLink, 0], [shortLink, 1]]) {
        re.lastIndex = 0;
        for (let m; out.size < 16 && (m = re.exec(text));) {
          const link = m[group];
          let url;
          try {
            url = new URL(link, base).href;
          } catch (e) {
            continue;
          }
          if (!/^https?:/i.test(url) || url.length > 4096 || out.has(url)) continue;
          if (notTheFilm.test(new URL(url).pathname)) continue;
          const at = m.index + m[0].indexOf(link);
          const ext = m[group + 1].toLowerCase();
          out.set(url, { url, kind: ext === "m3u8" ? "hls" : ext === "mpd" ? "dash" : "video", height: heightOf(text, at, at + link.length, link), at, end: at + link.length });
        }
      }
      return sets(text, [...out.values()]);
    }

    // sets finds the links that are one film in several qualities: next to
    // each other in one list, and each with another height. They are marked
    // with the link of the first ("set"). A list of different films has the
    // same height again and again, or none.
    function sets(text, links) {
      const near = [...links].sort((x, y) => x.at - y.at);
      for (let i = 0; i < near.length;) {
        const run = [near[i]];
        const seen = new Set([near[i].height]);
        let j = i + 1;
        for (; near[i].height > 0 && j < near.length; j++) {
          const l = near[j], between = text.slice(near[j - 1].end, l.at);
          if (!(l.height > 0) || seen.has(l.height) || between.length > 600 || /[[\]]/.test(between)) break;
          seen.add(l.height);
          run.push(l);
        }
        if (run.length > 1) for (const l of run) l.set = run[0].url;
        i = j;
      }
      return links.map((l) => ({ url: l.url, kind: l.kind, height: l.height, ...(l.set ? { set: l.set } : {}) }));
    }

    // search looks through an answer or a script for what a player would
    // load: links to streams and files, and an HLS list wrapped into JSON.
    const told2 = new Set();
    function search(text, base) {
      if (budget <= 0 || !text) return;
      budget -= text.length;
      if (text.includes("#EXTM3U")) {
        // Only a string that begins with the list: looking for one inside
        // every string would take seconds on a big answer.
        text = text.replace(/"(?:\s|\\[nrt]|\uFEFF|\\ufeff){0,20}#EXTM3U(?:[^"\\]|\\.)*"/gi, (quoted) => {
          try {
            const list = JSON.parse(quoted);
            const found = inspect(list);
            if (!found) return quoted;
            fromMemory(list, found);
            return '""'; // what it names belongs to it
          } catch (e) {
            return quoted; // not a JSON string after all
          }
        });
      }
      const links = linksIn(text, base).filter((l) => !told2.has(l.url));
      for (const l of links) told2.add(l.url);
      if (links.length > 0 && told2.size < 200) tell({ links });
    }

    // --- what is found ---

    function fresh(link) {
      const now = Date.now();
      if (now - (told.get(link) || 0) < againAfterMs) return false;
      if (told.size > 500) told.clear();
      told.set(link, now);
      return true;
    }

    function absolute(url) {
      try {
        return new URL(url, win.location.href).href;
      } catch (e) {
        return "";
      }
    }

    function report(url, text) {
      const link = absolute(url);
      const found = inspect(text);
      if (!found) {
        if (link) search(text, link);
        return;
      }
      if (!link) return;
      // A list the page built itself and keeps in memory has no link a
      // downloader could open: the list itself is passed on.
      if (!/^https?:/i.test(link)) {
        fromMemory(text, found);
        return;
      }
      if (!fresh(link)) return;
      const detail = { url: link, kind: found.kind, master: found.master, duration: found.duration };
      if (found.live) detail.live = true;
      if (found.qualities && found.qualities.length > 0) detail.qualities = found.qualities;
      tell(detail);
      if (found.kind === "hls" && !found.live && text.length <= maxList) tell({ text, url: link });
    }

    // fromMemory passes on a list the player built in memory, which has no
    // link: the text is all there is of it. Each list once; a quality that
    // is read after the list of qualities it is written into says nothing new.
    const passed = new Set();
    let passedMaster = false;
    function fromMemory(text, found) {
      tell({ blob: true });
      if (found.kind !== "hls" || text.length > maxList || (passedMaster && !found.master)) return;
      const mark = text.length + ":" + text.slice(-80);
      if (passed.has(mark) || passed.size >= 6) return;
      passed.add(mark);
      passedMaster = passedMaster || found.master === true;
      tell({ list: text, master: found.master, duration: found.duration });
    }

    function reportFile(url, bytes) {
      const link = absolute(url);
      const file = /^https?:/i.test(link) && mediaFile(bytes);
      if (!file) return false;
      if (fresh(link)) tell({ url: link, kind: "file", tracks: file.tracks, width: file.width, height: file.height, duration: file.duration });
      return true;
    }

    // --- fetch ---

    async function readStart(response, url, type) {
      const reader = response.body.getReader();
      const decoder = new TextDecoder();
      let text = "";
      let first = true;
      try {
        for (;;) {
          const { done, value } = await reader.read();
          if (value && first) {
            first = false;
            if (reportFile(url, value)) return "";
            if (/^(video|audio)\//.test(type) && !/mpegurl|dash/.test(type) && value[0] !== 0x23 && value[0] !== 0x3c && value[0] !== 0xef) return "";
          }
          if (value) text += decoder.decode(value, { stream: true });
          if (done || text.length > maxChars) break;
          if (text.length >= 16 && !worthReading(text, type)) break;
        }
      } finally {
        reader.cancel().catch(() => {}); // already at its end is fine
      }
      return text;
    }

    function onResponse(response) {
      // The copy must be taken now, before the page reads the answer.
      let copy, type;
      try {
        if (!response || !response.ok || response.type === "opaque" || !response.body || response.bodyUsed) return;
        type = (response.headers.get("content-type") || "").toLowerCase();
        if (/^(image|font)\//.test(type)) return;
        if (/^(video|audio)\//.test(type) && !/mpegurl|dash/.test(type) && looks-- <= 0) return;
        copy = response.clone();
      } catch (e) {
        return;
      }
      const url = response.url;
      readStart(copy, url, type).then((text) => { if (text) report(url, text); }).catch(() => {}); // an answer cut off: nothing found
    }

    // --- XMLHttpRequest ---

    function onLoad() {
      try {
        if (this.status < 200 || this.status >= 300) return;
        const url = this.responseURL;
        const type = this.responseType;
        if (type === "" || type === "text") {
          const text = this.responseText || "";
          if (text.length <= maxChars) report(url, text);
        } else if (type === "json" && this.response) {
          if (budget > 0) search(JSON.stringify(this.response).slice(0, maxChars), absolute(url));
        } else if (type === "arraybuffer" && this.response) {
          const bytes = new Uint8Array(this.response, 0, Math.min(this.response.byteLength, maxChars));
          if (reportFile(url, bytes)) return;
          const head = new TextDecoder().decode(bytes.subarray(0, headChars));
          if (worthReading(head, (this.getResponseHeader && this.getResponseHeader("content-type")) || "") || inspect(head)) report(url, new TextDecoder().decode(bytes));
        } else if (type === "blob" && this.response) {
          const kind = String(this.response.type || "");
          this.response.slice(0, maxChars).text().then((text) => { if (worthReading(text, kind) || inspect(text)) report(url, text); }).catch(() => {}); // unreadable: nothing found
        }
      } catch (e) {
        // An answer that cannot be read as text is no manifest.
      }
    }

    // --- putting it in place ---

    function hookFetch(w) {
      const pageFetch = w.fetch;
      if (typeof pageFetch !== "function") return;
      w.fetch = function fetch(...args) {
        const promise = pageFetch.apply(this, args);
        try {
          promise.then(onResponse).catch(() => {}); // a failed request is the page's business
        } catch (e) {
          // Not a promise (a page that replaced fetch itself): left alone.
        }
        return promise;
      };
    }

    function hookXhr(w) {
      const Xhr = w.XMLHttpRequest;
      if (!Xhr || !Xhr.prototype || typeof Xhr.prototype.open !== "function") return;
      const pageOpen = Xhr.prototype.open;
      Xhr.prototype.open = function open(...args) {
        try {
          this.addEventListener("load", onLoad);
        } catch (e) {
          // Not a real request object: the page's own call decides.
        }
        return pageOpen.apply(this, args);
      };
    }

    return { inspect, worthReading, fromMemory, mediaFile, search, hookFetch, hookXhr, headChars, maxList, maxChars };
  }

  const { inspect, worthReading, fromMemory, mediaFile, search, hookFetch, hookXhr, headChars, maxList, maxChars } = core(window, tell);

  // --- notes for the report ---

  // When nothing is found, the user can copy a report (popup). These notes
  // say how the player gets its video where the requests do not show it: a
  // list it builds in memory, a worker that does the asking. Short words
  // about the page, never a link with its keys and nothing of an answer.
  const noted = new Set();
  function note(text) {
    if (noted.size >= 30 || noted.has(text)) return;
    noted.add(text);
    tell({ note: text.replace(/[^\x20-\x7e]/g, "?").slice(0, 200) });
  }

  // where says of a link only its kind, its host and how its name ends.
  function where(link) {
    try {
      const u = new URL(link, location.href);
      if (!/^https?:$/.test(u.protocol)) return u.protocol;
      const end = /\.[A-Za-z0-9]{1,6}$/.exec(u.pathname);
      return u.host + " " + (end ? end[0] : "(no ending)") + (u.search ? " ?" : "");
    } catch (e) {
      return "(no link)";
    }
  }

  // fromData reads a list that is written into a link itself ("data:"),
  // which is how a list built in memory names its qualities.
  function fromData(link) {
    const m = /^data:([^,]*),([\s\S]*)$/i.exec(link);
    if (!m || m[2].length > maxChars) return null;
    try {
      return /;base64/i.test(m[1]) ? atob(m[2]) : decodeURIComponent(m[2]);
    } catch (e) {
      return null;
    }
  }

  // describe says what a list built in memory looks like: how many parts,
  // where the first one points, and how the parts are locked (the method
  // and where the key comes from, never the key or its link). Of a list of
  // qualities that are lists in memory too, the first one is described.
  function describe(text, found, inner) {
    if (found.kind !== "hls") return found.kind;
    const lines = text.split("\n").map((l) => l.trim()).filter((l) => l && !l.startsWith("#"));
    const key = /#EXT-X-KEY:[^\n]*METHOD=([A-Z0-9-]+)/.exec(text);
    const keyAt = /#EXT-X-KEY:[^\n]*URI="([^"]*)"/.exec(text);
    const iv = /#EXT-X-KEY:[^\n]*IV=/.test(text);
    let out = "hls " + (found.master ? "master" : "one quality, " + found.duration + " s") + ", " + lines.length + " entries, first: " +
      (lines.length > 0 ? (/^[a-z][a-z0-9+.-]*:/i.test(lines[0]) ? "" : "relative ") + where(lines[0]) : "none") +
      (key ? ", key " + key[1] + (keyAt ? " at " + where(keyAt[1]) : "") + (iv ? ", iv" : "") : found.master ? "" : ", no key");
    if (/#EXT-X-MAP:/.test(text)) out += ", map";
    if (found.master && !inner && lines.length > 0) {
      const first = fromData(lines[0]);
      const sub = first && inspect(first);
      if (sub) out += " -> " + describe(first, sub, true);
    }
    return out;
  }

  // --- memory: lists, whole films, and scripts for workers ---

  const scripts = new Map(); // link of a script in memory -> the script, until the page lets go of it
  function hookMemory(win) {
    const urls = win.URL;
    if (urls && typeof urls.createObjectURL === "function") {
      const pageCreate = urls.createObjectURL;
      urls.createObjectURL = function createObjectURL(...args) {
        const link = pageCreate.apply(this, args);
        try {
          const b = args[0];
          if (b && typeof b.slice === "function" && typeof b.size === "number") {
            if (/script/.test(b.type || "") || (!b.type && b.size < maxChars)) {
              if (scripts.size > 20) scripts.clear();
              scripts.set(link, b);
            }
            if (b.size > 0 && b.size <= maxList && !/^(image|video|audio|font)\//.test(b.type || "")) {
              b.slice(0, headChars).text().then((head) => (/^\uFEFF?\s*(#EXTM3U|<)/.test(head) && worthReading(head) || inspect(head) ? b.text() : "")).then((text) => {
                const found = text && inspect(text);
                if (!found) return;
                fromMemory(text, found);
                note("list built in memory: " + describe(text, found));
              }).catch(() => {}); // unreadable: nothing to note
            }
            if (b.size > maxChars) {
              b.slice(0, 64).arrayBuffer().then((head) => {
                if (!/^(video|audio)\//.test(b.type || "") && !mediaFile(new Uint8Array(head))) return;
                tell({ blob: true });
                note("a whole video in memory");
                record.film(b);
              }).catch(() => {}); // unreadable: nothing to note
            }
          } else if (b) {
            note("video fed from memory (MediaSource)");
          }
        } catch (e) {
          // Whatever the page passed: it has its link.
        }
        return link;
      };
      const pageRevoke = urls.revokeObjectURL;
      if (typeof pageRevoke === "function") {
        urls.revokeObjectURL = function revokeObjectURL(...args) {
          scripts.delete(String(args[0]));
          return pageRevoke.apply(this, args);
        };
      }
    }
    hookWorkers(win);
  }

  // A worker whose script the page keeps in memory gets the watcher in
  // front of its own script, and tells what it finds on a channel of its
  // own. A worker with a link is left as it is: background.js sees its
  // requests, and its script must load from its own address.
  let channelName = "";
  function workerScript(own) {
    if (!channelName) {
      channelName = "vc" + Array.from(crypto.getRandomValues(new Uint32Array(4)), (n) => n.toString(36)).join("");
      new BroadcastChannel(channelName).onmessage = (e) => { if (e.data && typeof e.data === "object") tell(e.data); };
    }
    const start = "(() => { try { const c = new BroadcastChannel(" + JSON.stringify(channelName) + "); const k = (" + core.toString() +
      ")(self, (d) => c.postMessage(d)); k.hookFetch(self); k.hookXhr(self); } catch (e) {} })();\n";
    return new Blob([start, own], { type: "text/javascript" });
  }

  function hookWorkers(win) {
    const pageCreate = win.URL && win.URL.createObjectURL;
    for (const name of ["Worker", "SharedWorker"]) {
      const Page = win[name];
      if (typeof Page !== "function" || typeof Proxy !== "function") continue;
      win[name] = new Proxy(Page, {
        construct(target, args, newTarget) {
          let mine = "";
          try {
            const link = String(args[0]);
            note(name + " started: " + where(link));
            const own = name === "Worker" && scripts.get(link);
            if (own && typeof BroadcastChannel === "function") {
              mine = pageCreate.call(win.URL, workerScript(own));
              args = [mine, ...args.slice(1)];
              setTimeout(() => win.URL.revokeObjectURL(mine), 60000);
            }
          } catch (e) {
            // A worker without a readable address, or no way to add to it.
          }
          return Reflect.construct(target, args, newTarget);
        },
      });
    }
  }

  // --- copy protection ---

  // A player that sets keys on its video (EME: Widevine, PlayReady and the
  // like) shows a copy protected film. That is where VideoCatcher stops.
  function hookLocks(win) {
    const locked = () => {
      record.locked();
      tell({ locked: true });
    };
    const media = win.HTMLMediaElement && win.HTMLMediaElement.prototype;
    if (media && typeof media.setMediaKeys === "function") {
      const pageSet = media.setMediaKeys;
      media.setMediaKeys = function setMediaKeys(...args) {
        if (args[0]) locked();
        return pageSet.apply(this, args);
      };
    }
    const session = win.MediaKeySession && win.MediaKeySession.prototype;
    if (session && typeof session.generateRequest === "function") {
      const pageGenerate = session.generateRequest;
      session.generateRequest = function generateRequest(...args) {
        locked();
        return pageGenerate.apply(this, args);
      };
    }
  }

  // --- recording: a copy of what the player feeds to the browser ---

  // The last way, for a player whose stream cannot be asked for from
  // outside: while the user records, every piece the player hands to the
  // browser is copied and passed to content.js, which passes it on. Until
  // content.js has said whether this tab is being recorded (a moment after
  // the page started), the pieces are kept, so the start is not missing.
  const record = (() => {
    const maxWaiting = 128 * 1024 * 1024;
    let on = null; // null: not known yet
    let port = null;
    let waiting = [];
    let waitingBytes = 0;
    let isLocked = false;
    let sources = 0;
    let taken = null; // called when a piece has arrived in VideoCatcher
    const info = new WeakMap(); // SourceBuffer -> { source, track, cut, media }
    const sourceIds = new WeakMap(); // MediaSource -> number
    let medias = []; // the MediaSources that are in use

    function send(message, bytes) {
      if (on === false || isLocked) return;
      if (on && port) {
        port.postMessage(message, message.data ? [message.data] : []);
        return;
      }
      waitingBytes += bytes || 0;
      if (waitingBytes > maxWaiting) {
        // Nobody answered: the extension was updated or is gone.
        on = false;
        waiting = [];
        return;
      }
      waiting.push(message);
    }

    function start(yes) {
      on = yes === true;
      const old = waiting;
      waiting = [];
      waitingBytes = 0;
      if (on) for (const m of old) send(m, 0);
    }

    // content.js hands over its end of a channel once, before any script of
    // the page runs. The page never gets to see that message.
    function onMessage(e) {
      if (e.source !== window || !e.data || e.data.vc !== "port" || !e.ports || e.ports.length !== 1) return;
      e.stopImmediatePropagation();
      window.removeEventListener("message", onMessage, true);
      port = e.ports[0];
      port.onmessage = (m) => {
        if (m.data && "record" in m.data) start(m.data.record);
        else if (m.data && m.data.taken && taken) taken();
        else if (m.data && m.data.drop > 0) drop(m.data.drop, m.data.length);
      };
    }
    if (typeof window.addEventListener === "function") {
      window.addEventListener("message", onMessage, true);
      setTimeout(() => { if (on === null) start(false); }, 10000); // nobody answered
    } else {
      on = false;
    }

    function idOf(source) {
      if (!sourceIds.has(source)) sourceIds.set(source, ++sources);
      return sourceIds.get(source);
    }

    // hasAll says whether the player has fed the whole video. Players say
    // endOfStream too when they let go of a video that has only begun: to
    // show an advert in its place, or to start it over.
    function hasAll(media) {
      try {
        const buffers = [...media.sourceBuffers];
        if (buffers.length === 0) return false; // let go of already
        const full = Number(media.duration);
        if (!Number.isFinite(full)) return true; // its length is not known
        return buffers.some((b) => b.buffered.length > 0 && b.buffered.end(b.buffered.length - 1) >= full - 5);
      } catch (e) {
        return true;
      }
    }

    // drop empties the store of a film up to a place, as browsers do it
    // themselves when it gets full. The player hears nothing of it, and what
    // it wants to feed in that moment waits until it is done.
    const dropping = new Map(); // SourceBuffer -> what the player wants meanwhile
    function drop(to, length) {
      for (const media of medias) {
        try {
          if (media.readyState !== "open" || Math.abs(media.duration - length) > 6) continue;
          for (const sb of media.sourceBuffers) {
            if (sb.updating || dropping.has(sb) || !info.has(sb)) continue;
            dropping.set(sb, []);
            try {
              info.get(sb).remove.call(sb, 0, to);
            } catch (e) {
              dropping.delete(sb);
            }
          }
        } catch (e) {
          // The player has let go of it.
        }
      }
    }
    function onDropEvent(e) {
      const later = dropping.get(e.target);
      if (!later) return;
      e.stopImmediatePropagation();
      if (e.type !== "updateend") return;
      dropping.delete(e.target);
      for (const fn of later) {
        try {
          fn();
        } catch (err) {
          e.target.dispatchEvent(new Event("updateend")); // refused: the player goes on and loads it again
        }
      }
    }
    // waits says whether a drop is under way; the call is made after it.
    function waits(buffer, name, args) {
      const later = dropping.get(buffer);
      if (later) later.push(() => buffer[name](...args));
      return !!later;
    }

    function hook(win) {
      const ms = win.MediaSource && win.MediaSource.prototype;
      const sb = win.SourceBuffer && win.SourceBuffer.prototype;
      if (!ms || !sb || typeof sb.appendBuffer !== "function") return;
      const pageAdd = ms.addSourceBuffer;
      ms.addSourceBuffer = function addSourceBuffer(...args) {
        const buffer = pageAdd.apply(this, args);
        try {
          const source = idOf(this);
          const track = this.sourceBuffers.length;
          info.set(buffer, { source, track, cut: false, media: this, remove: pageRemove });
          note("fed to the browser: " + String(args[0]).slice(0, 80));
          send({ what: "track", source, track, mime: String(args[0]).slice(0, 200) }, 0);
          if (on !== false) {
            // Before the player can listen: what drop does is not its business.
            for (const name of ["updatestart", "update", "updateend"]) buffer.addEventListener(name, onDropEvent);
            if (!medias.includes(this)) medias = [...medias.filter((m) => m.readyState !== "closed"), this];
          }
        } catch (e) {
          // The page has its buffer; only the recording would lack it.
        }
        return buffer;
      };
      const pageRemove = sb.remove;
      const pageAppend = sb.appendBuffer;
      sb.appendBuffer = function appendBuffer(...args) {
        if (waits(this, "appendBuffer", args)) return;
        let copy = null;
        const at = info.get(this);
        if (at && on !== false && !isLocked) {
          try {
            const d = args[0];
            copy = ArrayBuffer.isView(d) ? d.buffer.slice(d.byteOffset, d.byteOffset + d.byteLength) : d.slice(0);
          } catch (e) {
            copy = null;
          }
        }
        const result = pageAppend.apply(this, args); // throws when the browser refuses the piece
        if (copy && copy.byteLength > 0) {
          send({ what: "data", source: at.source, track: at.track, cut: at.cut, offset: Number(this.timestampOffset) || 0, length: Number(at.media.duration) || 0, data: copy }, copy.byteLength);
          at.cut = false;
        }
        return result;
      };
      if (typeof pageRemove === "function") {
        sb.remove = function remove(...args) {
          if (!waits(this, "remove", args)) return pageRemove.apply(this, args);
        };
      }
      // After these the browser starts reading anew: a piece that was not
      // complete is dropped, so the recording must not join over it.
      for (const name of ["abort", "changeType"]) {
        const pageOwn = sb[name];
        if (typeof pageOwn !== "function") continue;
        sb[name] = function (...args) {
          if (waits(this, name, args)) return;
          const at = info.get(this);
          if (at) at.cut = true;
          return pageOwn.apply(this, args);
        };
      }
      const pageEnd = ms.endOfStream;
      ms.endOfStream = function endOfStream(...args) {
        const all = !args[0] && hasAll(this); // asked first: the call makes the video as long as what is there
        const result = pageEnd.apply(this, args);
        if (all) send({ what: "end", source: idOf(this), seconds: Number(this.duration) || 0 }, 0);
        return result;
      };
    }

    // film passes on a whole video the page made in its memory.
    async function film(blob) {
      if (on === false || isLocked) return;
      const source = ++sources;
      const step = 1024 * 1024;
      send({ what: "track", source, track: 1, mime: String(blob.type || "video/mp4").slice(0, 200), file: true }, 0);
      for (let i = 0; i < blob.size && on !== false && !isLocked; i += step) {
        const data = await blob.slice(i, i + step).arrayBuffer();
        // Piece by piece, each when the one before has arrived: a film is
        // too much to have on the way at once.
        const arrived = new Promise((ok) => { taken = ok; setTimeout(ok, 5000); });
        send({ what: "data", source, track: 1, cut: false, offset: 0, wait: true, data }, data.byteLength);
        if (on) await arrived;
      }
      send({ what: "end", source, seconds: 0, file: true }, 0);
    }

    function locked() {
      if (isLocked) return;
      if (on && port) port.postMessage({ what: "locked" });
      isLocked = true;
      waiting = [];
    }
    return { hook, film, locked };
  })();

  // --- what the page itself says about its player ---

  // Settings of players are often written into the page, and only used
  // after a click. Players that many sites use can also be asked.
  let lookedAt = "";
  function lookAround() {
    try {
      const parts = [];
      let size = 0;
      for (const s of document.scripts) {
        if (s.src || size > 2 * maxChars) continue;
        const t = s.textContent || "";
        if (t.length < 20 || /ld\+json/.test(s.type) && !/contentUrl/.test(t)) continue;
        parts.push(t);
        size += t.length;
      }
      for (const el of document.querySelectorAll("[data-config], [data-setup], [data-options], [data-player], [data-video], [data-sources], [data-src], [data-file], [data-url], [data-hls], [data-stream], [data-item]")) {
        if (parts.length > 400) break;
        if (/^(IMG|SCRIPT|LINK)$/.test(el.tagName)) continue;
        for (const a of el.attributes) if (a.name.startsWith("data-") && a.value.length > 5) parts.push("\"" + a.value + "\"");
      }
      const text = parts.join("\n");
      const mark = text.length + ":" + parts.length;
      if (text && mark !== lookedAt) {
        lookedAt = mark;
        search(text, document.baseURI);
      }
    } catch (e) {
      // A page that is going away while it is read.
    }
    try {
      const found = [];
      if (typeof window.jwplayer === "function") {
        const p = window.jwplayer();
        for (const item of (p && p.getPlaylist && p.getPlaylist()) || []) found.push(item && (item.sources || item.file));
      }
      if (window.videojs && typeof window.videojs.getPlayers === "function") {
        for (const p of Object.values(window.videojs.getPlayers() || {})) if (p && p.currentSources) found.push(p.currentSources());
      }
      if (found.length > 0) search(JSON.stringify(found).slice(0, maxChars), document.baseURI);
    } catch (e) {
      // A player that is not ready, or not the one it is called.
    }
  }
  if (typeof window.addEventListener === "function") {
    const atLast = () => {
      lookAround();
      for (const ms of [1500, 5000, 12000]) setTimeout(lookAround, ms);
    };
    // In Safari (extension/safari) this script can come after the page.
    if (document.readyState === "complete") atLast();
    else {
      document.addEventListener("DOMContentLoaded", lookAround);
      window.addEventListener("load", atLast);
    }
  }

  // --- putting it in place ---

  // A player can ask for its video with the fetch of another window: a
  // frame of its own without an address, made only for that. So the same
  // goes into every window of this page that can be reached, at the moment
  // the page reaches for it (watchFrames), before it can use what is in it.
  let hooked;
  try {
    hooked = new WeakSet();
  } catch (e) {
    hooked = { has: () => false, add: () => {} };
  }

  // watchFrames makes the page's way to another window (a frame's
  // contentWindow or contentDocument) pass through install first.
  function watchFrames(win) {
    for (const name of ["HTMLIFrameElement", "HTMLFrameElement", "HTMLObjectElement", "HTMLEmbedElement"]) {
      const proto = win[name] && win[name].prototype;
      if (!proto) continue;
      for (const prop of ["contentWindow", "contentDocument"]) {
        const d = Object.getOwnPropertyDescriptor(proto, prop);
        if (!d || typeof d.get !== "function" || d.configurable === false) continue;
        Object.defineProperty(proto, prop, {
          ...d,
          get() {
            const got = d.get.call(this);
            try {
              install(prop === "contentWindow" ? got : got && got.defaultView);
            } catch (e) {
              // A frame of another site: its own copy of this script watches it.
            }
            return got;
          },
        });
      }
    }
  }

  function install(win) {
    if (!win || hooked.has(win)) return;
    // A window of another site throws here, before anything is changed.
    void win.fetch;
    hooked.add(win);
    for (const part of [hookFetch, hookXhr, hookMemory, hookLocks, record.hook, watchFrames]) {
      try {
        part(win);
      } catch (e) {
        // A page that locked one of them: the others still go in.
      }
    }
  }

  install(window);
})();
