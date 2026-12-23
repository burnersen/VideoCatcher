// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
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

  // make returns the memory for the player of one frame.
  function make() {
    const films = []; // a player shows adverts in between, and comes back to the film

    function filmOf(length) {
      let film = films.find((f) => Math.abs(f.length - length) < 6);
      if (!film) films.push(film = { length, loaded: [], reach: 0, height: 0, since: 0, to: 0, at: 0, seen: 0, tries: 0, wait: 0, off: false });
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
      film.seen = v.at;
      // How far this player loads ahead. A third of that is kept, so the
      // picture does not stop at every part a slow site is late with (some
      // players then take a worse quality), and the player still loads on.
      const here = v.ranges.find((r) => r[0] <= v.at + 0.1 && r[1] >= v.at);
      if (here) film.reach = Math.max(film.reach, here[1] - v.at);
      const keep = Math.min(near[1], Math.max(near[0], film.reach / 3));
      if (now < film.wait) return null;
      film.loaded = join(film.loaded, v.ranges);
      if (v.paused) return null;
      if (!film.since) film.since = now;
      const to = upTo(film);
      if (Math.abs(to - film.to) > 0.25) Object.assign(film, { to, at: now, tries: 0 });
      if (film.off) return { play: true };
      if (now - film.since < settle || v.seeking || late > maxLate || to >= film.length - hole) return null;
      const want = Math.max(0, to - keep);
      if (v.at >= want - near[0] && v.at <= to + hole) {
        // In place: the player's turn. A part that does not come although
        // later ones are there is given up; the program says that it lacks.
        if (now - film.at > patience && gap(film)) skip(film);
        return null;
      }
      if (++film.tries > 4) {
        // The page takes the picture back every time.
        if (gap(film)) skip(film);
        else film.off = true;
        return null;
      }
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
      // whole says whether a film of this length was loaded from start to end.
      whole(length) {
        const film = films.find((f) => Math.abs(f.length - length) < 6);
        return !film || film.off || upTo(film) >= film.length - 6;
      },
      // loaded is how far the film of this length is there, for the popup.
      loaded(length) {
        const film = films.find((f) => Math.abs(f.length - length) < 6);
        return film ? upTo(film) : 0;
      },
    };
  }

  globalThis.vcAhead = { make };
})();
