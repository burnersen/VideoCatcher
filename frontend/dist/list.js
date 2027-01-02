// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Around the list of downloads: which ones are shown (tabs and search), in
// what order, which are marked and what the buttons above do with those. The
// rows themselves are in jobs.js.
//
// The order (the user's wish of 30.12.2026): what loads is always at the
// top, the one that began first above all others; then what waits for the
// user, then what waits in line, then what is finished, the newest first.
// Only the finished ones can be sorted another way.
"use strict";

/* global t, esc, ui, placeOf, hostOf */

const tabs = {
  all: () => true,
  run: (j) => placeOf(j) === 3,
  wait: (j) => placeOf(j) === 2 || placeOf(j) === 1,
  done: (j) => j.status === "done",
  bad: (j) => j.status === "failed" || j.status === "cancelled",
};
const sorts = ["date", "name", "size", "site", "state"];
const sortPlace = "vc-sort"; // in the memory of this browser ("vc2-sort" before 1.0.0)

// time: a moment from Go as a number that can be compared; none is 0.
function time(iso) {
  const n = Date.parse(iso || "");
  return n > 0 ? n : 0;
}

// Go says "began" since beta 19; a download from before has only "started".
const beganAt = (j) => time(j.began) || time(j.started) || Infinity;

const compare = {
  date: (a, b) => time(b.ended) - time(a.ended),
  name: (a, b) => String(a.title || a.url).localeCompare(String(b.title || b.url), globalThis.vcLang(), { numeric: true }),
  size: (a, b) => (b.size || 0) - (a.size || 0),
  site: (a, b) => hostOf(a.url).localeCompare(hostOf(b.url)),
  state: (a, b) => (a.status === "done") - (b.status === "done") || String(b.status).localeCompare(String(a.status)),
};

