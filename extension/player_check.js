// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// More checks of the extension without a browser: node extension/player_check.js
// extension_check.js looks at the lists, messages and manifests; this file at
// the harder cases: links in the data of a page, files known by their first
// bytes, lists that open only once, copy protection, workers, and recording
// (page.js, recorder.js). The real thing, with a browser, is e2e/run.mjs.
"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const src = path.join(__dirname, "src");
const read = (f) => fs.readFileSync(path.join(src, f), "utf8");
const settle = (ms) => new Promise((r) => setTimeout(r, ms || 20));
let failures = 0;
function check(name, ok, detail) {
  console.log((ok ? "ok    " : "FAIL  ") + name + (ok || detail === undefined ? "" : "\n      " + JSON.stringify(detail)));
  if (!ok) failures++;
}
const h = (pairs) => Object.entries(pairs).map(([name, value]) => ({ name, value }));

function common(api) {
  const context = vm.createContext({ URL, console, chrome: api || {} });
  vm.runInContext(read("common.js"), context, { filename: "common.js" });
  return context.vc;
}

// A page for page.js: enough of a window for the hooks to have something to
// hold on to. "answers" maps links to [type, body].
function fakePage(answers, more) {
  const events = [];
  const listeners = {};
  const answer = (url) => {
    const [type, body] = answers[url];
    const r = new Response(body, { headers: type ? { "content-type": type } : {} });
    Object.defineProperty(r, "url", { value: url });
    const clone = r.clone.bind(r);
    r.clone = () => { const c = clone(); Object.defineProperty(c, "url", { value: url }); return c; };
    return r;
  };
  const document = { dispatchEvent: (e) => events.push(e), addEventListener() {}, scripts: [], querySelectorAll: () => [], baseURI: "https://site.example/watch" };
  const win = { location: { href: "https://site.example/watch" }, fetch: async (url) => answer(url),
    addEventListener: (name, fn) => { (listeners[name] = listeners[name] || []).push(fn); }, removeEventListener: (name, fn) => { listeners[name] = listeners[name].filter((x) => x !== fn); }, ...more };
  const ctx = vm.createContext({
    window: win, document, location: win.location, URL, TextDecoder, TextEncoder, Uint8Array, Uint32Array, ArrayBuffer, Map, Set, WeakSet, WeakMap, JSON, Math, Date, Proxy, Reflect,
    Blob, Array, atob, btoa, crypto: globalThis.crypto, setTimeout: (fn, ms) => { const t = setTimeout(fn, ms); t.unref(); return t; }, BroadcastChannel: undefined,
    CustomEvent: class { constructor(name, init) { this.name = name; this.detail = init.detail; } }, ...(more && more.globals),
  });
  vm.runInContext(read("page.js"), ctx, { filename: "page.js" });
  return { win, document, listeners, events, found: () => events.map((e) => JSON.parse(e.detail)), ctx };
}

