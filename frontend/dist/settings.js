// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The settings: what they are about on the left, one page of them on the
// right. A phone shows first the one, then the other. Every change counts at
// once, there is nothing to save. The parts about the sign-in, phones and
// logins of sites are in account.js, wireguard.js and device.js.
"use strict";

/* global t, ui */

const pages = ["downloads", "general", "logins", "phone", "account", "updates", "log", "about"];
// A changed version names its own repository here (NOTICE.md).
const home = "https://github.com/burnersen/VideoCatcher";
const lookWait = 90000; // then the look for updates counts as over

Object.assign(ui, {
  page: "downloads", // the open page of the settings
  keeping: Promise.resolve(), // one change is saved after the other
  look: "", // of the look for updates: "", "on", "done", "failed"
  lookTimer: null,

  wireSettings(on) {
    on("open-settings", "click", () => this.openSettings());
    on("open-history", "click", () => this.openSettings("log"));
    for (const id of ["set-close", "set-close-list"]) on(id, "click", () => this.el("settings").close());
    on("settings", "click", (e) => { if (e.target === this.el("settings")) this.el("settings").close(); }); // beside it
    on("set-back", "click", () => { this.el("settings").classList.remove("in"); this.el("cat-" + this.page).focus(); });
    on("set-nav", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-cat]") : null;
      if (b) this.showPage(b.dataset.cat);
    });

    const parallel = (by) => () => this.change((s) => ({ parallel: Math.min(5, Math.max(1, s.parallel + by)) }));
    on("set-less", "click", parallel(-1));
    on("set-more", "click", parallel(1));
    on("set-choose-folder", "click", () => this.chooseFolder());
    on("set-change-defaults", "click", () => {
      this.el("settings").close();
      this.showOptions(true);
      this.el("opt-says").textContent = t("opt.keepHow");
      this.el("options-box").scrollIntoView({ block: "start" });
      this.el("quality").focus();
    });
    on("set-after", "change", () => this.setAfterAll("set-after"));
    on("set-language", "change", async () => {
      const language = this.el("set-language").value;
      if (await this.change({ language })) this.setLanguage(language);
    });
    on("set-sort", "change", () => this.sortBy(this.el("set-sort").value, false));
    on("set-link-to", "change", async () => {
      if (await this.change({ linkTo: this.el("set-link-to").value.trim() })) this.renderLinkTo(this.init.settings.linkTo);
    });
    on("set-browser", "change", () => this.change({ browser: this.el("set-browser").value }));
    for (const [id, name] of [["set-check-updates", "checkUpdates"], ["set-auto-update", "autoUpdate"], ["set-watch-clipboard", "watchClipboard"]]) {
      on(id, "change", () => this.change({ [name]: !!this.el(id).checked }));
    }
    // What belongs to this computer and is not in the settings file.
    for (const [id, method] of [["set-browser-links", "SetBrowserLinks"], ["set-browser-ext", "SetBrowserExtension"], ["set-autostart", "SetAutostart"]]) {
      on(id, "change", () => this.changeHere(id, method));
    }
    on("check-updates", "click", () => this.checkUpdates());
    on("clear-log", "click", () => this.twice(this.el("clear-log"), () => this.clearLog()));
    on("open-log", "click", () => this.backend() && this.backend().OpenFolder("log").catch((err) => this.showError(err, "set-error")));
  },

  // openSettings shows them, on a phone the list of what there is; with a
  // page it goes straight there.
  openSettings(page) {
    if (!this.init) return; // the program has not answered yet
    this.clearError("set-error");
    this.fillSettings();
    const app = this.backend();
    for (const id of ["set-browser-links", "set-browser-ext", "set-autostart"]) this.el(id).checked = false;
    this.el("old-box").hidden = true;
    this.showLogins(app.Logins());
    if (!this.remote) {
      const state = (id, answer) => answer.then((yes) => { this.el(id).checked = yes; }).catch((err) => this.showError(err, "set-error"));
      state("set-autostart", app.Autostart());
      state("set-browser-links", app.BrowserLinks());
      state("set-browser-ext", app.BrowserExtension());
      app.OldSettings().then((there) => { this.el("old-box").hidden = !there; }).catch(() => {}); // then there is no button
    }
    this.showAccount();
    this.showPhones();
    this.el("cat-phone").hidden = !this.remote;
    this.el("cat-account").hidden = !this.remote && !this.init.server;
    this.showAbout();
    this.showPage(page || this.page);
    if (!page) this.el("settings").classList.remove("in");
    this.el("settings").showModal();
  },

  // showAbout leads to the source of exactly this version; a build of one's
  // own has no tag.
  showAbout() {
    const v = this.init.version;
    const at = /^[1-9]\d*\.\d+\.\d+/.test(v) ? "v" + v : "main";
    this.el("about-version").textContent = v;
    this.el("about-source").href = home + "/tree/" + at;
    for (const [id, file] of [["license", "LICENSE"], ["notice", "NOTICE.md"], ["parts", "THIRD_PARTY_NOTICES.md"]]) {
      this.el("about-" + id).href = home + "/blob/" + at + "/" + file;
    }
  },

  showPage(page) {
    if (!pages.includes(page) || this.el("cat-" + page).hidden) page = pages[0];
    this.page = page;
    for (const p of pages) {
      this.el("page-" + p).hidden = p !== page;
      this.el("cat-" + p).ariaCurrent = p === page ? "page" : null;
    }
    this.el("set-heading").textContent = t("cat." + page);
    this.el("set-says").textContent = "";
    this.el("restart-says").textContent = t("set.restartHint");
    this.el("set-at-once").hidden = !["downloads", "general", "updates"].includes(page);
    this.el("settings").classList.add("in"); // on a phone: the page, not the list
    this.el("set-main").scrollTop = 0;
  },

  fillSettings() {
    const s = this.init.settings;
    this.el("set-parallel").value = s.parallel;
    this.el("set-less").disabled = s.parallel <= 1;
    this.el("set-more").disabled = s.parallel >= 5;
    this.el("set-language").value = s.language;
    this.el("set-folder").textContent = s.downloadDir || this.init.defaultDir;
    this.el("set-check-updates").checked = s.checkUpdates;
    this.el("set-auto-update").checked = !!s.autoUpdate;
    this.el("set-watch-clipboard").checked = s.watchClipboard;
    this.el("set-link-to").value = s.linkTo || "";
    this.el("set-defaults").textContent = this.optionWords(s.defaults);
    this.fillBrowsers(s.browser || "");
    this.fillSortSelect();
    if (this.afterAll) this.el("set-after").value = this.afterAll.action;
    this.el("set-heading").textContent = t("cat." + this.page);
    this.showLook();
  },

  // optionWords says what new downloads begin with, in a few words.
  optionWords(o) {
    const audio = o.quality === "audio";
    const file = audio ? (o.audioFormat === "best" ? t("a.best") : o.audioFormat.toUpperCase())
      : o.container === "auto" ? t("c.auto") : o.container === "phone" ? t("c.phone") : o.container.toUpperCase();
    return [t("q." + o.quality), file, o.subMode === "none" ? "" : t("opt.subtitles") + ": " + t("s." + o.subMode)].filter(Boolean).join(", ");
  },

  // keep saves some of the settings; all others stay as they are. A function
  // gets the settings as they are when its turn comes (two quick clicks).
  keep(change) {
    const save = async () => {
      const next = Object.assign({}, this.init.settings, typeof change === "function" ? change(this.init.settings) : change);
      const folder = next.downloadDir || this.init.defaultDir;
      next.defaults = Object.assign({}, next.defaults, { formatId: "", playlistItems: "", fileName: "", outputDir: folder });
      await this.backend().SaveSettings(next);
      this.init.settings = next;
      this.fillSettings();
    };
    this.keeping = this.keeping.catch(() => {}).then(save); // the one before has said its error itself
    return this.keeping;
  },

  // change is a change in the window of the settings: it says so there, or
  // what went wrong, and then the page shows again what counts.
  async change(what) {
    this.clearError("set-error");
    this.el("set-says").textContent = "";
    try {
      await this.keep(what);
      this.el("set-says").textContent = t("set.kept");
      return true;
    } catch (err) {
      this.showError(err, "set-error");
      const typed = this.el("set-link-to").value;
      this.fillSettings();
      if (what.linkTo !== undefined) this.el("set-link-to").value = typed; // to be put right
      return false;
    }
  },

  async changeHere(id, method) {
    const box = this.el(id);
    const yes = !!box.checked;
    this.clearError("set-error");
    this.el("set-says").textContent = "";
    try {
      await this.backend()[method](yes);
      this.el("set-says").textContent = t("set.kept");
    } catch (err) {
      box.checked = !yes;
      this.showError(err, "set-error");
    }
  },

  // --- updates ---

  async checkUpdates() {
    const app = this.backend();
    if (!app) return;
    this.clearError("set-error");
    this.look = "on";
    this.showLook();
    clearTimeout(this.lookTimer);
    this.lookTimer = setTimeout(() => { if (this.look === "on") this.look = ""; this.showLook(); }, lookWait);
    try {
      await app.CheckUpdates(); // it goes on in the background; lookedFor hears of the end
    } catch (err) {
      this.look = "";
      this.showLook();
      this.showError(err, "set-error");
    }
  },

  // lookedFor: the line of the log that ends a look for updates.
  lookedFor(line) {
    if (this.look !== "on" || !["log.ready", "log.notReady"].includes(line.key)) return;
    this.look = line.key === "log.ready" ? "done" : "failed";
    this.showLook();
  },

  // showLook says how the program stands: up to date, or what there is.
  showLook() {
    const v = this.update.version;
    this.el("check-updates").disabled = this.look === "on";
    this.el("upd-now").hidden = !v || !!this.update.busy;
    let text = "";
    if (this.look === "on") text = t("tools.checking");
    else if (v) text = this.el("update-text").textContent;
    else if (this.look) text = t(this.look === "done" ? "upd.current" : "log.notReady");
    this.el("upd-says").textContent = text;
  },
});
