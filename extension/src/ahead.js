// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// How a recording gets through a film faster than anybody can watch it. A
// player loads only some seconds ahead of the picture and then waits. So the
// picture is moved to just before the end of what is loaded, again and
// again, never behind it: the player loads on without a break, as fast as
// the line and the site allow, and no part of the film is left out.
//
// This file only decides where to go; content.js asks it several times a
// second and moves the picture. It is loaded before content.js and knows
// neither the page nor the browser, so player_check.js can try it alone.
//
//   make   the way through the film, also when the page was loaded anew in
//          the middle (known: what was there before) and with an upper limit
//          for how fast it goes
//   pace   how fast a video plays that cannot be moved like that
//   care   what to do when nothing goes on any more: a player that hangs, or
//          one the site has paused
(() => {
  "use strict";

  const near = [2, 10]; // seconds the picture stays before the end of what is loaded, at least and at most
  const minFilm = 90;   // shorter videos are adverts and previews: they play as they are
  const settle = 8000;  // ms a film plays first: time to choose the quality
  const hole = 1;       // seconds that are no hole yet, as in mediaparts.go
  const patience = 20000; // ms to wait for a part before it is given up
  const maxLate = 32 * 1024 * 1024; // bytes that may wait to be written

  // join adds ranges ([from, to], seconds) to a list and closes what is no hole.
  function join(list, more) {
    const all = [...list, ...more].sort((a, b) => a[0] - b[0]);
    const out = [];
    for (const [from, to] of all) {
      const last = out[out.length - 1];
      if (last && from <= last[1] + hole) last[1] = Math.max(last[1], to);
      else out.push([from, to]);
    }
    return out;
  }

  const sum = (list) => list.reduce((n, r) => n + r[1] - r[0], 0);

  // make returns the memory for the player of one frame. known are the films
  // of this recording from before the page was loaded anew (memory), limit is
  // how many times faster than the film it may go at most.
  function make(known, limit) {
    const most = limit > 0 ? limit : Infinity;
    const films = []; // a player shows adverts in between, and comes back to the film
    for (const k of known || []) {
      Object.assign(filmOf(k.length), { height: k.height || 0, loaded: join([], k.loaded || []), again: true, back: true });
    }

    function filmOf(length) {
      let film = films.find((f) => Math.abs(f.length - length) < 6);
      if (!film) films.push(film = { length, loaded: [], reach: 0, height: 0, since: 0, to: 0, at: 0, seen: 0, tries: 0, wait: 0, off: false,
        again: false, back: false, came: 0, hold: 0, falls: 0, low: false, base: 0, baseAt: 0, went: -1 });
      return film;
    }

    // upTo is the first place that was not loaded yet.
    const upTo = (film) => (film.loaded.length > 0 && film.loaded[0][0] <= hole ? film.loaded[0][1] : 0);

    // next says what to do now: { to } moves the picture there, { play: true }
    // lets the video play on by itself (faster, if that is wanted), null
    // changes nothing, { drop } wants the player's store emptied up to there
    // first. now is a time in ms; v what the video element says:
    // at, length, height, paused, seeking, ranges ([[from, to], ...]), and
    // whether it is raw: pieces without a time of their own must come in the
    // order of the film, so nothing is loaded twice or later; late how many
    // bytes are still on their way to the disk.
    function next(now, v, late) {
      if (!Number.isFinite(v.length) || v.length <= 0) return null; // live, or not known yet
      if (v.length < minFilm) return { play: true };
      const film = filmOf(v.length);
      if (v.raw) {
        const here = v.ranges.find((r) => r[0] <= v.at + 0.1 && r[1] >= v.at);
        v = { ...v, ranges: here ? [[0, here[1]]] : [] };
      } else if (film.again && v.height > 0 && v.height < film.height && now - (film.came = film.came || now) < 30000) {
        // The page was loaded anew, and the player begins with a small
        // picture again: the place where it goes on waits for the good one.
        return null;
      } else if (v.height > film.height) {
        // Players begin with a small picture and get better, or the user
        // chose a better one. A film of two sizes is no good: what came
        // before is taken out of the player's store, and what is not there
        // any more it loads once more, now in the better quality.
        const drop = v.at - film.seen < 1 ? film.seen : v.at;
        const first = film.height === 0;
        Object.assign(film, { height: v.height, loaded: [], wait: now + 1000 });
        if (!first && drop > 0) return { drop };
      }
      film.again = false;
      film.seen = v.at;
      // The player takes a worse picture: the line does not keep up. It gets
      // some time to fill its store, so the good picture comes back.
      const low = v.height > 0 && v.height < film.height;
      if (low && !film.low && film.falls < 3) film.hold = now + 10000 * 2 ** film.falls++;
      film.low = low;
      // How far this player loads ahead. A third of that is kept, so the
      // picture does not stop at every part a slow site is late with (some
      // players then take a worse quality), and the player still loads on.
      const here = v.ranges.find((r) => r[0] <= v.at + 0.1 && r[1] >= v.at);
      if (here) film.reach = Math.max(film.reach, here[1] - v.at);
      const keep = Math.min(near[1], Math.max(near[0], film.reach / 3));
      if (now < film.wait) return null;
      film.loaded = join(film.loaded, v.ranges);
      if (v.paused) return null;
      if (!film.since) Object.assign(film, { since: now, base: v.at, baseAt: now });
      const to = upTo(film);
      if (Math.abs(to - film.to) > 0.25) Object.assign(film, { to, at: now, tries: 0 });
      if (film.off) return { play: true };
      if (now - film.since < settle || v.seeking || late > maxLate || to >= film.length - hole) return null;
      let want = Math.max(0, to - keep);
      if (most < Infinity && !film.back) {
        // Not faster than the user wants it: in small steps.
        if (film.went >= 0 && v.at >= film.went - 1) Object.assign(film, { tries: 0, went: -1 });
        if (v.at < want) want = Math.max(v.at, Math.min(want, film.base + (now - film.baseAt) / 1000 * most));
      }
      if (v.at >= want - near[0] && v.at <= to + hole) {
        // In place: the player's turn. A part that does not come although
        // later ones are there is given up; the program says that it lacks.
        if (now - film.at > patience && gap(film)) skip(film);
        return null;
      }
      if (now < film.hold && v.at < want) return null;
      if (++film.tries > 4) {
        // The page takes the picture back every time.
        if (gap(film)) skip(film);
        else film.off = true;
        return null;
      }
      if (film.back || want < v.at) Object.assign(film, { back: false, base: want, baseAt: now });
      film.went = want;
      return { to: want };
    }

    const gap = (film) => film.loaded.length > 1 || (film.loaded.length === 1 && film.loaded[0][0] > hole);

    // skip closes the first hole although nothing was loaded for it.
    function skip(film) {
      const [first, ...rest] = film.loaded;
      if (first[0] > hole) film.loaded = [[0, first[1]], ...rest];
      else film.loaded = [[first[0], rest[0][1]], ...rest.slice(1)];
    }

    return {
      next,
      // saw only notes what is there, for a recording that plays as it is.
      saw(length, ranges) {
        if (!(length >= minFilm) || !Number.isFinite(length)) return;
        const film = filmOf(length);
        film.loaded = join(film.loaded, ranges);
      },
      // memory is what make can go on with, the longest films first.
      memory: () => films.filter((f) => f.loaded.length > 0).sort((a, b) => b.length - a.length).slice(0, 4)
        .map((f) => ({ length: f.length, height: f.height, loaded: f.loaded.slice(0, 50) })),
      // returns says whether this film was begun before the page was loaded
      // anew, and the picture is not back at its place yet.
      returns: (length) => films.some((f) => Math.abs(f.length - length) < 6 && f.back),
      // whole says whether a film of this length was loaded from start to end.
      whole(length) {
        const film = films.find((f) => Math.abs(f.length - length) < 6);
        return !film || film.off || upTo(film) >= film.length - 6;
      },
      // loaded is how much of the film of this length is there, for the popup.
      loaded(length) {
        const film = films.find((f) => Math.abs(f.length - length) < 6);
        return film ? Math.min(sum(film.loaded), film.length) : 0;
      },
    };
  }

  // pace says how fast a video plays that cannot be moved: slower when the
  // player does not keep up or takes a worse picture, faster when all goes
  // well. limit is what the user allows; browsers take 16 at most.
  function pace(limit) {
    const most = Math.min(16, limit > 0 ? limit : 16);
    let cap = most, rate = 1, good = 0, best = 0, src = null;
    // now in ms; v: src, height, ready (seconds loaded ahead of the picture),
    // left (seconds to the end).
    return (now, v) => {
      if (v.src !== src) [src, best, good, cap, rate] = [v.src, 0, now, most, Math.min(4, most)];
      const worse = v.height > 0 && v.height < best;
      if (v.height > 0) best = v.height;
      if (worse) cap = Math.max(1, rate * 0.7);
      if (worse || (v.ready < Math.min(0.5 * rate, v.left) && now - good > 1000)) {
        rate = Math.max(1, Math.min(rate * 0.7, cap));
        good = now;
      } else if (now - good > 8000 && v.ready >= Math.min(3 * rate, v.left)) {
        rate = Math.min(cap, rate * 1.25);
        good = now;
      }
      return Math.round(rate * 100) / 100;
    };
  }

  const hangs = 90000;   // ms without a new piece while the picture stands still: the player hangs
  const breaks = 15000;  // the same after the player said that it cannot go on
  const pauses = 45000;  // ms a video stands paused by the site: longer than an advert
  const starts = 5000;   // the same right after the page was loaded anew for the recording

  // care looks after one recording. before is how often the page was loaded
  // anew already without getting any further: each time it waits longer.
  function care(before, back) {
    const longer = 2 ** Math.min(before || 0, 3);
    let fed = -1, since = 0, asked = false;
    let paused = 0, started = 0, ever = false, byUser = false, soon = false, tries = 0;
    // now in ms; v: fed (bytes the player has fed so far), paused, ended,
    // failed (it says it cannot go on), ready (seconds loaded ahead of the
    // picture), whole (the film is there), other (another video plays: an
    // advert), touched (when the user last clicked or pressed a key; ms).
    return (now, v) => {
      if (v.ended || v.whole) return null;
      if (since === 0 || v.fed !== fed || (!v.failed && (v.paused || v.ready > 1))) [fed, since] = [v.fed, now];
      if (!asked && now - since > (v.failed ? breaks : hangs) * longer) {
        asked = true;
        return "reload";
      }
      if (!v.paused) {
        if (!started) started = now;
        if (now - started > 60000) tries = 0;
        ever = true;
        paused = 0;
        return null;
      }
      if (!paused) {
        paused = now;
        byUser = v.touched > 0 && now - v.touched < 3000;
        soon = tries > 0 && now - started < 10000;
      }
      if (v.other) paused = now;
      // The first start is the user's, who also chooses the quality.
      if (byUser || tries >= 6 || !(ever || back) || now - paused < (soon || !ever ? starts : pauses)) return null;
      [paused, started, soon] = [now, 0, true];
      return ++tries % 2 === 1 ? "play" : "click";
    };
  }

  globalThis.vcAhead = { make, pace, care };
})();