(async () => {
  const vc = common();

  // --- which requests are videos ---
  for (const [url, type, headers, want] of [
    ["https://cdn.net/raw/8841", "media", { "Content-Type": "application/octet-stream", "Content-Length": "5000000" }, "video"],
    ["https://cdn.net/raw/8841", "media", { "Content-Length": "5000000" }, "video"],
    ["https://cdn.net/raw/8841", "xmlhttprequest", { "Content-Type": "application/octet-stream", "Content-Length": "5000000" }, null],
    ["https://cdn.net/raw/short", "media", { "Content-Type": "application/octet-stream", "Content-Length": "9000" }, null],
    ["https://cdn.net/refused", "media", { "Content-Type": "text/html" }, null],
    ["https://cdn.net/track", "media", { "Content-Type": "text/plain" }, null],
    ["https://rr3---sn-x.googlevideo.com/videoplayback?id=1", "xmlhttprequest", { "Content-Type": "video/mp4", "Content-Length": "5000000" }, null],
  ]) {
    const got = vc.classify(url, type, h(headers));
    check(`classify ${type} ${url} ${JSON.stringify(headers)} -> ${want}`, got === want, got);
  }
  check("a link to a piece of a file becomes the link of the file", vc.tidyLink("https://v.cdn.net/f.mp4?sig=1&bytestart=0&byteend=99&x=2") === "https://v.cdn.net/f.mp4?sig=1&x=2" &&
    vc.tidyLink("https://v.cdn.net/f.mp4?bytestart=0&byteend=99") === "https://v.cdn.net/f.mp4" && vc.tidyLink("https://v.cdn.net/f.mp4?a=1#t") === "https://v.cdn.net/f.mp4?a=1#t",
    vc.tidyLink("https://v.cdn.net/f.mp4?bytestart=0&byteend=99"));

  // --- the list of a tab ---
  {
    const sender = { url: "https://site.example/watch", frameId: 0 };
    const items = vc.pageItems({ items: [
      { url: "https://cdn.net/small.mp4", kind: "video", height: 360, via: "named" }, { url: "https://cdn.net/big.mp4", kind: "video", height: 1080, via: "named" },
      { url: "https://cdn.net/seen.mp4", kind: "video", via: "dom" }, { url: "https://cdn.net/x", kind: "audio", via: "named" }, { url: "javascript:1", kind: "hls", via: "named" },
      { url: "https://a.googlevideo.com/x.mp4", kind: "video", via: "named" }, { url: "https://cdn.net/f", kind: "file", tracks: "a", via: "sniff" }, { url: "https://cdn.net/g", kind: "file", tracks: "<b>", via: "sniff" },
    ] }, sender, 5);
    let l = [];
    for (const x of items) l = vc.addItem(l, x);
    check("named links: after what was seen, the biggest first", l.map((x) => x.url.split("/").pop()).join(" ") === "g seen.mp4 big.mp4 small.mp4 f", l.map((x) => x.url));
    check("a file known by its first bytes: what is in it", l[4].kind === "audio" && l[4].tracks === "a" && l[0].tracks === "" && l[0].file === true, l);
    const kept = vc.leavePage(l, "https://site.example/watch", "Film one");
    l = vc.addItem(kept, { url: "https://cdn.net/new.mp4", kind: "video", via: "named", time: 9 });
    check("the next film without a new page: on top, the old ones keep their name", l[0].url.endsWith("new.mp4") && l.slice(1).every((x) => x.title === "Film one"), l);
    const m = vc.buildMessage({ url: "https://site.example/watch?2", title: "Film two" }, l[1]);
    check("an older find is sent under the page it was found on", m.title === "Film one" && m.fileName === "Film one" && m.pageUrl === "https://site.example/watch", m);
  }

  // --- picture and sound in two files ---
  {
    const v = { url: "https://cdn.net/v", kind: "video", tracks: "v", time: 10 };
    const tab = { url: "https://site.example/", title: "T" };
    const m = vc.buildMessage(tab, v, { items: [v, { url: "https://cdn.net/a1", kind: "audio", tracks: "a", time: 900 }, { url: "https://cdn.net/a2", kind: "audio", tracks: "a", time: 12 },
      { url: "https://cdn.net/a3", kind: "audio", tracks: "a", time: 10, frameUrl: "https://ad.net/" }] });
    check("the sound of the same player goes along", m.soundUrl === "https://cdn.net/a2", m.soundUrl);
    check("a file with both needs no other", vc.buildMessage(tab, { ...v, tracks: "va" }, { items: [{ tracks: "a", url: "https://x.net/a" }] }).soundUrl === undefined);
  }

  // --- lists that open only once ---
  {
    const master = "#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"a\",URI=\"snd.m3u8\"\n#EXT-X-STREAM-INF:BANDWIDTH=1\nq/high.m3u8?t=1\n";
    const texts = vc.pageTexts({ texts: [{ url: "https://cdn.net/a/m.m3u8", text: master }, { url: "https://cdn.net/a/q/high.m3u8?t=1", text: "#EXTM3U\n#EXTINF:4,\n1.ts\n" },
      { url: "https://cdn.net/a/snd.m3u8", text: "#EXTM3U\n#EXTINF:4,\n1.aac\n" }, { url: "https://other.net/x.m3u8", text: "#EXTM3U\n" }, { url: "https://cdn.net/no", text: "<html>" }, { url: "blob:x", text: "#EXTM3U" }, null] });
    check("only lists with a web link are kept", texts.length === 4, texts.map((x) => x.url));
    const m = vc.buildMessage({ url: "https://site.example/" }, { url: "https://cdn.net/a/m.m3u8", kind: "hls" }, { texts: vc.addTexts([], texts) });
    check("the list goes along first, then those it names", m.lists[0].text === master && m.lists.length === 3 && !m.lists.some((x) => x.url.includes("other.net")), m.lists.map((x) => x.url));
    check("no copy, no lists", vc.buildMessage({ url: "https://site.example/" }, { url: "https://cdn.net/b.m3u8", kind: "hls" }, { texts }).lists === undefined);
    const big = "#EXTM3U\n" + "x".repeat(900 * 1024);
    const kept = vc.addTexts([{ url: "https://cdn.net/old", text: big }, { url: "https://cdn.net/a", text: big }], [{ url: "https://cdn.net/a", text: big + "2" }, { url: "https://cdn.net/new", text: big }]);
    check("the newest lists stay, not endless", kept.map((x) => x.url.split("/").pop()).join(" ") === "new a" && kept[1].text.endsWith("2"), kept.map((x) => x.url));
  }

  // --- tickets of a video server go along, logins do not ---
  {
    const names = ["CloudFront-Policy", "CloudFront-Signature", "CloudFront-Key-Pair-Id", "hdnts", "hdntl", "session", "CloudFront-user"];
    const v = common({ cookies: { getAll: async () => names.map((name) => ({ domain: "cdn.net", path: "/", name, value: "v", session: true })) }, storage: { session: { get: async () => ({}) } } });
    const m = await v.messageFor({ id: 1, url: "https://site.example/", title: "T" }, { url: "https://cdn.net/a.m3u8", kind: "hls" }, false);
    check("tickets yes, logins no", names.slice(0, 5).every((n) => m.cookies.includes("\t" + n + "\t")) && !/session\t|CloudFront-user/.test(m.cookies), m.cookies);
  }

  // --- a link sent before the player asked for it: as this browser ---
  {
    const browser = vc.browserHeaders([{ name: "User-Agent", value: "UA" }, { name: "Accept-Language", value: "de" }, { name: "Authorization", value: "secret" }]);
    check("only the browser's name and languages are kept", JSON.stringify(browser) === '{"User-Agent":"UA","Accept-Language":"de"}', browser);
    const v = common({ cookies: { getAll: async () => [] }, storage: { session: { get: async () => ({ "tab:1": { items: [] }, browser }) } } });
    const tab = { id: 1, url: "https://site.example/", title: "T" };
    const early = await v.messageFor(tab, { url: "https://cdn.net/a.m3u8", kind: "hls", via: "named" }, false);
    check("a link of the page goes as this browser", early.headers["User-Agent"] === "UA" && early.headers["Accept-Language"] === "de", early.headers);
    const seen = await v.messageFor(tab, { url: "https://cdn.net/a.m3u8", kind: "hls", via: "net", headers: { "user-agent": "own", "Accept-Language": "fr" } }, false);
    check("what the request really had stays", JSON.stringify(seen.headers) === '{"user-agent":"own","Accept-Language":"fr"}', seen.headers);
    const page = await v.messageFor(tab, null, false);
    check("a page is asked for anew", Object.keys(page.headers).length === 0, page.headers);
  }

  // --- page.js: what the data of a page names ---
  {
    const config = { title: "Film", previews: "https://cdn.net/previews/x.mp4", player: { sources: [{ label: "360p", file: "/v/low.mp4?t=1" }, { label: "1080p", file: "https:\/\/cdn.net/v/high.mp4?t=1" }] }, hls: "//cdn.net/live/master.m3u8" };
    const wrapped = "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nhttps://cdn.net/q.m3u8\n";
    const mp4 = Buffer.concat([Buffer.from([0, 0, 0, 24]), Buffer.from("ftypisom0000isommp42"), Buffer.alloc(200), Buffer.from("hdlr"), Buffer.alloc(8), Buffer.from("vide"), Buffer.alloc(300)]);
    const p = fakePage({
      "https://site.example/api/cfg": ["application/json", JSON.stringify(config).replace(/\//g, "\\/")],
      "https://site.example/api/wrapped": ["application/json", JSON.stringify({ data: { m: wrapped } })],
      "https://cdn.net/part/v": ["application/octet-stream", mp4],
      "https://site.example/words": ["text/plain", "nothing of interest, only words about film.mp4x and more of them"],
    });
    const r = await p.win.fetch("https://site.example/api/cfg");
    check("the page gets its JSON as before", JSON.parse(await r.text()).title === "Film");
    for (const u of ["https://site.example/api/wrapped", "https://cdn.net/part/v", "https://site.example/words"]) await p.win.fetch(u);
    await settle();
    const links = p.found().filter((d) => d.links).flatMap((d) => d.links);
    check("links in JSON, with their size, without previews", links.map((x) => x.url.split("/").pop() + ":" + x.kind + ":" + x.height).sort().join(" ") === "high.mp4?t=1:video:1080 low.mp4?t=1:video:360 master.m3u8:hls:0", links);
    check("a list wrapped into JSON is a list from memory", p.found().some((d) => d.list === wrapped && d.master === true), p.found());
    check("a video file is known by its first bytes", p.found().some((d) => d.url === "https://cdn.net/part/v" && d.kind === "file" && d.tracks === "v"), p.found());
  }

  // --- page.js: an answer full of traps costs no time a user would feel ---
  {
    const answers = {
      "https://x.net/1": ["application/json", JSON.stringify({ f: "/a.mp4", img: "data:image/png;base64," + Buffer.from(Array.from({ length: 600000 }, (_, i) => (i * 7919) % 251)).toString("base64") })],
      "https://x.net/2": ["application/json", '{"f":"/b.mp4","a":"' + "//a".repeat(300000) + '"}'],
      "https://x.net/3": ["application/json", '"#EXTM3' + '"a\\'.repeat(200000) + '#EXTM3U /c.mp4"'],
      "https://x.net/4": ["application/json", '"x.mp4' + '"a'.repeat(400000)],
    };
    for (const u of Object.keys(answers)) {
      const p = fakePage(answers);
      const began = Date.now();
      await p.win.fetch(u);
      await settle(60);
      check("page.js: no long wait for " + u, Date.now() - began < 1500, Date.now() - began);
    }
  }

  // --- page.js: copy protection is told, and never recorded ---
  {
    class Media { setMediaKeys(k) { this.keys = k; return "set"; } }
    const p = fakePage({}, { HTMLMediaElement: Media });
    const m = new Media();
    check("the page's call still works", m.setMediaKeys({}) === "set" && m.keys !== undefined);
    check("copy protection is told", p.found().some((d) => d.locked === true), p.found());
    const q = fakePage({}, { HTMLMediaElement: class { setMediaKeys() {} } });
    new q.win.HTMLMediaElement().setMediaKeys(null);
    check("taking keys away is none", q.found().length === 0);
  }

  // --- page.js: a worker made from memory is watched too ---
  {
    class PageWorker { constructor(url, options) { this.url = url; this.options = options; } }
    const channels = [];
    class Channel { constructor(name) { this.name = name; channels.push(this); } postMessage(d) { for (const c of channels) if (c !== this && c.name === this.name && c.onmessage) c.onmessage({ data: d }); } }
    const blobs = new Map();
    const urls = { createObjectURL: (b) => { const u = "blob:https://site.example/" + blobs.size; blobs.set(u, b); return u; }, revokeObjectURL() {} };
    const p = fakePage({}, { Worker: PageWorker, URL: urls, globals: { BroadcastChannel: Channel } });
    const own = p.win.URL.createObjectURL(new Blob(["self.started = 1;"], { type: "text/javascript" }));
    const w = new p.win.Worker(own, { name: "x" });
    check("the worker gets its script with ours in front", w.url !== own && w.options.name === "x" && w instanceof PageWorker, w.url);
    const script = await blobs.get(w.url).text();
    const self = { location: { href: w.url }, fetch: async (url) => { const r = new Response("#EXTM3U\n#EXTINF:4,\n1.ts\n#EXT-X-ENDLIST\n"); Object.defineProperty(r, "url", { value: url }); const c = r.clone.bind(r); r.clone = () => { const x = c(); Object.defineProperty(x, "url", { value: url }); return x; }; return r; } };
    vm.runInContext(script, vm.createContext({ self, BroadcastChannel: Channel, URL, TextDecoder, Uint8Array, Map, Set, Math, Date, JSON, setTimeout }));
    check("the worker's own script runs", self.started === 1);
    await self.fetch("https://cdn.net/w/list");
    await settle();
    check("what it loads is found", p.found().some((d) => d.url === "https://cdn.net/w/list" && d.kind === "hls" && d.duration === 4), p.found());
    const other = new p.win.Worker("https://site.example/w.js");
    check("a worker with a link is left as it is", other.url === "https://site.example/w.js");
  }

  // --- page.js: recording ---
  {
    class SourceBuffer { constructor() { this.to = 0; } get buffered() { return { length: this.to > 0 ? 1 : 0, end: () => this.to }; } appendBuffer(d) { if (d === "bad") throw new Error("no"); this.got = (this.got || 0) + (d.byteLength || 0); } abort() {} }
    class MediaSource { constructor() { this.sourceBuffers = []; this.duration = 120; } addSourceBuffer() { const b = new SourceBuffer(); this.sourceBuffers.push(b); return b; } endOfStream() { this.over = true; } }
    const make = () => {
      const p = fakePage({}, { MediaSource: class extends MediaSource {}, SourceBuffer });
      const out = [];
      const port = { postMessage: (m) => out.push(m) };
      return { p, out, port, connect: () => { let stopped = false; for (const fn of [...p.listeners.message]) fn({ source: p.win, data: { vc: "port" }, ports: [port], stopImmediatePropagation: () => { stopped = true; } }); return stopped; } };
    };
    const a = make();
    // Another copy of the classes per page: the hooks sit on the prototypes.
    const ms = new a.p.win.MediaSource();
    const sb = ms.addSourceBuffer('video/mp4; codecs="avc1"');
    sb.appendBuffer(new Uint8Array([9, 1, 2, 3, 9]).subarray(1, 4));
    check("the page never sees the message with the channel", a.connect() === true && a.p.listeners.message.length === 0);
    check("nothing goes out before the answer", a.out.length === 0);
    a.port.onmessage({ data: { record: true } });
    check("what was fed before the answer is not lost", a.out.length === 2 && a.out[0].what === "track" && a.out[0].mime.startsWith("video/mp4") && [...new Uint8Array(a.out[1].data)].join() === "1,2,3", a.out);
    sb.abort();
    sb.timestampOffset = 30;
    sb.appendBuffer(new Uint8Array(4).buffer);
    let threw = false;
    try { sb.appendBuffer("bad"); } catch (e) { threw = true; }
    check("a cut and an offset are noted, a refused piece is not recorded", a.out.length === 3 && a.out[2].cut === true && a.out[2].offset === 30 && threw, a.out);
    check("a piece says how long the whole video is", a.out[2].length === 120, a.out[2]);
    // A player says "end" too when it lets go of a video, to show an advert.
    sb.to = 30;
    ms.endOfStream();
    check("not the end: only the first seconds are there", a.out.length === 3 && ms.over === true, a.out);
    const gone = new a.p.win.MediaSource();
    gone.endOfStream();
    check("not the end: the player has let go of its buffers", a.out.length === 3, a.out);
    sb.to = 118;
    ms.endOfStream();
    check("the end, with the length", a.out.length === 4 && a.out[3].what === "end" && a.out[3].seconds === 120, a.out[3]);
    ms.duration = Infinity;
    ms.endOfStream();
    check("a video whose length nobody knows ends as the player says", a.out.length === 5 && a.out[4].what === "end", a.out[4]);
    check("the browser still gets everything", sb.got === 7, sb.got);

    const b = make();
    b.connect();
    b.port.onmessage({ data: { record: false } });
    new b.p.win.MediaSource().addSourceBuffer("video/mp4").appendBuffer(new Uint8Array(4));
    check("no recording: nothing is copied", b.out.length === 0, b.out);
  }

  // --- page.js: the start of a film is loaded once more, in a better quality ---
  {
    class SourceBuffer {
      constructor() { this.on = {}; this.updating = false; this.log = []; }
      addEventListener(name, fn) { (this.on[name] = this.on[name] || []).push(fn); }
      fire(type) { let go = true; for (const fn of this.on[type] || []) if (go) fn({ type, target: this, stopImmediatePropagation: () => { go = false; } }); }
      get buffered() { return { length: 0 }; }
      appendBuffer(d) { if (this.updating) throw new Error("busy"); this.log.push("append " + d.byteLength); }
      remove(from, to) { this.updating = true; this.log.push(`remove ${from}-${to}`); }
      done() { this.updating = false; for (const n of ["update", "updateend"]) this.fire(n); }
      abort() {}
    }
    class MediaSource { constructor() { this.sourceBuffers = []; this.duration = 3000; this.readyState = "open"; } addSourceBuffer() { const b = new SourceBuffer(); this.sourceBuffers.push(b); return b; } endOfStream() {} }
    const p = fakePage({}, { MediaSource, SourceBuffer });
    const port = { postMessage: () => {} };
    for (const fn of [...p.listeners.message]) fn({ source: p.win, data: { vc: "port" }, ports: [port], stopImmediatePropagation: () => {} });
    port.onmessage({ data: { record: true } });
    const film = new p.win.MediaSource(), advert = new p.win.MediaSource();
    advert.duration = 20;
    const sb = film.addSourceBuffer("video/mp4"), other = advert.addSourceBuffer("video/mp4");
    const heard = [];
    sb.addEventListener("updateend", () => heard.push("end"));
    port.onmessage({ data: { drop: 4, length: 3000 } });
    check("the store of the film is emptied, that of an advert is not", sb.log.join() === "remove 0-4" && other.log.length === 0, sb.log);
    sb.appendBuffer(new Uint8Array(3));
    check("what the player feeds meanwhile waits", sb.log.length === 1);
    sb.done();
    check("it comes after that, and the player heard nothing of it", sb.log.join() === "remove 0-4,append 3" && heard.length === 0, [sb.log, heard]);
    sb.done();
    check("its own updates it hears", heard.length === 1, heard);
    port.onmessage({ data: { drop: 5, length: 3000 } });
    sb.remove(0, 2);
    const busy = sb.log.slice(2).join();
    sb.done();
    check("what the player removes meanwhile waits too", busy === "remove 0-5" && sb.log.slice(2).join() === "remove 0-5,remove 0-2", sb.log);
    sb.done();
    sb.log.length = 2;
    sb.updating = true;
    port.onmessage({ data: { drop: 9, length: 3000 } });
    check("a store that is busy is left alone", sb.log.length === 2, sb.log);
  }

  // --- ahead.js: how a recording gets through a film ---
  {
    const ctx = vm.createContext({});
    vm.runInContext(read("ahead.js"), ctx, { filename: "ahead.js" });
    // A player that loads 30 seconds ahead of the picture, 4 at a time.
    const play = (o) => {
      const opts = { length: 600, at: 0, height: () => 1080, seek: (v, to) => to, broken: () => false, goal: 30, load: 0, ...o };
      const ahead = ctx.vcAhead.make(opts.known, opts.limit);
      const have = new Set(), v = { at: opts.at, length: opts.length, height: 0, paused: false, seeking: false, raw: opts.raw === true };
      const ranges = () => { const out = []; for (const n of [...have].sort((a, b) => a - b)) { const l = out[out.length - 1]; if (l && l[1] === n * 4) l[1] += 4; else out.push([n * 4, n * 4 + 4]); } return out; };
      const jumps = [], dropped = [];
      let now = 0, fast = 0, free = 0, idle = 0, stops = 0;
      for (; now < 200000 && !(ahead.whole(v.length) && ahead.loaded(v.length) >= v.length - 1 && now > 1000); now += 250) {
        let n = Math.floor(v.at / 4);
        while (have.has(n)) n++;
        if (n * 4 < v.length && n * 4 - v.at < opts.goal && !opts.broken(n, have) && now >= free) { have.add(n); free = now + opts.load; } else if (now >= free) idle++;
        const end = ranges().find((r) => r[0] <= v.at && r[1] > v.at);
        if (end) v.at = Math.min(end[1], v.at + (fast ? 1 : 0.25));
        if (jumps.length === 0) idle = 0;
        else if (end && end[1] - v.at < 0.1 && end[1] < v.length) stops++;
        v.height = opts.height(v.at, dropped.length);
        const act = ahead.next(now, { ...v, ranges: ranges() }, opts.late ? opts.late(now) : 0);
        if (act && "to" in act) {
          const inside = ranges().some((r) => r[0] <= act.to && r[1] >= act.to);
          jumps.push({ now, to: act.to, inside });
          v.at = opts.seek(v, act.to);
        }
        if (act && act.play) fast++;
        if (act && act.drop) { dropped.push(act.drop); for (const k of [...have]) if (k * 4 < act.drop) have.delete(k); }
      }
      return { seconds: now / 1000, jumps, dropped, all: have.size === Math.ceil(v.length / 4), fast, idle, stops, whole: ahead.whole(v.length) };
    };
    const film = play();
    check("a film of 10 minutes is there in a fraction of the time, whole", film.all && film.whole && film.seconds < 60 && film.jumps.length > 5, film);
    check("the picture never goes behind what is loaded", film.jumps.every((j) => j.inside), film.jumps);
    check("the first seconds play as they are: time to choose the quality", film.jumps[0].now >= 8000, film.jumps[0]);
    const slow = play({ load: 2500, length: 240 });
    check("a slow site: the picture does not stop, and the player never waits", slow.all && slow.jumps.length > 5 && slow.stops === 0 && slow.idle === 0, [slow.seconds, slow.stops, slow.idle, slow.all]);
    const near = play({ load: 1000, goal: 10 });
    check("the same with a player that loads only 10 seconds ahead", near.all && near.stops === 0 && near.idle === 0, [near.seconds, near.stops, near.idle, near.all]);
    const middle = play({ at: 300 });
    check("a player that goes on in the middle is sent back to the start", middle.all && middle.jumps[0].to === 0, middle.jumps[0]);
    const better = play({ height: (at, n) => (n || at >= 4 ? 1080 : 360) });
    check("what came in a small picture is loaded again in the better one", better.all && better.dropped.length === 1 && better.dropped[0] >= 3.5 && better.dropped[0] <= 4 && better.jumps[0].to === 0, better.dropped);
    const worse = play({ height: (at) => (at < 100 ? 1080 : 720) });
    check("a worse picture later on changes nothing", worse.all && worse.dropped.length === 0, worse.dropped);
    const stubborn = play({ length: 120, seek: (v) => v.at });
    check("a page that takes the picture back: the film plays faster instead", stubborn.fast > 0 && stubborn.jumps.length <= 4 && stubborn.all, stubborn);
    const lacking = play({ broken: (n, have) => n === 0 && have.size > 0, at: 40 });
    check("a part that never comes is given up after a while, the rest is loaded", lacking.whole && lacking.seconds > 20 && lacking.seconds < 120, lacking.seconds);
    const behind = play({ late: (now) => (now < 60000 ? 1e9 : 0) });
    check("nothing goes ahead while the disk is behind", behind.jumps.length > 0 && behind.jumps[0].now >= 60000 && behind.all, behind.jumps[0]);
    const raw = play({ at: 40, raw: true, height: (at) => (at < 60 ? 360 : 1080) });
    check("pieces without times are never loaded twice or in another order", raw.dropped.length === 0 && raw.jumps.every((j) => j.to > 40), raw);
    // The page was loaded anew in the middle: back to the place, not before
    // the good picture is there, and nothing is loaded that is there already.
    const known = [{ length: 600, height: 1080, loaded: [[0, 300]] }];
    const gone = play({ known });
    check("after the page was loaded anew it goes on at its place", gone.whole && gone.jumps[0].to > 285 && gone.jumps[0].to < 300 && gone.jumps[0].now >= 8000, gone.jumps[0]);
    let turn = 0;
    const small = play({ known, height: () => (++turn < 80 ? 360 : 1080) });
    check("it waits for the good picture first, and drops nothing", small.whole && small.jumps[0].now >= 20000 && small.dropped.length === 0, small.jumps[0]);
    const never = play({ known, height: () => 360 });
    check("but not for ever", never.whole && never.jumps[0].now >= 30000 && never.jumps[0].now < 45000, never.jumps[0]);
    const three = play({ limit: 3 });
    check("not faster than the user wants it", three.all && three.seconds > 600 / 3 - 15 && three.seconds < 600 / 3 + 40, three.seconds);
    const twice = play({ limit: 3, known });
    check("the same after the page was loaded anew", twice.whole && twice.seconds > 85 && twice.seconds < 140 && twice.jumps[0].to > 285, [twice.seconds, twice.jumps[0]]);
    const seen = ctx.vcAhead.make();
    seen.saw(600, [[0, 40]]); seen.saw(600, [[100, 130]]); seen.saw(30, [[0, 30]]); seen.saw(Infinity, [[0, 9]]);
    check("what plays as it is is noted too", seen.loaded(600) === 70 && !seen.whole(600) && seen.memory().length === 1 && JSON.stringify(seen.memory()[0].loaded) === "[[0,40],[100,130]]", seen.memory());
    check("a memory goes on where it was", ctx.vcAhead.make(seen.memory()).loaded(600) === 70 && ctx.vcAhead.make(seen.memory()).returns(600) && !seen.returns(600));

    // pace: slower when it does not keep up, faster when all is well.
    const runs = (limit, v, seconds) => { const p = ctx.vcAhead.pace(limit); let r = 0; for (let t = 1000; t <= seconds * 1000; t += 250) r = p(t, { src: "a", height: 720, ready: 60, left: 999, ...(typeof v === "function" ? v(t) : v) }); return r; };
    check("it begins as before", runs(0, {}, 2) === 4 && runs(2, {}, 2) === 2 && runs(1, {}, 60) === 1);
    check("faster when all goes well, up to the limit", runs(0, {}, 200) === 16 && runs(6, {}, 200) === 6);
    check("slower when the player does not keep up", runs(0, { ready: 0.2 }, 30) === 1);
    check("the end of a video is no want of parts", runs(4, { ready: 0.3, left: 0.3 }, 5) === 4);
    const worsePicture = runs(0, (t) => ({ height: t < 40000 ? 1080 : 720 }), 200);
    check("a worse picture: slower, and it stays so", worsePicture < 8 && worsePicture > 1, worsePicture);

    // care: what nobody is there for.
    const cares = (before, back, v, seconds) => { const c = ctx.vcAhead.care(before, back), out = []; for (let t = 1000; t <= seconds * 1000; t += 1000) { const act = c(t, { fed: 1, paused: false, ended: false, failed: false, ready: 0, whole: false, other: false, touched: 0, ...v(t / 1000, out) }); if (act) out.push(act + "@" + Math.round(t / 1000)); } return out.join(" "); };
    check("a player that hangs gets its page loaded anew, once", cares(0, false, () => ({}), 400) === "reload@92", cares(0, false, () => ({}), 400));
    check("a slow one does not", cares(0, false, (t) => ({ fed: Math.floor(t / 80) }), 400) === "");
    check("nor one that still has something to play", cares(0, false, () => ({ ready: 5 }), 400) === "");
    check("nor one that is done, or that the user has paused", cares(0, false, () => ({ whole: true }), 400) === "" && cares(0, false, () => ({ ended: true }), 400) === "" && cares(0, false, (t) => ({ ready: 9, paused: t > 10, touched: 9500 }), 400) === "");
    check("one that says it cannot go on, sooner", cares(0, false, () => ({ failed: true, ready: 9 }), 400) === "reload@17", cares(0, false, () => ({ failed: true, ready: 9 }), 400));
    check("in vain before: it waits longer", cares(1, true, () => ({}), 400) === "reload@182", cares(1, true, () => ({}), 400));
    const asks = cares(0, false, (t, out) => ({ ready: 9, paused: t > 10 && !out.some((o) => /click/.test(o)) }), 400);
    check("paused by the site: play, then what a user would click", asks === "play@56 click@61", asks);
    check("not during an advert", cares(0, false, (t) => ({ ready: 9, paused: t > 10, other: t < 100 }), 130) === "", cares(0, false, (t) => ({ ready: 9, paused: t > 10, other: t < 100 }), 130));
    check("the first start is the user's, after a new page it is not", cares(0, false, () => ({ ready: 9, paused: true }), 400) === "" && /^play@6 click@11/.test(cares(0, true, () => ({ ready: 9, paused: true }), 60)), cares(0, true, () => ({ ready: 9, paused: true }), 60));
    check("it does not go on for ever", cares(0, true, () => ({ ready: 9, paused: true }), 4000).split(" ").length === 6);

    const say = (v) => ctx.vcAhead.make().next(0, { at: 1, height: 1080, paused: false, seeking: false, ranges: [[0, 10]], ...v }, 0);
    check("a live stream is left alone, an advert plays faster", say({ length: Infinity }) === null && say({ length: NaN }) === null && say({ length: 30 }).play === true);
  }

  // --- recorder.js: from the page to the helper ---
  {
    const run = async (answers) => {
      const sent = [], reloads = [];
      const states = {};
      let onConnect = null;
      let nativeMessage = null;
      let nativeGone = null;
      const native = { postMessage: (m) => { sent.push(m); const r = (answers && answers(m)) || { ok: true }; setTimeout(() => nativeMessage(r), 0); }, disconnect: () => { native.closed = true; },
        onMessage: { addListener: (fn) => { nativeMessage = fn; } }, onDisconnect: { addListener: (fn) => { nativeGone = fn; } } };
      const api = { runtime: { id: "me", connectNative: (name) => { native.name = name; return native; }, onConnect: { addListener: (fn) => { onConnect = fn; } } },
        tabs: { get: async () => ({ url: at.url }), reload: async (id) => { reloads.push(id); } },
        storage: { session: { set: async (o) => { Object.assign(states, o); } } } };
      const at = { url: "https://site.example/watch" };
      const ctx = vm.createContext({ URL, console, chrome: api, setTimeout: (fn, ms) => setTimeout(fn, ms / 100), clearTimeout });
      vm.runInContext(read("common.js"), ctx);
      vm.runInContext(read("recorder.js"), ctx);
      const tab = { id: 7, url: "https://site.example/watch", title: "Film" };
      const connect = (frameId) => {
        let say = null;
        const port = { name: "vc-record", sender: { id: "me", tab, frameId }, out: [], postMessage: (m) => port.out.push(m), disconnect: () => { port.closed = true; }, onMessage: { addListener: (fn) => { say = fn; } } };
        onConnect(port);
        return { port, say: (m) => say(m) };
      };
      return { rec: ctx.vcRecorder, sent, reloads, at, states, native, tab, connect, gone: () => nativeGone() };
    };
    const a = await run();
    const reply = await a.rec.start(a.tab, {});
    check("a recording begins with its page", reply.ok && a.sent[0].type === "record" && a.sent[0].url === a.tab.url && a.sent[0].fileName === "Film" && a.rec.has(7), a.sent);
    check("one at a time for a tab", (await a.rec.start(a.tab, {})).code === "running");
    a.rec.newPage(7, "r1");
    a.rec.newPage(7, "r1"); // the same page, led on
    a.rec.newPage(7, "r2"); // loaded again before anything came
    const f1 = a.connect(0), f2 = a.connect(3);
    f1.say({ what: "track", source: 1, track: 1, mime: "video/mp4" });
    f2.say({ what: "track", source: 1, track: 1, mime: "video/mp4" });
    f1.say({ what: "data", source: 1, track: 1, data: "AAAA", cut: "yes", offset: "x", wait: true });
    f1.say({ what: "data", source: -1, track: 1, data: "AAAA" });
    f1.say({ what: "data", source: 1, track: 1, data: { evil: 1 } });
    f1.say("rubbish");
    await settle();
    check("players of different frames stay apart", a.sent[1].source === 1 && a.sent[2].source === 2, a.sent);
    const data = a.sent.filter((m) => m.type === "record-data");
    check("only what the helper knows is passed on, checked", data[0].cut === false && data[0].offset === 0 && data.length === 2 && data[1].source === 3, data);
    check("a page that waits is told", f1.port.out.some((m) => m.taken === true));
    check("the page hears how much is written", f1.port.out.length === 2 && f1.port.out.every((m) => m.wrote === 3), f1.port.out);
    a.rec.newPage(7, "r3");
    await settle();
    check("another page ends it and keeps what is there", a.sent.some((m) => m.type === "record-end") && !a.rec.has(7) && a.states["rec:7"].state === "done" && a.native.closed, a.states);

    const b = await run();
    await b.rec.start(b.tab, {});
    const f = b.connect(0);
    f.say({ what: "end", source: 1, seconds: 3000 });
    await settle(120);
    check("an end before anything came ends nothing", b.rec.has(7));
    f.say({ what: "data", source: 1, track: 1, data: "AAAA", length: 20 });
    f.say({ what: "end", source: 1, seconds: 20 });
    await settle(100);
    check("the length of the video goes along", b.sent.at(-1).type === "record-data" && b.sent.at(-1).length === 20, b.sent.at(-1));
    const film = b.connect(1), preview = b.connect(2);
    film.say({ what: "time", at: 5, of: 3000 });
    preview.say({ what: "time", at: 9, of: 30 });
    f.say({ what: "data", source: 1, track: 1, data: "AAAA" });
    check("after a short one (an ad) it goes on", b.rec.has(7));
    f.say({ what: "data", source: 2, track: 1, data: "AAAA" });
    f.say({ what: "end", source: 2, seconds: 3000 });
    await settle(120);
    check("after the film it ends by itself", !b.rec.has(7) && b.states["rec:7"].state === "done", b.states);
    check("shown was the film, not a preview in another frame", b.states["rec:7"].at === 5 && b.states["rec:7"].of === 3000, b.states["rec:7"]);

    const c = await run();
    await c.rec.start(c.tab, {});
    const g = c.connect(0);
    g.say({ what: "data", source: 1, track: 1, data: "AAAA" });
    g.say({ what: "locked" });
    await settle();
    check("copy protection: thrown away, and said", c.sent.at(-1).type === "record-cancel" && !c.rec.has(7) && c.states["rec:7"].code === "locked", c.sent.at(-1));

    // The page is loaded anew in the middle.
    const films = [{ length: 3000, height: 720, loaded: [[0, 1200], ["x", 1], 7] }, { length: "x" }];
    const go = async (more) => {
      const r = await run((m) => ({ ok: true, ...(m.type === "record-end" && m.partial ? { recording: "ab" } : {}) }));
      await r.rec.start(r.tab, more || {});
      r.rec.newPage(7, "r1", r.tab.url);
      r.frame = r.connect(0);
      r.frame.say({ what: "track", source: 1, track: 1, mime: "video/mp4" });
      r.frame.say({ what: "data", source: 1, track: 1, data: "AAAA" });
      r.frame.say({ what: "time", at: 1200, of: 3000, films });
      await settle();
      return r;
    };
    const d = await go({ limit: 3 });
    d.rec.newPage(7, "r2", d.tab.url + "#t=1");
    const told = d.rec.about(7);
    check("the same page anew: the recording goes on, and the page hears where", d.rec.has(7) && d.states["rec:7"].state === "again" && told.record && told.fast && told.limit === 3 && JSON.stringify(told.films) === '[{"length":3000,"height":720,"loaded":[[0,1200],[0,1]]}]', [told, d.states]);
    d.connect(0).say({ what: "data", source: 1, track: 1, data: "AAAA" });
    await settle();
    check("the new player is another one for the program", d.sent.at(-1).source === 2, d.sent.at(-1));
    d.rec.newPage(7, "r3", "https://site.example/next");
    await settle();
    check("another page ends it: a part is there, the rest can follow", !d.rec.has(7) && d.sent.at(-1).partial === true && d.states["rec:7"].state === "done" && d.states["rec:7"].recording === "ab" && d.states["rec:7"].films.length === 1 && d.states["rec:7"].page === d.tab.url, d.states);
    const e = await go({ limit: 1, earlier: d.states["rec:7"] });
    check("the rest: which recording, and what is there", e.sent[0].continue === "ab" && e.rec.about(7).fast === false && e.states["rec:7"].at === 1200, e.sent[0]);
    e.frame.say({ what: "time", at: 2998, of: 3000, films });
    await e.rec.stop(7);
    check("whole now: nothing to go on with", e.sent.at(-1).partial === false && !e.states["rec:7"].recording, e.states);
    const h = await go();
    h.at.url = "https://site.example/watch?film=2"; // the site changed it while the film plays
    h.frame.say({ what: "time", at: 1200, of: 3000, films });
    await settle();
    h.rec.newPage(7, "r2", h.at.url);
    check("an address the site changed is the same page", h.rec.has(7));
    for (let i = 0; i < 4; i++) h.connect(0).say({ what: "hangs" });
    check("a player that hangs: loaded anew", h.reloads.length === 4 && h.rec.has(7) && h.rec.about(7).reloads === 4, h.reloads);
    h.connect(0).say({ what: "hangs" });
    await settle();
    check("but not for ever: what is there is kept", h.reloads.length === 4 && !h.rec.has(7) && h.states["rec:7"].recording === "ab", h.states);
    const line = await go();
    line.rec.newPage(7, "r2", line.tab.url);
    await settle(600);
    check("no page comes back (the line is gone): tried again", line.reloads.length === 1 && line.rec.has(7), line.reloads);
    line.rec.newPage(7, "r3", line.tab.url);
    line.connect(0);
    await settle(1000);
    check("not when it is there", line.reloads.length === 1 && line.rec.has(7), line.reloads);
    await line.rec.stop(7);
    const files = await go();
    files.connect(0).say({ what: "track", source: 1, track: 1, mime: "video/mp4", file: true });
    files.rec.newPage(7, "r2", files.tab.url);
    await settle();
    check("a film in one file cannot go on in the middle", !files.rec.has(7) && files.sent.at(-1).partial === false);

    const old = await run(() => ({ ok: false, code: "bad-message" }));
    check("an older VideoCatcher: said as such", (await old.rec.start(old.tab, {})).code === "old-app" && !old.rec.has(7));
    const full = await run((m) => (m.type === "record-data" ? { ok: false, code: "disk", error: "full" } : { ok: true }));
    await full.rec.start(full.tab, {});
    full.connect(0).say({ what: "data", source: 1, track: 1, data: "AAAA" });
    await settle();
    check("a full disk: what is there is kept", full.sent.at(-1).type === "record-end" && !full.rec.has(7), full.sent);
    check("other pages cannot join in", (() => { const x = full.connect(0); return x.port.closed === true; })());
  }

  if (failures > 0) {
    console.log(failures + " check(s) failed");
    process.exit(1);
  }
})();
