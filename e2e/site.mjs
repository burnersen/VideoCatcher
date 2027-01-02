// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The test site: one page per way a site hands out (or hides) its video.
// Two servers, so a page and an embedded player are on different sites:
// http://127.0.0.1:PORT and http://localhost:PORT2.
import http from "node:http";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";

const types = { ".mp4": "video/mp4", ".m4s": "video/iso.segment", ".ts": "video/mp2t", ".m3u8": "application/vnd.apple.mpegurl", ".mpd": "application/dash+xml" };

// A small player, enough to play HLS with fMP4 parts through MediaSource.
// It runs in the page like the player of any site.
const playerJS = `
"use strict";
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
const append = (sb, data) => new Promise((ok, bad) => { sb.addEventListener("updateend", ok, { once: true }); sb.addEventListener("error", bad, { once: true }); sb.appendBuffer(data); });
const fullType = 'video/mp4; codecs="avc1.64001e,mp4a.40.2"';
function openMedia(video) {
  const ms = new MediaSource();
  video.src = URL.createObjectURL(ms);
  return new Promise((ok) => ms.addEventListener("sourceopen", () => ok(ms), { once: true }));
}
// feed appends parts, a few seconds ahead of the picture like real players do.
async function feed(video, sb, parts, load, ahead) {
  for (const p of parts) {
    while (video.buffered.length && video.buffered.end(video.buffered.length - 1) - video.currentTime > (ahead || 60)) await wait(100);
    await append(sb, await load(p));
  }
}
function parse(text, base) {
  const lines = text.split("\\n").map((l) => l.trim());
  const map = /#EXT-X-MAP:URI="([^"]+)"/.exec(text);
  return { map: map && new URL(map[1], base).href, parts: lines.filter((l) => l && !l.startsWith("#")).map((l) => new URL(l, base).href) };
}
const bytes = async (u, o) => { const r = await fetch(u, o); if (!r.ok) throw new Error(u + " " + r.status); return r.arrayBuffer(); };
async function playHLS(video, url, getText, load) {
  getText = getText || (async (u) => (await fetch(u)).text());
  load = load || bytes;
  let text = await getText(url);
  let base = new URL(url, location.href).href;
  if (/STREAM-INF/.test(text)) { base = parse(text, base).parts[0]; text = await getText(base); }
  const { map, parts } = parse(text, base);
  const ms = await openMedia(video);
  const sb = ms.addSourceBuffer(fullType);
  if (map) await append(sb, await load(map));
  await feed(video, sb, parts, load);
  ms.endOfStream();
}
// follow plays a long film like hls.js: it loads the part the picture needs
// next, waits when enough is there, says "end" after the last one, and
// loads what is missing when the picture goes back.
async function follow(video, { count, ahead, from, quality, slow, stop }) {
  const load = async (n) => new Uint8Array(await bytes("/x/q/" + n)).map((b) => b ^ 0x5a).buffer;
  const ms = await openMedia(video);
  // A slow site: the player knows the length long before it has a part.
  const late = () => (slow ? bytes("/late/" + slow) : null);
  if (slow) { ms.duration = count * 4; await bytes("/late/2500"); }
  const sb = ms.addSourceBuffer(fullType); ms.duration = count * 4;
  const have = new Set(); let now = "", over = false;
  if (from) video.currentTime = from;
  for (;;) {
    if (quality() !== now) {
      if (now) { await new Promise((ok) => { sb.addEventListener("updateend", ok, { once: true }); sb.remove(0, Infinity); }); have.clear(); }
      now = quality(); await append(sb, await load(now + "/99"));
    }
    const at = video.currentTime; let i = Math.floor(at / 4 + 0.01);
    while (have.has(i)) i++;
    if (i >= count) { if (!over) { over = true; ms.endOfStream(); } if (have.size === count) return; }
    if (i >= count || i * 4 - at > ahead) {
      // Events as well: the timers of a tab in the background are slow.
      await new Promise((ok) => { setTimeout(ok, 50); for (const n of ["seeking", "timeupdate"]) video.addEventListener(n, ok, { once: true }); });
      continue;
    }
    if (stop && i >= stop) await new Promise(() => {}); // hangs
    await late();
    const part = await load(now + "/" + (i % 6));
    if (now !== quality()) continue;
    sb.timestampOffset = Math.floor(i / 6) * 24;
    await append(sb, part); have.add(i); over = false;
  }
}
const video = () => document.querySelector("video");
const go = (fn) => { fn().catch((e) => { document.title = "FAILED " + e; console.error(e); }); video() && video().play().catch(() => {}); };
`;

const page = (title, body) => `<!DOCTYPE html><html><head><meta charset="utf-8"><title>${title}</title><script src="/player.js"></script></head><body><h1>${title}</h1>${body}</body></html>`;
const player = (js) => `<video muted autoplay controls width="640" height="360"></video><script>${js}</script>`;
const xor = (buf) => Buffer.from(buf.map((b) => b ^ 0x5a));

