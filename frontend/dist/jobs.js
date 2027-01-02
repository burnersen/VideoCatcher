// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The list of downloads: what a row shows and its buttons; the order, the
// tabs and the marks are in list.js. This file adds its part to the "ui" object of app.js, which index.html loads
// first; both share one name space (esc, t, formatSize ... come from there).
//
// Everything that comes from a web site (titles, file names, links) is put
// into the page with esc(), like in app.js.
"use strict";

/* global t, esc, ui, formatSize, formatDuration, hostOf, clipLong */

// formatWhen is the day and time a download ended: "Today, 16:40", or the
// date the way the browser is set up to write it. No date gives "".
function formatWhen(iso) {
  const d = new Date(iso || "");
  if (isNaN(d.getTime()) || d.getFullYear() < 2000) return "";
  const time = d.toLocaleTimeString(undefined, { timeStyle: "short" });
  const day = new Date();
  if (d.toDateString() === day.toDateString()) return t("when.today", { t: time });
  day.setDate(day.getDate() - 1);
  if (d.toDateString() === day.toDateString()) return t("when.yesterday", { t: time });
  return d.toLocaleString(undefined, { dateStyle: "short", timeStyle: "short" });
}

// fileName is the name of a path without its folder.
function fileName(p) {
  return String(p || "").split(/[\\/]/).pop();
}

// Files of one job listed in its row; a channel can have thousands.
const maxFilesShown = 300;

// placeOf: what loads stands on top of the list (3), then what waits for the
// user (2), then what waits in line (1), then what is finished (0).
function placeOf(j) {
  return j.status === "running" ? 3 : j.status === "confirm" || j.status === "paused" ? 2 : j.status === "waiting" ? 1 : 0;
}

// What stands in the field at the left of a row when there is no percent to show.
const stateIcons = { done: "check", failed: "warn", cancelled: "stop", confirm: "ask", waiting: "clock" };
const signs = { done: "\u2713", failed: "!", cancelled: "\u2013", confirm: "?", waiting: "\u2026" };

