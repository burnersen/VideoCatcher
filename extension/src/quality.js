// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Makes videos out of links. A player loads one film as many links: the list
// of all qualities, the list of each one, the same film as a file next to
// it. For the user that is one video, with qualities to choose from, and the
// links are ways to it: when the first does not work, VideoCatcher goes on
// with the next (ways.go).
//
// Only decides, touches nothing: the popup shows what comes out of it, and
// check.js asks VideoCatcher about it. What cannot be shown to be the same
// film stays a video of its own; an advert must never stand in for a film.
(() => {
  "use strict";

  const { hostOf } = globalThis.vc;

  const usual = [144, 240, 360, 480, 540, 576, 720, 1080, 1440, 2160, 4320];
  // The height in a link's path. Small numbers count only with the "p": they
  // may as well say which episode it is.
  const inPath = /(^|[^0-9])(2160|1440|1080|720|576|540|480|360|(?:240|144)(?=p))(?=p?(?![0-9]))/gi;

  // nameOf is what people call a size: 1920 x 800 is "1080", a film cut to
  // cinema format has its lines missing, not its quality.
  function nameOf(width, height) {
    const long = Math.max(width || 0, height || 0), short = width ? Math.min(width, height) : height;
    const lines = Math.max(short, Math.round((long === short ? 0 : long) * 9 / 16));
    const near = usual.find((n) => Math.abs(n - lines) <= n * 0.04);
    return near || (width ? lines : height);
  }

  // variants reads the qualities out of an HLS master list: the size and
  // rate of each, and all the lists it names, also those of the sound.
  function variants(text, base) {
    const out = { sizes: [], links: [] };
    const link = (s) => { try { out.links.push(new URL(s, base).href); } catch (e) { /* not a link: the list's own problem */ } };
    let next = null;
    for (const line of String(text || "").split(/\r?\n/)) {
      if (line.startsWith("#EXT-X-STREAM-INF:")) {
        const size = /RESOLUTION=(\d+)x(\d+)/.exec(line), rate = /[:,]BANDWIDTH=(\d+)/.exec(line), mean = /AVERAGE-BANDWIDTH=(\d+)/.exec(line);
        next = { w: size ? Number(size[1]) : 0, h: size ? Number(size[2]) : 0, rate: Math.round(Number((mean || rate || [0, 0])[1]) / 1000) };
        if (next.h > 0) out.sizes.push(next);
      } else if (line.startsWith("#EXT-X-MEDIA:")) {
        const uri = /URI="([^"]+)"/.exec(line);
        if (uri) link(uri[1]);
      } else if (next && line.trim() && !line.startsWith("#")) {
        link(line.trim());
        next = null;
      }
    }
    return out;
  }

  // sameLength: two ways to one film are equally long, nearly to the second.
  const sameLength = (a, b) => a > 0 && b > 0 && Math.abs(a - b) <= Math.max(1.5, 0.001 * Math.max(a, b));

  // patternOf is a link without its height ("film_720.mp4", "film_1080.mp4"),
  // or "" for one that names none. What stands behind the "?" counts only
  // when the path itself hardly names the film.
  function patternOf(url) {
    try {
      const u = new URL(url);
      const path = u.pathname.replace(inPath, "$1#");
      if (path === u.pathname) return "";
      const says = path.replace(/\.\w+$/, "").replace(/[^a-z0-9]/gi, "").length >= 8;
      return u.host + path + (says ? "" : u.search);
    } catch (e) {
      return "";
    }
  }
  function heightInPath(url) {
    try {
      const all = [...new URL(url).pathname.matchAll(inPath)];
      return all.length > 0 ? Number(all[all.length - 1][2]) : 0;
    } catch (e) {
      return 0;
    }
  }

  // Opened by the player, or only named by the page.
  const opened = (x) => x.via !== "named" && x.via !== "dom";

  // sizesOf lists the qualities behind one link: what the check found, what
  // the list or manifest says, or the one size of a file.
  function sizesOf(x, check) {
    let all = x.sizes || [];
    if (all.length === 0 && check && check.qualities) all = check.qualities.map((q) => ({ w: q.width || 0, h: q.height, rate: q.rate || 0, size: q.size || 0 }));
    if (all.length === 0) {
      const h = x.height || (x.kind === "embed" ? 0 : heightInPath(x.url));
      if (h) all = [{ w: x.width || 0, h, rate: 0 }];
    }
    const best = new Map();
    for (const q of all) {
      const lines = nameOf(q.w, q.h), old = best.get(lines);
      if (lines > 0 && (!old || q.rate > old.rate)) best.set(lines, { ...q, lines });
    }
    return [...best.values()].sort((a, b) => b.lines - a.lines);
  }

  // How a quality is measured in bytes: said by the server, or worked out of
  // its rate ("about").
  function bytesOf(q, x, only, duration) {
    if (q.size > 0) return { size: q.size };
    if (only && x.size > 0 && (x.kind === "video" || x.kind === "audio")) return { size: x.size };
    if (q.rate > 0 && duration > 0) return { size: q.rate * 125 * duration, about: true };
    return { size: 0 };
  }

  // videos turns what a tab found into its videos, the best first. Each has
  //   links      the ways to it, the best first (items of the tab's list)
  //   qualities  [{ lines, h, size, about, link }], the best first; "link" is
  //              the way that has it, "h" what VideoCatcher is asked for
  //   duration, live, kind, page, state (of the check: yes, no, maybe,
  //   running or "") and check, what the check of the first link said.
  // checks is { url: result } (check.js), texts the player's lists.
  function videos(items, texts, checks) {
    const known = checks || {};
    const all = items || [];
    const sound = all.some((x) => x.tracks === "a"), picture = all.some((x) => x.tracks === "v");
    const list = all.filter((x) => !(picture && x.tracks === "a")).map((x, at) => {
      const text = x.via === "memory" ? x.list : ((texts || []).find((t) => t.url === x.url) || {}).text;
      const v = x.kind === "hls" && x.master !== false && text ? variants(text, x.base || x.url) : null;
      const sizes = v ? v.sizes : (x.qualities || []);
      const c = known[x.url];
      return { ...x, at, sizes, names: v ? v.links : [], hasSound: sound, duration: x.duration || (c && c.duration) || 0, live: x.live || (c && c.live) || false };
    });

    // Which links are one film. Each starts as a group of its own.
    const group = list.map((_, i) => i);
    const find = (i) => { while (group[i] !== i) i = group[i]; return i; };
    const join = (a, b) => { group[Math.max(find(a), find(b))] = Math.min(find(a), find(b)); };
    for (let i = 0; i < list.length; i++) {
      for (let j = i + 1; j < list.length; j++) {
        const a = list[i], b = list[j];
        if ((a.page || "") !== (b.page || "") || a.kind === "embed" || b.kind === "embed" || (a.kind === "audio") !== (b.kind === "audio")) continue;
        const pattern = patternOf(a.url);
        if (a.names.includes(b.url) || b.names.includes(a.url)) join(i, j);
        else if (a.set && a.set === b.set) join(i, j);
        else if (pattern && pattern === patternOf(b.url) && !(a.duration && b.duration && !sameLength(a.duration, b.duration))) join(i, j);
        else if (!a.live && !b.live && sameLength(a.duration, b.duration) && a.duration >= ((a.frameUrl || "") === (b.frameUrl || "") ? 60 : 600)) join(i, j);
      }
    }

    const groups = new Map();
    list.forEach((x, i) => { const g = find(i); groups.set(g, [...(groups.get(g) || []), x]); });
    const out = [...groups.values()].map((links) => {
      const failed = (x) => (known[x.url] && known[x.url].state === "no" ? 1 : 0);
      const most = (x) => (sizesOf(x, known[x.url])[0] || { lines: 0 }).lines;
      // One that was tried and does not work goes last; the list of all
      // qualities before one of them; one the player has opened before one
      // that is only named; the better picture before the worse.
      const part = (x) => (links.some((y) => y !== x && y.names.includes(x.url)) ? 1 : 0);
      links.sort((a, b) => failed(a) - failed(b) || part(a) - part(b) || Number(opened(b)) - Number(opened(a)) || most(b) - most(a) || a.at - b.at);
      const first = links[0];
      const duration = Math.max(...links.map((x) => x.duration || 0));
      const qualities = new Map();
      for (const x of links) {
        const sizes = sizesOf(x, known[x.url]);
        for (const q of sizes) {
          if (!qualities.has(q.lines)) qualities.set(q.lines, { lines: q.lines, h: q.w ? Math.min(q.w, q.h) : q.h, link: x, ...bytesOf(q, x, sizes.length === 1, duration) });
        }
      }
      const check = known[first.url] || null; // the best that is known: a link that works goes first
      return {
        links, duration, qualities: [...qualities.values()].sort((a, b) => b.lines - a.lines),
        kind: first.kind, live: links.some((x) => x.live), page: first.page || "", check, state: check ? check.state : "",
      };
    });

    // The film is what plays, not a trailer named somewhere on the page, and
    // not the advert before it.
    const longest = Math.max(0, ...out.map((v) => (v.page ? 0 : v.duration)));
    const order = (v) => (v.page ? 100 : 0) + (v.kind === "audio" ? 30 : v.kind === "embed" ? 20 : 0) + (v.state === "no" ? 10 : 0) +
      (!v.live && v.duration > 0 && v.duration < 90 && longest > 5 * v.duration ? 6 : 0) + (v.links.some(opened) ? 0 : 3);
    // A stream nobody could read a size of mostly has a good one, a file less.
    const top = (v) => (v.qualities[0] ? v.qualities[0].lines : v.kind === "video" ? 500 : 1000);
    out.sort((a, b) => order(a) - order(b) || top(b) - top(a) || a.links[0].at - b.links[0].at);
    return out;
  }

  // wanted is the quality of a video that fits the settings of the window
  // ("best", "1080" ...): the best that is not more; null when none is known.
  function wanted(video, setting) {
    const most = /^\d+$/.test(setting || "") ? Number(setting) : Infinity;
    return video.qualities.find((q) => q.lines <= most) || video.qualities[video.qualities.length - 1] || null;
  }

  // choose says what to send for a video: the link, the lines to ask for (0:
  // as in the settings) and the other ways to the same film, those nearest
  // to the chosen quality first.
  function choose(video, quality, picked) {
    const link = (quality && quality.link) || video.links[0];
    const far = (x) => {
      const q = quality && video.qualities.filter((y) => y.link === x).map((y) => Math.abs(y.lines - quality.lines)).sort((a, b) => a - b)[0];
      return q === undefined || q === null ? 1e6 : q;
    };
    const others = video.links.filter((x) => x !== link).map((x, i) => ({ x, i })).sort((a, b) => far(a.x) - far(b.x) || a.i - b.i).map((o) => o.x).slice(0, 6);
    return { link, height: picked && quality ? quality.h : 0, others };
  }

  // toCheck picks what may be looked at without being asked: links the
  // player has opened already. One nobody opened may be good for one time
  // only, and a look would use it up; it is tried only where another link of
  // the same server has shown that it opens again. Players of other sites
  // are looked at only when nothing else was found.
  // For each video it is the way that would be sent, and where that one may
  // not be opened, the one the player has opened.
  const checkAtOnce = 6;
  const againAfterMs = 10 * 60 * 1000;
  function toCheck(found, checks, now, setting) {
    const fresh = (x) => { const c = checks[x.url]; return !c || now - (c.at || 0) > againAfterMs; };
    const proven = new Set(Object.entries(checks).filter(([, c]) => c.state === "yes" && c.by === "link" && c.again).map(([url]) => hostOf(url)));
    const here = found.filter((v) => !v.page && v.kind !== "audio");
    const real = here.filter((v) => v.kind !== "embed");
    const out = [];
    for (const v of (real.length > 0 ? real : here).slice(0, checkAtOnce)) {
      const may = (x) => opened(x) || x.kind === "embed" || proven.has(hostOf(x.url));
      const x = [choose(v, wanted(v, setting)).link, ...v.links].find(may);
      if (x && fresh(x)) out.push(x.url);
    }
    return out;
  }

  globalThis.vcQuality = { videos, wanted, choose, toCheck, nameOf, variants, opened };
})();
