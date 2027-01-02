// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Choosing folders and videos on the computer the program runs on
// (folders.go). The browser itself never tells a page where a file is.
"use strict";

/* global t, esc, ui, formatSize */

Object.assign(ui, {
  pickerView: null, // FolderView from Go
  pickerDone: null, // ends the choice: a list of paths, or null
  pickerVideos: false, // files are chosen too

  wirePicker(on) {
    on("pk-cancel", "click", () => this.endPicker(null));
    on("picker", "cancel", () => this.endPicker(null)); // Esc
    on("pk-take", "click", () => this.endPicker([this.pickerView.path]));
    on("pk-files", "click", () => this.endPicker(this.pickerFiles()));
    on("pk-up", "click", () => this.browse(this.pickerView.parent));
    on("pk-make", "click", () => this.makeFolder());
    on("pk-list", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-dir]") : null;
      if (b) return this.browse(b.dataset.dir);
      return null;
    });
    on("pk-places", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-dir]") : null;
      if (b) return this.browse(b.dataset.dir);
      return null;
    });
    on("pk-list", "change", () => this.pickerButtons());
  },

  // pick opens the dialog at dir and gives the chosen paths, or null.
  async pick(dir, videos) {
    this.pickerVideos = !!videos;
    this.el("pk-title").textContent = t(videos ? "pk.videos" : "pk.folder");
    this.el("pk-new").value = "";
    this.el("pk-make-row").hidden = this.pickerVideos;
    this.el("picker").showModal();
    const chosen = new Promise((resolve) => { this.pickerDone = resolve; });
    await this.browse(dir);
    return chosen;
  },

  endPicker(paths) {
    const done = this.pickerDone;
    this.pickerDone = null;
    if (this.el("picker").open) this.el("picker").close();
    if (done) done(paths);
  },

  async browse(dir) {
    this.clearError("pk-error");
    try {
      this.showFolder(await this.backend().Browse(dir || "", this.pickerVideos));
    } catch (err) {
      this.showError(err, "pk-error");
    }
  },

  async makeFolder() {
    this.clearError("pk-error");
    try {
      this.showFolder(await this.backend().MakeFolder(this.pickerView.path, this.el("pk-new").value));
      this.el("pk-new").value = "";
    } catch (err) {
      this.showError(err, "pk-error");
    }
  },

  showFolder(v) {
    this.pickerView = v;
    this.el("pk-path").textContent = v.path;
    this.el("pk-up").disabled = !v.parent;
    this.el("pk-places").innerHTML = (v.places || []).map((p) => `<button type="button" class="ghost chip" data-dir="${esc(p.path)}">${esc(p.name)}</button>`).join("");
    const rows = (v.folders || []).map((f) => `<li><button type="button" class="folder" data-dir="${esc(f.path)}">${esc(f.name)}</button></li>`)
      .concat((v.files || []).map((f) => `<li><label class="check"><input type="checkbox" value="${esc(f.path)}"> <span>${esc(f.name)}</span> <span class="muted num">${esc(formatSize(f.size))}</span></label></li>`));
    if (v.more) rows.push(`<li class="muted">${esc(t("pk.more"))}</li>`);
    this.el("pk-list").innerHTML = rows.join("") || `<li class="muted">${esc(t("pk.empty"))}</li>`;
    this.pickerButtons();
  },

  pickerFiles() {
    return Array.from(this.el("pk-list").querySelectorAll("input:checked")).map((x) => x.value);
  },

  pickerButtons() {
    const n = this.pickerVideos ? this.pickerFiles().length : 0;
    this.el("pk-files").hidden = !this.pickerVideos;
    this.el("pk-files").disabled = n === 0;
    this.el("pk-files").textContent = t("pk.takeFiles", { n });
    this.el("pk-take").textContent = t(this.pickerVideos ? "pk.takeAll" : "pk.take");
  },
});