Object.assign(ui, {
  jobShapes: new Map(), // id -> what a row looks like apart from the numbers (see upsertJob)
  filter: "", // what is typed into the search field, in lower case
  order: [], // ids of the rows from top to bottom
  shown: new Set(), // ids of the jobs that have a row (the search hides the others)

  jobParts(j) {
    // A live stream has no end to count to.
    const live = j.live === true && j.status === "running";
    const pct = live ? "live" : signs[j.status] && !(j.status === "waiting" && j.percent >= 1) ? signs[j.status] : Math.floor(j.percent || 0) + "%";
    const files = j.files || [];
    // A playlist that is done, but some of its videos could not be loaded.
    const skipped = j.status === "done" ? Number(j.skipped) || 0 : 0;
    // A stream or a recording with parts missing is done too, with a word about it.
    const gaps = j.status === "done" && j.missing > 0;
    // A paused job keeps its numbers: they say how far it got.
    // What has a column of its own in the table is marked "col": it is part
    // of the line under the title only where there are no columns (a phone).
    const meta = [];
    const item = (text, cls) => { if (text) meta.push(`<span${cls ? ` class="${cls}"` : ""}>${esc(text)}</span>`); };
    // The stage comes from Go in English (queue.go, postStepLabel) and is
    // shown in the page's language when i18n.js knows it.
    const stage = (x) => ("st." + x in globalThis.vcTexts.en ? t("st." + x) : x);
    if (j.status === "running") {
      if (j.stage !== "downloading") item(stage(j.stage)); // the percent says it
      if (j.items > 0) item(t("job.item", { i: j.item, n: j.items }));
      if (j.total > 0) item(t("job.of", { a: formatSize(j.done), b: (j.estimated ? "~" : "") + formatSize(j.total) }), "num col");
      else if (live && j.done > 0) item(formatSize(j.done), "num col");
      if (j.speed > 0) item(formatSize(j.speed) + "/s", "num col");
      if (j.eta > 0) item(t("job.eta", { t: formatDuration(j.eta) }), "num col");
    } else {
      // Why it waits, when there is more to say than "waiting": next in
      // line, continues after a restart, tries again after a lost connection.
      const why = j.status === "waiting" && j.stage && j.stage !== "waiting" && "st." + j.stage in globalThis.vcTexts.en;
      if (j.status !== "done") item(why ? stage(j.stage) : j.status === "confirm" ? t("job.asks") : t("job." + j.status), why || j.status === "paused" ? "" : "col");
      if (j.status === "done") {
        if (skipped > 0) item(t("job.skipped", { n: skipped }), "warn");
        else if (j.stage && j.stage !== "done") item(stage(j.stage), gaps ? "warn" : "");
        if (files.length > 1) item(t("job.files", { n: files.length }));
        item(formatSize(j.size), "num col");
        if (j.elapsed >= 1) item(t("job.took", { t: formatDuration(j.elapsed) }), "num wide");
      }
      if (placeOf(j) === 0) item(formatWhen(j.ended), "num col");
    }

    const id = esc(j.id);
    const btn = (action, label, extra) => `<button type="button" class="ghost small" data-action="${action}" data-id="${id}"${extra || ""}>${esc(t(label))}</button>`;
    const mainBtn = (action, sign, label, extra) =>
      `<button type="button" class="ghost sign" data-action="${action}" data-id="${id}" title="${esc(t(label))}" aria-label="${esc(t(label))}"${extra || ""}>${globalThis.vcIcon(sign)}</button>`;
    // One button for what one most likely wants, the rest behind "...".
    const first = ' data-index="0"';
    const actions = [];
    const more = [];
    const stop = btn("cancel", "job.stop");
    if (j.status === "waiting") {
      actions.push(j.next ? mainBtn("pause", "pause", "job.pause") : mainBtn("next", "up", "job.next"));
      if (!j.next) more.push(btn("pause", "job.pause"));
      more.push(stop);
    } else if (live) actions.push(mainBtn("cancel", "stop", "job.stopLive"));
    else if (j.status === "running") {
      actions.push(mainBtn("pause", "pause", "job.pause"));
      more.push(stop);
    } else if (j.status === "paused") {
      actions.push(mainBtn("resume", "play", "job.resume"));
      more.push(stop);
    } else if (j.status === "confirm") more.push(stop);
    else if (j.status !== "done") actions.push(mainBtn("retry", "retry", "job.retry"));
    else if (this.away) {
      if (files.length === 1) {
        actions.push(mainBtn("to-device", "save", "job.toDevice", first));
        more.push(btn("play-here", "job.play", first));
      }
      if (files.length > 0) more.push(btn("delete-files", "job.delete"));
    } else {
      if (files.length === 1) actions.push(mainBtn("open", "play", "job.play", first));
      if (files.length > 0) more.push(btn("show", "job.show", first));
    }

    let below = "";
    if (j.status === "confirm" && j.there) {
      const size = j.thereSize > 0 ? " · " + formatSize(j.thereSize) : "";
      // own: another version of the film (versions.go), maybe in a folder below.
      const dir = j.own ? j.own.slice(0, -fileName(j.own).length) : "";
      const file = dir && j.there.startsWith(dir) ? j.there.slice(dir.length) : fileName(j.there);
      const lines = (n) => (n > 0 ? n + "p" : "");
      below += `<p class="confirm-text">${esc(t(j.own ? "job.otherText" : "job.thereText"))} <b>${esc(file)}</b>${esc(j.thereLines > 0 ? " · " + lines(j.thereLines) : "")}${esc(size)}` +
        `${j.own && j.ownLines > 0 ? "<br>" + esc(t("job.otherNew", { lines: lines(j.ownLines) })) : ""}</p>` +
        `<span class="answer">${[["leave", "primary"], ["replace", "ghost"], ["both", "ghost"]].map(([a, look]) => btn("there-" + a, "job." + a).replace("ghost small", look)).join("")}</span>` +
        `<p class="hint-small">${esc(t(j.own ? "job.otherHint" : "job.thereHint"))}</p>`;
    } else if (j.status === "confirm") below += `<p class="confirm-text">${esc(t("job.confirm"))} ${esc(clipLong(j.url))}</p>` +
      `<span class="answer">${btn("confirm", "job.yes").replace("ghost small", "primary")}${btn("cancel", "job.no").replace("ghost small", "ghost")}</span>`;
    if ((j.status === "failed" || skipped > 0 || gaps) && j.error) {
      const [msg, ...hint] = globalThis.vcError(j.error).split("\n");
      const site = j.status === "failed" ? j.loginSite : "";
      below += `<p class="error-text"><b>${esc(site ? site + ": " : "")}${esc(clipLong(msg))}</b>${esc(clipLong(hint.join(" ")))}</p>`;
      if (site) below += `<span class="answer">${btn("login", "job.login").replace("ghost small", "ghost")}</span>`;
    }
    if (j.status === "done" && files.length > 1) {
      // Every file of a playlist: a click plays it (or shows it in its
      // folder, when it is no video or audio file); on another device it
      // is saved there.
      const rows = files.slice(0, maxFilesShown).map((f, i) =>
        `<li><button type="button" class="file" data-action="${this.away ? "to-device" : "open"}" data-id="${id}" data-index="${i}" title="${esc(f)}">${esc(fileName(f))}</button></li>`);
      below += `<details class="files"><summary>${esc(t("job.files", { n: files.length }))}</summary><ul>${rows.join("")}</ul></details>`;
    }
    const hasDetails = (j.details || []).length > 0 && (j.status === "failed" || j.status === "done");
    if (hasDetails) {
      below += `<details><summary>${esc(t("job.details"))}</summary><pre>${esc(j.details.join("\n"))}</pre></details>`;
    }
    if (j.status === "failed" || (hasDetails && skipped > 0)) more.push(btn("copy-details", "job.copyDetails"));
    if (j.status !== "running") more.push(btn("remove", "job.remove"));
    if (more.length > 0) {
      // A popover: the browser puts it over everything, and a click beside
      // it or Esc closes it. placeMenu says where it stands.
      const words = esc(t("job.more"));
      actions.push(`<button type="button" class="ghost sign dots" popovertarget="job-${id}-more" title="${words}" aria-label="${words}">${globalThis.vcIcon("dots")}</button>` +
        `<span id="job-${id}-more" class="more" popover>${more.join("")}</span>`);
    }
    // The site: a click copies the link. It stands next to the numbers but
    // is no part of them, so it stays in place while they change.
    const host = hostOf(j.url);
    const hostButton = host ? `<button type="button" class="host" data-action="copy-link" data-id="${id}" title="${esc(t("job.copyLink"))}">${esc(host)}</button>` : "";
    const parts = {
      pct,
      title: j.title || j.url,
      meta: meta.join(""),
      // The columns of the table.
      size: j.status === "done" ? formatSize(j.size) : live ? formatSize(j.done) : j.total > 0 ? (j.estimated ? "~" : "") + formatSize(j.total) : "",
      eta: j.status === "running" && j.eta > 0 ? formatDuration(j.eta) : "",
      speed: j.status === "running" && j.speed > 0 ? formatSize(j.speed) + "/s" : "",
      width: Math.min(100, Math.max(0, Number(j.percent) || 0)) + "%",
      // Everything else: when it stays the same, an update changes only
      // the numbers (upsertJob).
      shape: [j.status, j.url, actions.join(""), below, placeOf(j) === 0 ? j.ended : ""].join("\u0000"),
    };
    const marked = this.marked.has(j.id);
    const word = t(j.status === "confirm" ? "job.asks" : "job." + j.status);
    parts.html = `<li id="job-${id}" class="job ${esc(j.status)}${live ? " live" : ""}${marked ? " marked" : ""}" data-id="${id}">` +
      `<input id="job-${id}-mark" class="mark" type="checkbox" data-mark="${id}" aria-label="${esc(parts.title)}"${marked ? " checked" : ""}>` +
      `<span class="name"><span id="job-${id}-title" class="title" title="${esc(j.url)}">${esc(parts.title)}</span>` +
      `<span class="sub"><span id="job-${id}-meta" class="meta">${parts.meta}</span>${hostButton}</span></span>` +
      `<span id="job-${id}-size" class="c-size num">${esc(parts.size)}</span>` +
      `<span class="word">${globalThis.vcIcon(stateIcons[j.status])}${esc(word)}</span>` +
      `<span class="track"><span id="job-${id}-fill" class="fill" style="width:${parts.width}"></span></span>` +
      `<span id="job-${id}-pct" class="pct">${esc(pct)}</span>` +
      `<span id="job-${id}-eta" class="c-eta num">${esc(parts.eta)}</span>` +
      `<span id="job-${id}-speed" class="c-speed num">${esc(parts.speed)}</span>` +
      `<span class="c-date num">${placeOf(j) === 0 ? esc(formatWhen(j.ended)) : ""}</span>` +
      `<span class="actions">${actions.join("")}</span>` +
      (below ? `<div class="below">${below}</div>` : "") + "</li>";
    return parts;
  },

  jobRow(j) {
    return this.jobParts(j).html;
  },

  // matches says whether a job fits the tab and what is typed into the
  // search field: a part of its title, link, state or of one of its file names.
  matches(j) {
    if (!this.inTab(j)) return false;
    if (!this.filter) return true;
    const hay = [j.title, j.url, j.itemTitle, t("job." + j.status)].concat((j.files || []).map(fileName));
    return hay.join("\n").toLowerCase().includes(this.filter);
  },

  renderJobs() {
    const groups = this.inOrder([...this.jobs.values()].filter((j) => this.matches(j)));
    // Where there is no toolbar, what is finished has its button right there.
    const tidy = `<button type="button" class="ghost small" data-action="tidy">${globalThis.vcIcon("tidy")}${esc(t("jobs.clear"))}</button>`;
    this.order = groups.flatMap(([, jobs]) => jobs.map((j) => j.id));
    this.shown = new Set(this.order);
    // What is not in view must not be paused or removed with the others.
    this.marked = new Set([...this.marked].filter((id) => this.shown.has(id)));
    this.jobShapes = new Map();
    this.el("jobs").innerHTML = groups.map(([head, jobs]) => `<li class="group">${esc(head)}${placeOf(jobs[0]) === 0 ? tidy : ""}</li>` + jobs.map((j) => {
      const parts = this.jobParts(j);
      this.jobShapes.set(j.id, parts.shape);
      return parts.html;
    }).join("")).join("");
    this.el("jobs-empty").hidden = this.jobs.size > 0;
    this.el("jobs-nomatch").hidden = this.jobs.size === 0 || this.order.length > 0;
    this.el("table-head").hidden = this.order.length === 0;
    this.el("table").dataset.sort = this.sort.by + (this.sort.turned ? "-turned" : "");
    this.el("sort-says").textContent = t("sort.says", { s: t("sort." + this.sort.by) });
    this.renderCounts();
  },

  renderCounts() {
    const has = (...states) => [...this.jobs.values()].some((j) => states.includes(j.status));
    this.renderTabs();
    this.renderToolbar();
    // Only the buttons that would do something.
    this.el("retry-failed").hidden = !has("failed");
    this.el("pause-all").disabled = !has("running", "waiting");
    this.el("resume-all").disabled = !has("paused");
    this.el("clear-done").disabled = !has("done", "failed", "cancelled");
    this.el("jobs-search").hidden = this.jobs.size < 6 && !this.filter;
    this.showSent();
  },

  // upsertJob changes one row in place; a new job draws the whole list.
  // While only the numbers change (progress comes four times a second), the
  // row stays and only its numbers and bar change: a new row each time
  // would swallow a click on "Stop" that starts on the old row and ends on
  // the new one, and the bar could not glide.
  upsertJob(j) {
    const old = this.jobs.get(j.id);
    const known = !!old;
    this.jobs.set(j.id, j);
    const want = this.matches(j);
    if (known && !want && !this.shown.has(j.id)) {
      this.renderCounts(); // hidden by the search, and it stays hidden
      return;
    }
    const row = known && want && this.orderKey(old) === this.orderKey(j) && this.shown.has(j.id) ? this.el("job-" + j.id) : null;
    if (!row) {
      this.renderJobs();
      return;
    }
    const parts = this.jobParts(j);
    if (this.jobShapes.get(j.id) === parts.shape) {
      this.el("job-" + j.id + "-pct").textContent = parts.pct;
      this.el("job-" + j.id + "-title").textContent = parts.title;
      this.el("job-" + j.id + "-meta").innerHTML = parts.meta;
      this.el("job-" + j.id + "-fill").style.width = parts.width;
      for (const c of ["size", "eta", "speed"]) this.el("job-" + j.id + "-" + c).textContent = parts[c];
    } else {
      row.outerHTML = parts.html;
      this.jobShapes.set(j.id, parts.shape);
    }
    this.renderCounts();
  },

  // placeMenu puts a menu under its button, or above it when
  // there is no room below. On a phone the style sheet puts it at the bottom.
  placeMenu(e) {
    const menu = e.target;
    if (menu.classList.contains("more")) menu.style.visibility = e.type === "beforetoggle" && e.newState === "open" ? "hidden" : ""; // not a blink of it elsewhere
    if (e.type === "beforetoggle") return;
    if (e.newState !== "open" || !menu.classList.contains("more")) return;
    const from = menu.previousElementSibling.getBoundingClientRect();
    const size = menu.getBoundingClientRect();
    const below = from.bottom + 4;
    menu.style.left = Math.max(8, from.right - size.width) + "px";
    menu.style.top = (below + size.height > globalThis.innerHeight ? Math.max(8, from.top - size.height - 4) : below) + "px";
  },

  async onJobsClick(e) {
    const target = e.target && e.target.closest ? e.target.closest("[data-action]") : null;
    if (!target) {
      this.onRowClick(e);
      return;
    }
    const app = this.backend();
    if (!app) return;
    const id = target.dataset.id;
    // What asks again or says "Copied" on itself leaves the menu open.
    const menu = target.closest("[popover]");
    if (menu && menu.hidePopover && !["delete-files", "copy-details"].includes(target.dataset.action)) menu.hidePopover();
    try {
      switch (target.dataset.action) {
        case "cancel": await app.Cancel(id); break;
        case "tidy": await this.tidyShown(); break;
        case "login": this.openLogins(); break;
        case "pause": await app.Pause(id); break;
        case "resume": await app.Resume(id); break;
        case "retry": await app.Retry(id); break;
        case "confirm": await app.Confirm(id); break;
        case "there-replace": await app.AnswerThere(id, "replace"); break;
        case "there-both": await app.AnswerThere(id, "keep"); break;
        case "there-leave":
          await app.AnswerThere(id, "leave");
          this.jobs.delete(id);
          this.renderJobs();
          break;
        case "show": await app.ShowFile(id, Number(target.dataset.index) || 0); break;
        case "open": await app.OpenFile(id, Number(target.dataset.index) || 0); break;
        case "next": await app.StartNext(id); break;
        case "to-device": await this.toDevice(id, Number(target.dataset.index) || 0); break;
        case "play-here": await this.playHere(id, Number(target.dataset.index) || 0); break;
        case "delete-files": await this.twice(target, () => this.deleteFiles(id)); break;
        case "copy-link": await this.copyText((this.jobs.get(id) || {}).url || "", target); break;
        case "copy-details": await this.copyText(app.JobReport(id), target); break;
        case "remove":
          await app.Remove(id);
          this.jobs.delete(id);
          this.renderJobs();
          break;
      }
    } catch (err) {
      this.showError(err);
    }
  },

  // onRowClick: a click beside the buttons marks the row (only in the table,
  // on a phone there are no marks).
  onRowClick(e) {
    const row = e.target && e.target.closest ? e.target.closest(".job") : null;
    if (!row) return;
    const box = e.target.closest(".mark");
    if (!box && (e.target.closest("button, summary, details, [popover]") || !this.el("toolbar").offsetParent)) return;
    this.markRow(row.dataset.id, !!box || e.ctrlKey || e.metaKey, e.shiftKey);
  },

  // sayCopied shows on the button itself that the text is in the clipboard.
  sayCopied(button) {
    const before = button.textContent;
    button.textContent = t("job.copied");
    setTimeout(() => { button.textContent = before; }, 1500);
  },

  async retryFailed() {
    const app = this.backend();
    if (!app) return;
    try {
      await app.RetryFailed(); // every job that waits again reports itself
    } catch (err) {
      this.showError(err);
    }
  },

  // tidyShown: the button beside what is finished. In a tab or with a search
  // it takes only what one sees there.
  async tidyShown() {
    const ended = [...this.jobs.values()].filter((j) => placeOf(j) === 0);
    const seen = ended.filter((j) => this.matches(j));
    if (seen.length === ended.length) return this.clearFinished();
    for (const j of seen) {
      await this.backend().Remove(j.id);
      this.jobs.delete(j.id);
    }
    return this.renderJobs();
  },

  async clearFinished() {
    const app = this.backend();
    if (!app) return;
    const jobs = await app.ClearFinished();
    this.jobs = new Map((jobs || []).map((j) => [j.id, j]));
    this.renderJobs();
  },
});

globalThis.vcFormatWhen = formatWhen;
