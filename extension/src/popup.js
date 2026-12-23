// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The window behind the toolbar button: send the page, or one of the videos
// background.js found on it. Everything from a page (links, titles) goes in
// as text (textContent), never as markup.
"use strict";

const { api, sendToApp, messageFor, tabKey, recKey, hostOf, shortPath, formatSize, formatDuration } = globalThis.vc;

const msg = (key, ...subs) => api.i18n.getMessage(key, subs.map(String)) || key;
const $ = (id) => document.getElementById(id);

const popup = {
  tab: null,

  texts() {
    for (const node of document.querySelectorAll("[data-i18n]")) node.textContent = msg(node.dataset.i18n);
  },

  async currentTab() {
    const [tab] = await api.tabs.query({ active: true, currentWindow: true });
    return tab || null;
  },

  // Firefox gives site access in Manifest V3 only when the user allows it;
  // without it nothing can be seen.
  async checkAccess() {
    const ok = await api.permissions.contains({ origins: ["<all_urls>"] });
    $("need-access").hidden = ok;
  },

  async checkConnection() {
    const reply = await sendToApp({ type: "ping" });
    $("not-connected").hidden = reply.ok;
    $("status").textContent = reply.ok ? msg("connected", reply.version || "") : "";
    return reply.ok;
  },

  // explain turns a reply of the helper into a sentence.
  explain(reply) {
    switch (reply.code) {
      case "not-connected": return msg("notConnected");
      case "bad-link": return msg("errBadLink");
      case "start": return msg("errStart");
      case "locked": return msg("lockedVideo");
      case "old-app": return msg("errOldApp");
      case "empty": return msg("recordEmpty");
      case "disk": return msg("recordDisk", reply.error || "");
    }
    return msg("errOther", reply.error || reply.code || "?");
  },

  showResult(el, reply) {
    el.hidden = false;
    el.className = "result " + (reply.ok ? "ok" : "bad");
    el.textContent = reply.ok ? msg("sent") : this.explain(reply);
    if (reply.code === "not-connected") $("not-connected").hidden = false;
  },

  async send(item, button, resultEl) {
    if (!this.tab) return;
    button.disabled = true;
    resultEl.hidden = false;
    resultEl.className = "result";
    resultEl.textContent = msg("sending");
    const reply = await sendToApp(await messageFor(this.tab, item, $("with-cookies").checked));
    this.showResult(resultEl, reply);
    button.disabled = reply.ok;
  },

  kindLabel(kind) {
    return {
      hls: msg("kindHls"), dash: msg("kindDash"), ism: msg("kindIsm"), video: msg("kindVideo"), audio: msg("kindAudio"),
      embed: msg("kindEmbed"),
    }[kind] || kind;
  },

  // details says what is known about a found video, after its host: for an
  // HLS stream whether it holds all qualities or one, how long it is, and
  // for a file its size (for a stream that would be the size of its list).
  details(item) {
    const parts = [hostOf(item.via === "memory" ? item.base : item.url)];
    if (item.via === "memory") parts.push(msg("fromMemory"));
    if (item.kind === "hls" && item.master === true) parts.push(msg("allQualities"));
    if (item.kind === "hls" && item.master === false) parts.push(msg("oneQuality"));
    if (item.live) parts.push(msg("liveNow"));
    if (item.height) parts.push(item.height + "p");
    if (item.tracks === "v" && item.hasSound) parts.push(msg("withSound"));
    parts.push(formatDuration(item.duration));
    if (item.kind === "video" || item.kind === "audio") parts.push(formatSize(item.size));
    if (item.via === "named") parts.push(msg("fromData"));
    return parts.filter(Boolean).join(", ");
  },

  itemRow(item) {
    const li = document.createElement("li");
    li.className = "item";
    const what = document.createElement("span");
    what.className = "what";
    const kind = document.createElement("span");
    kind.className = "kind";
    kind.textContent = item.kind === "embed" ? "PLAYER" : item.kind.toUpperCase();
    kind.title = this.kindLabel(item.kind);
    what.append(kind, document.createTextNode(this.details(item)));
    const where = document.createElement("span");
    where.className = "where";
    where.textContent = [shortPath(item.via === "memory" ? item.base : item.url), item.frameUrl ? msg("inFrame", hostOf(item.frameUrl)) : "",
      item.page ? msg("fromBefore", item.title || shortPath(item.page)) : ""].filter(Boolean).join("  ");
    where.title = item.via === "memory" ? item.base : item.url;
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = msg("send");
    const result = document.createElement("p");
    result.hidden = true;
    button.addEventListener("click", () => this.send(item, button, result));
    li.append(what, button, where, result);
    return li;
  },

  async showItems() {
    const list = $("items");
    list.textContent = "";
    $("record").disabled = !this.canRecord();
    if (!this.tab) return;
    const got = await api.storage.session.get(tabKey(this.tab.id));
    const tab = got[tabKey(this.tab.id)] || { items: [] };
    // Sound of its own goes with its picture (common.js, soundFor).
    const all = tab.items || [];
    const sound = all.some((x) => x.tracks === "a");
    const picture = all.some((x) => x.tracks === "v");
    const items = all.filter((x) => !(picture && x.tracks === "a")).map((x) => ({ ...x, hasSound: sound }));
    // A video that plays from memory and no stream to it: say so instead of
    // "nothing found", the page itself or a listed player may still work.
    const hidden = tab.blob === true && !items.some((x) => x.kind !== "embed");
    $("hidden-video").hidden = !hidden;
    $("found-hint").hidden = !items.some((x) => x.kind !== "embed");
    $("nothing").hidden = items.length > 0 || hidden || tab.locked === true;
    $("locked-video").hidden = tab.locked !== true;
    if (tab.locked) $("hidden-video").hidden = true;
    $("record").disabled = !this.canRecord() || tab.locked === true;
    for (const item of items) list.append(this.itemRow(item));
  },

  canRecord() {
    return !!this.tab && /^https?:/i.test(this.tab.url || "");
  },

  // showRecording says how the recording of this tab goes (recorder.js).
  async showRecording() {
    if (!this.tab) return;
    const key = recKey(this.tab.id);
    const rec = (await api.storage.session.get(key))[key];
    const running = !!rec && (rec.state === "waiting" || rec.state === "running");
    this.recording = running;
    const button = $("record");
    button.textContent = msg(running ? "recordStop" : "record");
    button.className = running ? "recording" : "primary";
    $("record-hint").hidden = running;
    $("record-fast").disabled = running; // it counts when the page loads anew
    const out = $("record-state");
    out.hidden = !rec;
    if (!rec) return;
    out.className = "result" + (rec.state === "done" ? " ok" : rec.state === "failed" ? " bad" : "");
    if (rec.state === "waiting") out.textContent = msg("recordWaiting");
    else if (rec.state === "running") out.textContent = msg("recordRunning", formatSize(rec.bytes), formatDuration(rec.at) || "0:00", rec.of ? formatDuration(rec.of) : "?");
    else if (rec.state === "done") out.textContent = msg("recordDone", formatSize(rec.bytes));
    else out.textContent = this.explain({ code: rec.code, error: rec.error });
  },

  async toggleRecording() {
    const button = $("record");
    button.disabled = true;
    const reply = await api.runtime.sendMessage({ type: "vc-record", tabId: this.tab.id, stop: this.recording === true });
    button.disabled = false;
    if (reply && !reply.ok && !(this.recording && reply.code === "not-running")) {
      const out = $("record-state");
      out.hidden = false;
      out.className = "result bad";
      out.textContent = this.explain(reply);
      return;
    }
    await this.showRecording();
  },

  // copyReport puts what the extension saw on this page on the clipboard,
  // with the links shortened, for an issue about a video it did not find.
  async copyReport() {
    const out = $("report-result");
    out.hidden = false;
    let ok = false;
    try {
      const reply = await api.runtime.sendMessage({ type: "vc-report", tabId: this.tab.id, pageUrl: this.tab.url || "" });
      if (reply && reply.text) {
        await navigator.clipboard.writeText(reply.text);
        ok = true;
      }
    } catch (e) {
      // No answer or no clipboard: said below.
    }
    out.className = "result " + (ok ? "ok" : "bad");
    out.textContent = msg(ok ? "reportCopied" : "reportFailed");
  },

  async start() {
    this.texts();
    this.tab = await this.currentTab();
    const settings = await api.storage.local.get(["withCookies", "recordFast"]);
    $("record-fast").checked = settings.recordFast !== false;
    $("record-fast").addEventListener("change", (e) => api.storage.local.set({ recordFast: e.target.checked }));
    $("record").addEventListener("click", () => this.toggleRecording());
    $("with-cookies").checked = !!settings.withCookies;
    $("with-cookies").addEventListener("change", (e) => api.storage.local.set({ withCookies: e.target.checked }));
    $("send-page").disabled = !this.tab || !/^https?:/i.test(this.tab.url || "");
    $("send-page").addEventListener("click", () => this.send(null, $("send-page"), $("page-result")));
    $("allow-sites").addEventListener("click", async () => {
      // Must be called right in the click, or the browser refuses to ask.
      const ok = await api.permissions.request({ origins: ["<all_urls>"] });
      $("need-access").hidden = ok;
    });
    $("report").disabled = !this.tab;
    $("report").addEventListener("click", () => this.copyReport());
    $("clear").addEventListener("click", async () => {
      if (!this.tab) return;
      await api.storage.session.remove(tabKey(this.tab.id));
      api.action.setBadgeText({ tabId: this.tab.id, text: "" }).catch(() => {}); // the tab may be gone
      this.showItems();
    });
    api.storage.onChanged.addListener((changes, area) => {
      if (area !== "session" || !this.tab) return;
      if (tabKey(this.tab.id) in changes) this.showItems();
      if (recKey(this.tab.id) in changes) this.showRecording();
    });
    await Promise.all([this.showItems(), this.showRecording(), this.checkAccess(), this.checkConnection()]);
  },
};

globalThis.vcPopup = popup;
document.addEventListener("DOMContentLoaded", () => popup.start());