Object.assign(ui, {
  tab: "all",
  sort: { by: "date", turned: false },
  marked: new Set(), // ids of the marked downloads
  lastMark: "", // where a mark with Shift begins
  drawnTabs: "",

  wireList(on) {
    try {
      const s = JSON.parse(globalThis.localStorage.getItem(sortPlace) || globalThis.localStorage.getItem("vc2-sort"));
      if (s && sorts.includes(s.by)) this.sort = { by: s.by, turned: !!s.turned };
    } catch (_) {
      // no memory in this browser: the usual order
    }
    on("jobs", "click", (e) => this.onJobsClick(e));
    for (const type of ["beforetoggle", "toggle"]) {
      for (const id of ["jobs", "sort-menu", "menu-sheet"]) this.el(id).addEventListener(type, (e) => this.placeMenu(e), true); // it does not bubble
    }
    on("sort-menu", "beforetoggle", (e) => { if (e.newState === "open") this.fillSortMenu(); });
    on("menu-sheet", "beforetoggle", (e) => { if (e.newState === "open") this.fillMenu(); });
    on("menu-sheet", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-for]") : null;
      if (!b) return null;
      this.el("menu-sheet").hidePopover();
      return this.el(b.dataset.for).click();
    });
    const sortClick = (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-sort]") : null;
      if (!b) return;
      const by = b.dataset.sort;
      if (by === "turn") this.sortBy(this.sort.by, !this.sort.turned);
      // The head of a column turns its order round with the second click.
      else this.sortBy(by, e.currentTarget === this.el("table-head") && by === this.sort.by && !this.sort.turned);
      if (this.el("sort-menu").hidePopover) this.el("sort-menu").hidePopover();
    };
    on("sort-menu", "click", sortClick);
    on("table-head", "click", sortClick);
    on("mark-all", "change", () => this.markAll(!!this.el("mark-all").checked));
    on("tabs", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-tab]") : null;
      if (!b) return;
      this.tab = b.dataset.tab;
      this.renderJobs();
    });
    on("jobs-search", "input", () => {
      this.filter = this.el("jobs-search").value.trim().toLowerCase();
      this.renderJobs();
    });
    on("clear-done", "click", () => this.clearFinished());
    on("retry-failed", "click", () => this.retryFailed());
    on("tb-resume", "click", () => this.withMarked(this.canResume, (app, j) => (j.status === "paused" ? app.Resume(j.id) : app.Retry(j.id))));
    on("tb-pause", "click", () => this.withMarked(this.canPause, (app, j) => app.Pause(j.id)));
    on("tb-device", "click", () => this.withMarked(this.oneFile, async (_, j) => {
      await this.toDevice(j.id, 0);
      await new Promise((go) => { setTimeout(go, 700); }); // a browser drops downloads that begin all at once
    }));
    on("tb-show", "click", () => this.withMarked(this.oneFile, (app, j) => app.ShowFile(j.id, 0)));
    on("tb-remove", "click", () => this.withMarked(this.canRemove, async (app, j) => {
      await app.Remove(j.id);
      this.jobs.delete(j.id);
    }).then(() => this.renderJobs()));
  },

  // --- the order ---

  // inOrder gives the groups of the list from top to bottom: their heading
  // and the downloads in them.
  inOrder(list) {
    const next = (j) => (j.next ? 0 : 1);
    const added = (a, b) => time(a.added) - time(b.added);
    const by = this.sort.turned ? (a, b) => compare[this.sort.by](b, a) : compare[this.sort.by];
    const group = (place, order) => list.filter((j) => placeOf(j) === place).sort(order);
    return [
      [t("list.runs"), group(3, (a, b) => beganAt(a) - beganAt(b) || added(a, b))],
      [t("list.you"), group(2, (a, b) => (b.status === "confirm") - (a.status === "confirm") || added(a, b))],
      [t("list.waits"), group(1, (a, b) => next(a) - next(b) || added(a, b))],
      [this.sort.by === "date" ? t(this.sort.turned ? "list.oldest" : "list.newest") : t("list.sorted", { s: t("sort." + this.sort.by) }),
        group(0, (a, b) => by(a, b) || time(b.ended) - time(a.ended))],
    ].filter(([, jobs]) => jobs.length > 0);
  },

  // orderKey: as long as it is the same, a download keeps its place.
  orderKey(j) {
    return placeOf(j) > 0 ? [placeOf(j), j.status === "confirm", !!j.next].join() : [0, j.status, j.ended, j.size, j.title].join();
  },

  sortBy(by, turned) {
    this.sort = { by, turned };
    try {
      globalThis.localStorage.setItem(sortPlace, JSON.stringify(this.sort));
    } catch (_) {
      // then only until the page is loaded again
    }
    this.fillSortSelect();
    this.renderJobs();
  },

  fillSortSelect() {
    this.fillSelect("set-sort", sorts, (s) => t(s === "date" ? "sort.usual" : "sort." + s));
    this.el("set-sort").value = this.sort.by;
  },

  fillSortMenu() {
    this.el("sort-menu").innerHTML = `<p class="hint-small">${esc(t("sort.hint"))}</p>` + sorts.map((s) =>
      `<button type="button" class="ghost small" data-sort="${s}"${s === this.sort.by ? ' aria-current="true"' : ""}>${esc(t(s === "date" ? "sort.usual" : "sort." + s))}</button>`).join("") +
      `<hr><button type="button" class="ghost small" data-sort="turn">${globalThis.vcIcon("sort")}${esc(t("sort.turn"))}</button>`;
  },

  // --- what is shown ---

  // renderTabs: how many there are of each kind. A tab without any goes, and
  // whoever was in it sees all again.
  renderTabs() {
    const all = [...this.jobs.values()];
    const counts = Object.entries(tabs).map(([name, fits]) => [name, all.filter(fits).length]);
    if (this.tab !== "all" && !counts.find(([name]) => name === this.tab)[1]) {
      this.tab = "all";
      this.renderJobs();
      return;
    }
    const html = counts.filter(([name, n]) => name === "all" || n > 0).map(([name, n]) =>
      `<button type="button" data-tab="${name}" aria-pressed="${name === this.tab}">${esc(t("tab." + name))} <span class="num">${n}</span></button>`).join("");
    if (html !== this.drawnTabs) this.el("tabs").innerHTML = html; // else a click on one could get lost
    this.drawnTabs = html;
  },

  inTab(j) {
    return tabs[this.tab](j);
  },

  // --- marks, and the buttons for them ---

  canResume: (j) => ["paused", "failed", "cancelled"].includes(j.status),
  canPause: (j) => j.status === "waiting" || (j.status === "running" && !j.live),
  canRemove: (j) => j.status !== "running",
  oneFile: (j) => j.status === "done" && (j.files || []).length === 1,

  markedJobs() {
    return this.order.filter((id) => this.marked.has(id)).map((id) => this.jobs.get(id)).filter(Boolean);
  },

  showMark(id) {
    const on = this.marked.has(id);
    this.el("job-" + id).classList[on ? "add" : "remove"]("marked");
    this.el("job-" + id + "-mark").checked = on;
  },

  // markRow: a click marks this one alone, with Ctrl or in the box also
  // this one, with Shift all from the last one to here.
  markRow(id, more, range) {
    const before = [...this.marked];
    const from = this.order.indexOf(this.lastMark);
    if (range && from >= 0) {
      globalThis.getSelection().removeAllRanges(); // Shift marks text as well
      const to = this.order.indexOf(id);
      for (const x of this.order.slice(Math.min(from, to), Math.max(from, to) + 1)) this.marked.add(x);
    } else {
      const was = this.marked.has(id);
      const alone = was && this.marked.size === 1;
      if (!more) this.marked.clear();
      if (more ? was : alone) this.marked.delete(id);
      else this.marked.add(id);
      this.lastMark = id;
    }
    for (const x of new Set([...before, ...this.marked])) if (this.shown.has(x)) this.showMark(x);
    this.renderToolbar();
  },

  markAll(on) {
    this.marked = new Set(on ? this.order : []);
    for (const id of this.order) this.showMark(id);
    this.renderToolbar();
  },

  renderToolbar() {
    const m = this.markedJobs();
    for (const [id, fits] of [["tb-resume", this.canResume], ["tb-pause", this.canPause], ["tb-device", this.oneFile], ["tb-remove", this.canRemove]]) {
      this.el(id).disabled = !m.some(fits);
    }
    this.el("tb-show").disabled = m.length !== 1 || !this.oneFile(m[0]);
    this.el("mark-all").checked = m.length > 0 && m.length === this.order.length;
    this.el("mark-all").indeterminate = m.length > 0 && m.length < this.order.length;
  },

  async withMarked(fits, what) {
    const app = this.backend();
    if (!app) return;
    try {
      for (const j of this.markedJobs().filter(fits)) await what(app, j);
    } catch (err) {
      this.showError(err);
    }
  },

  // fillMenu: where the buttons have no room, they are in one menu. Each
  // entry clicks the button it stands for, and only what would do something
  // is there.
  fillMenu() {
    const entry = ([id, sign, key]) => (this.el(id).hidden || this.el(id).disabled ? "" :
      `<button type="button" class="ghost small" data-for="${id}">${globalThis.vcIcon(sign)}${esc(t(key))}</button>`);
    const list = [["pause-all", "pause", "jobs.pauseAll"], ["resume-all", "play", "jobs.resumeAll"], ["retry-failed", "retry", "jobs.retryFailed"],
      ["clear-done", "tidy", "jobs.clear"], ["open-folder", "folder", "jobs.openFolder"]].map(entry).join("");
    const space = this.el("space").textContent;
    this.el("menu-sheet").innerHTML = [["open-settings", "gear", "settings.open"], ["open-repair", "wrench", "rp.open"], ["open-history", "clock", "log.title"]].map(entry).join("") +
      (list ? "<hr>" + list : "") + (space ? `<p class="hint-small">${esc(space)}</p>` : "");
  },
});
