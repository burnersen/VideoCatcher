// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// What came with the page in the browser: finished videos onto the device
// that has the page open, playing them there, deleting files, the kept
// logins of sites, and ending the program.
"use strict";

/* global t, esc, ui, formatSize, formatWhen */

// standalone: opened from the home screen of an iPhone. There iOS cannot
// save a file, but Safari can: x-safari-https:// is its own way in.
const isApple = (nav) => /iPhone|iPad|iPod/.test(nav.userAgent || "") || ((nav.platform || "") === "MacIntel" && nav.maxTouchPoints > 1);

Object.assign(ui, {
  remote: false, // the page of another device (signin.go)
  away: false, // the program cannot open files for this page: remote, or it runs as a service
  restarts: false, // the user started the program again and waits for it
  sure: "", // the button that asks "really?" now
  oldSettings: false,

  wireDevice(on) {
    on("play-close", "click", () => this.stopPlaying());
    on("play", "close", () => this.stopPlaying());
    on("play-video", "error", () => { if (this.el("play-video").src) this.el("play-hint").hidden = false; });
    on("quit", "click", () => this.endProgram("quit", "Quit"));
    on("restart", "click", () => this.endProgram("restart", "Restart"));
    on("sign-out", "click", () => this.signOut());
    on("upd-now", "click", () => this.installUpdate());
    on("old-settings", "click", () => this.takeOldSettings());
    on("login-file", "change", () => this.saveLogins());
    on("login-form", "submit", (e) => this.pasteLogins(e));
    on("login-list", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-site]") : null;
      if (!b) return null;
      return this.twice(b, () => this.showLogins(this.backend().DeleteLogin(b.dataset.site)));
    });
  },

  // showSide shows what fits where the page is open: at the computer itself
  // or on another device.
  showSide() {
    this.remote = !!this.init.remote;
    this.away = this.remote || !!this.init.service;
    for (const id of ["open-folder", "open-log", "opt-autostart", "opt-browser", "quit"]) this.el(id).hidden = this.away;
    this.el("local-settings").hidden = this.remote;
    this.el("sign-out").hidden = !this.remote;
    this.el("tb-device").hidden = !this.away;
    this.el("tb-show").hidden = this.away;
    this.el("opt-watch-clipboard").hidden = !this.init.canWatch;
    this.el("after-box").hidden = this.el("set-after-box").hidden = (this.init.choices.afterAll || []).length < 2;
    this.renderSpace(this.init.space);
    this.renderLinkTo(this.init.settings.linkTo);
  },

  // showUpdate: a newer VideoCatcher is out. The program installs it
  // itself, or on a server the setup does; where neither can, the button
  // leads to the release. After it the page loads itself anew (bridge.js).
  showUpdate(u) {
    this.update = u || { version: "" };
    const v = this.update.version;
    this.el("update-banner").hidden = !v;
    this.el("opt-auto-update").hidden = !this.update.can;
    this.el("update-now").hidden = !!this.update.busy;
    let text = t("update.available", { v });
    if (this.update.busy) text = this.update.percent > 0 && this.update.percent < 100 ? t("update.loading", { v, p: this.update.percent }) : t("update.busy", { v });
    this.el("update-text").textContent = text;
    this.showLook();
  },

  openRelease() {
    window.open("https://github.com/burnersen/VideoCatcher/releases/tag/v" + encodeURIComponent(this.update.version), "_blank", "noopener");
  },

  async installUpdate() {
    if (!this.update.can) return this.openRelease();
    try {
      await this.backend().InstallUpdate();
    } catch (err) {
      this.showError(err);
    }
  },

  // fillBrowsers: which browser the program opens its page in.
  fillBrowsers(chosen) {
    const list = [["", t("set.browserDefault")], ...(this.init.browsers || []).map((b) => [b.id, b.name]), ["none", t("set.browserNone")]];
    if (!list.some(([id]) => id === chosen)) list.push([chosen, chosen]); // not installed any more, but still the choice
    const box = this.el("set-browser");
    box.innerHTML = list.map(([id, name]) => `<option value="${esc(id)}">${esc(name)}</option>`).join("");
    box.value = chosen;
    this.el("set-browser-hint").textContent = t("set.browserHint", { a: this.init.address || "" });
  },

  // renderLinkTo: the way to another page of the user's in the top bar.
  renderLinkTo(link) {
    const a = this.el("link-to");
    a.hidden = !/^https?:\/\//.test(link || "");
    if (a.hidden) return;
    a.href = link;
    const host = new URL(link).host;
    this.el("link-host").textContent = host;
    // A phone has room for one word: "server" of server.example.org.
    this.el("link-short").textContent = /^[\d.:[\]]+$/.test(host) ? host : host.replace(/^www\./, "").split(/[.:]/)[0];
  },

  renderSpace(s) {
    this.el("space").textContent = this.remote && s && s.total > 0 ? t("space", { free: formatSize(s.free) || "0", total: formatSize(s.total) }) : "";
  },

  // twice: a button that deletes asks once more, on itself.
  twice(button, what, ask = "job.sure") {
    const key = [button.id, button.dataset.action, button.dataset.id, button.dataset.site].join(" ");
    if (this.sure === key) {
      this.sure = "";
      return what();
    }
    this.sure = key;
    const before = button.says || button.textContent; // asked again within the time
    button.says = before;
    button.textContent = t(ask);
    button.classList.add("danger");
    setTimeout(() => {
      if (this.sure === key) this.sure = "";
      button.textContent = before;
      button.says = "";
      button.classList.remove("danger");
    }, 4000);
    return null;
  },

  // toDevice hands a finished file to the browser, which saves it.
  async toDevice(id, index) {
    const link = new URL(await this.backend().FileLink(id, index, false), location.href).href;
    if (isApple(navigator) && navigator.standalone) {
      location.href = "x-safari-" + link;
      return;
    }
    const a = document.createElement("a");
    a.href = link;
    a.download = "";
    document.body.appendChild(a);
    a.click();
    a.remove();
  },

  async playHere(id, index) {
    const link = await this.backend().FileLink(id, index, true);
    const j = this.jobs.get(id);
    this.el("play-title").textContent = j ? j.title || j.url : "";
    this.el("play-hint").hidden = true;
    this.el("play-video").src = link;
    this.el("play").showModal();
    const started = this.el("play-video").play();
    if (started && started.catch) started.catch(() => {}); // the user presses play
  },

  stopPlaying() {
    const v = this.el("play-video");
    if (v.src) {
      v.pause();
      v.removeAttribute("src");
      v.load(); // lets go of the file
    }
    if (this.el("play").open) this.el("play").close();
  },

  async deleteFiles(id) {
    await this.backend().DeleteFiles(id);
    this.jobs.delete(id);
    this.renderJobs();
  },

  // --- logins of sites ---

  async showLogins(answer) {
    this.clearError("login-error");
    try {
      const list = await answer;
      this.el("login-list").innerHTML = (list || []).map((l) =>
        `<li><span><b>${esc(l.site)}</b> <span class="muted">${esc(t(l.expired ? "login.expired" : "login.saved", { d: formatWhen(new Date(l.saved * 1000).toISOString()) }))}</span></span>` +
        `<button type="button" class="ghost small" data-site="${esc(l.site)}">${esc(t("login.delete"))}</button></li>`).join("");
    } catch (err) {
      this.showError(err, "login-error");
    }
  },

  // openLogins: from a download that failed for want of a login.
  openLogins() {
    this.openSettings("logins");
  },

  async saveLogins() {
    const input = this.el("login-file");
    const file = (input.files || [])[0];
    if (!file) return null;
    this.el("login-text").value = await file.text();
    input.value = "";
    return this.keepLogins();
  },

  // pasteLogins: the same from the clipboard.
  async pasteLogins(e) {
    e.preventDefault();
    if (!this.el("login-text").value.trim()) {
      this.el("login-text").focus();
      return null;
    }
    return this.keepLogins();
  },

  // keepLogins hands over what is in the field. It goes from the page as soon
  // as it is kept; after an error it stays, to be put right. Some forms do not
  // say which site they are from: then the page asks.
  async keepLogins() {
    const field = this.el("login-text"), from = this.el("login-from"), site = this.el("login-site");
    this.clearError("login-error");
    try {
      const answer = await this.backend().SaveLogins(field.value, from.hidden ? "" : site.value.trim());
      from.hidden = !answer.needSite;
      if (answer.needSite) {
        site.focus();
        return null;
      }
      field.value = "";
      site.value = "";
      return this.showLogins(answer.logins);
    } catch (err) {
      this.showError(err, "login-error");
      return null;
    }
  },

  // --- the program itself ---

  async takeOldSettings() {
    try {
      await this.backend().TakeOldSettings();
      this.el("old-box").hidden = true;
      this.el("set-says").textContent = t("set.oldTaken");
    } catch (err) {
      this.showError(err, "set-error");
    }
  },

  // endProgram ends it, or starts it again (then bridge.js waits for it and
  // "refresh" in app.js says that it is back). Asks when something loads.
  async endProgram(id, method) {
    const running = [...this.jobs.values()].some((j) => j.status === "running");
    const go = async () => {
      try {
        await this.backend()[method]();
        this.restarts = id === "restart";
        if (this.restarts) this.el("restart-says").textContent = t("set.restarts");
      } catch (err) {
        this.showError(err, "set-error");
      }
    };
    return running ? this.twice(this.el(id), go, "set.sureRuns") : go();
  },

  showEnded() {
    for (const id of ["settings", "repair", "picker", "play"]) if (this.el(id).open) this.el(id).close();
    this.el("ended").hidden = false;
  },

  showOnline(on) {
    this.el("offline").hidden = on || !this.el("ended").hidden;
    if (on) this.el("ended").hidden = true;
  },

  async signOut() {
    try {
      await fetch("api/signout", { method: "POST", headers: { "Content-Type": "application/json" }, body: "{}" });
    } finally {
      location.reload();
    }
  },
});
