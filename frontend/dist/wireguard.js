// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Phones with the internet address of the server, over WireGuard
// (wireguard.go): connect one, see whether it is connected, remove it. The
// picture and the file with its key are here only until they are closed.
"use strict";

/* global t, esc, ui, isApple, formatWhen */

const PHONE_WAIT = 3000; // between two looks, while something is awaited
const PHONE_LOOKS = 200; // then nobody is waiting any more

Object.assign(ui, {
  phoneNew: null, // the phone that was just made: { config, key, address, port }

  wirePhones(on) {
    on("phones-box", "toggle", () => { if (this.el("phones-box").open) this.lookPhones(); });
    on("phones-form", "submit", (e) => this.addPhone(e));
    on("phones-file", "click", () => this.phoneFile());
    on("phones-copy", "click", () => { if (this.phoneNew) this.copyText(this.phoneNew.config, this.el("phones-copy")); });
    on("phones-done", "click", () => { this.clearPhone(); this.lookPhones(); });
    on("settings", "close", () => this.clearPhone());
    on("phones-list", "click", (e) => {
      const b = e.target.closest("button[data-id]");
      if (b) this.twice(b, () => (b.dataset.action === "keep" ? this.keepPhone(b.dataset.id) : this.removePhone(b.dataset.id)));
    });
  },

  showPhones() {
    this.clearPhone();
    this.el("phones-box").hidden = !this.remote;
    this.el("phones-box").open = false;
    this.el("phones-list").innerHTML = "";
    this.el("phones-name").value = "";
  },

  // clearPhone forgets the key of a new phone, on the page too.
  clearPhone() {
    this.phoneNew = null;
    this.el("phones-new").hidden = true;
    this.el("phones-form").hidden = false;
    this.el("phones-picture").src = "data:,";
    this.el("phones-password").value = "";
    this.el("phones-says").textContent = "";
  },

  async askPhones(what) {
    const a = await this.askServer("api/phones", what);
    if (!a.ok && a.code && a.code !== "wait") a.why = t("wg.err." + (a.code === "error" ? "other" : a.code));
    return a;
  },

  async lookPhones() {
    const a = await this.askPhones({ what: "state" });
    if (this.phoneNew) return;
    this.el("phones-says").textContent = a.ok ? "" : a.why;
    if (a.ok) this.listPhones(a);
  },

  listPhones(a) {
    this.el("phones-form").hidden = !a.can;
    if (!a.can) this.el("phones-says").textContent = t("wg.old");
    if (a.busy) this.el("phones-says").textContent = t("wg.err.busy");
    const several = (a.phones || []).length > 1;
    this.el("phones-list").innerHTML = (a.phones || []).map((p) => `<li><strong>${esc(p.name)}</strong>
      <span class="muted">${esc(p.last ? t("wg.last", { d: formatWhen(new Date(p.last * 1000).toISOString()) }) : t("wg.never"))}</span>
      ${several ? `<button type="button" class="ghost small" data-action="keep" data-id="${esc(p.key)}">${esc(t("wg.keep"))}</button>` : ""}
      <button type="button" class="ghost small" data-action="phone" data-id="${esc(p.key)}">${esc(t("wg.remove"))}</button></li>`).join("");
  },

  pausePhones() { return new Promise((go) => { setTimeout(go, PHONE_WAIT); }); },

  async addPhone(e) {
    e.preventDefault();
    const says = this.el("phones-says");
    const go = this.el("phones-go");
    says.textContent = "";
    go.disabled = true;
    let a = await this.askPhones({ what: "add", name: this.el("phones-name").value, password: this.el("phones-password").value });
    if (a.ok) {
      this.el("phones-password").value = "";
      says.textContent = t("wg.making");
      const token = a.token;
      let looks = 0;
      do {
        await this.pausePhones();
        a = await this.askPhones({ what: "made", token });
        looks++;
        // No answer at all: the connection had a hiccup, the setup goes on.
      } while (looks < PHONE_LOOKS && (a.busy || (!a.ok && !a.code)));
    }
    go.disabled = false;
    if (!a.ok || !a.config) {
      says.textContent = a.why || t("wg.err.late");
      return;
    }
    if (this.el("settings").open === false) return; // closed meanwhile: the key is not shown to nobody
    this.showNewPhone(a);
  },

  showNewPhone(a) {
    this.phoneNew = a;
    this.el("phones-form").hidden = true;
    this.el("phones-new").hidden = false;
    this.el("phones-picture").src = "data:image/svg+xml," + encodeURIComponent(a.picture);
    this.el("phones-picture").alt = t("wg.picture");
    this.el("phones-here-text").textContent = t("wg.hereAlso");
    this.el("phones-port").textContent = t("wg.port", { p: a.port });
    this.el("phones-says").textContent = t("wg.waiting");
    return this.awaitPhone(a);
  },

  // awaitPhone says when the new phone has connected: then everything on the
  // way is right, also the firewall of the provider.
  async awaitPhone(mine) {
    for (let i = 0; i < PHONE_LOOKS; i++) {
      await this.pausePhones();
      if (this.phoneNew !== mine) return;
      const a = await this.askPhones({ what: "state" });
      if (this.phoneNew !== mine) return;
      if (!a.ok) continue;
      this.listPhones(a);
      this.el("phones-form").hidden = true;
      if ((a.phones || []).some((p) => p.key === mine.key && p.last > 0)) {
        this.el("phones-says").textContent = t("wg.works", { a: mine.address });
        return;
      }
    }
  },

  // phoneFile: the same as the picture, for the device that shows it. An
  // iPhone gives files to an app through its share sheet, also from the home
  // screen, where it cannot save one.
  async phoneFile() {
    if (!this.phoneNew) return;
    const name = "videocatcher.conf"; // the app takes the name of the connection from it
    const file = new File([this.phoneNew.config], name, { type: "text/plain" });
    if (isApple(navigator) && navigator.canShare && navigator.canShare({ files: [file] })) {
      try {
        await navigator.share({ files: [file] });
      } catch (err) {
        if (err.name !== "AbortError") this.el("phones-says").textContent = t("wg.err.other");
      }
      return;
    }
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([this.phoneNew.config], { type: "application/octet-stream" }));
    a.download = name;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 60000);
  },

  async removePhone(key) {
    const a = await this.askPhones({ what: "remove", key });
    this.el("phones-says").textContent = a.ok ? "" : a.why;
    if (a.ok) this.listPhones(a);
    return a.ok;
  },

  // keepPhone removes all the others, one after the other.
  async keepPhone(key) {
    const now = await this.askPhones({ what: "state" });
    if (!now.ok) {
      this.el("phones-says").textContent = now.why;
      return;
    }
    // Only as long as the one to keep is there: else nobody would be left.
    if (!(now.phones || []).some((p) => p.key === key)) {
      this.listPhones(now);
      return;
    }
    for (const p of now.phones) {
      if (p.key !== key && !await this.removePhone(p.key)) return;
    }
  },
});
