// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Checks of the extension without a browser: node extension/extension_check.js
// Loads the shipped src/common.js (not a copy) and checks what decides
// which requests are videos, the list of a tab, the cookie format, the
// messages to the helper, the manifests and the texts; and the two scripts
// that run in the pages (page.js, content.js) against a fake page.
"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");
const { execFileSync } = require("child_process");

const src = path.join(__dirname, "src");
let failures = 0;
function check(name, ok, detail) {
  console.log((ok ? "ok    " : "FAIL  ") + name + (ok || detail === undefined ? "" : "\n      " + JSON.stringify(detail)));
  if (!ok) failures++;
}

function load(api, fetch) {
  const context = vm.createContext({ URL, console, fetch, chrome: api || {} });
  for (const f of ["common.js", "quality.js"]) vm.runInContext(fs.readFileSync(path.join(src, f), "utf8"), context, { filename: f });
  context.vc.quality = context.vcQuality;
  return context.vc;
}

(async () => {
  const vc = load();
  const h = (pairs) => Object.entries(pairs).map(([name, value]) => ({ name, value }));

  // Which requests are videos.
  const cases = [
    ["https://cdn.x.net/hls/master.m3u8?token=1", "xmlhttprequest", {}, "hls"],
    ["https://cdn.x.net/v/manifest.mpd", "xmlhttprequest", {}, "dash"],
    ["https://cdn.x.net/v/movie.mp4", "media", { "Content-Length": "52428800" }, "video"],
    ["https://cdn.x.net/v/movie.mp4", "media", { "Content-Range": "bytes 0-1023/52428800", "Content-Length": "1024" }, "video"],
    ["https://cdn.x.net/v/movie.mp4", "media", {}, "video"],
    ["https://cdn.x.net/ads/preroll.mp4", "media", { "Content-Length": "300000" }, null],
    ["https://cdn.x.net/get?id=5", "xmlhttprequest", { "Content-Type": "application/vnd.apple.mpegurl" }, "hls"],
    ["https://cdn.x.net/get?id=6", "xmlhttprequest", { "Content-Type": "application/x-mpegURL; charset=utf-8" }, "hls"],
    ["https://cdn.x.net/get?id=7", "other", { "Content-Type": "application/dash+xml" }, "dash"],
    ["https://cdn.x.net/stream", "media", { "Content-Type": "video/webm" }, "video"],
    ["https://cdn.x.net/seg/1.ts", "xmlhttprequest", { "Content-Type": "video/mp2t" }, null],
    ["https://cdn.x.net/get?seg=1", "xmlhttprequest", { "Content-Type": "video/mp2t" }, null],
    ["https://cdn.x.net/chunk-stream0-00001.m4s", "xmlhttprequest", { "Content-Type": "video/iso.segment" }, null],
    ["https://cdn.x.net/thumb.jpg", "image", { "Content-Type": "image/jpeg" }, null],
    ["https://cdn.x.net/player.js", "script", {}, null],
    ["https://cdn.x.net/a.m3u8", "image", {}, null],
    ["https://cdn.x.net/subs/de.vtt", "xmlhttprequest", {}, null],
    ["blob:https://x.net/1234", "media", {}, null],
    ["data:video/mp4;base64,AAAA", "media", {}, null],
    ["not a link", "media", {}, null],
    ["https://x.net/page.html", "main_frame", { "Content-Type": "text/html" }, null],
    ["https://x.net/song.mp3", "media", { "Content-Length": "4000000" }, "audio"],
    // Streams that hide: named behind the "?", by other types, by the
    // file name of a download.
    ["https://x.net/get.php?file=a%2Fmaster.m3u8&t=1", "xmlhttprequest", { "Content-Type": "application/octet-stream" }, "hls"],
    ["https://x.net/proxy?url=https%3A%2F%2Fcdn.x.net%2Fa.mpd", "xmlhttprequest", {}, "dash"],
    ["https://x.net/stats?page=https%3A%2F%2Fcdn.x.net%2Fa.m3u8", "xmlhttprequest", { "Content-Type": "application/json" }, null],
    ["https://x.net/watch?next=a.m3u8", "sub_frame", { "Content-Type": "text/html; charset=utf-8" }, null],
    ["https://x.net/get?file=a.m3u8&seg=4", "xmlhttprequest", { "Content-Type": "video/mp2t" }, null],
    ["https://x.net/get?id=8", "xmlhttprequest", { "Content-Type": "application/mpegurl" }, "hls"],
    ["https://x.net/get?id=9", "xmlhttprequest", { "Content-Type": "video/vnd.mpeg.dash.mpd" }, "dash"],
    ["https://x.net/v/film.ism/Manifest", "xmlhttprequest", { "Content-Type": "text/xml" }, "ism"],
    ["https://x.net/get?id=10", "xmlhttprequest", { "Content-Type": "application/vnd.ms-sstr+xml" }, "ism"],
    ["https://x.net/radio/list.m3u", "xmlhttprequest", {}, "hls"],
    ["https://x.net/dl?id=3", "other", { "Content-Type": "application/octet-stream", "Content-Disposition": 'attachment; filename="My film.mp4"', "Content-Length": "90000000" }, "video"],
    ["https://x.net/dl?id=4", "other", { "Content-Type": "application/octet-stream", "Content-Disposition": "attachment; filename*=UTF-8''film.mkv" }, "video"],
    ["https://x.net/dl?id=5", "other", { "Content-Type": "application/octet-stream", "Content-Disposition": 'attachment; filename="setup.zip"' }, null],
    ["https://x.net/dl?id=6", "xmlhttprequest", { "Content-Type": "application/octet-stream", "Content-Disposition": 'attachment; filename="seg-4.ts"' }, null],
  ];
  for (const [url, type, headers, want] of cases) {
    const got = vc.classify(url, type, h(headers));
    check(`classify ${type} ${url} ${JSON.stringify(headers)} -> ${want}`, got === want, got);
  }

  // The list of a tab: newest first, each link once, a limit.
  let list = [];
  for (let i = 0; i < 50; i++) list = vc.addItem(list, { url: "https://x.net/" + (i % 45) + ".m3u8" });
  check("list keeps each link once", new Set(list.map((x) => x.url)).size === list.length);
  check("list has a limit", list.length === vc.maxItemsPerTab);
  check("newest first", list[0].url === "https://x.net/4.m3u8");

  // The best on top: a stream with all qualities, then streams nobody
  // looked into, single qualities, files, players. Files go first when the
  // list is full, so the segments of a stream cannot push it out.
  {
    let l = [];
    const put = (x) => { l = vc.addItem(l, { via: "net", ...x }); };
    put({ url: "https://x.net/embed/1", kind: "embed", via: "dom" });
    put({ url: "https://x.net/a.mp4", kind: "video" });
    put({ url: "https://x.net/q/720", kind: "hls", master: false, via: "sniff" });
    put({ url: "https://x.net/b.m3u8", kind: "hls" });
    put({ url: "https://x.net/master", kind: "hls", master: true, via: "sniff" });
    put({ url: "https://x.net/song.mp3", kind: "audio" });
    check("list order: best first", l.map((x) => x.url.split("/").pop()).join(" ") === "master b.m3u8 720 a.mp4 1 song.mp3", l.map((x) => x.url));
    for (let i = 0; i < 60; i++) put({ url: "https://x.net/seg" + i + ".mp4", kind: "video" });
    check("a full list keeps the streams", l.length === vc.maxItemsPerTab && l[0].url === "https://x.net/master" && l[2].url === "https://x.net/q/720");

    // One link seen twice: the answer itself counts more than the link, the
    // Referer of the real request stays.
    let m = vc.addItem([], { url: "https://x.net/get.mp4", kind: "video", via: "net", size: 5000000, referer: "https://player.net/e/1", frameUrl: "https://player.net", time: 1 });
    m = vc.addItem(m, { url: "https://x.net/get.mp4", kind: "hls", via: "sniff", master: true, duration: 0, size: 0, referer: "https://player.net/", frameUrl: "https://player.net/e/1", time: 2 });
    check("merge: the read answer decides the kind", m.length === 1 && m[0].kind === "hls" && m[0].master === true && m[0].via === "sniff", m);
    check("merge: the Referer of the request stays", m[0].referer === "https://player.net/e/1" && m[0].time === 2, m);
    m = vc.addItem(m, { url: "https://x.net/get.mp4", kind: "video", via: "dom", size: 0, referer: "https://other.net/", frameUrl: "", time: 3 });
    check("merge: the markup does not overrule", m[0].kind === "hls" && m[0].master === true && m[0].referer === "https://player.net/e/1", m);
  }

  // Videos out of links (quality.js): what is one film, its qualities, and
  // which one is on top.
  {
    const q = vc.quality;
    const x = (url, more) => ({ url, kind: /mp4/.test(url) ? "video" : "hls", via: "net", size: 0, time: 1, ...more });
    const short = (list) => list.map((v) => v.links.map((l) => l.url.split("/").pop()).join("+") + ":" + v.qualities.map((s) => s.lines).join(","));
    for (const [w, h, want] of [[1920, 1080, 1080], [1920, 800, 1080], [1280, 536, 720], [854, 480, 480], [640, 360, 360], [1080, 1920, 1080], [1440, 1080, 1080], [3840, 1600, 2160], [0, 534, 540], [0, 720, 720], [1000, 700, 720], [900, 640, 640]]) {
      check(`${w} x ${h} is ${want}p`, q.nameOf(w, h) === want, q.nameOf(w, h));
    }
    const master = "#EXTM3U\n#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"a\",URI=\"sound.m3u8\"\n#EXT-X-STREAM-INF:BANDWIDTH=6000000,AVERAGE-BANDWIDTH=5000000,RESOLUTION=1920x800\nhigh.m3u8\n#EXT-X-STREAM-INF:BANDWIDTH=900000,RESOLUTION=640x266\nlow.m3u8\n";
    const c = "https://c.net/a/";
    let v = q.videos([x(c + "high.m3u8", { via: "sniff", master: false, duration: 2530 }), x(c + "master.m3u8", { via: "sniff", master: true }), x(c + "low.m3u8", { via: "sniff", master: false, duration: 2530 })],
      [{ url: c + "master.m3u8", text: master }], {});
    check("a list of qualities and its parts are one video", short(v).join(" ") === "master.m3u8+high.m3u8+low.m3u8:1080,360", short(v));
    check("the size is worked out of rate and length", v[0].duration === 2530 && v[0].qualities[0].about === true && v[0].qualities[0].size === 5000 * 125 * 2530, v[0].qualities);
    let sent = q.choose(v[0], v[0].qualities[1], true);
    check("a chosen quality: its lines, and the way to it first", sent.link.url === c + "master.m3u8" && sent.height === 266 && sent.others.length === 2, sent);
    check("nothing chosen: no lines", q.choose(v[0], v[0].qualities[0], false).height === 0);
    check("the quality of the settings", q.wanted(v[0], "best").lines === 1080 && q.wanted(v[0], "720").lines === 360 && q.wanted(v[0], "360").lines === 360 && q.wanted(v[0], "audio").lines === 1080);

    // The same film as a stream and as a file: equally long. Two episodes,
    // two adverts and a film with its trailer are not one film.
    v = q.videos([x("https://a.net/s.m3u8", { duration: 5400, qualities: [{ w: 1920, h: 1080, rate: 4000 }] }), x("https://b.net/f.mp4", { duration: 5401, height: 720, width: 1280, size: 9e8 })], [], {});
    check("equally long: one video, two ways", short(v).join(" ") === "s.m3u8+f.mp4:1080,720" && v[0].qualities[1].size === 9e8 && v[0].qualities[1].link.url === "https://b.net/f.mp4", short(v));
    const apart = (name, a, b) => { const got = q.videos([a, b], [], {}); check(name + " stay two videos", got.length === 2, short(got)); };
    apart("two lengths", x("https://a.net/1.mp4", { duration: 2530, height: 720 }), x("https://a.net/2.mp4", { duration: 2541, height: 720 }));
    apart("two short adverts", x("https://a.net/1.mp4", { duration: 30 }), x("https://a.net/2.mp4", { duration: 30 }));
    apart("a film and the one before", x("https://a.net/1.mp4", { duration: 5400 }), x("https://b.net/2.mp4", { duration: 5400, page: "https://site.net/old" }));
    apart("players of two sites with short videos", x("https://a.net/1.mp4", { duration: 200, frameUrl: "https://p.net/1" }), x("https://b.net/2.mp4", { duration: 200, frameUrl: "https://q.net/1" }));
    apart("episodes 480 and 720", x("https://a.net/e.php?id=480&f=x.mp4", {}), x("https://a.net/e.php?id=720&f=x.mp4", {}));
    apart("episodes 144 and 240", x("https://a.net/show/episode-144.mp4", {}), x("https://a.net/show/episode-240.mp4", {}));
    apart("links that name a height but have two lengths", x("https://a.net/films/film_720.mp4", { duration: 100 }), x("https://a.net/films/film_360.mp4", { duration: 300 }));
    apart("two live streams", x("https://a.net/1.m3u8", { live: true, duration: 90 }), x("https://a.net/2.m3u8", { live: true, duration: 90 }));
    v = q.videos([x("https://a.net/films/film_360p.mp4", {}), x("https://a.net/films/film_1080p.mp4?t=2", {})], [], {});
    check("links that differ in the height only are one video", short(v).join(" ") === "film_1080p.mp4?t=2+film_360p.mp4:1080,360", short(v));
    v = q.videos([x("https://a.net/x1.mp4", { via: "named", height: 360, set: "s" }), x("https://a.net/x2.mp4", { via: "named", height: 1080, set: "s" })], [], {});
    check("a set of the page's data: the chosen quality has its own link", v.length === 1 && q.choose(v[0], q.wanted(v[0], "best"), false).link.url === "https://a.net/x2.mp4" && q.choose(v[0], q.wanted(v[0], "360"), false).link.url === "https://a.net/x1.mp4", short(v));

    // What plays goes before a trailer the page names in a better quality,
    // the film before its advert, a link that failed after all others.
    const film = x("https://a.net/film.m3u8", { duration: 5000, height: 720 });
    v = q.videos([x("https://a.net/ad.mp4", { duration: 20, height: 1080 }), x("https://a.net/trailer.mp4", { via: "named", height: 1080 }), film, x("https://p.net/e", { kind: "embed", via: "dom" }), x("https://a.net/old.mp4", { page: "https://site.net/1", height: 2160 })], [], {});
    check("the film is on top", v.map((g) => g.links[0].url.split("/").pop()).join(" ") === "film.m3u8 trailer.mp4 ad.mp4 e old.mp4", short(v));
    v = q.videos([film, x("https://b.net/copy.mp4", { duration: 5000, height: 480 })], [], { [film.url]: { state: "no", why: "gone" } });
    check("a way that does not work goes behind the others", v.length === 1 && v[0].links[0].url === "https://b.net/copy.mp4" && v[0].state === "", short(v));
    v = q.videos([x("https://a.net/v", { kind: "dash" })], [], { "https://a.net/v": { state: "yes", qualities: [{ height: 2160, width: 3840, rate: 9000 }, { height: 1080, width: 1920, size: 5 }], duration: 100 } });
    check("the check brings qualities and length", v[0].duration === 100 && v[0].qualities[0].lines === 2160 && v[0].qualities[0].size === 9000 * 125 * 100 && v[0].qualities[1].size === 5 && v[0].state === "yes", v[0]);
    const cut = q.videos([x("https://a.net/v.mp4", { tracks: "v" }), x("https://a.net/a.mp4", { tracks: "a", kind: "audio" })], [], {});
    check("the sound of a picture is no video of its own", cut.length === 1 && cut[0].links[0].hasSound === true, short(cut));

    // What is looked at without being asked: only what was opened before.
    const now = 1e12;
    const named = x("https://a.net/n.mp4", { via: "named", height: 1080 }), seen = x("https://a.net/s.mp4", { duration: 100 }), player = x("https://p.net/e", { kind: "embed", via: "dom" });
    const ask = (items, checks) => q.toCheck(q.videos(items, [], checks), checks, now, "best").map((u) => u.split("/").pop()).join(" ");
    check("a link nobody opened is not touched", ask([named], {}) === "" && ask([named, x("https://z.net/s.mp4", {})], { "https://z.net/s.mp4": { state: "yes", by: "link", again: true, at: now } }) === "");
    check("what was opened is", ask([named, seen, player], {}) === "s.mp4", ask([named, seen, player], {}));
    check("one that opened again speaks for its server", ask([named, seen], { [seen.url]: { state: "yes", by: "link", again: true, at: now } }) === "n.mp4");
    check("the list of the player speaks for nobody", ask([named, seen], { [seen.url]: { state: "yes", by: "list", again: true, at: now } }) === "");
    check("players only when nothing else is there", ask([player], {}) === "e");
    check("not again at once, but after a while", ask([seen], { [seen.url]: { state: "no", at: now - 1000 } }) === "" && ask([seen], { [seen.url]: { state: "maybe", at: now - 11 * 60000 } }) === "s.mp4");
    check("not more than a few", q.toCheck(q.videos([...Array(20)].map((_, i) => x("https://a.net/" + "abcdefghijklmnopqrst"[i] + ".mp4", {})), [], {}), {}, now, "best").length === 6);

    // What goes to VideoCatcher-v2: the other ways with their own headers, and
    // not more than it takes.
    const items = [film, x("https://b.net/copy.mp4", { duration: 5000, headers: { "X-T": "2" }, referer: "https://p.net/" }), x("memory://p.net/1", { via: "memory", kind: "hls", base: "https://p.net/", list: "#EXTM3U\n" + "x".repeat(100) }),
      x("memory://p.net/2", { via: "memory", kind: "hls", base: "https://p.net/", list: "#EXTM3U\n" + "x".repeat(3200000) })];
    const w = load({ storage: { session: { get: async () => ({ "tab:7": { items } }) } }, cookies: { getAll: async ({ url }) => (/b\.net/.test(url) ? [{ name: "cf_clearance", value: "1", domain: "b.net", path: "/" }] : []), getAllCookieStores: async () => [] } });
    const m = await w.messageFor({ id: 7, url: "https://site.net/w", title: "T" }, film, false, { height: 534, others: items.slice(1) });
    check("the message with height and other ways", m.height === 534 && m.others.length === 2 && m.others[0].url === "https://b.net/copy.mp4" && m.others[0].headers["X-T"] === "2" &&
      m.others[0].referer === "https://p.net/" && m.others[1].list.length > 100 && /cf_clearance/.test(m.cookies), m);
    const plain = await w.messageFor({ id: 7, url: "https://site.net/w", title: "T" }, film, false);
    check("without them the message is the old one", !("height" in plain) && !("others" in plain));
  }

  // The slider for the speed of a recording, and the tick it was before.
  check("the speed of a recording", vc.recordLimit({}) === 0 && vc.recordLimit({ recordFast: false }) === 1 && vc.recordLimit({ recordFast: false, recordLimit: 0 }) === 0 && vc.recordLimit({ recordLimit: 99 }) === 16 &&
    vc.recordLimit({ recordLimit: "x" }) === 0 && vc.limitAt(0) === 1 && vc.limitAt(100) === 0 && vc.limitAt(96) === 16);
  check("the slider comes back to its place", [1, 2.5, 4, 16, 0].every((l) => Math.abs(vc.limitAt(vc.placeOf(l)) - l) < 0.001));

  // Asking VideoCatcher-v2 (check.js): two at a time, the answers beside the
  // tab's list, and an end when the tab is gone.
  {
    const store = {}, ports = [], local = {}, asked = [];
    const ev = () => { const l = []; return { addListener: (f) => l.push(f), fire: (...a) => l.forEach((f) => f(...a)) }; };
    const api = {
      storage: { local: { get: async () => ({ ...local }) }, session: { get: async (k) => (Array.isArray(k) ? {} : { [k]: store[k] && JSON.parse(JSON.stringify(store[k])) }), set: async (o) => { Object.assign(store, JSON.parse(JSON.stringify(o))); } } },
      cookies: { getAll: async () => [], getAllCookieStores: async () => [] }, tabs: { get: async (id) => ({ id, url: "https://site.net/", title: "T" }) },
      runtime: { connectNative: (host) => { const p = { host, onMessage: ev(), onDisconnect: ev(), sent: [], gone: false, postMessage: (m) => p.sent.push(m), disconnect: () => { p.gone = true; } }; ports.push(p); return p; } },
    };
    const fetch = (url, o) => new Promise((ok, bad) => { asked.push({ url, o, ok }); o.signal.addEventListener("abort", () => bad(new Error("aborted"))); });
    const ctx = vm.createContext({ URL, console, setTimeout, clearTimeout, AbortController, fetch, chrome: api });
    for (const f of ["common.js", "quality.js", "check.js"]) vm.runInContext(fs.readFileSync(path.join(src, f), "utf8"), ctx, { filename: f });
    const settle = () => new Promise((r) => setTimeout(r, 20));
    const item = (n) => ({ url: "https://a.net/" + n, kind: "video", via: "net", time: 1 });
    await ctx.vcChecks.start(3, [item(1), item(2), item(3)], false);
    await ctx.vcChecks.start(3, [item(1)], false);
    await settle();
    check("two checks at a time, each its own helper", ports.length === 2 && ports[0].sent[0].type === "check" && ports[0].sent[0].url === "https://a.net/1" && ports[0].host === "de.burnersen.videocatcher_v2", ports.map((p) => p.sent));
    check("all are shown as running", ["1", "2", "3"].every((n) => store["checks:3"]["https://a.net/" + n].state === "running"), store);
    ports[0].onMessage.fire({ ok: true, check: { state: "yes", by: "link", qualities: [{ height: 720 }], duration: 9 } });
    ports[1].onMessage.fire({ ok: true, check: { state: "no", why: "gone", error: "Gone" } });
    await settle();
    const got = store["checks:3"];
    check("the answers", got["https://a.net/1"].state === "yes" && got["https://a.net/1"].again === true && got["https://a.net/1"].qualities[0].height === 720 && got["https://a.net/2"].why === "gone" && ports[0].gone, got);
    check("the next one follows", ports.length === 3 && ports[2].sent[0].url === "https://a.net/3");
    ctx.vcChecks.stop(3);
    await settle();
    check("the tab is gone: the helper too, and no answer stays open", ports[2].gone && !store["checks:3"]["https://a.net/3"], store);
    await ctx.vcChecks.start(4, [item(5)], false);
    await settle();
    ports[3].onDisconnect.fire();
    await settle();
    check("no helper, no answer", !store["checks:4"]["https://a.net/5"], store["checks:4"]);
    // The same questions to a server of one's own.
    Object.assign(local, { server: "https://videos.example.org", toServer: true });
    await ctx.vcChecks.start(5, [item(6), item(7)], false);
    await settle();
    check("a server is asked instead of the helper", ports.length === 4 && asked.length === 2 && asked[0].url === "https://videos.example.org/api/extension" &&
      asked[0].o.credentials === "include" && JSON.parse(asked[0].o.body).type === "check", asked);
    asked[0].ok({ status: 200, json: async () => ({ ok: true, check: { state: "yes" } }) });
    await settle();
    ctx.vcChecks.stop(5);
    await settle();
    check("the server's answer, and the end of a question", store["checks:5"]["https://a.net/6"].state === "yes" && asked[1].o.signal.aborted && !store["checks:5"]["https://a.net/7"], store["checks:5"]);
  }

  // The headers of a request that go on with the download: the login and
  // what the player adds; not what yt-dlp sets itself or what has its own
  // way (cookies, Referer).
  {
    const picked = vc.sentHeaders(h({
      "User-Agent": "Mozilla/5.0 Test", Authorization: "Bearer abc.def", Origin: "https://player.net", "X-Token": "t1",
      "Accept-Language": "de-DE,de;q=0.9", Accept: "*/*",
      Cookie: "sid=1", Referer: "https://player.net/e/1", Range: "bytes=0-", Host: "x.net", "Sec-Fetch-Mode": "cors",
      "If-Range": "1", "Accept-Encoding": "gzip", "X-Client-Data": "abc", "X-Bad": "a\nb", "X-Umlaut": "\u00e4", "X-Empty": "",
    }));
    check("request headers worth sending", JSON.stringify(Object.keys(picked).sort()) === JSON.stringify(["Accept-Language", "Authorization", "Origin", "User-Agent", "X-Token"]), picked);
    const many = vc.sentHeaders(h(Object.fromEntries([...Array(30)].map((_, i) => ["X-H" + i, "v"]).concat([["User-Agent", "UA"]]))));
    check("at most 12 headers and the browser's name", Object.keys(many).length === 13 && many["User-Agent"] === "UA", Object.keys(many).length);
    check("no headers, no trouble", JSON.stringify(vc.sentHeaders(undefined)) === "{}");
    const goSkip = /var skipHeaders = map\[string\]bool\{([\s\S]*?)\n\}/.exec(fs.readFileSync(path.join(__dirname, "..", "headers.go"), "utf8"))[1];
    const goNames = [...goSkip.matchAll(/"([a-z-]+)": true/g)].map((m) => m[1]).filter((n) => n !== "user-agent").sort();
    const jsNames = [...Object.keys(vc.sentHeaders(h(Object.fromEntries(goNames.map((n) => [n, "v"])))))];
    check("the same headers are left out as in headers.go", goNames.length > 15 && jsNames.length === 0, jsNames);

    // A stream found by its answer keeps the headers of its request.
    let m = vc.addItem([], { url: "https://x.net/get", kind: "video", via: "net", referer: "https://player.net/e/1", headers: { Authorization: "Bearer 1" }, time: 1 });
    m = vc.addItem(m, { url: "https://x.net/get", kind: "hls", via: "sniff", master: true, referer: "https://player.net/", time: 2 });
    check("merge: the headers of the request stay", m[0].kind === "hls" && m[0].headers.Authorization === "Bearer 1", m);
  }

  // What a page reports (content.js): nothing in it is trusted.
  {
    const sender = { url: "https://player.net/e/1", frameId: 3 };
    const got = vc.pageItems({
      items: [
        { url: "https://cdn.net/get?id=1", kind: "hls", master: true, duration: 0, via: "sniff" },
        { url: "https://cdn.net/q/1", kind: "hls", master: false, duration: 5400.4, via: "sniff" },
        { url: "https://cdn.net/film", kind: "video", via: "dom" },
        { url: "https://cdn.net/a/index.m3u8", kind: "video", via: "dom" },
        { url: "javascript:alert(1)", kind: "hls", via: "sniff" },
        { url: "file:///C:/x.m3u8", kind: "video", via: "dom" },
        { url: "https://cdn.net/x", kind: "embed", via: "sniff" },
        { url: "https://cdn.net/y", kind: "hls", via: "net" },
        { url: "https://cdn.net/" + "a".repeat(5000), kind: "hls", via: "sniff" },
        { url: "https://cdn.net/z", kind: "hls", master: "yes", duration: "<b>", via: "sniff" },
        null, "text",
      ],
      embed: true,
    }, sender, 7);
    check("page message: only web links and known kinds", got.map((x) => x.url.replace("https://", "")).join(" ") ===
      "cdn.net/get?id=1 cdn.net/q/1 cdn.net/film cdn.net/a/index.m3u8 cdn.net/z player.net/e/1", got.map((x) => x.url));
    check("page message: kinds", got.map((x) => x.kind).join(" ") === "hls hls video hls hls embed", got.map((x) => x.kind));
    check("page message: master and duration are checked", got[0].master === true && got[1].duration === 5400 && got[4].master === false && got[4].duration === 0, got);
    check("page message: referer and frame come from the browser", got[0].referer === sender.url && got[0].frameUrl === sender.url && got[0].time === 7);
    const top = vc.pageItems({ items: [{ url: "https://cdn.net/a", kind: "dash", via: "sniff" }], embed: true }, { url: "https://site.net/watch", frameId: 0 }, 1);
    check("page message: the page itself is no embedded player", top.length === 1 && top[0].frameUrl === "" && top[0].referer === "https://site.net/watch", top);
    const blank = vc.pageItems({ items: [{ url: "https://cdn.net/a", kind: "dash", via: "sniff" }], embed: true }, { url: "about:blank", frameId: 2 }, 1);
    check("page message: a frame without an address", blank.length === 1 && blank[0].referer === "" && blank[0].frameUrl === "", blank);
    check("page message: rubbish gives nothing", vc.pageItems({ items: "x" }, sender, 1).length === 0 && vc.pageItems({}, { url: "", frameId: 0 }, 1).length === 0);
    const many = vc.pageItems({ items: Array.from({ length: 100 }, (_, i) => ({ url: "https://cdn.net/" + i, kind: "dash", via: "sniff" })) }, sender, 1);
    check("page message: a limit per message", many.length === 20, many.length);
  }
  check("duration as text", vc.formatDuration(59) === "0:59" && vc.formatDuration(125) === "2:05" && vc.formatDuration(3723) === "1:02:03" && vc.formatDuration(0) === "");

  // page.js, which runs inside the pages: it finds a stream by the start
  // of an answer, tells only its link, and leaves the page's answers alone.
  {
    const master = "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=800000\nlow.m3u8\n";
    const media = "\uFEFF#EXTM3U\n" + "#EXTINF:10.0,\nseg.jpg\n".repeat(90) + "#EXT-X-ENDLIST\n";
    const live = "#EXTM3U\n" + "#EXTINF:6.0,\nseg.ts\n".repeat(5);
    const mpd = '<?xml version="1.0"?>\n<!-- c -->\n<MPD xmlns="urn:mpeg:dash:schema:mpd:2011"></MPD>';
    const bodies = {
      "https://x.net/api/1": ["text/plain", master], "https://x.net/api/2": ["application/octet-stream", media],
      "https://x.net/api/3": ["text/xml", mpd], "https://x.net/api/4": ["application/json", '{"a":"#EXTM3U"}'],
      "https://x.net/api/5": ["text/html", "<html><body>#EXTM3U</body></html>" + " ".repeat(5000)],
      "https://x.net/api/6": ["image/png", master], "https://x.net/api/7": ["text/plain", live],
      "https://x.net/api/8": ["text/xml", '<SmoothStreamingMedia MajorVersion="2"></SmoothStreamingMedia>'],
      "blob:https://x.net/1-2-3": ["", master],
    };
    const events = [];
    let now = 1000000;
    const enc = new TextEncoder();
    class FakeXhr {
      constructor() { this.listeners = {}; this.responseType = ""; this.status = 0; }
      addEventListener(name, fn) { this.listeners[name] = fn; }
      open(method, url) { this.url = url; return "opened"; }
      finish() {
        const text = bodies[this.url][1];
        this.status = 200;
        this.responseURL = this.url;
        if (this.responseType === "arraybuffer") this.response = enc.encode(text).buffer;
        else if (this.responseType === "blob") this.response = new Blob([text]);
        else if (this.responseType === "json") this.response = {};
        else this.responseText = text;
        this.listeners.load.call(this);
      }
    }
    const pageFetch = async (url) => {
      const [type, text] = bodies[url];
      const r = new Response(text, { headers: type ? { "content-type": type } : {} });
      Object.defineProperty(r, "url", { value: url });
      const clone = r.clone.bind(r);
      r.clone = () => { const c = clone(); Object.defineProperty(c, "url", { value: url }); return c; };
      return r;
    };
    const win = { fetch: pageFetch, XMLHttpRequest: FakeXhr, location: { href: "https://x.net/watch" } };
    const ctx = vm.createContext({
      window: win, location: { href: "https://x.net/watch" }, URL, TextDecoder, Uint8Array, Map, JSON, Math, setTimeout,
      Date: { now: () => now },
      CustomEvent: class { constructor(name, init) { this.name = name; this.detail = init.detail; } },
      document: { dispatchEvent: (e) => events.push(e) },
    });
    vm.runInContext(fs.readFileSync(path.join(src, "page.js"), "utf8"), ctx, { filename: "page.js" });
    const settle = () => new Promise((r) => setTimeout(r, 20));
    const found = () => events.map((e) => JSON.parse(e.detail));

    const r1 = await win.fetch("https://x.net/api/1");
    check("page.js: the page still gets its answer", (await r1.text()) === master);
    for (const n of [2, 3, 4, 5, 6, 7, 8]) await (await win.fetch("https://x.net/api/" + n)).text();
    await settle();
    const byUrl = Object.fromEntries(found().filter((d) => d.kind).map((d) => [d.url, d]));
    check("page.js: an event of its own name, text only", events.length > 0 && events.every((e) => e.name === "videocatcher-v2-found" && typeof e.detail === "string"));
    check("page.js fetch: HLS list of qualities as text/plain", byUrl["https://x.net/api/1"] && byUrl["https://x.net/api/1"].kind === "hls" && byUrl["https://x.net/api/1"].master === true, found());
    check("page.js fetch: one quality with its length", byUrl["https://x.net/api/2"] && byUrl["https://x.net/api/2"].master === false && byUrl["https://x.net/api/2"].duration === 900, found());
    check("page.js fetch: DASH behind a comment", byUrl["https://x.net/api/3"] && byUrl["https://x.net/api/3"].kind === "dash", found());
    check("page.js fetch: Smooth Streaming", byUrl["https://x.net/api/8"] && byUrl["https://x.net/api/8"].kind === "ism", found());
    check("page.js fetch: a live list has no length", byUrl["https://x.net/api/7"] && byUrl["https://x.net/api/7"].duration === 0, found());
    check("page.js fetch: JSON, a web page and a picture are no stream", !byUrl["https://x.net/api/4"] && !byUrl["https://x.net/api/5"] && !byUrl["https://x.net/api/6"], found());
    const texts = found().filter((d) => typeof d.text === "string");
    check("page.js: the text of an HLS list with an end goes along, nothing else does", texts.map((d) => d.url.slice(-1)).join("") === "12" && texts[0].text === master &&
      events.every((e) => JSON.parse(e.detail).text !== undefined || !/EXT-X|EXTINF|xmlns/.test(e.detail)), texts.map((d) => d.url));
    check("page.js: a live list says so and stays", byUrl["https://x.net/api/7"].live === true);

    events.length = 0;
    await win.fetch("https://x.net/api/1");
    await settle();
    check("page.js: the same link is not told again at once", events.length === 0, found());
    now += 20000;
    await win.fetch("https://x.net/api/1");
    await settle();
    check("page.js: but again later (a cleared list)", found().filter((d) => d.kind).length === 1, found());

    events.length = 0;
    await win.fetch("blob:https://x.net/1-2-3");
    await settle();
    check("page.js: a list kept in memory is told as hidden, and passed on as it is", events.length === 2 && found()[0].blob === true && !found()[0].url &&
      found()[1].list === master && found()[1].master === true, found());

    events.length = 0;
    now += 20000;
    for (const [type, url] of [["", "https://x.net/api/1"], ["arraybuffer", "https://x.net/api/2"], ["blob", "https://x.net/api/3"], ["json", "https://x.net/api/8"], ["text", "https://x.net/api/4"]]) {
      const x = new win.XMLHttpRequest();
      x.responseType = type;
      const opened = x.open("GET", url);
      if (url.endsWith("/1")) check("page.js XHR: open still does its work", opened === "opened" && x.url === url);
      x.finish();
    }
    await settle();
    check("page.js XHR: text, bytes and blob are read, the rest left alone", found().filter((d) => d.kind).map((d) => d.url.slice(-1) + d.kind).sort().join(" ") === "1hls 2hls 3dash", found());

    const bad = new win.XMLHttpRequest();
    bad.open("GET", "https://x.net/api/1");
    bad.status = 404;
    let threw = false;
    try { bad.listeners.load.call(bad); bad.listeners.load.call({}); } catch (e) { threw = true; }
    check("page.js: a failed or strange request does no harm", !threw);
    let rejected = false;
    win.fetch = undefined;
    const ctx2 = vm.createContext({ setTimeout, window: { location: { href: "https://x.net/" }, fetch: () => Promise.reject(new Error("offline")) }, location: { href: "https://x.net/" }, URL, TextDecoder, Uint8Array, Map, JSON, Math, Date, CustomEvent: class {}, document: { dispatchEvent() {} } });
    vm.runInContext(fs.readFileSync(path.join(src, "page.js"), "utf8"), ctx2, { filename: "page.js" });
    await ctx2.window.fetch("https://x.net/").catch(() => { rejected = true; });
    check("page.js: the page's failed request stays the page's", rejected);
  }

  // page.js and a player that goes around it: the fetch of a frame of its
  // own, a list built in memory, a worker. The first is watched like the
  // page's own, the others are noted for the report in a few words.
  {
    const events = [];
    const list = "#EXTM3U\n#EXT-X-KEY:METHOD=AES-128,URI=\"https://k.net/key?secret=1\"\n" + "#EXTINF:4.0,\nhttps://img.net/a/seg-1.jpg?token=secret\n".repeat(3) + "#EXT-X-ENDLIST\n";
    const frameFetch = async (url) => {
      const r = new Response("#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\nlow.m3u8\n", { headers: { "content-type": "text/plain" } });
      Object.defineProperty(r, "url", { value: url });
      const clone = r.clone.bind(r);
      r.clone = () => { const c = clone(); Object.defineProperty(c, "url", { value: url }); return c; };
      return r;
    };
    const inner = { fetch: frameFetch };
    const foreign = new Proxy({}, { get() { throw new Error("SecurityError"); } });
    class Frame { }
    Object.defineProperty(Frame.prototype, "contentWindow", { configurable: true, get() { return this.win; } });
    Object.defineProperty(Frame.prototype, "contentDocument", { configurable: true, get() { return this.win === foreign ? null : { defaultView: this.win }; } });
    class PageWorker { constructor(url) { this.url = url; } }
    const made = [];
    const win = {
      location: { href: "https://x.net/watch" }, fetch: frameFetch, HTMLIFrameElement: Frame, Worker: PageWorker,
      URL: { createObjectURL: (b) => { made.push(b); return "blob:https://x.net/1"; } },
    };
    const ctx = vm.createContext({
      window: win, location: { href: "https://x.net/watch" }, URL, TextDecoder, Uint8Array, Map, Set, WeakSet, JSON, Math, Date, Proxy, Reflect, atob, setTimeout,
      CustomEvent: class { constructor(name, init) { this.name = name; this.detail = init.detail; } },
      document: { dispatchEvent: (e) => events.push(e) },
    });
    vm.runInContext(fs.readFileSync(path.join(src, "page.js"), "utf8"), ctx, { filename: "page.js" });
    const settle = () => new Promise((r) => setTimeout(r, 20));
    const found = () => events.map((e) => JSON.parse(e.detail));

    const frame = new Frame();
    frame.win = inner;
    await frame.contentWindow.fetch("https://x.net/hidden/1");
    await settle();
    check("page.js: the fetch of the player's own frame is watched too", found().some((d) => d.url === "https://x.net/hidden/1" && d.master === true), found());
    const before = inner.fetch;
    check("page.js: a frame is prepared once", frame.contentDocument.defaultView === inner && inner.fetch === before);
    const other = new Frame();
    other.win = foreign;
    let threw = false;
    try { if (other.contentWindow !== foreign || other.contentDocument !== null) threw = true; } catch (e) { threw = true; }
    check("page.js: a frame of another site is handed over untouched", !threw);

    events.length = 0;
    const blobUrl = win.URL.createObjectURL(new Blob([list], { type: "application/vnd.apple.mpegurl" }));
    win.URL.createObjectURL({ readyState: "closed" });
    win.URL.createObjectURL(new Blob(["<html></html>"]));
    const w = new win.Worker("https://x.net/js/hls.worker.js?v=secret");
    await settle();
    const notes = found().filter((d) => d.note).map((d) => d.note);
    const lists = found().filter((d) => typeof d.list === "string");
    check("page.js: the page's own calls still do their work", blobUrl === "blob:https://x.net/1" && made.length === 3 && w instanceof PageWorker && w.url.endsWith("v=secret"));
    check("page.js: a list built in memory is told as hidden and noted", found().some((d) => d.blob === true) &&
      notes.includes("list built in memory: hls one quality, 12 s, 3 entries, first: img.net .jpg ?, key AES-128 at k.net (no ending) ?"), notes);
    check("page.js: MediaSource and a worker are noted", notes.includes("video fed from memory (MediaSource)") && notes.includes("Worker started: x.net .js ?"), notes);
    // A list of qualities whose qualities are lists in memory too.
    events.length = 0;
    const plain = "#EXTM3U\n" + "#EXTINF:5.0,\nhttps://cdn.net/v/1080_enc/1.html\n".repeat(4) + "#EXT-X-ENDLIST\n";
    win.URL.createObjectURL(new Blob(["#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\ndata:application/vnd.apple.mpegurl;base64," + Buffer.from(plain).toString("base64") + "\n"]));
    await settle();
    const nested = found().filter((d) => d.note).map((d) => d.note);
    check("page.js: a quality written into the list itself is described", nested.join() ===
      "list built in memory: hls master, 1 entries, first: data: -> hls one quality, 20 s, 4 entries, first: cdn.net .html, no key", nested);
    check("page.js: a list built in memory is passed on once, whole", lists.length === 1 && lists[0].list === list && lists[0].master === false && lists[0].duration === 12, lists.map((x) => [x.master, x.duration, x.list === list, x.list.length, list.length]));
    events.length = 0;
    win.URL.createObjectURL(new Blob([list]));
    await settle();
    check("page.js: the same list is not passed on twice", found().filter((d) => typeof d.list === "string").length === 0, found().length);
    check("page.js: no key and nothing of a list in a note", notes.length === 3 && notes.every((n) => !/secret|token|EXTINF|seg-1/.test(n)), notes);
  }

  // A list the player built in memory: an entry of its own in the list of
  // the tab, sent as text with the player's page as its link.
  {
    const sender = { url: "https://player.example/player/index.php?data=1", frameId: 3 };
    const text = "#EXTM3U\n#EXT-X-STREAM-INF:BANDWIDTH=1\ndata:application/vnd.apple.mpegurl;base64,AAAA\n";
    const got = vc.pageItems({ lists: [{ text, master: true, duration: 0 }] }, sender, 5);
    check("list from memory: one entry, named after its player", got.length === 1 && got[0].via === "memory" && got[0].kind === "hls" && got[0].master === true &&
      got[0].base === sender.url && got[0].list === text && /^memory:\/\/player\.example\//.test(got[0].url), got);
    const bad = vc.pageItems({ lists: [{ text: "<html>#EXTM3U" }, { text: 5 }, null] }, sender, 5).concat(
      vc.pageItems({ lists: [{ text }] }, { url: "about:blank", frameId: 3 }, 5),
      vc.pageItems({ lists: [{ text: "#EXTM3U\n" + "x".repeat(1600 * 1024) }] }, sender, 5));
    check("list from memory: only a list, of a web page, not endless", bad.length === 0, bad);
    let l = vc.addItem([], { url: "https://player.example/player/index.php?data=1", kind: "embed", via: "dom" });
    l = vc.addItem(l, got[0]);
    check("list from memory: on top of the player it comes from", l[0].via === "memory" && l[1].kind === "embed", l.map((x) => x.kind));
    const again = vc.pageItems({ lists: [{ text: text + "#EXT-X-ENDLIST\n", master: true }] }, sender, 6)[0];
    l = vc.addItem(l, again);
    check("list from memory: a new one replaces the old one", l.filter((x) => x.via === "memory").length === 1 && l[0].list === again.list, l.length);
    const stay = vc.addItem(l, { ...again, time: 7 });
    check("list from memory: found again, it keeps its text", stay[0].list === again.list && stay[0].base === sender.url);
    const withNav = vm.createContext({ URL, console, navigator: { userAgent: "Mozilla/5.0 Browser" }, chrome: {} });
    vm.runInContext(fs.readFileSync(path.join(src, "common.js"), "utf8"), withNav, { filename: "common.js" });
    const m = withNav.vc.buildMessage({ url: "https://site.example/watch/1", title: "A title" }, got[0]);
    check("list from memory: sent as text, with the player's page as link and referer", m.url === sender.url && m.referer === sender.url && m.list === text &&
      m.pageUrl === "https://site.example/watch/1" && m.fileName === "A title", m);
    check("list from memory: asked for the way the player asks", m.headers.Origin === "https://player.example" && m.headers["User-Agent"] === "Mozilla/5.0 Browser", m.headers);
    const report = vc.reportText({ items: l });
    check("list from memory: the report names it, without its text", /hls memory master memory:/.test(report) && !/EXT-X/.test(report), report);
  }

  // The report a user copies when nothing is found: links are shortened so
  // that no key and no link that still works leaves the browser.
  {
    const long = "https://s2.cdn.example/hls2/02/00036/in2vevq7rmz6_n/master.m3u8?t=t-MA46CPldaug6qvij-gC3HXGo17H31Cf0Plt5nKpGg&s=1794681068&e=43200";
    check("brief: values behind the ? become lengths", vc.brief(long) === "https://s2.cdn.example/hls2/02/00036/in2vevq7rmz6_n/master.m3u8?t=<43>&s=<10>&e=<5>", vc.brief(long));
    check("brief: a long name in the path becomes its length", vc.brief("https://x.net/v/581c2ccb2333cbefb5909c5b06953f60/seg.jpg") === "https://x.net/v/<32>/seg.jpg" &&
      vc.brief("https://x.net/581c2ccb2333cbefb5909c5b06953f60.m3u8") === "https://x.net/<32>.m3u8");
    check("brief: no web link says only its kind", vc.brief("blob:https://x.net/1-2") === "blob:" && vc.brief("nonsense") === "(no link)");
    const line = vc.traceLine({ type: "xmlhttprequest", statusCode: 200, frameId: 3, url: "https://x.net/player/xs1.php?data=abcdef",
      responseHeaders: h({ "Content-Type": "text/html; charset=utf-8", "Content-Length": "5120" }) });
    check("trace line", line === "xmlhttprequest 200 text/html 5120 frame https://x.net/player/xs1.php?data=<6>", line);
    const notes = vc.pageNotes({ notes: ["Worker started: x.net .js", 5, "a\nb", "x".repeat(201), "ok"] });
    check("notes of a page: short plain text only", notes.join("|") === "Worker started: x.net .js|ok", notes);
    const report = vc.reportText({ version: "1.2.3", browser: "UA", pageUrl: "https://site.example/watch?id=secret", blob: true,
      items: [{ url: "https://p.example/player/index.php?data=secret", kind: "embed", via: "dom" }], notes, requests: [line] });
    check("report: page, finds, notes, requests, no keys", /page https:\/\/site\.example\/watch\?id=<6>/.test(report) && /video from memory: yes/.test(report) &&
      /embed dom https:\/\/p\.example\/player\/index\.php\?data=<6>/.test(report) && report.includes("  ok\n") && report.includes("  " + line + "\n") && !/secret/.test(report), report);
  }

  // What goes along without the tick: the proof of a bot check, never a
  // login, and with it the browser's name.
  {
    const cookie = (name) => ({ domain: ".site.example", path: "/", name, value: "v", session: true });
    const mk = (cookies) => {
      const c = vm.createContext({ URL, console, navigator: { userAgent: "Mozilla/5.0 Browser" }, chrome: { cookies: { getAll: async () => cookies } } });
      vm.runInContext(fs.readFileSync(path.join(src, "common.js"), "utf8"), c, { filename: "common.js" });
      return c.vc;
    };
    const t = { url: "https://site.example/watch/1", title: "T" };
    const some = mk([cookie("sid"), cookie("cf_clearance"), cookie("__cf_bm"), cookie("__ddg1_"), cookie("auth_token")]);
    const m = await some.withPass(some.buildMessage(t, null), t, null);
    check("pass: only the proof of the bot check", ["cf_clearance", "__cf_bm", "__ddg1_"].every((n) => m.cookies.includes("\t" + n + "\t")) && !/sid|auth_token/.test(m.cookies), m.cookies);
    check("pass: with the browser's name", m.headers["User-Agent"] === "Mozilla/5.0 Browser", m.headers);
    const none = mk([cookie("sid")]);
    const m2 = await none.withPass(none.buildMessage(t, null), t, null);
    check("pass: no bot check, nothing added", m2.cookies === undefined && JSON.stringify(m2.headers) === "{}", m2);
  }

  // content.js, next to the pages: the videos a page names, what page.js
  // found, a video from memory, a player in a frame.
  {
    const run = async (top, elements, events) => {
      const sent = [];
      const docListeners = {};
      const winListeners = {};
      const document = {
        addEventListener: (name, fn) => { docListeners[name] = fn; },
        querySelectorAll: (sel) => (sel === "video, audio" ? elements : []),
      };
      const window = { addEventListener: (name, fn) => { winListeners[name] = fn; } };
      window.top = top ? window : {};
      const ctx = vm.createContext({
        window, document, location: { href: "https://player.net/e/1" }, Date, Map, Set, WeakSet, JSON, Number,
        setTimeout: (fn, ms) => setTimeout(fn, Math.min(ms, 5)),
        chrome: { runtime: { sendMessage: (m) => { sent.push(JSON.parse(JSON.stringify(m))); return Promise.resolve(); } } },
      });
      vm.runInContext(fs.readFileSync(path.join(src, "content.js"), "utf8"), ctx, { filename: "content.js" });
      for (const detail of events) docListeners["videocatcher-v2-found"]({ detail });
      docListeners.DOMContentLoaded();
      for (const el of elements) docListeners.playing({ target: el });
      await new Promise((r) => setTimeout(r, 40));
      return sent;
    };
    const el = (tag, o) => ({ tagName: tag, duration: NaN, paused: true, clientWidth: 640, controls: false, currentSrc: "", src: "", querySelectorAll: () => [], ...o });
    const elements = [
      el("VIDEO", { src: "https://cdn.net/film.mp4", querySelectorAll: () => [{ src: "https://cdn.net/film.webm" }] }),
      el("VIDEO", { src: "https://cdn.net/tile.mp4", clientWidth: 160 }),
      el("VIDEO", { src: "https://cdn.net/ad.mp4", duration: 8 }),
      el("VIDEO", { currentSrc: "blob:https://player.net/1", paused: false }),
      el("AUDIO", { src: "https://cdn.net/talk.mp3", duration: 1800 }),
      el("AUDIO", { src: "https://cdn.net/click.mp3" }),
      el("DIV", { src: "https://cdn.net/no.mp4" }),
    ];
    const events = [
      JSON.stringify({ url: "https://cdn.net/get?id=1", kind: "hls", master: true, duration: 0 }),
      JSON.stringify({ blob: true }), "not json", { url: "https://cdn.net/object" }, "x".repeat(9000), "null",
      JSON.stringify({ note: "Worker started: x.net .js" }), JSON.stringify({ note: "y".repeat(300) }),
      JSON.stringify({ list: "#EXTM3U\n" + "#EXTINF:4,\nhttps://cdn.net/1.ts\n".repeat(600), master: false, duration: 2400 }),
      JSON.stringify({ url: "https://cdn.net/big", kind: "hls", pad: "z".repeat(9000) }),
    ];
    const sent = await run(false, elements, events);
    const all = sent.flatMap((m) => m.items);
    check("content.js: one message for what it found", sent.length === 1 && sent[0].type === "vc-found", sent);
    check("content.js: a short note of page.js goes along", JSON.stringify(sent[0].notes) === '["Worker started: x.net .js"]', sent[0].notes);
    check("content.js: a list from memory goes along, long as it is", sent[0].lists.length === 1 && sent[0].lists[0].text.length > 8192 && sent[0].lists[0].duration === 2400, sent[0].lists.length);
    check("content.js: nothing else may be that long", !all.some((x) => x.url === "https://cdn.net/big"), all);
    check("content.js: the stream from page.js", all.some((x) => x.url === "https://cdn.net/get?id=1" && x.via === "sniff" && x.master === true), all);
    check("content.js: videos named by the page, each once", all.filter((x) => x.via === "dom").map((x) => x.url.split("/").pop() + ":" + x.kind).sort().join(" ") === "film.mp4:video film.webm:video talk.mp3:audio", all);
    check("content.js: a video from memory and a player in a frame", sent[0].blob === true && sent[0].embed === true, sent);
    const topSent = await run(true, [elements[0]], []);
    check("content.js: the page itself is no embedded player", topSent.length === 1 && topSent[0].embed === false && topSent[0].blob === false, topSent);
    const none = await run(true, [elements[1], elements[2]], ["not json"]);
    check("content.js: nothing found, nothing sent", none.length === 0, none);
  }

  // Cookies in the format yt-dlp reads.
  const text = vc.netscapeCookies([
    { domain: ".example.org", path: "/", secure: true, httpOnly: true, expirationDate: 1893456000.5, name: "sid", value: "abc" },
    { domain: "example.org", path: "/x", secure: false, session: true, name: "pref", value: "1" },
    { domain: ".example.org", path: "/", secure: true, httpOnly: true, expirationDate: 1893456000.5, name: "sid", value: "abc" },
    { domain: "evil.org", path: "/", name: "a\tb", value: "x" },
  ]);
  const lines = text.trim().split("\n");
  check("cookie file header", lines[0] === "# Netscape HTTP Cookie File", lines[0]);
  check("httpOnly cookie line", lines.includes("#HttpOnly_.example.org\tTRUE\t/\tTRUE\t1893456000\tsid\tabc"), lines);
  check("session cookie line", lines.includes("example.org\tFALSE\t/x\tFALSE\t0\tpref\t1"), lines);
  check("each cookie once, broken ones left out", lines.length === 4, lines);

  // The messages to the helper (fields as nativeMessage in nativehost.go).
  const tab = { url: "https://site.example/watch/1", title: "A title | Site" };
  const page = vc.buildMessage(tab, null);
  check("page message", page.type === "add" && page.url === tab.url && page.fileName === "" && page.referer === "");
  const item = vc.buildMessage(tab, { url: "https://cdn.example/x/index.m3u8", referer: "https://player.example/e/1", frameUrl: "https://player.example/e/1" });
  check("stream message: referer and name", item.url === "https://cdn.example/x/index.m3u8" && item.referer === "https://player.example/e/1" && item.fileName === "A title | Site" && item.pageUrl === tab.url);
  const player = vc.buildMessage(tab, { url: "https://player.example/e/1", kind: "embed", referer: "" });
  check("embedded player message: its page, the page around it as referer, named by yt-dlp", player.url === "https://player.example/e/1" && player.referer === tab.url && player.fileName === "" && player.pageUrl === tab.url);
  const noRef = vc.buildMessage(tab, { url: "https://cdn.example/x.mp4" });
  check("stream without referer: the page", noRef.referer === tab.url);
  const withHeaders = vc.buildMessage(tab, { url: "https://cdn.example/x.m3u8", headers: { Authorization: "Bearer 1", "User-Agent": "UA" } });
  check("stream message: the headers of its request", withHeaders.headers.Authorization === "Bearer 1" && withHeaders.headers["User-Agent"] === "UA");
  check("page and player: no headers of a request", JSON.stringify(page.headers) === "{}" && JSON.stringify(player.headers) === "{}");

  // The login that goes along: cookies of the video, the page and the
  // player's frame, from the cookie store of the tab, also the ones the
  // browser keeps apart for an embedded player; and the browser's name.
  {
    const cookie = (domain, name) => ({ domain, path: "/", name, value: "v", session: true });
    const asked = [];
    const firefox = load({ cookies: { getAll: async (q) => { asked.push(q); return [cookie(new URL(q.url).hostname, "sid")]; } } });
    const m1 = await firefox.withLogin(firefox.buildMessage(tab, { url: "https://cdn.example/x.m3u8", frameUrl: "https://player.example/e/1", referer: "https://player.example/e/1" }),
      { ...tab, id: 7, cookieStoreId: "firefox-container-2" }, { frameUrl: "https://player.example/e/1", referer: "https://player.example/e/1" });
    check("cookies: video, page and frame, each once", asked.map((q) => new URL(q.url).hostname).join(" ") === "cdn.example site.example player.example", asked);
    check("cookies: the tab's store, partitioned ones too", asked.every((q) => q.storeId === "firefox-container-2" && q.partitionKey && q.firstPartyDomain === null), asked);
    check("cookies of all three in the file", ["cdn.example", "site.example", "player.example"].every((d) => m1.cookies.includes(d + "\t")), m1.cookies);

    for (const keepLogin of [undefined, false, true]) {
      const kept = load({ storage: { local: { get: async () => ({ keepLogin }) } }, cookies: { getAll: async () => [cookie("site.example", "sid")] } });
      check(`a login is kept only when the user wants it (${keepLogin})`, (await kept.withLogin(kept.buildMessage(tab, null), tab, null)).keepLogin === (keepLogin || undefined));
      check(`never without the tick for the login (${keepLogin})`, !("keepLogin" in await kept.withPass(kept.buildMessage(tab, null), tab, null)));
    }

    // Chrome refuses what it does not know (firstPartyDomain) and names the
    // store of a private window in a list.
    const chromeAsked = [];
    const chrome = load({ cookies: {
      getAll: async (q) => { if ("firstPartyDomain" in q) throw new Error("Unexpected property: 'firstPartyDomain'."); chromeAsked.push(q); return [cookie("site.example", "sid")]; },
      getAllCookieStores: async () => [{ id: "0", tabIds: [1, 2] }, { id: "1", tabIds: [7] }],
    } });
    const m2 = await chrome.withLogin(chrome.buildMessage(tab, null), { ...tab, id: 7 }, null);
    check("Chrome: the store of the private window, the next question", chromeAsked.length === 1 && chromeAsked[0].storeId === "1" && !!chromeAsked[0].partitionKey && m2.cookies.includes("sid"), chromeAsked);
    // The same site in several pages: the cookie of this tab counts, in
    // whatever order the browser lists them.
    const apart = (value, more) => ({ ...cookie("player.example", "sid"), value, ...more });
    const kept = async (list, url) => {
      const v = load({ cookies: { getAll: async (q) => (q.url.includes("player.example") ? list : []) } });
      const m = await v.withLogin(v.buildMessage({ ...tab, url }, { url: "https://player.example/x.m3u8" }), { ...tab, url }, null);
      return m.cookies.split("\n").filter((l) => l.includes("\tsid\t")).map((l) => l.split("\t").pop()).join(" ");
    };
    const plain = apart("plain"), here = apart("here", { partitionKey: { topLevelSite: "https://site.example" } }), other = apart("other", { partitionKey: { topLevelSite: "https://other.example" } });
    for (const list of [[plain, other, here], [here, plain, other], [other, here, plain]]) {
      check("cookies of an embedded player: the ones of this page count", (await kept(list, "https://www.site.example/watch")) === "here", await kept(list, "https://www.site.example/watch"));
    }
    check("... on a subdomain of the page too, not on a name that only ends alike", (await kept([plain, here], "https://a.b.site.example/")) === "here" && (await kept([here, plain], "https://mysite.example/")) === "plain");
    check("... none for this page: the plain one", (await kept([other, plain], "https://www.site.example/watch")) === "plain");
    check("... only one there: that one", (await kept([other], "https://www.site.example/watch")) === "other");
    const isolated = (page) => apart(page, { firstPartyDomain: page });
    check("... Firefox with first party isolation", (await kept([isolated("other.example"), apart("plain", { firstPartyDomain: "" }), isolated("site.example")], "https://www.site.example/watch")) === "site.example");

    const old = load({ cookies: { getAll: async (q) => { if (Object.keys(q).length > 1) throw new Error("no"); return [cookie("site.example", "sid")]; } } });
    const m3 = await old.withLogin(old.buildMessage(tab, null), tab, null);
    check("a browser that only knows the plain question", m3.cookies.includes("sid"));
    const none = load({ cookies: { getAll: async () => { throw new Error("no"); } } });
    check("no cookies to read: the message goes without", (await none.withLogin(none.buildMessage(tab, null), tab, null)).cookies === "");

    const withNav = vm.createContext({ URL, console, navigator: { userAgent: "Mozilla/5.0 Browser" }, chrome: { cookies: { getAll: async () => [] } } });
    vm.runInContext(fs.readFileSync(path.join(src, "common.js"), "utf8"), withNav, { filename: "common.js" });
    const m4 = await withNav.vc.withLogin(withNav.vc.buildMessage(tab, null), tab, null);
    check("with the login goes the browser's name", m4.headers["User-Agent"] === "Mozilla/5.0 Browser", m4.headers);
    const m5 = await withNav.vc.withLogin(withNav.vc.buildMessage(tab, { url: "https://cdn.example/x.m3u8", headers: { "user-agent": "UA of the request" } }), tab, null);
    check("the name the request had stays", Object.keys(m5.headers).length === 1 && m5.headers["user-agent"] === "UA of the request", m5.headers);
  }

  const goFields = [...fs.readFileSync(path.join(__dirname, "..", "nativehost.go"), "utf8")
    .match(/type nativeMessage struct \{([\s\S]*?)\n\}/)[1].matchAll(/json:"([^"]+)"/g)].map((m) => m[1]);
  for (const k of Object.keys(item).concat("cookies", "list")) check(`field "${k}" is known to the helper`, goFields.includes(k), goFields);

  // The way to the app: a missing helper is a reply, not an exception.
  {
    const v = load({ runtime: { sendNativeMessage: async () => { throw new Error("Specified native messaging host not found."); } } });
    const r = await v.sendToApp({ type: "ping" });
    check("missing helper: not-connected", r.ok === false && r.code === "not-connected");
    const w = load({ runtime: { sendNativeMessage: async (host, m) => ({ ok: true, version: "0.2.0", host, m }) } });
    const r2 = await w.sendToApp({ type: "ping" });
    check("helper name", r2.ok && r2.host === "de.burnersen.videocatcher_v2");
    // A server of one's own (extension.go).
    const addresses = { "videos.example.org": "https://videos.example.org", " https://Videos.example.org/#send ": "https://videos.example.org", "https://videos.example.org:8443/x": "https://videos.example.org:8443",
      "http://videos.example.org": "", "a b": "", "": "", "javascript:alert(1)": "", "https://me:pw@videos.example.org": "" };
    for (const [typed, want] of Object.entries(addresses)) check(`server address "${typed}"`, vc.serverAddress(typed) === want, vc.serverAddress(typed));
    const calls = [], local = { server: "https://videos.example.org", toServer: true, serverFolder: "Serien" };
    let answer = { status: 200, json: async () => ({ ok: true }) };
    const s = load({ storage: { local: { get: async () => local } }, runtime: { sendNativeMessage: async () => ({ ok: true, native: true }) } }, async (url, o) => { calls.push(o); if (answer instanceof Error) throw answer; return answer; });
    check("to the server, into the chosen folder", (await s.deliver({ type: "add", url: "https://a.net/" })).ok && JSON.parse(calls[0].body).folder === "Serien" && calls[0].redirect === "error", calls);
    await s.deliver({ type: "ping" });
    check("the folder only with a video", !("folder" in JSON.parse(calls[1].body)));
    answer = { status: 401, json: async () => ({ error: "Please sign in." }) };
    check("not signed in", (await s.deliver({ type: "ping" })).code === "sign-in");
    for (const a of [new Error("down"), { status: 200, json: async () => { throw new Error("HTML"); } }, { status: 404, json: async () => ({ error: "x" }) }]) {
      answer = a;
      check("no such server: " + (a.message || a.status), (await s.deliver({ type: "ping" })).code === "no-server");
    }
    local.toServer = false;
    check("back to this computer", (await s.deliver({ type: "ping" })).native === true);
    const hostGo = /nativeHostName = "([^"]+)"/.exec(fs.readFileSync(path.join(__dirname, "..", "nativehost.go"), "utf8"))[1];
    check("same helper name as nativehost.go", hostGo === vc.nativeHost);
  }

  // Manifest and build.
  const manifest = JSON.parse(fs.readFileSync(path.join(src, "manifest.json"), "utf8"));
  check("manifest version 3", manifest.manifest_version === 3);
  const pageScripts = manifest.content_scripts.flatMap((c) => c.js);
  for (const f of [manifest.background.service_worker, manifest.action.default_popup, ...Object.values(manifest.icons), ...pageScripts]) {
    check(`file ${f} exists`, fs.existsSync(path.join(src, f)));
  }
  check("only the permissions it needs", JSON.stringify([...manifest.permissions].sort()) ===
    JSON.stringify(["contextMenus", "cookies", "nativeMessaging", "storage", "webRequest"]), manifest.permissions);
  // The scripts in the pages: every frame, before the page's own scripts,
  // page.js inside the page (it must replace fetch before the player
  // calls it), content.js outside it, and web pages only.
  check("page scripts: page.js in the page, content.js beside it", manifest.content_scripts.length === 2 &&
    manifest.content_scripts[0].world === "MAIN" && manifest.content_scripts[0].js.join() === "page.js" &&
    manifest.content_scripts[1].world === undefined && manifest.content_scripts[1].js.join() === "ahead.js,content.js", manifest.content_scripts);
  for (const c of manifest.content_scripts) {
    check(`page script ${c.js}: every frame, at the start, web pages only`, c.all_frames === true && c.run_at === "document_start" &&
      JSON.stringify(c.matches) === '["http://*/*","https://*/*"]', c);
  }
  const pageJs = fs.readFileSync(path.join(src, "page.js"), "utf8");
  const contentJs = fs.readFileSync(path.join(src, "content.js"), "utf8");
  const eventNames = [pageJs, contentJs].map((t) => /const eventName = "([^"]+)"/.exec(t)[1]);
  check("page.js and content.js use the same event", eventNames[0] === eventNames[1], eventNames);
  check("page.js keeps no browser API and makes no request", !/chrome\.|browser\.|sendMessage|pageFetch\((?!\.)|new Xhr|sendBeacon|WebSocket/.test(pageJs));
  check("the page scripts write nothing into the page", !/innerHTML|document\.write|appendChild|insertAdjacent|\beval\(/.test(pageJs + contentJs));
  execFileSync(process.execPath, [path.join(__dirname, "build.js"), "1.2.3"], { stdio: "ignore" });
  const mc = JSON.parse(fs.readFileSync(path.join(__dirname, "dist", "chromium", "manifest.json"), "utf8"));
  const mf = JSON.parse(fs.readFileSync(path.join(__dirname, "dist", "firefox", "manifest.json"), "utf8"));
  check("chromium build: worker, key, no gecko", mc.background.service_worker === "background.js" && mc.key && !mc.browser_specific_settings && mc.version === "1.2.3");
  // Mozilla counts what goes to the program on this PC as well: the links,
  // the requests' headers and the logins that go along with a video.
  check("firefox build: says what goes to VideoCatcher-v2",
    JSON.stringify(mf.browser_specific_settings.gecko.data_collection_permissions.required) === '["authenticationInfo","browsingActivity","websiteContent"]');
  check("firefox build: scripts, gecko, no key", JSON.stringify(mf.background.scripts) === '["common.js","quality.js","recorder.js","check.js","background.js"]' && !mf.key &&
    mf.browser_specific_settings.gecko.id === "videocatcher-v2@burnersen.de" && mf.version === "1.2.3");

  // Texts: both languages have the same keys, and every key used exists.
  const en = JSON.parse(fs.readFileSync(path.join(src, "_locales", "en", "messages.json"), "utf8"));
  const de = JSON.parse(fs.readFileSync(path.join(src, "_locales", "de", "messages.json"), "utf8"));
  check("English and German have the same keys", JSON.stringify(Object.keys(en).sort()) === JSON.stringify(Object.keys(de).sort()));
  const used = new Set();
  for (const f of ["popup.html", "popup.js", "background.js", "manifest.json"]) {
    const s = fs.readFileSync(path.join(src, f), "utf8");
    for (const m of s.matchAll(/data-i18n="([^"]+)"|msg\("([^"]+)"|getMessage\(key\)|__MSG_([A-Za-z]+)__|m\("vc-[a-z]+", \[[^\]]*\], "([^"]+)"\)/g)) {
      const k = m[1] || m[2] || m[3] || m[4];
      if (k && !k.endsWith("_")) used.add(k); // "why_" + a reason: below
    }
  }
  // The reasons a check gives (check.go) all have their words.
  const goCode = ["check.go", "ytdlp_errors.go"].map((f) => fs.readFileSync(path.join(__dirname, "..", f), "utf8")).join("\n");
  const reasons = new Set([...goCode.matchAll(/(?:\bwhy: |Why: |res\.Why, res\.Error = "maybe", |\breturn )"([a-z]+)"/g)].map((m) => m[1]));
  check("the reasons of a check are read out of the program", reasons.size > 15 && reasons.has("slow") && reasons.has("expired"), [...reasons]);
  for (const r of reasons) used.add("why_" + r);
  check("texts are used at all", used.size > 15, [...used]);
  for (const k of used) check(`text "${k}" exists`, k in en);
  for (const [k, v] of Object.entries(de)) check(`German "${k}" without dashes`, !/[\u2013\u2014]/.test(v.message));

  // The scripts load together as the browser loads them: one global scope.
  // A name declared twice stops the second file (see common.js).
  {
    const ev = () => ({ addListener() {} });
    const fake = {
      runtime: { onInstalled: ev(), onMessage: ev(), onConnect: ev(), sendNativeMessage: async () => ({ ok: true }) },
      webRequest: { onSendHeaders: ev(), onHeadersReceived: ev(), onBeforeRequest: ev() },
      tabs: { onRemoved: ev(), onUpdated: ev() }, contextMenus: { onClicked: ev() }, storage: { session: {}, local: {}, onChanged: ev() },
      action: {}, i18n: { getMessage: (k) => k },
    };
    const doc = { addEventListener() {}, getElementById: () => ({}), querySelectorAll: () => [] };
    for (const [name, files] of [["background (Chrome)", ["background.js"]], ["background (Firefox)", ["common.js", "quality.js", "recorder.js", "check.js", "background.js"]], ["popup", ["common.js", "quality.js", "popup.js"]]]) {
      const ctx = vm.createContext({ URL, console, chrome: fake, document: doc, importScripts: undefined });
      if (name === "background (Chrome)") ctx.importScripts = (...all) => all.forEach((f) => vm.runInContext(fs.readFileSync(path.join(src, f), "utf8"), ctx, { filename: f }));
      let err = null;
      try {
        for (const f of files) vm.runInContext(fs.readFileSync(path.join(src, f), "utf8"), ctx, { filename: f });
      } catch (e) {
        err = String(e);
      }
      check(`${name} loads without error`, err === null, err);
    }
  }

  // No page content as markup in the popup.
  const popupJs = fs.readFileSync(path.join(src, "popup.js"), "utf8");
  check("popup never uses innerHTML", !/innerHTML/.test(popupJs));

  if (failures > 0) {
    console.log(failures + " check(s) failed");
    process.exit(1);
  }
})();