// pack writes a script the way "p.a.c.k.e.d" tools do, which many embed
// hosts use to hide the address of their stream.
function pack(js) {
  const words = [...new Set(js.match(/\b\w+\b/g))];
  const p = js.replace(/\b\w+\b/g, (w) => words.indexOf(w).toString(36)).replace(/\\/g, "\\\\").replace(/'/g, "\\'");
  return `eval(function(p,a,c,k,e,d){e=function(c){return c.toString(36)};if(!''.replace(/^/,String)){while(c--){d[c.toString(a)]=k[c]||c.toString(a)}k=[function(e){return d[e]}];e=function(){return'\\\\w+'};c=1};while(c--){if(k[c]){p=p.replace(new RegExp('\\\\b'+e(c)+'\\\\b','g'),k[c])}}return p}('${p}',36,${words.length},'${words.join("|")}'.split('|'),0,{}))`;
}

// The cases. "send" says what the test sends: "best" (the first entry of the
// extension's list), "page" (the page itself, as pasted into the window),
// "record" (nothing was found, the player is recorded), "popup" (through the window of the extension: "says" is what the check has to say, "pick" the quality chosen there). "min" is how long
// the result has to be, "height" how high; "max" where it is longer than 40 seconds; "within" how many seconds it may take; "limit" how many times faster than the film a recording may go, "stopAt" the second at which it is stopped, to record the rest after that, "even" every picture is equally high; "first" the link that must come to
// the top of the list before it is sent (Firefox slows down the timers of tabs in the background).
export function cases(A, B) {
  const full = { min: 22, height: 360 };
  return [
    { name: "file", what: "a plain MP4 file", send: "best", ...full,
      html: () => `<video muted autoplay controls width="640" src="/m/movie.mp4"></video>` },
    { name: "file-disorder", what: "a file whose pictures lost their order", send: "best", ...full, order: true,
      html: () => `<video muted autoplay controls width="640" src="/m/disorder.mp4"></video>` },
    { name: "file-hidden", what: "a file behind an address and a type that say nothing", send: "best", ...full,
      html: () => `<video muted autoplay controls width="640" src="/raw/8841"></video>` },
    { name: "file-signed", what: "a file that wants the signed cookies of its CDN", send: "best", ...full,
      html: () => `<video muted autoplay controls width="640" src="/signed/movie.mp4"></video>` },
    { name: "file-redirect", what: "a link that leads to another one with a token", send: "best", ...full,
      html: () => `<video muted autoplay controls width="640" src="/go/movie.mp4"></video>` },
    { name: "hls", what: "HLS whose parts want the Referer", send: "best", ...full,
      html: () => player(`go(() => playHLS(video(), "/ref/fmp4/master.m3u8"));`) },
    { name: "hls-sound", what: "HLS with the sound in a list of its own", send: "best", sound: true, ...full,
      html: () => player(`fetch("/m/split/master.m3u8").then((r) => r.text()); go(() => playHLS(video(), "/m/fmp4/low/index.m3u8"));`) },
    { name: "hls-hidden", what: "HLS as plain text, parts called pictures", send: "best", ...full,
      html: () => player(`go(() => playHLS(video(), "/play?id=5"));`) },
    { name: "hls-as-video", what: "an HLS list that calls itself video/mp4", send: "best", ...full,
      html: () => player(`go(() => playHLS(video(), "/wrong-type/film"));`) },
    { name: "hls-once", what: "HLS whose lists open only once", send: "best", ...full,
      html: (id) => player(`go(() => playHLS(video(), "/once/${id}/master.m3u8"));`) },
    { name: "hls-json", what: "an HLS list wrapped into JSON", send: "best", ...full,
      html: () => player(`go(() => playHLS(video(), "/m/fmp4/master.m3u8", async (u) => u.endsWith("master.m3u8") ? (await (await fetch("/api/wrapped")).json()).data.manifest : (await fetch(u)).text()));`) },
    { name: "hls-worker", what: "a player that asks in a worker", send: "best", ...full,
      html: () => player(`
        const src = 'onmessage = async (e) => { const r = await fetch(e.data); const b = await r.arrayBuffer(); postMessage(b, [b]); }';
        const w = new Worker(URL.createObjectURL(new Blob([src], { type: "text/javascript" })));
        const ask = (u) => new Promise((ok) => { w.onmessage = (e) => ok(e.data); w.postMessage(new URL(u, location.href).href); });
        go(() => playHLS(video(), "/play?id=5", async (u) => new TextDecoder().decode(await ask(u)), ask));`) },
    { name: "hls-gap", what: "HLS with one part missing for good", send: "best", min: 18, height: 360, slow: true,
      html: () => player(`go(() => playHLS(video(), "/gap/master.m3u8", null, async (u) => { const r = await fetch(u); return r.ok ? r.arrayBuffer() : new ArrayBuffer(0); }).catch(() => {}));`) },
    { name: "sw", what: "a site whose service worker does the asking", send: "best", ...full,
      html: () => player(`
        go(async () => {
          await navigator.serviceWorker.register("/sw.js", { scope: "/" });
          await navigator.serviceWorker.ready;
          if (!navigator.serviceWorker.controller) await new Promise((ok) => navigator.serviceWorker.addEventListener("controllerchange", ok, { once: true }));
          await playHLS(video(), "/swonly/fmp4/master.m3u8");
        });`) },
    { name: "dash", what: "DASH", send: "best", sound: true, ...full,
      html: () => player(`fetch("/m/dash/manifest.mpd").then((r) => r.text()); video().src = "/m/small.mp4";`) },
    { name: "json-config", what: "a player that waits for a click, its links in JSON", send: "best", ...full,
      html: () => `<div id="p">Click to play</div><script>fetch("/api/config").then((r) => r.json()).then((c) => { window.cfg = c; });</script>` },
    { name: "script-config", what: "a player that waits for a click, its links in a script of the page", send: "best", ...full,
      html: () => `<div id="p">Click to play</div><script>window.playerSetup = {"sources":[{"file":"\\/ref\\/fmp4\\/master.m3u8","type":"hls"}],"image":"\\/x.jpg"};</script>` },
    { name: "closed-shadow", what: "a player inside a closed shadow tree", send: "best", ...full,
      html: () => `<x-player></x-player><script>customElements.define("x-player", class extends HTMLElement { connectedCallback() { const s = this.attachShadow({ mode: "closed" }); s.innerHTML = '<video muted autoplay width="640" height="360" src="/raw/8842"></video>'; } });</script>` },
    { name: "two-files", what: "picture and sound in two files, joined by the player", send: "best", sound: true, ...full,
      html: () => player(`go(async () => {
          const v = video(); const ms = await openMedia(v);
          const one = async (type, url) => {
            const sb = ms.addSourceBuffer(type); const step = 1 << 20;
            const size = Number((await fetch(url, { method: "HEAD" })).headers.get("content-length"));
            const parts = []; for (let i = 0; i < size; i += step) parts.push([i, Math.min(size, i + step) - 1]);
            await feed(v, sb, parts, ([a, b]) => bytes(url, { headers: { Range: "bytes=" + a + "-" + b } }));
          };
          await Promise.all([one('video/mp4; codecs="avc1.64001e"', "/part/v"), one('audio/mp4; codecs="mp4a.40.2"', "/part/a")]);
          ms.endOfStream();
        });`) },
    { name: "page-packed", what: "a pasted page: the link in a packed script inside an embedded player", send: "page", ...full,
      html: () => `<p>Film</p><iframe data-lazy="1" data-src="${B}/embed/77" width="640" height="360"></iframe>` },
    { name: "page-script", what: "a pasted page: the link in a script of the page", send: "page", ...full,
      html: () => `<div id="p"></div><script>window.playerSetup = {"sources":[{"file":"\\/ref\\/fmp4\\/master.m3u8","type":"hls"}],"image":"\\/x.jpg"};</script>` },
    { name: "page-title", what: "a pasted page of a host whose titles are file names, its player in a frame", send: "page", ...full,
      html: () => `<meta name="og:title" content="KV-1.mp4"><h1 title="KV-1.mp4">KV-1</h1><script>var info = {"fileName":"KV-1.mp4","size":"1 GB"};</script><iframe src="${B}/embed/77"></iframe>` },
    { name: "page-heavy", what: "a pasted page with megabytes of pictures written into it, the link behind them", send: "page", ...full,
      html: () => `<img src="data:image/png;base64,${Buffer.from(Array.from({ length: 1500000 }, (_, i) => (i * i * 31 + i * 7919) >> 5 & 255)).toString("base64")}">` +
        `<script>var seen = "${"//a".repeat(200000)}"; window.playerSetup = {"file":"\\/ref\\/fmp4\\/master.m3u8"};</script>` },
    // Windows programs do not agree on letters: the name must arrive whole,
    // also the letters no Western code page has.
    { name: "title-letters", what: "a title with umlauts and Japanese, sent by the extension", send: "best", ...full, title: "Übung größer 東京 Ж", file: /^Übung\.größer\.東京\.Ж(\.\d+)?\.mp4$/,
      html: () => `<video muted autoplay controls width="640" src="/m/movie.mp4?letters=1"></video>` },
    { name: "title-letters-page", what: "the same title, the page pasted: yt-dlp names the file", send: "page", ...full, title: "Käse aus Zürich 京都 Я", file: /^Käse\.aus\.Zürich\.京都\.Я\..*mp4$/,
      html: () => `<video muted autoplay controls width="640" src="/m/movie.mp4?letters=2"></video>` },
    { name: "page-files", what: "a pasted page: one film in two sizes, in an attribute", send: "page", ...full,
      html: () => `<div class="player" data-config="{&quot;mp4&quot;:{&quot;180p&quot;:&quot;/m/small.mp4?res=180p&quot;,&quot;360p&quot;:&quot;/m/movie.mp4?res=360p&quot;}}"></div>` },
    { name: "page-hidden", what: "a pasted page: a list without a name, handed to a player by a script", send: "page", ...full,
      html: () => player(`go(() => playHLS(video(), "/play?id=5"));`) },
    { name: "page-config", what: "a pasted page: the settings of the player come as JSON", send: "page", ...full,
      html: () => `<div id="p">Click to play</div><script>fetch("/api/config").then((r) => r.json()).then((c) => { window.cfg = c; });</script>` },
    { name: "page-pieces", what: "a pasted page: a script asks for the file in pieces", send: "page", ...full,
      html: () => player(`const piece = (a, b) => fetch("/m/movie.mp4?sig=1&bytestart=" + a + "&byteend=" + b);`) },
    { name: "page-check", what: "a pasted page behind a check that knows yt-dlp's Chrome, but not its Firefox", send: "page", ...full,
      html: () => player(`go(() => { video().src = "/m/movie.mp4?check=1"; });`) },
    { name: "record-scrambled", what: "parts only the player can read", send: "record", sound: true, min: 20, height: 360,
      html: () => player(`go(() => playHLS(video(), "/x/list", async (u) => atob(await (await fetch(u)).text()), async (u) => new Uint8Array(await bytes(u)).map((b) => b ^ 0x5a).buffer));`) },
    { name: "record-two", what: "picture and sound fed apart from a socket like source", send: "record", sound: true, min: 20, height: 360,
      html: () => player(`go(async () => {
          const v = video(); const ms = await openMedia(v);
          const sv = ms.addSourceBuffer('video/mp4; codecs="avc1.64001e"'), sa = ms.addSourceBuffer('audio/mp4; codecs="mp4a.40.2"');
          const list = async (n) => { const c = await (await fetch("/x/chunks/" + n)).json(); return c; };
          const load = async (u) => new Uint8Array(await bytes(u)).map((b) => b ^ 0x5a).buffer;
          await Promise.all([feed(v, sv, await list("v"), load), feed(v, sa, await list("a"), load)]);
          ms.endOfStream();
        });`) },
    { name: "record-blob", what: "a whole film the page unscrambles into memory", send: "record", ...full,
      html: () => player(`go(async () => { const b = new Uint8Array(await bytes("/x/whole")).map((x) => x ^ 0x5a); video().src = URL.createObjectURL(new Blob([b], { type: "video/mp4" })); await video().play(); });`) },
    { name: "record-quality", what: "a recording in which the player goes from a small picture to a better one", send: "record", sound: true, min: 23, height: 180,
      html: () => player(`go(async () => {
          const v = video(); const ms = await openMedia(v); const sb = ms.addSourceBuffer(fullType);
          const load = async (u) => new Uint8Array(await bytes(u)).map((b) => b ^ 0x5a).buffer;
          await feed(v, sb, ["low/99", "low/0", "low/1", "low/2", "high/99", "high/2", "high/3", "high/4", "high/5"].map((n) => "/x/q/" + n), load);
          ms.endOfStream();
        });`) },
    { name: "record-webm", what: "WebM in pieces that end anywhere", send: "record", sound: true, min: 23, height: 180,
      html: () => player(`go(async () => {
          const v = video(); const ms = await openMedia(v);
          const sv = ms.addSourceBuffer('video/webm; codecs="vp9"'), sa = ms.addSourceBuffer('audio/webm; codecs="opus"');
          const one = async (sb, n) => { const b = new Uint8Array(await bytes("/x/webm/" + n)).map((x) => x ^ 0x5a); for (let i = 0; i < b.length; i += 70001) await append(sb, b.slice(i, i + 70001)); };
          await Promise.all([one(sv, "v"), one(sa, "a")]);
          ms.endOfStream();
        });`) },
    // As players do it that show an advert in the place of the film: they let
    // go of the film, which has only begun, and feed it anew after the
    // advert, once from its start and once from where it was.
    { name: "record-advert", what: "a film that makes room for adverts and is fed anew", send: "record", sound: true, min: 94, max: 98, height: 360,
      html: () => player(`go(async () => {
          const v = video(), full = 96;
          const load = async (n) => new Uint8Array(await bytes("/x/q/high/" + n)).map((b) => b ^ 0x5a).buffer;
          const begin = async (from, to) => {
            const ms = await openMedia(v); const sb = ms.addSourceBuffer(fullType); ms.duration = full;
            await append(sb, await load(99));
            for (let i = from; i < to; i++) { sb.timestampOffset = Math.floor(i / 6) * 24; await append(sb, await load(i % 6)); }
            return ms;
          };
          const advert = async () => { v.removeAttribute("src"); v.load(); await wait(8000); };
          let ms = await begin(0, 8);
          ms.removeSourceBuffer(ms.sourceBuffers[0]); ms.endOfStream(); // the way of hls.js
          await advert();
          (await begin(0, 15)).endOfStream(); // and of others
          await advert();
          (await begin(14, 24)).endOfStream();
        });`) },
    // Long films, fast: "within" is what it may take on a busy computer (4
    // times as fast would take over 130 seconds with the start), and nothing
    // of the film may lack. This player keeps its own list of what it loaded
    // and does not see when the browser lets go of something.
    { name: "record-fast", what: "a film of 8 minutes whose player loads 30 seconds ahead", send: "record", sound: true, min: 479, max: 481, height: 360, within: 100,
      html: () => player(`go(() => follow(video(), { count: 120, ahead: 30, quality: () => "high" }));`) },
    { name: "record-resume", what: "the same, but the player goes on where the visitor stopped the last time", send: "record", sound: true, min: 479, max: 481, height: 360, within: 100,
      html: () => player(`go(() => follow(video(), { count: 120, ahead: 30, from: 300, quality: () => "high" }));`) },
    { name: "record-better", what: "the visitor chooses a better quality after some seconds", send: "record", sound: true, min: 479, max: 481, height: 360, within: 100,
      html: () => player(`let q = "low"; setTimeout(() => { q = "high"; }, 6000); go(() => follow(video(), { count: 120, ahead: 30, quality: () => q }));`) },
    { name: "record-back", what: "a page that takes every jump back: it plays 4 times as fast", send: "record", sound: true, min: 95, max: 97, height: 360,
      html: () => player(`let last = 0; const v = video(); v.addEventListener("timeupdate", () => { if (!v.seeking) last = v.currentTime; });
        v.addEventListener("seeking", () => { if (Math.abs(v.currentTime - last) > 1) v.currentTime = last; }); go(() => follow(v, { count: 24, ahead: 30, quality: () => "high" }));`) },
    { name: "record-slow", what: "a slow site: the player gives up when the picture stops for want of parts", send: "record", sound: true, min: 95, max: 97, height: 360,
      // Firefox says "waiting" after a jump too, with seconds of film still
      // loaded: only a picture with nothing after it has stopped for want of parts.
      html: () => player(`let stopped = false; const v = video(); v.dataset.waits = "";
        const left = () => { for (let i = 0; i < v.buffered.length; i++) if (v.buffered.start(i) <= v.currentTime + 0.1 && v.buffered.end(i) >= v.currentTime) return v.buffered.end(i) - v.currentTime; return 0; };
        v.addEventListener("waiting", () => { if (v.seeking || v.currentTime <= 9) return; v.dataset.waits += v.currentTime.toFixed(1) + "+" + left().toFixed(1) + " "; stopped = stopped || left() < 0.5; });
        go(() => follow(v, { count: 24, ahead: 30, quality: () => { if (stopped) throw new Error("no parts"); return "high"; }, slow: 1000 }));`) },
    // What happens in long recordings: the player hangs (at 48 s the first
    // time) and begins with a small picture after the page is loaded anew.
    { name: "record-hang", what: "a player that hangs in the middle: the page is loaded anew and the film goes on", send: "record", sound: true, min: 95, max: 97, height: 360, even: true,
      html: () => player(`const n = Number(sessionStorage.n || 0) + 1; sessionStorage.n = n; const began = Date.now();
        go(() => follow(video(), { count: 24, ahead: 30, stop: n === 2 ? 12 : 0, quality: () => (n > 2 && Date.now() - began < 4000 ? "low" : "high") }));`) },
    { name: "record-asks", what: "a site that asks whether anybody is still there", send: "record", sound: true, min: 95, max: 97, height: 360, limit: 4,
      html: () => player(`const v = video(); let there = false; const b = document.createElement("button"); b.textContent = "Weiter schauen"; b.onclick = () => { there = true; b.remove(); v.play(); };
        const ask = () => { if (v.currentTime > 25 && !there) { document.body.append(b); v.pause(); } }; v.addEventListener("timeupdate", ask); v.addEventListener("play", ask);
        go(() => follow(v, { count: 24, ahead: 30, quality: () => "high" }));`) },
    // Not too fast: after a pause of a busy computer a recording catches up
    // to its limit, and at 6 the whole film was there before it was stopped.
    { name: "record-rest", what: "a recording stopped in the middle, and the rest recorded after that", send: "record", sound: true, min: 95, max: 97, height: 360, stopAt: 30, limit: 3,
      html: () => player(`go(() => follow(video(), { count: 24, ahead: 12, quality: () => "high" }));`) },
    { name: "record-watch", what: "recorded as it plays, and the visitor loads the page anew in the middle", send: "record", sound: true, min: 95, max: 97, height: 360, limit: 1,
      html: () => player(`const n = Number(sessionStorage.n || 0) + 1; sessionStorage.n = n; if (n === 2) setTimeout(() => location.reload(), 15000);
        go(() => follow(video(), { count: 24, ahead: 60, quality: () => "high" }));`) },
    { name: "embed", what: "a player of another site in a frame, its stream wants that site as referer", send: "best", ...full,
      html: () => `<iframe src="${B}/embed/player" width="660" height="400" allow="autoplay"></iframe>` },
    { name: "frame-blob", what: "a player in a frame the page wrote itself", send: "best", ...full,
      html: () => `<script>const f = document.createElement("iframe"); f.width = 660; f.height = 400; f.allow = "autoplay";
        f.src = URL.createObjectURL(new Blob(['<script src="${A}/player.js"></' + 'script><video muted autoplay width="640" height="360"></video><script>go(() => playHLS(video(), "${A}/play?id=5"));</' + 'script>'], { type: "text/html" }));
        document.body.append(f);</script>` },
    { name: "token", what: "HLS that wants a header of the player with every request", send: "best", ...full,
      html: () => player(`const ask = (u) => fetch(u, { headers: { "X-Play-Token": "k7" } }); go(() => playHLS(video(), "/token/fmp4/master.m3u8", async (u) => (await ask(u)).text(), async (u) => (await ask(u)).arrayBuffer()));`) },
    { name: "bound", what: "HLS whose link is good only for the browser name and language the page was opened with, on a page that opens once", send: "best", ...full,
      html: (_, who) => player(`go(() => playHLS(video(), "/bound/${who}/fmp4/master.m3u8"));`) },
    { name: "bound-early", what: "the same, sent before the player loaded anything: the link is only in a script of the page", send: "best", ...full,
      html: (_, who) => `<button>Play</button><script>var setup = { sources: [{ file: "/bound/${who}/fmp4/master.m3u8?early" }] };</script>` },
    { name: "aes", what: "HLS locked with a key the list names", send: "best", sound: true, ...full,
      html: () => player(`fetch("/m/aes/index.m3u8").then((r) => r.text()); video().src = "/m/small.mp4";`) },
    { name: "pieces", what: "a file the player asks for in pieces named in the address", send: "best", ...full,
      html: () => player(`go(async () => {
          const v = video(); const ms = await openMedia(v); const sb = ms.addSourceBuffer('video/mp4; codecs="avc1.64001e"');
          const size = Number(await (await fetch("/pieces/size")).text());
          const parts = []; for (let i = 0; i < size; i += 400000) parts.push([i, Math.min(size, i + 400000) - 1]);
          await feed(v, sb, parts, ([a, b]) => bytes("/pieces/v.mp4?sig=1&bytestart=" + a + "&byteend=" + b)); ms.endOfStream();
        });`) },
    { name: "next-film", what: "a site that goes to the next film without loading a page", send: "best", first: /fmp4/, file: /Film.two/, ...full,
      html: () => player(`(async () => { fetch("/m/split/video/index.m3u8").then((r) => r.text()); await wait(1500);
          history.pushState({}, "", "/case/next-film?film=2"); document.title = "Film two"; await wait(500); await playHLS(video(), "/m/fmp4/master.m3u8"); })();`) },
    { name: "locked", what: "a copy protected film (EME): hands off", send: "none", locked: true,
      html: () => player(`go(async () => {
          const v = video(); const enc = (hex) => btoa(String.fromCharCode(...hex.match(/../g).map((x) => parseInt(x, 16)))).replace(/=+$/, "").replace(/\\+/g, "-").replace(/\\//g, "_");
          const access = await navigator.requestMediaKeySystemAccess("org.w3.clearkey", [{ initDataTypes: ["cenc", "keyids"], videoCapabilities: [{ contentType: 'video/mp4; codecs="avc1.64001e"' }] }]);
          const keys = await access.createMediaKeys(); await v.setMediaKeys(keys);
          v.addEventListener("encrypted", async () => { const s = keys.createSession(); s.addEventListener("message", (e) => s.update(new TextEncoder().encode(JSON.stringify({ keys: [{ kty: "oct", kid: enc("0123456789abcdef0123456789abcdef"), k: enc("00112233445566778899aabbccddeeff") }], type: "temporary" })))); await s.generateRequest("keyids", new TextEncoder().encode(JSON.stringify({ kids: [enc("0123456789abcdef0123456789abcdef")] }))); }, { once: true });
          const ms = await openMedia(v); const sb = ms.addSourceBuffer('video/mp4; codecs="avc1.64001e"');
          await append(sb, new Uint8Array(await bytes("/x/locked")).map((b) => b ^ 0x5a));
          ms.endOfStream();
        });`) },
    // Through the window of the extension: what it says about a video before
    // the click, and the quality chosen there.
    { name: "check-pick", what: "the check says yes, a smaller quality is chosen", send: "popup", says: "yes", qualities: [360, 180], pick: 180, min: 22, height: 180,
      html: () => player(`go(() => playHLS(video(), "/ref/fmp4/master.m3u8"));`) },
    { name: "check-no", what: "a file only the player gets: the check says no, and why", send: "popup", says: "no", why: "expired",
      html: (id) => player(`go(async () => { video().src = "/first/${id}/movie.mp4"; });`) },
    { name: "check-once", what: "links nobody opened: not touched before the click", send: "popup", says: "", untouched: /^GET \/once\/c_/, ...full,
      html: (id) => `<button>Play</button><script>var setup = { sources: [{ file: "/once/c_${id}/master.m3u8" }] };</script>` },
    { name: "next-link", what: "the best link of a video is dead, the next one of the same video is taken", send: "popup", says: "", qualities: [720, 360], links: 2, ...full,
      html: () => `<button>Play</button><script>var setup = { sources: [{ label: "720p", file: "/dead/film.mp4" }, { label: "360p", file: "/m/movie.mp4?q=360" }] };</script>` },
    { name: "live", what: "a live stream, stopped by the user", send: "best", live: true, min: 6, height: 360, sound: true,
      html: () => player(`fetch("/live/index.m3u8").then((r) => r.text()); video().src = "/m/small.mp4";`) },
  ].map((c) => ({ ...c, url: `${A}/case/${c.name}` }));
}

export async function startSite(media) {
  const used = new Set();
  const log = [];
  let A = "", B = "", list = [];
  let liveStart = 0;

  function sendFile(req, res, file, type, change) {
    if (!file.startsWith(media) || !fs.existsSync(file)) return void res.writeHead(404).end("no");
    let data = fs.readFileSync(file);
    if (change) data = change(data);
    const head = { "Content-Type": type || types[path.extname(file)] || "application/octet-stream", "Accept-Ranges": "bytes", "Access-Control-Allow-Origin": "*", "Cache-Control": "no-store" };
    const m = /^bytes=(\d+)-(\d*)$/.exec(req.headers.range || "");
    if (m) {
      const from = Number(m[1]), to = m[2] ? Math.min(Number(m[2]), data.length - 1) : data.length - 1;
      if (from >= data.length) return void res.writeHead(416, { "Content-Range": `bytes */${data.length}` }).end();
      res.writeHead(206, { ...head, "Content-Range": `bytes ${from}-${to}/${data.length}`, "Content-Length": to - from + 1 });
      return void res.end(req.method === "HEAD" ? undefined : data.subarray(from, to + 1));
    }
    res.writeHead(200, { ...head, "Content-Length": data.length });
    res.end(req.method === "HEAD" ? undefined : data);
  }
  const text = (res, type, body, code = 200, more = {}) => res.writeHead(code, { "Content-Type": type, "Access-Control-Allow-Origin": "*", ...more }).end(body);
  const who = (req) => crypto.createHash("sha256").update(`${req.headers["user-agent"]}|${req.headers["accept-language"]}`).digest("hex").slice(0, 16);
  const read = (p) => fs.readFileSync(path.join(media, p), "utf8");

  function handle(req, res) {
    const u = new URL(req.url, "http://x");
    const p = decodeURIComponent(u.pathname);
    log.push(`${req.method} ${req.url}`);
    let m;
    if ((m = /^\/late\/(\d+)$/.exec(p))) return void setTimeout(() => text(res, "text/plain", "now"), Math.min(5000, Number(m[1])));
    if (p === "/player.js") return text(res, "text/javascript", playerJS);
    if ((m = /^\/case\/([a-z-]+)$/.exec(p))) {
      const c = list.find((x) => x.name === m[1]);
      if (!c) return text(res, "text/plain", "no such case", 404);
      if (c.name === "page-check" && !/Firefox\//.test(req.headers["user-agent"])) return text(res, "text/html", "<title>Just a moment...</title>", 403, { "cf-mitigated": "challenge" });
      if (c.name.startsWith("bound") && used.has(p)) return text(res, "text/html", "<p>Come back tomorrow.</p>", 403);
      used.add(p);
      return text(res, "text/html; charset=utf-8", page(c.title || "Film " + c.name, c.html(Math.random().toString(36).slice(2), who(req))), 200,
        c.name === "file-signed" ? { "Set-Cookie": "CloudFront-Signature=abc123; Path=/; HttpOnly" } : {});
    }
    // Ten seconds for a film.
    if (p === "/slow/movie.mp4") {
      const data = fs.readFileSync(path.join(media, "movie.mp4")), step = Math.ceil(data.length / 10);
      res.writeHead(200, { "Content-Type": "video/mp4", "Content-Length": data.length });
      if (req.method === "HEAD") return void res.end();
      const next = (at) => { if (res.destroyed) return; if (at >= data.length) return void res.end(); res.write(data.subarray(at, at + step)); setTimeout(next, 1000, at + step); };
      return next(0);
    }
    if ((m = /^\/m\/(.+)$/.exec(p))) return sendFile(req, res, path.join(media, m[1]));
    if (/^\/raw\/\d+$/.test(p)) return sendFile(req, res, path.join(media, "movie.mp4"), "application/octet-stream");
    if (p === "/signed/movie.mp4") {
      if (!/CloudFront-Signature=abc123/.test(req.headers.cookie || "")) return text(res, "text/plain", "no signature", 403);
      return sendFile(req, res, path.join(media, "movie.mp4"));
    }
    // A file only a player in a browser gets; for all others it is gone.
    if ((m = /^\/first\/(\w+)\/movie\.mp4$/.exec(p))) {
      return req.headers["sec-fetch-dest"] !== "video" ? text(res, "text/plain", "gone", 404) : sendFile(req, res, path.join(media, "movie.mp4"));
    }
    if (p === "/go/movie.mp4") return void res.writeHead(302, { Location: "/m/movie.mp4?token=" + Math.random().toString(36).slice(2) }).end();
    // Everything below /ref wants a Referer of the page or the embedded player.
    if ((m = /^\/ref\/(.+)$/.exec(p))) {
      const r = req.headers.referer || "";
      if (!r.startsWith(A) && !r.startsWith(B)) return text(res, "text/plain", "no referer", 403);
      return sendFile(req, res, path.join(media, m[1]));
    }
    // HLS that does not say so: text, and parts that call themselves pictures.
    if (p === "/play") return text(res, "text/plain", read("fmp4/master.m3u8").replace(/^(high|low)\/index\.m3u8$/gm, "/play/$1"));
    if ((m = /^\/play\/(high|low)$/.exec(p))) return text(res, "text/plain", read(`fmp4/${m[1]}/index.m3u8`).replace(/init\.mp4/, `/pic/${m[1]}/init.jpg`).replace(/^(seg\d+)\.m4s$/gm, `/pic/${m[1]}/$1.jpg`));
    if ((m = /^\/pic\/(high|low)\/(\w+)\.jpg$/.exec(p))) return sendFile(req, res, path.join(media, "fmp4", m[1], m[2] === "init" ? "init.mp4" : m[2] + ".m4s"), "image/jpeg");
    if (p === "/wrong-type/film") return text(res, "video/mp4", read("fmp4/high/index.m3u8").replace(/init\.mp4/, "/m/fmp4/high/init.mp4").replace(/^(seg\d+\.m4s)$/gm, "/m/fmp4/high/$1"));
    // Lists that can be read once.
    if ((m = /^\/once\/(\w+)\/(.+\.m3u8)$/.exec(p))) {
      if (used.has(p)) return text(res, "text/plain", "used up", 403);
      used.add(p);
      return text(res, types[".m3u8"], read("fmp4/" + m[2]));
    }
    if ((m = /^\/once\/\w+\/(.+)$/.exec(p))) return sendFile(req, res, path.join(media, "fmp4", m[1]));
    if (p === "/api/wrapped") return text(res, "application/json", JSON.stringify({ ok: true, data: { title: "x", manifest: read("fmp4/master.m3u8").replace(/^(high|low)/gm, A + "/m/fmp4/$1") } }));
    if (p === "/api/config") return text(res, "application/json", JSON.stringify({ title: "Film", player: { sources: [{ label: "180p", file: "/m/small.mp4?q=180" }, { label: "360p", file: "/m/movie.mp4?q=360" }], preview: "/m/preview.mp4" } }));
    if ((m = /^\/gap\/(.+)$/.exec(p))) return p.endsWith("/seg2.m4s") ? text(res, "text/plain", "gone", 404) : sendFile(req, res, path.join(media, "fmp4", m[1]));
    if (p === "/sw.js") return text(res, "text/javascript", `self.addEventListener("install", () => self.skipWaiting()); self.addEventListener("activate", (e) => e.waitUntil(self.clients.claim()));
      self.addEventListener("fetch", (e) => { const u = new URL(e.request.url); if (u.pathname.startsWith("/swonly/")) e.respondWith(fetch(u.pathname.replace("/swonly/", "/m/"))); });`);
    if ((m = /^\/part\/([va])$/.exec(p))) return sendFile(req, res, path.join(media, m[1] === "v" ? "only-video.mp4" : "only-audio.mp4"), "application/octet-stream");
    // An embedded player on another site; its stream is in a packed script.
    if (p === "/embed/77") {
      if (!(req.headers.referer || "").startsWith(A)) return text(res, "text/html", "<p>Not allowed here.</p>", 403);
      return text(res, "text/html", page("Player", `<div id="vplayer"></div><script>${pack(`jwplay("vplayer").setup({sources:[{file:"${B}/ref/fmp4/master.m3u8"}],image:"${B}/a.jpg"});`)}</script>`));
    }
    if (p === "/embed/player") return text(res, "text/html", page("Player", player(`go(() => playHLS(video(), "/refb/fmp4/master.m3u8"));`)));
    if ((m = /^\/refb\/(.+)$/.exec(p))) return (req.headers.referer || "").startsWith(B) ? sendFile(req, res, path.join(media, m[1])) : text(res, "text/plain", "wrong referer", 403);
    if ((m = /^\/token\/(.+)$/.exec(p))) return req.headers["x-play-token"] === "k7" ? sendFile(req, res, path.join(media, m[1])) : text(res, "text/plain", "no token", 401);
    if ((m = /^\/bound\/(\w+)\/(.+)$/.exec(p))) return m[1] === who(req) ? sendFile(req, res, path.join(media, m[2])) : text(res, "text/plain", "made for someone else", 403);
    if (p === "/pieces/size") return text(res, "text/plain", String(fs.statSync(path.join(media, "only-video.mp4")).size));
    if (p === "/pieces/v.mp4") {
      const a = u.searchParams.get("bytestart"), b = u.searchParams.get("byteend");
      const data = fs.readFileSync(path.join(media, "only-video.mp4"));
      return a === null ? sendFile(req, res, path.join(media, "only-video.mp4")) : text(res, "video/mp4", data.subarray(Number(a), Number(b) + 1));
    }
    if ((m = /^\/x\/q\/(high|low)\/(\d+)$/.exec(p))) return sendFile(req, res, path.join(media, "fmp4", m[1], m[2] === "99" ? "init.mp4" : `seg${m[2]}.m4s`), "application/octet-stream", xor);
    if ((m = /^\/x\/webm\/([va])$/.exec(p))) return sendFile(req, res, path.join(media, "webm", m[1] + ".webm"), "application/octet-stream", xor);
    // Scrambled on the way, only the player of the site can read it.
    if (p === "/x/list") return text(res, "text/plain", Buffer.from(read("fmp4/high/index.m3u8").replace(/init\.mp4/, "/x/p/99").replace(/^seg(\d+)\.m4s$/gm, "/x/p/$1")).toString("base64"));
    if ((m = /^\/x\/p\/(\d+)$/.exec(p))) return sendFile(req, res, path.join(media, "fmp4/high", m[1] === "99" ? "init.mp4" : `seg${m[1]}.m4s`), "application/octet-stream", xor);
    if ((m = /^\/x\/chunks\/([va])$/.exec(p))) return text(res, "application/json", JSON.stringify(["init", 0, 1, 2, 3, 4, 5].map((n) => `/x/c/${m[1]}/${n}`)));
    if ((m = /^\/x\/c\/([va])\/(\w+)$/.exec(p))) return sendFile(req, res, path.join(media, "split", m[1] === "v" ? "video" : "audio", m[2] === "init" ? "init.mp4" : `seg${m[2]}.m4s`), "application/octet-stream", xor);
    if (p === "/x/whole") return sendFile(req, res, path.join(media, "movie.mp4"), "application/octet-stream", xor);
    if (p === "/x/locked") return sendFile(req, res, path.join(media, "locked.mp4"), "application/octet-stream", xor);
    // Live: a window of three parts that moves on, one part a second or so.
    if (p === "/live/index.m3u8") {
      liveStart = liveStart || Date.now();
      const n = Math.floor((Date.now() - liveStart) / 1500);
      const segs = [0, 1, 2].map((i) => `#EXTINF:4.0,\n${n + i}.ts${(n + i) % 6 === 5 ? "\n#EXT-X-DISCONTINUITY" : ""}`).join("\n");
      return text(res, types[".m3u8"], `#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:4\n#EXT-X-MEDIA-SEQUENCE:${n}\n${segs}\n`, 200, { "Cache-Control": "no-store" });
    }
    if ((m = /^\/live\/(\d+)\.ts$/.exec(p))) return sendFile(req, res, path.join(media, "ts/high", `seg${Number(m[1]) % 6}.ts`));
    text(res, "text/plain", "not here", 404);
  }
  const listen = (host) => new Promise((ok) => { const s = http.createServer((q, r) => { try { handle(q, r); } catch (e) { r.writeHead(500).end(String(e)); } }); s.listen(0, host, () => ok(s)); });
  const [sa, sb] = [await listen("127.0.0.1"), await listen("localhost")];
  A = `http://127.0.0.1:${sa.address().port}`;
  B = `http://localhost:${sb.address().port}`;
  list = cases(A, B);
  return { A, B, cases: list, log, close: () => { sa.closeAllConnections(); sb.closeAllConnections(); sa.close(); sb.close(); } };
}
