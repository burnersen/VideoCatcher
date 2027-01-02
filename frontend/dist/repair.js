// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The window "Repair videos" (repairs.go): choose videos or a folder, see
// what is wrong with each, tick, repair. This file adds its part to the
// "ui" object of app.js, like jobs.js.
//
// File names are put into the page with esc(), like in app.js.
"use strict";

/* global t, esc, ui, formatSize */

// canRepair: a fault that goes without converting.
const canRepair = (f) => !f.convert && !f.hopeless;

// The rows shown; what is behind them is told as a number.
const maxRepairShown = 500;

// isFaulty: these stand at the top; in a large folder nobody looks for them.
const isFaulty = (f) => (f.findings || []).length > 0;

Object.assign(ui, {
  films: [], // RepairItem from Go
  filmNews: new Map(), // id -> what the last event said
  filmsShown: new Set(), // ids that have a row
  filmTicks: new Map(), // id -> ticked by hand (true, false)

  wireRepair(on) {
    const ask = (method) => async () => {
      const app = this.backend();
      if (!app) return;
      this.clearError("rp-error");
      try {
        this.repairShow(await app[method]());
      } catch (err) {
        this.showError(err, "rp-error");
      }
    };
    on("open-repair", "click", () => { this.el("repair").showModal(); this.renderRepair(); return ask("RepairList")(); });
    on("rp-close", "click", () => this.el("repair").close());
    on("rp-files", "click", () => this.addFilms(true));
    on("rp-folder", "click", () => this.addFilms(false));
    on("rp-stop", "click", ask("RepairStop"));
    on("rp-clear", "click", () => { this.filmTicks.clear(); this.filmNews.clear(); return ask("RepairClear")(); });
    on("rp-start", "click", () => this.startRepair());
    on("rp-list", "change", (e) => {
      const box = e.target;
      if (!box || box.type !== "checkbox") return;
      this.filmTicks.set(box.dataset.id, box.checked);
      this.repairButtons();
    });
    on("rp-list", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-show]") : null;
      if (b) this.backend().RepairShow(b.dataset.show).catch((err) => this.showError(err, "rp-error"));
    });
  },

  // addFilms: videos, or a folder with everything below it.
  async addFilms(videos) {
    this.clearError("rp-error");
    try {
      const paths = await this.pick(this.el("folder").value, videos);
      if (paths) this.repairShow(await this.backend().RepairAdd(paths));
    } catch (err) {
      this.showError(err, "rp-error");
    }
  },

  repairShow(list) {
    // An event can be here before the answer that has the list.
    this.films = (list || []).map((f) => {
      const n = this.filmNews.get(f.id);
      return n && n.rev > f.rev ? n : f;
    });
    this.renderRepair();
  },

  // repairChanged: Go tells about one video of the list. Only its row
  // changes, or a click on another would be lost.
  repairChanged(f) {
    this.filmNews.set(f.id, f);
    const i = this.films.findIndex((x) => x.id === f.id);
    if (i < 0 || this.films[i].rev > f.rev) return;
    const row = isFaulty(f) === isFaulty(this.films[i]) && this.filmsShown.has(f.id) ? this.el("rp-" + f.id) : null;
    this.films[i] = f;
    if (!row) {
      this.renderRepair();
      return;
    }
    row.outerHTML = this.filmRow(f);
    this.repairCounts();
  },

  repairable(f) {
    return (f.state === "faulty" || f.state === "failed") && (f.findings || []).some(canRepair);
  },

  // ticked: as the user said; before that only what is proved and matters.
  ticked(f) {
    if (!this.repairable(f)) return false;
    if (this.filmTicks.has(f.id)) return this.filmTicks.get(f.id);
    const faults = f.findings.filter(canRepair);
    return f.state === "faulty" && faults.every((x) => x.sure) && faults.some((x) => !x.slight);
  },

  faultText(x) {
    const number = (n) => Number(n || 0).toLocaleString(globalThis.vcLang(), { maximumFractionDigits: 3 });
    const s = t("rp.f." + x.fault, { from: number(x.from), to: number(x.to), cycle: x.cycle || 0 });
    return x.sure ? s : t("rp.likely") + ": " + s;
  },

  filmRow(f) {
    const faults = f.state === "sound" || f.state === "done" ? [] : (f.findings || []);
    const state = f.state === "faulty" && !this.repairable(f) ? "" : t("rp.st." + f.state, { p: f.percent, f: f.result });
    const cls = f.state === "sound" || f.state === "done" ? "ok" : f.state === "failed" || f.state === "unreadable" || f.state === "unknown" ? "bad" : "";
    const box = this.repairable(f) ? `<input type="checkbox" data-id="${esc(f.id)}" aria-label="${esc(f.name)}"${this.ticked(f) ? " checked" : ""}>` : "<span></span>";
    return `<li id="rp-${esc(f.id)}" data-id="${esc(f.id)}" title="${esc(f.path)}">${box}` +
      `<span class="name">${esc(f.name)}<span class="muted">${esc(formatSize(f.size))}</span></span>` +
      (this.away ? "<span></span>" : `<button type="button" class="ghost small" data-show="${esc(f.id)}">${esc(t("rp.show"))}</button>`) +
      `<span class="what">${faults.map((x) => `<span class="fault${canRepair(x) && !x.slight ? " bad" : ""}">${esc(this.faultText(x))}</span>`).join("")}` +
      `${state ? `<span class="${cls}">${esc(state)}</span>` : ""}${f.error ? ` <span>${esc(f.error.slice(0, 300))}</span>` : ""}</span></li>`;
  },

  renderRepair() {
    const all = this.films.filter(isFaulty).concat(this.films.filter((f) => !isFaulty(f)));
    const shown = all.slice(0, maxRepairShown);
    this.filmsShown = new Set(shown.map((f) => f.id));
    this.el("rp-list").innerHTML = shown.map((f) => this.filmRow(f)).join("") +
      (all.length > shown.length ? `<li><span></span><span class="muted">+ ${all.length - shown.length}</span></li>` : "");
    this.repairCounts();
  },

  repairCounts() {
    const n = this.films.length;
    const left = this.films.filter((f) => f.state === "waiting" || f.state === "looking").length;
    this.el("rp-counts").textContent = n === 0 ? "" : left > 0 ? t("rp.counts.look", { n, left }) : t("rp.counts", { n, f: this.films.filter(isFaulty).length });
    this.repairButtons();
  },

  repairButtons() {
    const n = this.films.filter((f) => this.ticked(f)).length;
    const start = this.el("rp-start");
    start.disabled = n === 0;
    start.textContent = n === 0 ? t("rp.start") : t("rp.start.n", { n });
    this.el("rp-stop").hidden = !this.films.some((f) => ["waiting", "looking", "queued", "repairing"].includes(f.state));
    this.el("rp-clear").hidden = this.films.length === 0;
  },

  async startRepair() {
    const app = this.backend();
    if (!app) return;
    this.clearError("rp-error");
    try {
      const ids = this.films.filter((f) => this.ticked(f)).map((f) => f.id);
      this.repairShow(await app.RepairStart(ids, t("rp.word")));
    } catch (err) {
      this.showError(err, "rp-error");
    }
  },
});
