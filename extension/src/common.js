// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// What background.js and popup.js share: which requests are videos, how the
// list of a tab is kept, the login that goes with a download (cookies and
// request headers), and the way to VideoCatcher-v2, on this
// computer or on a server of one's own. Plain functions without
// browser state, so extension_check.js can test them without a browser.
// Everything stays inside this function: background.js and popup.js are
// loaded next to this file and share one global scope with it. A "const api"
// here and one there would stop the second script with a SyntaxError (found
// 2026-11-07 in Chrome: nothing was detected at all). Only globalThis.vc
// goes out.
(() => {
  "use strict";

  // The browser's API: Firefox has "browser" (promises), Chrome and Edge
  // "chrome" (promises too in Manifest V3).
  const api = globalThis.browser || globalThis.chrome;

  const nativeHost = "de.burnersen.videocatcher_v2";
  const maxItemsPerTab = 40;

  // Streams and files by their link. Segments of a stream (.ts, .m4s) are not
  // a video of their own and are left out.
  const extKinds = [
    [/\.m3u8?$/i, "hls"],
    [/\.mpd$/i, "dash"],
    [/\.ism\/manifest$/i, "ism"],
    [/\.(mp4|m4v|webm|mkv|mov|flv|avi|3gp)$/i, "video"],
    [/\.(mp3|m4a|ogg|opus|flac|wav)$/i, "audio"],
  ];
  const segmentPath = /\.(ts|m4s|aac|vtt|webvtt|srt|key)$/i;

  // Streams and files by their type, for links that say nothing.
  const typeKinds = [
    [/^(application\/(vnd\.apple\.mpegurl|x-mpegurl|mpegurl)|audio\/(x-)?mpegurl)\b/i, "hls"],
    [/^(application\/dash\+xml|video\/vnd\.mpeg\.dash\.mpd)\b/i, "dash"],
    [/^application\/vnd\.ms-sstr\+xml\b/i, "ism"],
    [/^video\/(mp2t|iso\.segment)\b/i, null], // stream segments
    [/^video\//i, "video"],
    [/^audio\//i, "audio"],
  ];

  // A stream named only behind the "?" ("/get.php?file=master.m3u8"). Such
  // a link is also what a counter or an API call looks like, so an answer
  // of one of these types is not taken for a stream.
  const queryKinds = [
    [/\.m3u8(?=$|[&#?\/])/i, "hls"],
    [/\.mpd(?=$|[&#?\/])/i, "dash"],
  ];
  const notAStream = /json|html|javascript|css|^image\/|^font\//i;

  // YouTube's own pieces: nothing a link of could be sent. Its page is what
  // yt-dlp knows.
  const junkHost = /(^|\.)googlevideo\.com$/i;

  // tidyLink takes out of a link which piece of the file it asks for
  // (Facebook, Instagram): without that, it is the whole file.
  function tidyLink(url) {
    if (!/[?&]byte(start|end)=/i.test(url)) return url;
    return url.replace(/([?&])byte(?:start|end)=\d*(?=&|#|$)/gi, "$1").replace(/&{2,}/g, "&").replace(/\?&/, "?").replace(/[?&](?=#|$)/, "");
  }

  // Files smaller than this are mostly previews, ads or pieces of a stream.
  const minFileBytes = 1024 * 1024;

  // Request types that never carry a video. "media", "xmlhttprequest" and
  // "other" are where players load them; main_frame for a video opened
  // directly.
  const skipTypes = new Set(["image", "imageset", "stylesheet", "font", "script", "ping", "csp_report", "websocket", "beacon", "speculative", "web_manifest"]);

  function header(headers, name) {
    const n = name.toLowerCase();
    for (const h of headers || []) if (String(h.name).toLowerCase() === n) return h.value || "";
    return "";
  }

  // totalSize reads the size of the whole file, also from a range answer
  // ("Content-Range: bytes 0-1023/52428800").
  function totalSize(headers) {
    const range = /\/(\d+)\s*$/.exec(header(headers, "content-range"));
    if (range) return Number(range[1]);
    const len = Number(header(headers, "content-length"));
    return Number.isFinite(len) && len > 0 ? len : 0;
  }

  // Request headers that are not passed on with a download: yt-dlp sets
  // them itself for each request, they have their own way (Cookie, Referer),
  // or they describe the browser and not the login. The same list as in
  // headers.go, which checks again.
  const skipHeaders = new Set(["accept", "accept-encoding", "cache-control", "connection",
    "content-length", "content-type", "cookie", "dnt", "expect", "host", "keep-alive", "pragma", "priority", "range",
    "referer", "te", "trailer", "transfer-encoding", "upgrade", "upgrade-insecure-requests", "via", "x-client-data"]);
  const skipHeaderPrefix = /^(sec-|proxy-|if-)/;
  const maxHeaders = 12;
  const maxHeaderValue = 4096;

  // sentHeaders picks, from the headers of a request, what a site may want
  // to see again when VideoCatcher-v2 asks for the same video: the browser's
  // name and languages (User-Agent, Accept-Language: some links are made for
  // exactly these), where the request came from (Origin), a login in a
  // header (Authorization) and the headers a player adds of its own
  // ("X-Token"). Sites that work with tokens check these.
  function sentHeaders(headers) {
    const out = {};
    let n = 0;
    for (const h of headers || []) {
      const name = String(h.name || "");
      const low = name.toLowerCase();
      const value = String(h.value || "").trim();
      if (!/^[A-Za-z0-9_-]{1,64}$/.test(name) || skipHeaders.has(low) || skipHeaderPrefix.test(low)) continue;
      if (!value || value.length > maxHeaderValue || !/^[\x20-\x7e]+$/.test(value)) continue;
      if (low !== "user-agent" && low !== "accept-language" && ++n > maxHeaders) continue;
      out[name] = value;
    }
    return out;
  }

  // browserHeaders picks the two that say which browser asks and in which
  // languages, from a request the browser made by itself.
  function browserHeaders(headers) {
    const all = sentHeaders(headers);
    return Object.fromEntries(Object.entries(all).filter(([n]) => /^(user-agent|accept-language)$/i.test(n)));
  }

  // withBrowser adds them to a message that does not have them: a link found
  // in the page before the player loaded it had no request of its own yet,
  // but a site can have made it for this browser and language only.
  function withBrowser(message, browser) {
    const has = new Set(Object.keys(message.headers || {}).map((n) => n.toLowerCase()));
    for (const [n, v] of Object.entries(browser || {})) if (!has.has(n.toLowerCase())) message.headers = { ...message.headers, [n]: v };
    return message;
  }

  function kindOfPath(path) {
    for (const [re, k] of extKinds) if (re.test(path)) return k;
    return null;
  }

  // kindOfUrl says what a link looks like by itself, without an answer:
  // for the videos a page names in its markup.
  function kindOfUrl(url) {
    try {
      const u = new URL(url);
      if (u.protocol !== "http:" && u.protocol !== "https:") return null;
      return kindOfPath(u.pathname);
    } catch (e) {
      return null;
    }
  }

  // The file name a server gives for a download
  // (Content-Disposition: attachment; filename="movie.mp4").
  function dispositionName(headers) {
    const m = /filename\*?=(?:UTF-8'')?"?([^";]+)/i.exec(header(headers, "content-disposition"));
    return m ? m[1].trim() : "";
  }

  // classify says what a finished request is: "hls", "dash", "ism",
  // "video", "audio" or null for anything else. In this order: the end of
  // the path, the type of the answer, a stream named behind the "?", the
  // file name of a download.
  function classify(url, type, headers) {
    if (skipTypes.has(type)) return null;
    let u;
    try {
      u = new URL(url);
    } catch (e) {
      return null;
    }
    if (u.protocol !== "http:" && u.protocol !== "https:" || junkHost.test(u.hostname)) return null;
    const path = u.pathname;
    if (segmentPath.test(path)) return null;
    const ctype = header(headers, "content-type").trim();
    let kind = kindOfPath(path);
    if (!kind) {
      for (const [re, k] of typeKinds) {
        if (re.test(ctype)) {
          if (!k) return null; // a segment
          kind = k;
          break;
        }
      }
    }
    if (!kind && !notAStream.test(ctype)) {
      let query = u.search;
      try {
        query = decodeURIComponent(u.search);
      } catch (e) {
        // A "%" that is no escape: the raw text is searched.
      }
      for (const [re, k] of queryKinds) {
        if (re.test(query)) {
          kind = k;
          break;
        }
      }
      if (!kind) {
        const name = dispositionName(headers);
        if (name && !segmentPath.test(name)) kind = kindOfPath(name);
      }
      // What a <video> itself asked for is a video, whatever the server
      // calls it ("application/octet-stream").
      if (!kind && type === "media" && !/^text\//i.test(ctype)) kind = "video";
    }
    if (!kind) return null;
    // A file must be big enough to be a video; unknown size counts as big
    // (a stream of unknown length).
    if (kind === "video" || kind === "audio") {
      const size = totalSize(headers);
      if (size > 0 && size < minFileBytes) return null;
    }
    return kind;
  }

  // netscapeCookies writes cookies in the format yt-dlp reads (--cookies).
  function netscapeCookies(list) {
    const seen = new Set();
    const lines = ["# Netscape HTTP Cookie File", "# Written by VideoCatcher-v2 for one download."];
    for (const c of list || []) {
      const key = [c.domain, c.path, c.name].join("\u0000");
      if (seen.has(key) || /[\t\r\n]/.test(c.name + c.value + c.domain + c.path)) continue;
      seen.add(key);
      const domain = (c.httpOnly ? "#HttpOnly_" : "") + c.domain;
      const sub = c.domain.startsWith(".") ? "TRUE" : "FALSE";
      const expires = c.session || !c.expirationDate ? 0 : Math.floor(c.expirationDate);
      lines.push([domain, sub, c.path || "/", c.secure ? "TRUE" : "FALSE", expires, c.name, c.value].join("\t"));
    }
    return lines.join("\n") + "\n";
  }

  function hostOf(url) {
    try {
      return new URL(url).hostname.replace(/^www\./, "");
    } catch (e) {
      return "";
    }
  }

  // shortPath is the end of a link's path, for the list in the popup.
  function shortPath(url) {
    try {
      const parts = new URL(url).pathname.split("/").filter(Boolean);
      const last = parts.slice(-2).join("/");
      return last.length > 48 ? "..." + last.slice(-45) : last;
    } catch (e) {
      return "";
    }
  }

  function formatSize(bytes) {
    if (!bytes) return "";
    const units = ["KB", "MB", "GB"];
    let v = bytes / 1024;
    let i = 0;
    while (v >= 1024 && i < units.length - 1) {
      v /= 1024;
      i++;
    }
    return v.toFixed(v < 10 ? 1 : 0) + " " + units[i];
  }

  // formatDuration writes seconds as 1:02:03 or 2:03.
  function formatDuration(seconds) {
    const s = Math.round(Number(seconds) || 0);
    if (s <= 0) return "";
    const two = (n) => String(n).padStart(2, "0");
    const h = Math.floor(s / 3600);
    const m = Math.floor((s % 3600) / 60);
    return h > 0 ? h + ":" + two(m) + ":" + two(s % 60) : m + ":" + two(s % 60);
  }

  // How much a find is worth, by where it comes from: "sniff" read the
  // answer itself (page.js), "net" saw the request (background.js), "dom"
  // only saw the page name the link (content.js)
  // or found it written in the page's data (page.js, "named").
  const viaRank = (via) => ({ named: -1, dom: 0, net: 1, sniff: 2, memory: 3 })[via || "net"];

  // rank puts what downloads best to the top of the list: a stream with all
  // its qualities, then streams nobody looked into, then one quality of a
  // stream, files; then the same from the page's data, which nobody has
  // opened yet; embedded players, sound; and last what belongs to a page the
  // tab has left without loading a new one.
  function rank(item) {
    const base = kindRank(item) + (item.via === "named" ? 4 : 0);
    return base + (item.page ? 100 : 0);
  }

  function kindRank(item) {
    switch (item.kind) {
      case "hls": return item.master === true ? 0 : item.master === false ? 2 : 1;
      case "dash": case "ism": return 0;
      case "video": return 3;
      case "embed": return 8;
    }
    return 9;
  }

  // mergeItem joins two finds of one link: what the better source says
  // counts, the Referer of the real request stays.
  function mergeItem(old, item) {
    const strong = viaRank(item.via) >= viaRank(old.via) ? item : old;
    const weak = strong === item ? old : item;
    const net = viaRank(item.via) === 1 ? item : viaRank(old.via) === 1 ? old : null;
    return {
      url: item.url,
      kind: strong.kind,
      via: strong.via,
      master: strong.master !== undefined ? strong.master : weak.master,
      duration: strong.duration || weak.duration || 0,
      size: strong.size || weak.size || 0,
      referer: (net && net.referer) || strong.referer || weak.referer || "",
      headers: (net && net.headers) || strong.headers || weak.headers,
      frameUrl: strong.frameUrl || weak.frameUrl || "",
      tracks: strong.tracks || weak.tracks,
      height: strong.height || weak.height,
      width: strong.height ? strong.width : weak.width,
      qualities: strong.qualities || weak.qualities,
      set: strong.set || weak.set,
      live: strong.live || weak.live,
      time: item.time,
      ...(strong.list ? { list: strong.list, base: strong.base } : {}),
    };
  }

  // addItem puts a found video into a tab's list: each link once, the best
  // on top (rank), the newest first among equals, at most maxItemsPerTab.
  function addItem(list, item) {
    const all = list || [];
    const old = all.find((x) => x.url === item.url);
    // A new list from the memory of the same player replaces the old one:
    // the player started over, and the old list's links are used up.
    const rest = all.filter((x) => x.url !== item.url && !(item.via === "memory" && x.via === "memory" && x.base === item.base));
    const sorted = [old ? mergeItem(old, item) : item, ...rest];
    // Stable: the order stays among equals. Of links from the page's data,
    // which often name one film in several sizes, the biggest first.
    sorted.sort((a, b) => rank(a) - rank(b) || (a.via === "named" && b.via === "named" ? (b.height || 0) - (a.height || 0) : 0));
    return sorted.slice(0, maxItemsPerTab);
  }

  // leavePage marks everything in the list as belonging to the page the tab
  // showed until now: some sites go to the next film without loading a new
  // page, and the old one must not get the new one's name.
  function leavePage(list, url, title) {
    return (list || []).map((x) => (x.page ? x : { ...x, page: url, title }));
  }

  const isWeb = (url) => typeof url === "string" && url.length <= 4096 && /^https?:\/\//i.test(url);

  // What a page says about the size and the length of a video, if it can be
  // true; 0 for anything else.
  const lines = (n) => (Number.isInteger(n) && n >= 64 && n <= 8640 ? n : 0);
  const length = (d) => (Number.isFinite(Number(d)) && Number(d) > 0 && Number(d) < 1e6 ? Math.round(Number(d)) : 0);
  function withSize(item, f) {
    if (lines(f.height)) Object.assign(item, { height: f.height, width: lines(f.width) });
    if (length(f.duration)) item.duration = length(f.duration);
  }

  // A list from memory, as the page passes it: as long as memlist.go takes.
  const maxListChars = 1536 * 1024;

  // textMark is a short name for a text, to tell two lists apart.
  function textMark(text) {
    let h = 5381;
    for (let i = 0; i < text.length; i++) h = ((h * 33) ^ text.charCodeAt(i)) >>> 0;
    return h.toString(16) + "-" + text.length;
  }

  // pageItems turns a message of content.js into list items. The message
  // comes out of a web page, so nothing in it is trusted: only http(s)
  // links, only known kinds, and the frame's address is the one the browser
  // names (sender), not one from the message.
  function pageItems(message, sender, now) {
    const frame = isWeb(sender.url) ? sender.url : "";
    const frameUrl = sender.frameId > 0 ? frame : "";
    const out = [];
    for (const f of Array.isArray(message.items) ? message.items.slice(0, 20) : []) {
      if (!f || !isWeb(f.url)) continue;
      const item = { url: f.url, size: 0, referer: frame, frameUrl, time: now };
      if (f.via === "sniff" && ["hls", "dash", "ism"].includes(f.kind)) {
        item.via = "sniff";
        item.kind = f.kind;
        if (f.kind === "hls") item.master = f.master === true;
        if (f.live === true) item.live = true;
        item.duration = length(f.duration);
        const sizes = (Array.isArray(f.qualities) ? f.qualities.slice(0, 40) : []).filter((q) => Array.isArray(q) && lines(q[1]))
          .map((q) => ({ w: lines(q[0]), h: q[1], rate: Number.isFinite(q[2]) && q[2] > 0 ? Math.round(q[2] / 1000) : 0 }));
        if (sizes.length > 0) item.qualities = sizes;
      } else if (f.via === "sniff" && f.kind === "file") {
        // A video file, known by its first bytes. How big it is only the
        // request shows (background.js): the start of a stream is one too.
        item.via = "sniff";
        item.url = tidyLink(f.url);
        item.tracks = ["v", "a", "va"].includes(f.tracks) ? f.tracks : "";
        item.kind = f.tracks === "a" ? "audio" : "video";
        item.file = true;
        withSize(item, f);
      } else if (f.via === "named" && ["hls", "dash", "video"].includes(f.kind)) {
        if (junkHost.test(hostOf(f.url))) continue;
        item.via = "named";
        item.kind = f.kind;
        const h = Number(f.height);
        if (Number.isInteger(h) && h >= 100 && h <= 4320) item.height = h;
        if (item.height && isWeb(f.set)) item.set = f.set;
      } else if (f.via === "dom") {
        item.via = "dom";
        item.kind = kindOfUrl(f.url) || (f.kind === "audio" ? "audio" : "video");
        withSize(item, f);
      } else {
        continue;
      }
      out.push(item);
    }
    // A list the player built in memory. It has no link, so it gets a name
    // of its own for the list of the tab; what is sent is the text.
    for (const l of Array.isArray(message.lists) ? message.lists.slice(-1) : []) {
      if (!l || typeof l.text !== "string" || l.text.length > maxListChars || !/^\uFEFF?\s*#EXTM3U/.test(l.text) || !frame) continue;
      out.push({
        url: "memory://" + hostOf(frame) + "/" + textMark(l.text), kind: "hls", via: "memory", master: l.master === true,
        duration: length(l.duration), size: 0, referer: frame, frameUrl, base: frame, list: l.text, time: now,
      });
    }
    // A player inside a frame: the frame's own address is something yt-dlp
    // often knows, where the page around it says nothing.
    if (message.embed === true && frameUrl) {
      out.push({ url: frameUrl, kind: "embed", via: "dom", size: 0, referer: "", frameUrl: "", time: now });
    }
    return out;
  }

  // pageTexts reads the texts of HLS lists the player got, by their link:
  // some links open only once, and then this copy is what is left.
  function pageTexts(message) {
    const out = [];
    for (const l of Array.isArray(message.texts) ? message.texts.slice(0, 20) : []) {
      if (l && isWeb(l.url) && typeof l.text === "string" && l.text.length <= maxListChars && /^\uFEFF?\s*#EXTM3U/.test(l.text)) out.push({ url: l.url, text: l.text });
    }
    return out;
  }

  // addTexts keeps the newest lists of a tab, not more than a request to
  // VideoCatcher-v2 can hold.
  const maxTexts = 2 * 1024 * 1024;
  function addTexts(old, more) {
    const out = [];
    let size = 0;
    const seen = new Set();
    for (const l of [...more.slice().reverse(), ...(old || [])]) {
      if (seen.has(l.url) || out.length >= 30 || size + l.text.length > maxTexts) continue;
      seen.add(l.url);
      size += l.text.length;
      out.push(l);
    }
    return out;
  }

  // knownLists picks the player's copies for one HLS link: its own list
  // first, then the lists it names (qualities, sound).
  function knownLists(url, texts) {
    const own = (texts || []).find((l) => l.url === url);
    if (!own) return [];
    const named = new Set();
    for (const line of own.text.split(/\r?\n/)) {
      const uri = /^#EXT-X-(?:MEDIA|I-FRAME-STREAM-INF):.*?URI="([^"]+)"/.exec(line);
      const link = uri ? uri[1] : line.trim();
      if (!link || (!uri && link.startsWith("#"))) continue;
      try {
        named.add(new URL(link, url).href);
      } catch (e) {
        // Not a link: the list's own problem.
      }
    }
    return [own, ...texts.filter((l) => l !== own && named.has(l.url))].map((l) => ({ url: l.url, text: l.text }));
  }

  // --- talking to VideoCatcher-v2 ---

  // sendToApp sends one message to the helper (nativehost.go) and returns its
  // reply. A missing helper becomes { ok: false, code: "not-connected" }.
  async function sendToApp(message) {
    try {
      const reply = await api.runtime.sendNativeMessage(nativeHost, message);
      return reply || { ok: false, code: "bad-reply" };
    } catch (e) {
      return { ok: false, code: "not-connected", error: String((e && e.message) || e) };
    }
  }

  // --- a server of one's own instead of the program on this computer ---

  // serverAddress makes the address of the server's page out of what the
  // user typed ("videos.example.org"): only HTTPS, no path. "" is none.
  function serverAddress(text) {
    const t = String(text || "").trim();
    if (!t || /\s/.test(t)) return "";
    try {
      const u = new URL(/^[a-z][a-z0-9+.-]*:\/\//i.test(t) ? t : "https://" + t);
      return u.protocol === "https:" && u.hostname && !u.username && !u.password ? u.origin : "";
    } catch (e) {
      return "";
    }
  }

  // targetServer is the server videos go to, or "" for this computer.
  async function targetServer() {
    const s = await api.storage.local.get(["server", "toServer"]);
    return s.toServer === true ? serverAddress(s.server) : "";
  }

  // sendToServer sends the same message as sendToApp to the server's page
  // (extension.go). The browser has to be signed in there: its cookie goes
  // along, the extension keeps no key.
  async function sendToServer(server, message, signal) {
    let r;
    try {
      r = await fetch(server + "/api/extension", { method: "POST", credentials: "include", cache: "no-store", redirect: "error", signal,
        headers: { "Content-Type": "application/json" }, body: JSON.stringify(message) });
      if (r.status === 401) return { ok: false, code: "sign-in" };
      const reply = await r.json();
      return typeof reply.ok === "boolean" ? reply : { ok: false, code: "no-server" };
    } catch (e) {
      return { ok: false, code: "no-server", error: String((e && e.message) || e) };
    }
  }

  // deliver sends a message to where the user wants the videos.
  async function deliver(message, signal) {
    const server = await targetServer();
    if (!server) return sendToApp(message);
    const { serverFolder } = await api.storage.local.get("serverFolder");
    return sendToServer(server, message.type === "add" && serverFolder ? { ...message, folder: serverFolder } : message, signal);
  }

  // storeOf names the cookie store of a tab: a private window and a
  // Firefox container have cookies of their own. Firefox says it on the
  // tab; Chrome and Edge list the tabs of each store.
  async function storeOf(tab) {
    if (!tab) return undefined;
    if (tab.cookieStoreId) return tab.cookieStoreId;
    try {
      const stores = await api.cookies.getAllCookieStores();
      const store = stores.find((s) => (s.tabIds || []).includes(tab.id));
      return store ? store.id : undefined;
    } catch (e) {
      return undefined; // the browser's usual store
    }
  }

  // cookiesOf reads the cookies for one link. The browsers keep the
  // cookies of an embedded player apart from the ones the same site has as
  // a page of its own (partitioned, Firefox also by first party): asked
  // plainly, they are left out, and it is the player that has the login.
  // Each browser knows other words for "all of them", and refuses the ones
  // it does not know, so the questions go from the most complete to the
  // plain one.
  async function cookiesOf(url, storeId) {
    const store = storeId ? { storeId } : {};
    const questions = [
      { url, ...store, partitionKey: {}, firstPartyDomain: null }, // Firefox
      { url, ...store, partitionKey: {} }, // Chrome, Edge
      { url, ...store },
      { url },
    ];
    for (const q of questions) {
      try {
        return await api.cookies.getAll(q);
      } catch (e) {
        // Not a question for this browser: the next one.
      }
    }
    // A link the browser cannot read cookies for: the download goes
    // without them, which is what happens without the option too.
    return [];
  }

  // inOrder puts the cookies the browser really sends in this tab first. A
  // site that is embedded in other pages has cookies of its own in each of
  // them, often with the same name, and the cookie file knows only one per
  // name: first those kept for the page of the tab, then the plain ones,
  // then those of other pages.
  function inOrder(list, tab) {
    const top = hostOf(tab && tab.url);
    const rank = (c) => {
      const site = c.partitionKey && c.partitionKey.topLevelSite; // Firefox with first party isolation says it the second way
      const page = hostOf(site || (c.firstPartyDomain ? "https://" + c.firstPartyDomain : ""));
      if (!page) return 1;
      return top === page || top.endsWith("." + page) ? 0 : 2;
    };
    return [...list].sort((a, b) => rank(a) - rank(b));
  }

  // cookiesFor collects the cookies for the given links (the video, the
  // page, the player's frame) in the Netscape format, from the cookie store
  // of the tab; with "only", just the ones it says yes to.
  async function cookiesFor(urls, tab, only) {
    const all = [];
    const storeId = await storeOf(tab);
    for (const url of new Set(urls.filter((u) => /^https?:/i.test(u || "")))) {
      const got = await cookiesOf(url, storeId);
      all.push(...(only ? got.filter(only) : got));
    }
    return all.length > 0 ? netscapeCookies(inOrder(all, tab)) : "";
  }

  const linksOf = (items) => (items || []).flatMap((x) => [x.url, x.frameUrl, x.referer]);
  const maxMessage = 3 * 1024 * 1024; // the helper takes 4 MB, cookies come on top

  // withLogin adds the site's login to a message: the cookies of the
  // video, the page and, for a found video, of the frame it plays in; and
  // the browser's name, because a login is often only good for the browser
  // it was made in.
  async function withLogin(message, tab, item, others) {
    const urls = [message.url, tab && tab.url, item && item.frameUrl, item && item.referer, ...linksOf(others)];
    message.cookies = await cookiesFor(urls, tab);
    // Kept for later videos of these sites, only when the user wants it.
    if (message.cookies && api.storage && (await api.storage.local.get("keepLogin")).keepLogin === true) message.keepLogin = true;
    const ua = globalThis.navigator && globalThis.navigator.userAgent;
    const has = Object.keys(message.headers || {}).some((k) => k.toLowerCase() === "user-agent");
    if (ua && !has) message.headers = { ...message.headers, "User-Agent": ua };
    return message;
  }

  // Cookies that are no login: the proof a bot wall (Cloudflare,
  // DDoS-Guard) hands a browser it let in. Without it, the same wall turns
  // VideoCatcher-v2 away, whatever link it comes with.
  // And the ticket a video server (CloudFront, Akamai, Google) hands out for
  // the video that is playing: it opens this video, not an account.
  const passCookie = /^(cf_clearance|__cf_bm|_cfuvid|__cflb|__ddg[0-9a-z_]*|CloudFront-(Policy|Signature|Key-Pair-Id)|hdn(ts|tl|ea|tk)|Edge-Cache-Cookie)$/i;

  // withPass adds that proof to a message, and the browser's name, because
  // the proof is only good for the browser it was given to. It is what goes
  // along when the user did not ask for the login; logins stay behind.
  async function withPass(message, tab, item, others) {
    const urls = [message.url, tab && tab.url, item && item.frameUrl, item && item.referer, ...linksOf(others)];
    const text = await cookiesFor(urls, tab, (c) => passCookie.test(c.name));
    if (!text) return message;
    message.cookies = text;
    const ua = globalThis.navigator && globalThis.navigator.userAgent;
    const has = Object.keys(message.headers || {}).some((k) => k.toLowerCase() === "user-agent");
    if (ua && !has) message.headers = { ...message.headers, "User-Agent": ua };
    return message;
  }

  // --- the report for a page whose video is not found ---

  // brief shortens a link for the report: host and path stay, what looks
  // like a key (the values behind the "?", long runs of letters and digits)
  // becomes its length. A report is pasted into an issue for everyone to
  // read; it must not hold a login or a link that still works.
  function brief(url) {
    let u;
    try {
      u = new URL(url);
    } catch (e) {
      return "(no link)";
    }
    if (u.protocol !== "http:" && u.protocol !== "https:") return u.protocol;
    const path = u.pathname.split("/").map((p) => {
      const dot = p.lastIndexOf(".");
      const name = dot > 0 ? p.slice(0, dot) : p;
      const end = dot > 0 ? p.slice(dot).slice(0, 8) : "";
      return name.length >= 20 || /^[0-9a-f]{12,}$/i.test(name) ? "<" + name.length + ">" + end : p;
    }).join("/").slice(0, 120);
    const keys = [...u.searchParams.entries()].slice(0, 8).map(([k, v]) => k.slice(0, 20) + "=<" + v.length + ">").join("&");
    return u.origin + path + (keys ? "?" + keys : "");
  }

  const maxTrace = 300;
  const maxNotes = 40;

  // traceLine is one request of a tab for the report: what kind, how it
  // ended, what the server called it, how big, and the shortened link.
  function traceLine(details) {
    const type = header(details.responseHeaders, "content-type").split(";")[0].trim().slice(0, 40) || "-";
    return [details.type, details.statusCode || 0, type, totalSize(details.responseHeaders) || "-",
      details.frameId > 0 ? "frame" : "top", brief(details.url)].join(" ");
  }

  // pageNotes reads what page.js noted about a player (a worker, a list
  // built in memory). It comes out of a web page: short plain text only.
  function pageNotes(message) {
    const out = [];
    for (const n of Array.isArray(message.notes) ? message.notes.slice(0, 10) : []) {
      if (typeof n === "string" && n.length <= 200 && /^[\x20-\x7e]+$/.test(n)) out.push(n);
    }
    return out;
  }

  // reportText is what "Copy a report" puts on the clipboard.
  function reportText(info) {
    const checks = info.checks || {};
    const lines = ["VideoCatcher-v2 extension report", "extension " + (info.version || "?") + ", " + (info.browser || "?"),
      "page " + brief(info.pageUrl || ""), "video from memory: " + (info.blob ? "yes" : "no"),
      "copy protection: " + (info.locked ? "yes" : "no"), "", "found (" + (info.items || []).length + "):"];
    for (const x of info.items || []) {
      lines.push("  " + [x.kind, x.via || "net", x.master === true ? "master" : x.master === false ? "one" : "", brief(x.url),
        x.frameUrl ? "in " + brief(x.frameUrl) : "", checks[x.url] ? "check " + [checks[x.url].state, checks[x.url].why].filter(Boolean).join(" ") : ""].filter(Boolean).join(" "));
    }
    lines.push("", "the player (" + (info.notes || []).length + "):");
    for (const n of info.notes || []) lines.push("  " + n);
    lines.push("", "requests (" + (info.requests || []).length + ", newest last):");
    for (const r of info.requests || []) lines.push("  " + r);
    return lines.join("\n") + "\n";
  }

  // buildMessage makes the "add" message for a found video or for the page.
  // A video gets the page title as its file name, because a stream link has
  // no name of its own ("index-v1-a1.m3u8"); a page is named by yt-dlp. An
  // embedded player is a page too, and its host mostly wants to see the page
  // it is embedded in. A video goes with the headers its request had in the
  // browser (sentHeaders); a page is asked for anew, so it has none.
  // "found" is the state of the tab: a picture without sound goes with the
  // sound the same player loaded, and a list with the player's copies of it.
  function buildMessage(tab, item, found) {
    if (item && item.page) tab = { ...tab, url: item.page, title: item.title || "" };
    if (!item) {
      return { type: "add", url: tab.url, pageUrl: tab.url, title: tab.title || "", referer: "", fileName: "", headers: {} };
    }
    if (item.kind === "embed") {
      return { type: "add", url: item.url, pageUrl: tab.url, title: tab.title || "", referer: tab.url, fileName: "", headers: {} };
    }
    if (item.via === "memory") {
      // A list the player built in memory: the list goes as text, the link
      // is the player's page, and the parts are asked for the way the
      // player asks: from its page, as this browser.
      const headers = {};
      try {
        headers.Origin = new URL(item.base).origin;
      } catch (e) {
        // No page, no origin.
      }
      const ua = globalThis.navigator && globalThis.navigator.userAgent;
      if (ua) headers["User-Agent"] = ua;
      return {
        type: "add", url: item.base, pageUrl: tab.url, title: tab.title || "", referer: item.base, fileName: tab.title || "",
        headers, list: item.list,
      };
    }
    const message = {
      type: "add", url: item.url, pageUrl: tab.url, title: tab.title || "",
      referer: item.referer || item.frameUrl || tab.url, fileName: tab.title || "", headers: { ...item.headers },
    };
    const sound = item.tracks === "v" && soundFor(item, (found && found.items) || []);
    if (sound) message.soundUrl = sound.url;
    const lists = item.kind === "hls" ? knownLists(item.url, found && found.texts) : [];
    if (lists.length > 0) message.lists = lists;
    return message;
  }

  // soundFor finds the sound that belongs to a picture without one: from
  // the same player, loaded at about the same time.
  function soundFor(item, items) {
    const all = items.filter((x) => x.tracks === "a" && (x.frameUrl || "") === (item.frameUrl || "") && (x.page || "") === (item.page || ""));
    return all.sort((a, b) => Math.abs(a.time - item.time) - Math.abs(b.time - item.time))[0] || null;
  }

  // The state of a tab in the browser's session storage: what was found, and
  // under a name of its own the lists, which can be long.
  const tabKey = (id) => "tab:" + id;
  const textKey = (id) => "texts:" + id;
  const checkKey = (id) => "checks:" + id; // what VideoCatcher-v2 says about them (check.js)
  const recKey = (id) => "rec:" + id; // how a recording of the tab goes (recorder.js), for the popup

  const browserKey = "browser"; // its name and languages (background.js)

  // messageFor makes the whole message for a found video (or the page): with
  // what the tab knows about it, and the login or the pass. "more" is for a
  // VideoCatcher-v2 that knows it (Can in nativehost.go): the lines chosen for
  // this video, and other links of the same one, for when this one fails.
  async function messageFor(tab, item, withCookies, more) {
    const got = tab && tab.id !== undefined ? await api.storage.session.get([tabKey(tab.id), textKey(tab.id), browserKey]) : {};
    const state = got[tabKey(tab.id)] || {};
    const m = buildMessage(tab, item, { items: state.items || [], texts: got[textKey(tab.id)] || [] });
    if (item && item.kind !== "embed") withBrowser(m, got[browserKey]);
    if (more && more.height) m.height = more.height;
    const others = (more && more.others) || [];
    for (const other of others) {
      const o = buildMessage(tab, other, { items: state.items || [], texts: got[textKey(tab.id)] || [] });
      if (other.kind !== "embed") withBrowser(o, got[browserKey]);
      const link = { url: o.url, referer: o.referer, headers: o.headers };
      for (const k of ["list", "lists", "soundUrl"]) if (o[k]) link[k] = o[k];
      if (JSON.stringify([m, link]).length > maxMessage) continue; // too long together: the first link counts
      m.others = [...(m.others || []), link];
    }
    // The logins of the other links' servers go along as well.
    return withCookies ? withLogin(m, tab, item, others) : withPass(m, tab, item, others);
  }

  // The speed of a recording: how many times faster than the film it may go
  // at most; 1 plays it as it is, 0 is as fast as it loads. recordFast is
  // the tick versions before 0.12.0 had for it.
  function recordLimit(settings) {
    const n = Number(settings.recordLimit);
    if (settings.recordLimit !== undefined && Number.isFinite(n) && n >= 0) return n === 0 ? 0 : Math.min(16, Math.max(1, n));
    return settings.recordFast === false ? 1 : 0;
  }

  // The slider goes from 0 to 100: 1 to 16 times, and no limit at the end.
  const limitAt = (place) => (place >= 97 ? 0 : place <= 2 ? 1 : 16 ** (place / 96));
  const placeOf = (limit) => (limit === 0 ? 100 : Math.log(Math.max(1, limit)) / Math.log(16) * 96);

  globalThis.vc = {
    api, nativeHost, maxItemsPerTab, classify, totalSize, header, netscapeCookies, hostOf, shortPath,
    formatSize, formatDuration, addItem, rank, kindOfUrl, pageItems, sendToApp, serverAddress, targetServer, sendToServer, deliver, cookiesFor, withLogin, buildMessage,
    sentHeaders, browserHeaders, withPass, brief, traceLine, pageNotes, reportText, maxTrace, maxNotes,
    tidyLink, leavePage, pageTexts, addTexts, knownLists, messageFor, tabKey, textKey, checkKey, recKey, browserKey, minFileBytes, recordLimit, limitAt, placeOf,
  };
})();
