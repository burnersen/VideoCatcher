// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The logic of the page. Plain JavaScript: no framework, no npm, no build
// step. More parts of "ui" are in jobs.js, list.js, settings.js, repair.js,
// picker.js, links.js, device.js and send.js. Go does the work (page.go); this file asks Go (bridge.js) and
// shows what Go reports. Texts come from i18n.js. Checked without a browser by
// ../app_check.js.
//
// Everything that comes from a web site (titles, names, links) is put into
// the page with esc(): a title is text, never markup. The page can call Go,
// so a title that turned into a script could do anything VideoCatcher can.
"use strict";

// t (the text of a key) comes from i18n.js, which index.html loads first.
/* global t */

function esc(s) {
  return String(s === undefined || s === null ? "" : s)
    .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
}

// formatSize turns bytes into "1.5 MB".
function formatSize(bytes) {
  if (!bytes || bytes < 0) return "";
  if (bytes < 1024) return bytes + " bytes";
  const units = ["KB", "MB", "GB", "TB"];
  let value = bytes / 1024;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return value.toFixed(value < 10 ? 1 : 0) + " " + units[unit];
}

// formatDuration turns seconds into "3:07" or "1:02:03".
function formatDuration(sec) {
  sec = Math.round(Number(sec) || 0);
  if (sec <= 0) return "";
  const h = Math.floor(sec / 3600);
  const m = Math.floor((sec % 3600) / 60);
  const s = String(sec % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${s}` : `${m}:${s}`;
}

function hostOf(link) {
  const m = /^https?:\/\/([^/?#]+)/i.exec(String(link || ""));
  return m ? m[1].replace(/^www\./, "") : "";
}

// clipLong shortens every very long word (in practice: a link) to its
// start and end, so a 900-character link fits in a line of the list or the
// log. The full link stays in the row's tooltip.
function clipLong(text) {
  return String(text === undefined || text === null ? "" : text)
    .replace(/\S{120,}/g, (w) => w.slice(0, 70) + "\u2026" + w.slice(-35));
}

// linksIn finds the web links in dropped text (a link, a list of links, a
// .txt file, an Internet shortcut "URL=..."). Each link once, in order.
const maxDroppedLinks = 201; // one more than a list takes (links.js)
function linksIn(text) {
  const seen = new Set();
  for (const m of String(text || "").matchAll(/https?:\/\/[^\s"'<>]+/gi)) {
    const link = m[0].replace(/[),.;]+$/, "");
    if (!seen.has(link)) seen.add(link);
    if (seen.size >= maxDroppedLinks) break;
  }
  return [...seen];
}

// Only https pictures are shown; anything else stays empty.
function safeImage(link) {
  return /^https:\/\/[^\s"'<>]+$/i.test(String(link || "")) ? link : "";
}

const presets = [
  { key: "fn.titleId", value: "%(title)s [%(id)s].%(ext)s" },
  { key: "fn.title", value: "%(title)s.%(ext)s" },
  { key: "fn.uploader", value: "%(uploader)s/%(title)s.%(ext)s" },
  { key: "fn.playlist", value: "%(playlist)s/%(playlist_index)03d %(title)s.%(ext)s" },
];

const maxLogLines = 300;

// baseName is the file name of a path without folder and ending:
// "D:\\V\\Holiday [abc].mp4" -> "Holiday [abc]".
function baseName(p) {
  const name = String(p || "").split(/[\\/]/).pop();
  const dot = name.lastIndexOf(".");
  return dot > 0 ? name.slice(0, dot) : name;
}

const ui = {
  init: null, // what Initial() returned
  info: null, // what is behind the last looked-up link
  infoLink: "", // the link as it was typed when it was looked up
  linkLength: 0, // how long the text in the link field was, to tell pasting from typing
  looking: 0, // the number of the newest look at a link; an older one that ends late counts for nothing
  tools: [],
  formatId: "", // a format chosen by hand, or ""
  jobs: new Map(),
  logLines: [],
  previewTimer: null,
  autoName: "", // the name the pattern gives the looked-up video
  ownNameEdited: false, // the user typed a name of their own
  speed: null, // SpeedState from Go
  speedDragging: false, // the slider is being moved: Go's numbers must not jump it back
  speedTimer: null,
  afterAll: null, // AfterAllState from Go
  afterLeft: 0, // seconds of the countdown shown
  afterRun: 0, // number of the running countdown; a new state stops the old one
  askedTwice: "", // the link the user was told is in the list already
  update: { version: "" }, // a newer VideoCatcher (device.js)

  backend() {
    return (window.go && window.go.main && window.go.main.App) || null;
  },

  el(id) {
    return document.getElementById(id);
  },

  // showError shows an error from Go: first line is the message, the rest
  // is the hint (see uiError in errors.go). Never an empty box, never only
  // a console.log: an error nobody sees did not get reported.
  showError(err, box) {
    box = box || "error";
    const text = globalThis.vcError(err && err.message ? err.message : err || "Unknown error");
    const lines = text.split("\n");
    this.el(box + "-msg").textContent = lines[0];
    this.el(box + "-hint").textContent = lines.slice(1).join(" ");
    this.el(box).hidden = false;
  },

  clearError(box) {
    box = box || "error";
    this.el(box).hidden = true;
    this.el(box + "-msg").textContent = "";
    this.el(box + "-hint").textContent = "";
  },

  applyTexts() {
    for (const node of document.querySelectorAll("[data-i18n]")) node.textContent = t(node.dataset.i18n);
    for (const node of document.querySelectorAll("[data-i18n-ph]")) node.placeholder = t(node.dataset.i18nPh);
    for (const node of document.querySelectorAll("[data-i18n-label]")) node.ariaLabel = node.title = t(node.dataset.i18nLabel);
  },

  fillSelect(id, values, label) {
    this.el(id).innerHTML = values.map((v) => `<option value="${esc(v)}">${esc(label(v))}</option>`).join("");
  },

  fillSelects() {
    const c = this.init.choices;
    this.fillQuality([]);
    this.fillSelect("container", c.container, (v) => (v === "auto" ? t("c.auto") : v === "phone" ? t("c.phone") : v.toUpperCase()));
    this.fillSelect("audio-format", c.audioFormat, (v) => (v === "best" ? t("a.best") : v.toUpperCase()));
    this.fillSelect("audio-quality", c.audioQuality, (v) => (v === "best" ? t("aq.best") : v + " kbit/s"));
    this.fillSelect("sub-mode", c.subMode, (v) => t("s." + v));
    this.fillSelect("playlist", c.playlist, (v) => t("p." + v));
    this.fillSelect("sponsor", c.sponsorBlock, (v) => t("sb." + v));
    this.fillSelect("cookies", c.cookies, (v) => (v === "none" ? t("ck.none") : v.charAt(0).toUpperCase() + v.slice(1)));
    this.el("template-preset").innerHTML = presets.map((p) => `<option value="${esc(p.value)}">${esc(t(p.key))}</option>`).join("") +
      `<option value="">${esc(t("fn.custom"))}</option>`;
    this.fillSelect("set-language", ["auto", "en", "de"], (v) => (v === "auto" ? t("set.lang.auto") : v === "de" ? "Deutsch" : "English"));
    for (const id of ["after-all", "set-after"]) this.fillSelect(id, c.afterAll || ["none"], (v) => t("after." + v));
  },

  // fillQuality marks the heights the looked-up video really has.
  fillQuality(heights) {
    const keep = this.el("quality").value;
    this.fillSelect("quality", this.init.choices.quality, (v) => {
      const name = t("q." + v);
      return heights.includes(Number(v)) ? t("q.available", { q: name }) : name;
    });
    if (keep) this.el("quality").value = keep;
  },

  setOptions(o) {
    const v = (id, x) => { this.el(id).value = x; };
    const c = (id, x) => { this.el(id).checked = !!x; };
    v("quality", o.quality); v("container", o.container); v("audio-format", o.audioFormat);
    v("audio-quality", o.audioQuality); v("sub-mode", o.subMode); v("sub-langs", o.subLangs);
    c("auto-subs", o.autoSubs); v("playlist", o.playlist); v("items", o.playlistItems || "");
    v("folder", o.outputDir); v("template", o.template); v("sponsor", o.sponsorBlock);
    v("cookies", o.cookies); v("rate", o.rateLimit || ""); v("fragments", o.fragments);
    c("embed-thumbnail", o.embedThumbnail); c("embed-metadata", o.embedMetadata); c("embed-chapters", o.embedChapters);
    c("clean-names", o.cleanNames);
    this.syncPreset();
    this.updateVisibility();
  },

  // options reads the form into the shape of DownloadOptions in options.go.
  options() {
    const v = (id) => this.el(id).value;
    const c = (id) => !!this.el(id).checked;
    return {
      quality: v("quality"), formatId: this.formatId, container: v("container"),
      audioFormat: v("audio-format"), audioQuality: v("audio-quality"),
      subLangs: v("sub-langs").trim(), subMode: v("sub-mode"), autoSubs: c("auto-subs"),
      outputDir: v("folder"), template: v("template").trim(), playlist: v("playlist"),
      playlistItems: v("items").trim(), embedThumbnail: c("embed-thumbnail"),
      embedMetadata: c("embed-metadata"), embedChapters: c("embed-chapters"),
      sponsorBlock: v("sponsor"), rateLimit: v("rate").trim(),
      fragments: Number(v("fragments")) || 1, cookies: v("cookies"),
      fileName: this.ownName(), cleanNames: c("clean-names"),
    };
  },

  // ownName is the name typed for this one download, or "" for the
  // pattern. It counts only while the field is shown.
  ownName() {
    if (this.el("opt-own-name").hidden || !this.ownNameEdited) return "";
    const n = this.el("own-name").value.trim();
    return n === this.autoName ? "" : n;
  },

  resetOwnName() {
    this.ownNameEdited = false;
    this.el("own-name").value = this.autoName;
    this.schedulePreview();
  },

  updateVisibility() {
    const audio = this.el("quality").value === "audio" && !this.formatId;
    this.el("opt-audio-format").hidden = !audio;
    this.el("opt-audio-quality").hidden = !audio;
    this.el("opt-container").hidden = audio;
    this.el("opt-sub-langs").hidden = this.el("sub-mode").value === "none";
    this.el("opt-items").hidden = this.el("playlist").value !== "all";
    this.el("opt-own-name").hidden = !this.info || !!this.info.isPlaylist || this.el("playlist").value === "all";
  },

  syncPreset() {
    const tpl = this.el("template").value;
    this.el("template-preset").value = presets.some((p) => p.value === tpl) ? tpl : "";
  },

  async paste() {
    let links = [];
    try {
      links = linksIn(await navigator.clipboard.readText());
    } catch (_) {
      // Firefox and a page that may not read it: the user pastes.
      this.el("link").focus();
      this.el("add-status").textContent = t("link.pasteSelf");
      return null;
    }
    this.clearError();
    if (links.length === 0) {
      this.el("add-status").textContent = t("ll.none");
      return null;
    }
    return this.takeLinks(links);
  },

  // onLink: the field changed. A whole link in it is looked up by itself: at
  // once when it came in one piece (a phone pastes without the page seeing
  // the event, a keyboard puts in a link it remembers), after a pause when
  // somebody types it.
  onLink() {
    this.endLook();
    this.clearError();
    const field = this.el("link");
    const link = field.value.trim();
    const piece = link.length - this.linkLength > 7;
    this.linkLength = link.length;
    if (!/^https?:\/\/[^\s/]+\.[^\s/.]{2,}(\/\S*)?$/i.test(link)) return;
    if (this.info && (link === this.infoLink || link === this.info.url)) return;
    const mine = this.looking;
    setTimeout(() => (mine === this.looking && field.value.trim() === link ? this.lookup() : null), piece ? 60 : 1100);
  },

  async lookup() {
    const app = this.backend();
    if (!app) return this.showError(t("err.noBackend"));
    this.clearError();
    const mine = ++this.looking;
    this.linkLength = this.el("link").value.length;
    const button = this.el("lookup");
    button.disabled = true;
    button.textContent = t("link.looking");
    const link = this.el("link").value.trim();
    try {
      const o = this.options();
      const info = await app.Probe(link, o.playlist, o.cookies);
      if (mine !== this.looking) return;
      this.infoLink = link;
      this.showInfo(info);
    } catch (err) {
      if (mine !== this.looking) return;
      this.showInfo(null);
      this.showError(err);
    } finally {
      if (mine === this.looking) this.endLook();
    }
  },

  // endLook makes room for the next link: a site can take minutes to answer
  // for this one, and its answer then no longer belongs to the field.
  endLook() {
    this.looking++;
    this.el("lookup").disabled = false;
    this.el("lookup").textContent = t("link.lookup");
  },

  showInfo(m) {
    if (m !== this.info) {
      this.ownNameEdited = false;
      this.autoName = "";
      this.el("own-name").value = "";
    }
    this.info = m;
    this.formatId = "";
    this.el("info").hidden = !m;
    if (!m) {
      this.fillQuality([]);
      this.updateVisibility();
      this.schedulePreview();
      return;
    }
    const thumb = safeImage(m.thumbnail);
    this.el("info-thumb").hidden = !thumb;
    if (thumb) this.el("info-thumb").src = thumb;
    this.el("info-title").textContent = m.title || m.url;
    const meta = [m.uploader, m.site, formatDuration(m.duration)].filter(Boolean);
    this.el("info-meta").textContent = meta.join(", ");
    let extra = "";
    if (m.isPlaylist) extra = t("info.playlist", { n: m.count });
    else if (m.live) extra = t("info.live");
    this.el("info-extra").textContent = extra;
    if (m.isPlaylist && this.el("playlist").value !== "all") {
      this.el("playlist").value = "all";
    }
    this.fillQuality(m.heights || []);
    this.showOptions(true); // whoever looks wants to choose
    this.renderFormats(m);
    this.renderSubChips(m);
    this.updateVisibility();
    this.schedulePreview();
  },

  renderFormats(m) {
    const box = this.el("formats-box");
    const list = m.formats || [];
    box.hidden = list.length === 0;
    const row = (f) => {
      const kind = f.hasVideo ? `${f.height ? f.height + "p" : "video"}${f.fps > 30 ? " " + Math.round(f.fps) + "fps" : ""}` : "audio";
      const codecs = [f.vcodec, f.acodec].filter(Boolean).join(" + ");
      const size = f.size ? (f.approx ? "~" : "") + formatSize(f.size) : "";
      return `<label><input type="radio" name="format" value="${esc(f.id)}" data-video="${f.hasVideo ? 1 : 0}" data-audio="${f.hasAudio ? 1 : 0}">` +
        `<span>${esc(kind)} ${esc(f.ext)} <span class="muted">${esc(codecs)} ${esc(f.note)}</span></span><span class="size">${esc(size)}</span></label>`;
    };
    this.el("formats").innerHTML = `<div class="format-list"><label><input type="radio" name="format" value="" checked><span>${esc(t("info.formatAuto"))}</span><span></span></label>` +
      list.map(row).join("") + "</div>";
  },

  // chooseFormat: a video stream without sound gets the best sound added.
  chooseFormat(id, hasVideo, hasAudio) {
    this.formatId = !id ? "" : hasVideo && !hasAudio ? `${id}+ba/${id}` : id;
    this.updateVisibility();
    this.schedulePreview();
  },

  renderSubChips(m) {
    const langs = [...new Set([...(m.subtitles || []), ...(m.autoSubs || [])])];
    const chosen = this.el("sub-langs").value.split(",").map((s) => s.trim());
    this.el("sub-chips").innerHTML = langs.map((l) =>
      `<button type="button" class="ghost chip${chosen.includes(l) ? " on" : ""}" data-lang="${esc(l)}">${esc(l)}</button>`).join("");
  },

  toggleLang(lang) {
    const list = this.el("sub-langs").value.split(",").map((s) => s.trim()).filter(Boolean);
    const i = list.indexOf(lang);
    if (i >= 0) list.splice(i, 1);
    else list.push(lang);
    this.el("sub-langs").value = list.join(",");
    if (this.info) this.renderSubChips(this.info);
  },

  // showOptionsLine says the options in a few words, so they can stay folded.
  showOptionsLine() {
    const chosen = (id) => { const e = this.el(id); return e.selectedOptions && e.selectedOptions[0] ? e.selectedOptions[0].textContent : ""; };
    const audio = this.el("quality").value === "audio" && !this.formatId;
    const folder = this.el("folder").value.split(/[\\/]/).filter(Boolean).pop();
    this.el("options-line").textContent = [chosen("quality"), chosen(audio ? "audio-format" : "container"), folder].filter(Boolean).join(", ");
  },

  showOptions(open) {
    this.el("options-box").hidden = !open;
    this.el("options-toggle").ariaExpanded = String(open);
  },

  // keepOptions: what the form says now is where new downloads begin. What
  // belongs to one video only (its format, its name) is left out (keep).
  async keepOptions() {
    try {
      await this.keep({ defaults: this.options() });
      this.el("opt-says").textContent = t("opt.kept");
    } catch (err) {
      this.showError(err);
    }
  },

  schedulePreview() {
    this.showOptionsLine();
    this.el("opt-says").textContent = "";
    clearTimeout(this.previewTimer);
    this.previewTimer = setTimeout(() => this.preview(), 350);
  },

  async preview() {
    const app = this.backend();
    if (!app) return;
    const info = this.info;
    try {
      const name = await app.Preview(info ? info.probeId : "", this.options());
      this.el("preview").textContent = name;
      // The field starts with the name the pattern gives, so changing a
      // word is enough. Once the user typed, the field is theirs.
      if (info && info === this.info && !this.ownNameEdited) {
        this.autoName = baseName(name);
        this.el("own-name").value = this.autoName;
      }
    } catch (err) {
      this.el("preview").textContent = String(err && err.message ? err.message : err).split("\n")[0];
    }
  },

  async add() {
    const app = this.backend();
    if (!app) return this.showError(t("err.noBackend"));
    this.clearError();
    const link = this.el("link").value.trim() || (this.info ? this.info.url : "");
    this.endLook();
    // What is shown may be another video: its format and name stay with it.
    if (this.info && this.infoLink !== link && this.info.url !== link) this.showInfo(null);
    const title = this.info ? this.info.title : "";
    const button = this.el("add");
    button.disabled = true;
    try {
      // A link that is in the list already: say so once. A second click
      // adds it anyway (another quality, or the file is gone).
      const known = link && app.Known ? await app.Known(link) : "";
      if (known && this.askedTwice !== link) {
        this.askedTwice = link;
        this.el("add-status").textContent = t(known === "done" ? "add.knownDone" : "add.known");
        return;
      }
      this.askedTwice = "";
      const job = await app.Add(link, this.options(), title || "");
      this.upsertJob(job);
      // Only so many load at a time; the others wait, which is no fault.
      const running = [...this.jobs.values()].filter((j) => j.status === "running" && j.id !== job.id).length;
      const waits = job.status === "waiting" && running >= this.init.settings.parallel;
      this.el("add-status").textContent = t(waits ? "add.addedWaits" : "add.added", { t: job.title || hostOf(job.url), n: running });
      this.el("link").value = "";
      this.linkLength = 0;
      this.showInfo(null);
      this.showOptions(false); // the list is what counts now
    } catch (err) {
      this.showError(err);
    } finally {
      button.disabled = false;
    }
  },

  async chooseFolder() {
    const app = this.backend();
    if (!app) return;
    const before = this.el("folder").value;
    try {
      const chosen = await this.pick(before, false);
      if (chosen) {
        this.el("folder").value = chosen[0];
        await this.keepFolder(chosen[0]);
        this.schedulePreview();
      }
    } catch (err) {
      this.el("folder").value = before; // never shows a folder that does not count
      this.showError(err);
    }
  },

  // keepFolder: the folder chosen beside a link is the one for all downloads
  // from now on. Before beta 19 it was gone with the next load of the page.
  async keepFolder(folder) {
    await this.keep({ downloadDir: folder === this.init.defaultDir ? "" : folder,
      defaults: Object.assign({}, this.init.settings.defaults, { outputDir: folder }) });
    this.el("add-status").textContent = t("opt.folderKept");
  },

  renderTools(list) {
    this.tools = list || [];
    // They are at the top only when one is not ready. That all is well needs
    // no place there: the versions are in the settings.
    const ready = this.tools.length > 0 && this.tools.every((s) => s.state === "ready");
    this.el("bar").classList[ready ? "add" : "remove"]("all-ready");
    const plain = (s) => String(s.version || "").replace(/^(FFmpeg|Deno) /, "").replace(/-.*$/, "");
    this.el("tool-versions").textContent = ready ? this.tools.map((s) => s.tool + " " + plain(s)).join(", ") : "";
    this.el("tools").innerHTML = this.tools.map((s) => {
      let state = t("tools." + (s.state === "checking" ? "downloading" : s.state));
      if (s.state === "checking") state = t("tools.checking");
      if (s.state === "downloading" && s.total > 0) state += " " + Math.floor((s.done * 100) / s.total) + " %";
      const ver = s.state === "ready" ? plain(s) : "";
      const tip = [s.purpose, s.error].filter(Boolean).join("\n");
      return `<span class="tool ${esc(s.state)}" title="${esc(tip)}"><span class="dot"></span>${esc(s.tool)} ` +
        `<span class="ver">${esc(ver || state)}</span></span>`;
    }).join("");
  },

  // --- downloads: the list itself is in jobs.js ---

  // copyText puts text into the clipboard. text can be a promise: Safari
  // allows it only when the copying itself starts right at the click.
  async copyText(text, button) {
    try {
      if (typeof text !== "string" && globalThis.ClipboardItem) {
        const blob = Promise.resolve(text).then((s) => new Blob([s], { type: "text/plain" }));
        await navigator.clipboard.write([new ClipboardItem({ "text/plain": blob })]);
      } else {
        await navigator.clipboard.writeText(await text);
      }
      this.sayCopied(button);
    } catch (err) {
      this.showError(t("err.copy"));
    }
  },

  // --- speed slider ---

  // renderSpeed shows what Go measured. While the slider is moved, its own
  // value counts, not the one Go sent a moment ago.
  renderSpeed(st) {
    if (!st) return;
    this.speed = st;
    const slider = this.el("speed");
    if (!this.speedDragging) slider.value = st.percent;
    slider.disabled = !st.active;
    this.el("speed-pct").textContent = (this.speedDragging ? slider.value : st.percent) + " %";
    const parts = [];
    if (!st.active) {
      parts.push(t("speed.off"));
    } else {
      if (st.limit > 0) parts.push(t("speed.limit", { limit: formatSize(st.limit) }));
      if (st.peak > 0) parts.push(t("speed.full", { peak: formatSize(st.peak) }));
      else if (st.percent < 100) parts.push(t("speed.notMeasured"));
    }
    this.el("speed-now").textContent = st.active && st.rate > 0 ? t("speed.now", { rate: formatSize(st.rate) }) : "";
    this.el("speed-info").textContent = parts.join(", ");
  },

  // moveSpeed: while the slider moves, Go hears about it a few times a
  // second, so the downloads follow the hand.
  moveSpeed(final) {
    this.speedDragging = !final;
    this.el("speed-pct").textContent = this.el("speed").value + " %";
    if (final) {
      clearTimeout(this.speedTimer);
      this.speedTimer = null;
      return this.sendSpeed();
    } else if (!this.speedTimer) {
      this.speedTimer = setTimeout(() => { this.speedTimer = null; return this.sendSpeed(); }, 150);
    }
    return null;
  },

  async sendSpeed() {
    const app = this.backend();
    if (!app || !app.SetSpeed) return;
    try {
      this.renderSpeed(await app.SetSpeed(Number(this.el("speed").value) || 100));
    } catch (err) {
      this.showError(err);
    }
  },

  // --- when all downloads are done ---

  renderAfterAll(st) {
    if (!st) return;
    this.afterAll = st;
    this.el("after-all").value = this.el("set-after").value = st.action;
    this.el("after-waiting").hidden = !st.waiting;
    this.afterRun++;
    this.afterLeft = st.seconds || 0;
    this.tickAfterAll(this.afterRun);
  },

  tickAfterAll(run) {
    if (run !== this.afterRun) return; // a newer state took over
    const st = this.afterAll;
    const counting = !!st && st.seconds > 0 && st.action !== "none";
    this.el("after-banner").hidden = !counting;
    if (!counting) return;
    this.el("after-text").textContent = t("after.done") + " " + t("after.count." + st.action, { s: Math.max(0, this.afterLeft) });
    if (this.afterLeft > 0) {
      setTimeout(() => { this.afterLeft--; this.tickAfterAll(run); }, 1000);
    }
  },

  async setAfterAll(id) {
    const app = this.backend();
    if (!app || !app.SetAfterAll) return;
    try {
      this.renderAfterAll(await app.SetAfterAll(this.el(id).value));
    } catch (err) {
      this.showError(err);
      this.renderAfterAll(this.afterAll);
    }
  },

  async abortAfterAll() {
    const app = this.backend();
    if (!app || !app.AbortAfterAll) return;
    this.renderAfterAll(await app.AbortAfterAll());
  },

  // --- links dropped on the window ---

  // One link goes into the field and is looked up, like a pasted one.
  // Several are shown as a list first (links.js).
  async onDrop(dt) {
    if (!dt) return;
    let text = [dt.getData ? dt.getData("text/uri-list") : "", dt.getData ? dt.getData("text/plain") : ""].join("\n");
    for (const f of Array.from(dt.files || [])) {
      if (/\.(txt|url)$/i.test(f.name || "") && f.size < 1 << 20 && f.text) text += "\n" + (await f.text());
    }
    const links = linksIn(text);
    this.clearError();
    if (links.length === 0) return this.showError(t("drop.none"));
    return this.takeLinks(links);
  },

  // takeLinks: links that were dropped or pasted. One goes into the field
  // and is looked up; several are shown as a list first (links.js).
  async takeLinks(links) {
    if (links.length === 1) {
      this.el("link").value = links[0];
      return this.lookup();
    }
    return this.openLinks(links);
  },

  // onPaste: Ctrl+V anywhere in the window takes the links in the
  // clipboard like dropped ones. Typing into another field (a file name,
  // the search) stays what it is, and so does pasting text without a link.
  onPaste(e) {
    const data = e && e.clipboardData;
    const text = data && data.getData ? data.getData("text/plain") || data.getData("text/uri-list") : "";
    if (this.el("links").open) return this.linksPasted(e, text);
    const target = (e && e.target) || {};
    const tag = String(target.tagName || "").toLowerCase();
    const typing = tag === "input" || tag === "textarea" || tag === "select" || !!target.isContentEditable;
    if ((typing && target.id !== "link") || ["settings", "repair", "picker", "play", "send"].some((id) => this.el(id).open)) return;
    const links = linksIn(text);
    if (links.length === 0) return;
    if (e.preventDefault) e.preventDefault();
    this.clearError();
    return this.takeLinks(links);
  },

  // wireDrop: the page takes every drop itself. Left to the web view, a
  // dropped link or file would replace the whole window with that page.
  wireDrop() {
    let depth = 0;
    const zone = this.el("drop-zone");
    document.addEventListener("dragenter", (e) => { e.preventDefault(); depth++; zone.hidden = false; });
    document.addEventListener("dragover", (e) => {
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
    });
    document.addEventListener("dragleave", () => {
      depth = Math.max(0, depth - 1);
      if (depth === 0) zone.hidden = true;
    });
    document.addEventListener("drop", (e) => {
      e.preventDefault();
      depth = 0;
      zone.hidden = true;
      return this.onDrop(e.dataTransfer);
    });
  },

  // sendTrayTexts gives Go the words for the tray icon, in the page's language.
  sendTrayTexts() {
    const app = this.backend();
    if (!app || this.remote) return;
    app.SetTrayTexts({ open: t("tray.open"), copy: t("tray.copy"), addressTitle: t("tray.addressTitle"), addressText: t("tray.addressText"),
      countdownTitle: t("tray.allDoneTitle"), countdownText: t("tray.countdownText"), quit: t("tray.quit"), running: t("tray.running"),
      balloonTitle: t("tray.balloonTitle"), balloonText: t("tray.balloonText"),
      allDoneTitle: t("tray.allDoneTitle"), allDoneText: t("tray.allDoneText"), allDoneBad: t("tray.allDoneBad"),
      failedTitle: t("tray.failedTitle"), thereTitle: t("tray.thereTitle"), failedText: "{t}",
      addedTitle: t("tray.addedTitle"), copiedTitle: t("tray.copiedTitle") }).catch(() => {}); // only words; the tray has English ones
  },

  // --- activity log ---

  // A line with a key is shown in the page's language (and again in the
  // new one after a switch); the text is the English line from Go.
  logText(l) {
    return clipLong(l.key && l.key in globalThis.vcTexts.en ? t(l.key, l.vars) : l.text);
  },

  log(entry) {
    if (entry) {
      this.logLines.push(entry);
      if (this.logLines.length > maxLogLines) this.logLines.shift();
      this.lookedFor(entry);
    }
    // lvl-: a plain "info" would also be the class of the video info box.
    // The newest line stands on top, as in the list of the downloads.
    this.el("log").innerHTML = this.logLines.map((l) =>
      `<li class="lvl-${esc(l.level)}"><span class="time">${esc(l.time)}</span><span>${esc(this.logText(l))}</span></li>`).reverse().join("");
    const none = this.logLines.length === 0;
    this.el("log").hidden = this.el("clear-log").hidden = none;
    this.el("log-empty").hidden = !none;
  },

  async clearLog() {
    try {
      await this.backend().ClearLog(); // every page hears of it
    } catch (err) {
      this.showError(err, "set-error");
    }
  },

  setLanguage(setting) {
    globalThis.vcSetLanguage(globalThis.vcPickLanguage(setting, (globalThis.navigator || {}).language));
    const o = this.options();
    this.applyTexts();
    this.fillSelects();
    this.setOptions(o);
    if (this.info) this.showInfo(this.info);
    this.renderTools(this.tools);
    this.renderJobs();
    this.log(null);
    this.renderSpeed(this.speed);
    this.renderAfterAll(this.afterAll);
    this.showUpdate(this.update);
    this.renderRepair();
    this.renderSpace(this.init.space);
    this.fillSettings();
    this.sendTrayTexts();
  },

  wire() {
    const on = (id, type, fn) => this.el(id).addEventListener(type, fn);
    on("paste", "click", () => this.paste());
    on("lookup", "click", () => this.lookup());
    on("link", "keydown", (e) => { if (e.key === "Enter") this.lookup(); });
    on("link", "input", () => this.onLink());
    on("add", "click", () => this.add());
    on("choose-folder", "click", () => this.chooseFolder());
    on("options-toggle", "click", () => this.showOptions(this.el("options-box").hidden));
    on("opt-keep", "click", () => this.keepOptions());
    on("template-preset", "change", () => {
      const v = this.el("template-preset").value;
      if (v) this.el("template").value = v;
      this.schedulePreview();
    });
    on("template", "input", () => { this.syncPreset(); this.schedulePreview(); });
    on("own-name", "input", () => { this.ownNameEdited = true; this.schedulePreview(); });
    on("own-name-reset", "click", () => this.resetOwnName());
    on("clean-names", "change", () => this.schedulePreview());
    on("pause-all", "click", () => this.backend() && this.backend().PauseAll());
    on("resume-all", "click", () => this.backend() && this.backend().ResumeAll());
    on("speed", "input", () => this.moveSpeed(false));
    on("speed", "change", () => this.moveSpeed(true));
    on("after-all", "change", () => this.setAfterAll("after-all"));
    on("after-abort", "click", () => this.abortAfterAll());
    this.wireDrop();
    for (const id of ["quality", "container", "audio-format", "sub-mode", "playlist"]) {
      on(id, "change", () => { this.updateVisibility(); this.schedulePreview(); });
    }
    on("formats", "change", (e) => {
      const r = e.target;
      if (r && r.name === "format") this.chooseFormat(r.value, r.dataset.video === "1", r.dataset.audio === "1");
    });
    on("sub-chips", "click", (e) => {
      const b = e.target && e.target.closest ? e.target.closest("[data-lang]") : null;
      if (b) this.toggleLang(b.dataset.lang);
    });
    on("update-now", "click", () => this.installUpdate());
    on("update-notes", "click", () => this.openRelease());
    document.addEventListener("paste", (e) => this.onPaste(e));
    on("open-folder", "click", () => this.backend() && this.backend().OpenFolder("downloads").catch((err) => this.showError(err)));
    this.wireList(on); // list.js
    this.wireSettings(on); // settings.js
    this.wireRepair(on); // repair.js
    this.wirePicker(on); // picker.js
    this.wireLinks(on); // links.js
    this.wireDevice(on); // device.js
    this.wireAccount(on); // account.js
    this.wireTries(on); // tries.js
    this.wirePhones(on); // wireguard.js
    this.wireSend(on); // send.js
    on("clip-use", "click", () => {
      this.el("link").value = this.el("clip-url").textContent;
      this.el("clip-banner").hidden = true;
      this.lookup();
    });
    on("clip-dismiss", "click", () => { this.el("clip-banner").hidden = true; });
  },

  listen() {
    const rt = window.runtime;
    if (!rt || !rt.EventsOn) return;
    rt.EventsOn("tools", (list) => this.renderTools(list));
    rt.EventsOn("job", (j) => this.upsertJob(j));
    rt.EventsOn("log", (l) => this.log(l));
    rt.EventsOn("logcleared", () => { this.logLines = []; this.log(null); });
    rt.EventsOn("speed", (st) => this.renderSpeed(st));
    rt.EventsOn("afterall", (st) => this.renderAfterAll(st));
    rt.EventsOn("repair", (f) => this.repairChanged(f));
    rt.EventsOn("update", (u) => this.showUpdate(u));
    rt.EventsOn("updatefailed", (text) => this.showError(text));
    rt.EventsOn("title", (title) => { document.title = title; });
    rt.EventsOn("space", (s) => this.renderSpace(s));
    rt.EventsOn("quit", () => this.showEnded());
    rt.EventsOn("online", (on) => this.showOnline(on));
    rt.EventsOn("refresh", () => this.refresh());
    rt.EventsOn("settings", () => this.newSettings());
    rt.EventsOn("clipboard", (link) => {
      this.el("clip-url").textContent = link;
      this.el("clip-banner").hidden = false;
    });
  },

  // showState shows everything of init but the form, which may hold what
  // the user is just typing.
  showState() {
    this.renderTools(this.init.tools);
    this.jobs = new Map((this.init.jobs || []).map((j) => [j.id, j]));
    this.logLines = (this.init.log || []).slice(-maxLogLines);
    this.log(null);
    this.renderSpeed(this.init.speed);
    this.renderAfterAll(this.init.afterAll);
    this.showUpdate(this.init.update);
    this.el("version").textContent = this.init.version;
    document.title = this.init.title || "VideoCatcher";
    this.showSide();
    this.renderJobs();
    this.askTries();
    if (window.runtime && window.runtime.EventsSince) window.runtime.EventsSince(this.init.seq);
  },

  // refresh: the line to the program was gone; whatever happened meanwhile
  // is in the state it gives now.
  async refresh() {
    try {
      this.init = await this.backend().Initial();
      this.showState();
      if (this.restarts) this.el("restart-says").textContent = t("set.restarted");
      this.restarts = false;
      if (this.el("repair").open) this.repairShow(await this.backend().RepairList());
    } catch (err) {
      this.showError(err);
    }
  },

  // newSettings: they were saved, here or on another page.
  async newSettings() {
    try {
      const before = this.init.settings;
      this.init.settings = (await this.backend().Initial()).settings;
      const folder = this.init.settings.defaults.outputDir;
      if (this.el("folder").value === before.defaults.outputDir && folder !== before.defaults.outputDir) {
        this.el("folder").value = folder;
        this.schedulePreview();
      }
      if (this.init.settings.language !== before.language) this.setLanguage(this.init.settings.language);
      this.renderLinkTo(this.init.settings.linkTo);
      if (this.el("settings").open && document.activeElement !== this.el("set-link-to")) this.fillSettings();
    } catch (err) {
      this.showError(err);
    }
  },

  async start() {
    globalThis.vcPlaceIcons();
    this.wire();
    // The language of the browser until the program has said the chosen one:
    // on a slow line the page would stand there without a word.
    globalThis.vcSetLanguage(globalThis.vcPickLanguage("auto", (globalThis.navigator || {}).language));
    this.applyTexts();
    const app = this.backend();
    if (!app) {
      this.showError(t("err.noBackend"));
      return;
    }
    try {
      this.listen();
      this.init = await app.Initial();
      globalThis.vcSetLanguage(globalThis.vcPickLanguage(this.init.settings.language, (globalThis.navigator || {}).language));
      this.applyTexts();
      this.fillSelects();
      this.setOptions(this.init.settings.defaults);
      this.showState();
      this.sendTrayTexts();
      this.schedulePreview();
      this.takeSent();
    } catch (err) {
      this.showError(err);
    }
  },
};

// The checks read these; in the window they are simply unused globals.
globalThis.kitUI = ui;
globalThis.kitFormatSize = formatSize;
globalThis.vcEsc = esc;
globalThis.vcFormatDuration = formatDuration;
globalThis.vcBaseName = baseName;
globalThis.vcClipLong = clipLong;
globalThis.vcLinksIn = linksIn;

document.addEventListener("DOMContentLoaded", () => ui.start());
