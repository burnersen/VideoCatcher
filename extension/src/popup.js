// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The window behind the toolbar button: the videos background.js found on the
// page, the best first (quality.js), with what VideoCatcher-v2 says about each
// (check.js); or send the page itself. Everything from a page (links, titles) goes in
// as text (textContent), never as markup.
"use strict";

const { api, deliver, serverAddress, messageFor, tabKey, textKey, checkKey, recKey, hostOf, shortPath, formatSize, formatDuration, recordLimit, limitAt, placeOf } = globalThis.vc;
const { videos: videosOf, wanted, choose, toCheck } = globalThis.vcQuality;

const msg = (key, ...subs) => api.i18n.getMessage(key, subs.map(String)) || key;
const $ = (id) => document.getElementById(id);

const popup = {
  tab: null,
  address: "", // of the server of one's own, if there is one
  server: "", // the same while videos go there, "" while they go to this computer
  app: null, // what VideoCatcher-v2 answered: its version, what it can, its quality setting
  checks: {},
  picked: new Map(), // url -> the quality picked for its video
  sent: new Map(), // url -> the quality it was sent in
  asked: new Set(), // checked by itself since the popup opened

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
    const reply = await deliver({ type: "ping" });
    this.app = reply.ok ? reply : null;
    this.showNoWay(reply);
    $("status").textContent = !reply.ok ? "" : this.server ? msg("connectedServer", hostOf(this.server)) : msg("connected", reply.version || "");
    await this.showFolders();
    return reply.ok;
  },

  // showNoWay says why nothing can be sent: the helper, or the server.
  showNoWay(reply) {
    const server = ["sign-in", "no-server"].includes(reply.code);
    $("not-connected").hidden = reply.ok || server;
    $("no-server").hidden = !server;
    if (server) $("no-server-text").textContent = this.explain(reply);
  },

  // --- a server of one's own ---

  // showTarget shows where videos go: this computer or the server.
  showTarget() {
    $("target").hidden = !this.address;
    $("to-pc").setAttribute("aria-pressed", String(!this.server));
    $("to-server").setAttribute("aria-pressed", String(!!this.server));
    $("cookies-hint").textContent = msg(this.server ? "withCookiesHintServer" : "withCookiesHint");
    this.showRecordPart();
  },
  // showKeep offers to keep the login only where one goes along, and to a
  // VideoCatcher-v2 that can keep it.
  showKeep() {
    $("keep-part").hidden = !$("with-cookies").checked || !this.can("keep");
  },
  // Recordings are written by the program on this computer while they run.
  showRecordPart() {
    $("record-part").hidden = !!this.server && !this.recording;
    $("record-here").hidden = !this.server || !!this.recording;
  },

  async readTarget() {
    const s = await api.storage.local.get(["server", "toServer"]);
    this.address = serverAddress(s.server);
    this.server = s.toServer === true ? this.address : "";
    this.showTarget();
  },

  async setTarget(change) {
    await api.storage.local.set(change);
    // What the one could load says nothing about the other.
    if (this.tab) await api.storage.session.remove(checkKey(this.tab.id));
    this.sent.clear();
    this.asked.clear();
    this.app = null;
    await this.readTarget();
    await this.checkConnection();
    await this.showItems();
    $("check-part").hidden = !this.can("check");
    this.showKeep();
  },

  async saveServer() {
    const text = $("server-address").value.trim();
    const address = serverAddress(text);
    const out = $("server-result");
    out.hidden = !text || !!address;
    out.className = "result bad";
    out.textContent = out.hidden ? "" : msg("errServerAddress");
    if (text && !address) return;
    $("server-address").value = address;
    await this.setTarget({ server: address, toServer: !!address, serverFolder: "" });
    if (!address) return;
    out.hidden = false;
    out.className = "result " + (this.app ? "ok" : "bad");
    out.textContent = this.app ? msg("connectedServer", hostOf(address)) : $("no-server-text").textContent;
  },

  // showFolders offers the folders the server has for its videos.
  async showFolders() {
    const names = (this.server && this.app && this.app.folders) || [];
    $("folder-part").hidden = names.length === 0;
    const select = $("server-folder");
    select.textContent = "";
    if (names.length === 0) return;
    const { serverFolder } = await api.storage.local.get("serverFolder");
    // A folder that is gone: back to the usual one.
    if (serverFolder && !names.includes(serverFolder)) await api.storage.local.set({ serverFolder: "" });
    for (const name of ["", ...names]) {
      const o = document.createElement("option");
      o.value = name;
      o.textContent = name || msg("folderUsual");
      o.selected = name === (serverFolder || "");
      select.append(o);
    }
  },

  // explain turns a reply of the helper into a sentence.
  explain(reply) {
    switch (reply.code) {
      case "not-connected": return msg("notConnected");
      case "sign-in": return msg("errSignIn");
      case "no-server": return msg("errNoServer", hostOf(this.server || this.address));
      case "no-folder": return msg("errNoFolder");
      case "bad-link": return msg("errBadLink");
      case "start": return msg("errStart");
      case "locked": return msg("lockedVideo");
      case "old-app": return msg("errOldApp");
      case "empty": return msg("recordEmpty");
      case "busy": return msg("recordBusy");
      case "gone": return msg("recordGone");
      case "disk": return msg("recordDisk", reply.error || "");
    }
    return msg("errOther", reply.error || reply.code || "?");
  },

  showResult(el, reply) {
    el.hidden = false;
    el.className = "result " + (reply.ok ? "ok" : "bad");
    el.textContent = reply.ok ? msg(this.server ? "sentServer" : "sent") : this.explain(reply);
    if (["not-connected", "sign-in", "no-server"].includes(reply.code)) this.showNoWay(reply);
  },

  async send(item, button, resultEl, more) {
    if (!this.tab) return null;
    button.disabled = true;
    resultEl.hidden = false;
    resultEl.className = "result";
    resultEl.textContent = msg("sending");
    const reply = await deliver(await messageFor(this.tab, item, $("with-cookies").checked, more));
    this.showResult(resultEl, reply);
    button.disabled = reply.ok;
    return reply;
  },

  kindLabel(kind) {
    return {
      hls: msg("kindHls"), dash: msg("kindDash"), ism: msg("kindIsm"), video: msg("kindVideo"), audio: msg("kindAudio"),
      embed: msg("kindEmbed"),
    }[kind] || kind;
  },

  can(what) {
    return ((this.app && this.app.can) || []).includes(what);
  },

  // chosen is the quality of a video that goes with a click: the one picked
  // in the popup, else what the settings of the window say.
  chosen(video) {
    const lines = video.links.map((x) => this.picked.get(x.url)).find(Boolean);
    const picked = video.qualities.find((q) => q.lines === lines);
    return { quality: picked || wanted(video, this.setting()), picked: !!picked };
  },
  setting() {
    return (this.app && this.app.quality) || "best";
  },

  async sendVideo(video, button, resultEl) {
    const { quality, picked } = this.chosen(video);
    const c = choose(video, quality, picked);
    const reply = await this.send(c.link, button, resultEl, { height: this.can("height") ? c.height : 0, others: this.can("others") ? c.others : [] });
    if (reply && reply.ok) for (const x of video.links) this.sent.set(x.url, quality ? quality.lines : 0);
  },
  // wasSent: this video in this quality is on its way already.
  wasSent(video) {
    const { quality } = this.chosen(video);
    return video.links.some((x) => this.sent.has(x.url) && this.sent.get(x.url) === (quality ? quality.lines : 0));
  },

  sizeText(q) {
    if (!q || !q.size) return "";
    return q.about ? msg("about", formatSize(q.size)) : formatSize(q.size);
  },

  // summary is a video in a few words: "1080p, 42:10, about 1.8 GB".
  summary(video) {
    const { quality, picked } = this.chosen(video);
    const sound = !picked && this.setting() === "audio" || video.kind === "audio";
    return [sound ? msg("soundOnly") : quality ? quality.lines + "p" : "", video.live ? msg("liveNow") : formatDuration(video.duration), sound ? "" : this.sizeText(quality)].filter(Boolean).join(", ");
  },

  // about says the rest of what is known: where it comes from and how.
  about(video) {
    const item = video.links[0];
    const parts = [hostOf(item.via === "memory" ? item.base : item.url)];
    if (item.via === "memory") parts.push(msg("fromMemory"));
    if (video.qualities.length === 0 && item.kind === "hls") parts.push(item.master === true ? msg("allQualities") : item.master === false ? msg("oneQuality") : "");
    if (item.tracks === "v" && item.hasSound) parts.push(msg("withSound"));
    if (video.links.every((x) => x.via === "named")) parts.push(msg("fromData"));
    if (video.links.length > 1) parts.push(msg("moreLinks", video.links.length));
    return parts.filter(Boolean).join(", ");
  },

  // qualityPicker is the list of qualities of a video, or nothing where
  // there is no choice, or a VideoCatcher-v2 that does not know it.
  qualityPicker(video) {
    const own = video.qualities.every((q) => q.link !== video.qualities[0].link || q === video.qualities[0]);
    if (video.qualities.length < 2 || !this.can("height") && !own) return null;
    const { quality, picked } = this.chosen(video);
    const select = document.createElement("select");
    select.title = msg("quality");
    select.setAttribute("aria-label", msg("quality"));
    const option = (value, text, on) => {
      const o = document.createElement("option");
      o.value = String(value);
      o.textContent = text;
      o.selected = on;
      select.append(o);
    };
    if (this.setting() === "audio") option(0, msg("soundOnly"), !picked);
    for (const q of video.qualities) option(q.lines, [q.lines + "p", this.sizeText(q)].filter(Boolean).join(", "), q === quality && (picked || this.setting() !== "audio"));
    select.addEventListener("change", () => {
      for (const x of video.links) this.picked.set(x.url, Number(select.value));
      select.blur();
      this.showItems();
    });
    return select;
  },

  // stateLine says what VideoCatcher-v2 found out about a video (check.js).
  stateLine(video) {
    const p = document.createElement("p");
    const state = video.state;
    p.className = "state" + (state === "yes" ? " ok" : state === "no" ? " bad" : "");
    const why = video.check && video.check.why ? msg("why_" + video.check.why) : "";
    if (video.check && video.check.error) p.title = video.check.error; // in VideoCatcher-v2's words
    const reason = why && why !== "why_" + video.check.why ? why : msg("why_other");
    p.textContent = state === "yes" ? msg("checkYes") : state === "no" ? msg("checkNo", reason) : state === "running" ? msg("checking")
      : state === "maybe" ? msg("checkMaybe", reason) : "";
    if (this.can("check") && !this.recording && !this.locked && state !== "yes" && state !== "running") {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "ghost small";
      button.textContent = msg(state ? "checkAgain" : "check");
      button.title = msg("checkHint");
      button.addEventListener("click", () => this.askCheck([choose(video, this.chosen(video).quality).link.url]));
      p.append(button);
    }
    return p;
  },

  videoRow(video) {
    const item = video.links[0];
    const li = document.createElement("li");
    li.className = "item";
    const what = document.createElement("span");
    what.className = "what";
    const kind = document.createElement("span");
    kind.className = "kind";
    kind.textContent = item.kind === "embed" ? "PLAYER" : item.kind.toUpperCase();
    kind.title = this.kindLabel(item.kind);
    what.append(kind);
    const picker = this.qualityPicker(video);
    if (picker) what.append(picker, document.createTextNode([" ", video.live ? msg("liveNow") : formatDuration(video.duration)].join("")));
    else what.append(document.createTextNode(this.summary(video) || (item.kind === "embed" ? hostOf(item.url) : msg("qualityUnknown"))));
    const where = document.createElement("span");
    where.className = "where";
    where.textContent = [this.about(video), shortPath(item.via === "memory" ? item.base : item.url), item.frameUrl ? msg("inFrame", hostOf(item.frameUrl)) : "",
      item.page ? msg("fromBefore", item.title || shortPath(item.page)) : ""].filter(Boolean).join("  ");
    where.title = item.via === "memory" ? item.base : item.url;
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = msg("send");
    const result = document.createElement("p");
    result.hidden = true;
    if (this.wasSent(video)) {
      button.disabled = true;
      this.showResult(result, { ok: true });
    }
    button.addEventListener("click", () => this.sendVideo(video, button, result));
    li.append(what, button, where, this.stateLine(video), result);
    return li;
  },

  // showBest is the one big button: the best video of the page, in the
  // quality of the settings. VideoCatcher-v2 goes on with the other ways to
  // the same video by itself when the first does not work.
  showBest(videos) {
    const best = videos.find((v) => !v.page && v.state !== "no" && (v.kind !== "embed" || v.state === "yes"));
    const button = $("best");
    this.bestVideo = this.locked ? null : best || null;
    $("best-part").hidden = !this.bestVideo;
    this.showRank();
    if (!this.bestVideo) return;
    const says = this.summary(best);
    button.textContent = says ? msg("best", says) : msg("bestPlain");
    button.disabled = this.wasSent(best);
    if (!button.disabled) return;
    this.showResult($("best-result"), { ok: true });
  },

  // autoCheck asks about the best finds as soon as the popup opens, each
  // once, unless the user does not want that.
  autoCheck(videos) {
    if (!this.can("check") || !$("check-found").checked || this.recording || this.locked) return;
    const urls = toCheck(videos, this.checks, Date.now(), this.setting()).filter((u) => !this.asked.has(u));
    if (urls.length > 0) this.askCheck(urls);
  },
  askCheck(urls) {
    for (const u of urls) this.asked.add(u);
    api.runtime.sendMessage({ type: "vc-check", tabId: this.tab.id, urls, cookies: $("with-cookies").checked }).catch(() => {}); // unchecked then, as before
  },

  async showItems() {
    const list = $("items");
    // An open list of qualities would close under the mouse.
    if (document.activeElement && document.activeElement.tagName === "SELECT") {
      this.later = true;
      return;
    }
    this.later = false;
    $("record").disabled = !this.canRecord();
    if (!this.tab) return;
    const id = this.tab.id;
    const got = await api.storage.session.get([tabKey(id), textKey(id), checkKey(id)]);
    const tab = got[tabKey(id)] || { items: [] };
    const now = Date.now();
    // One that never came to an end (the browser stopped the worker) is no answer.
    this.checks = Object.fromEntries(Object.entries(got[checkKey(id)] || {}).filter(([, c]) => c.state !== "running" || now - c.at < 180000));
    this.locked = tab.locked === true;
    const videos = videosOf(tab.items || [], got[textKey(id)] || [], this.checks);
    const real = videos.some((v) => v.kind !== "embed");
    // A video that plays from memory and no stream to it: say so instead of
    // "nothing found", the page itself or a listed player may still work.
    const hidden = tab.blob === true && !real;
    $("hidden-video").hidden = !hidden || this.locked;
    $("found-hint").hidden = !real;
    $("nothing").hidden = videos.length > 0 || hidden || this.locked;
    $("locked-video").hidden = !this.locked;
    $("record").disabled = !this.canRecord() || this.locked;
    list.textContent = "";
    for (const v of videos) list.append(this.videoRow(v));
    this.showBest(videos);
    this.autoCheck(videos);
  },

  canRecord() {
    return !!this.tab && /^https?:/i.test(this.tab.url || "");
  },

  // showRank gives the one button that is most likely wanted its color.
  showRank() {
    $("record").className = this.recording ? "recording" : this.bestVideo || !$("record-more").hidden ? "" : "primary";
  },

  // showRecording says how the recording of this tab goes (recorder.js).
  async showRecording() {
    if (!this.tab) return;
    const key = recKey(this.tab.id);
    const rec = (await api.storage.session.get(key))[key];
    const running = !!rec && ["waiting", "running", "again"].includes(rec.state);
    this.recording = running;
    this.showRecordPart();
    const button = $("record");
    button.textContent = msg(running ? "recordStop" : "record");
    $("record-hint").hidden = running;
    $("record-speed").disabled = running; // it counts when the page loads anew
    // The rest of a film, on the page it was recorded from.
    const page = (u) => String(u || "").split("#")[0];
    const more = !!rec && rec.state === "done" && !!rec.recording && page(rec.page) === page(this.tab.url) && !this.locked;
    $("record-more").hidden = !more;
    this.showRank();
    const out = $("record-state");
    out.hidden = !rec;
    if (!rec) return;
    out.className = "result" + (rec.state === "done" ? " ok" : rec.state === "failed" ? " bad" : "");
    if (rec.state === "waiting") out.textContent = msg("recordWaiting");
    else if (rec.state === "running") out.textContent = msg("recordRunning", formatSize(rec.bytes), ...this.howFar(rec));
    else if (rec.state === "again") out.textContent = msg("recordAgain", ...this.howFar(rec));
    else if (rec.state === "done" && rec.recording) out.textContent = msg("recordPart", formatSize(rec.bytes), ...this.howFar(rec));
    else if (rec.state === "done") out.textContent = msg("recordDone", formatSize(rec.bytes));
    else out.textContent = this.explain({ code: rec.code, error: rec.error });
  },

  // howFar is how much of a film is there: "43", "90 min"; short ones in
  // minutes and seconds.
  howFar(rec) {
    if (rec.of >= 600) return [Math.floor(rec.at / 60), msg("minutes", Math.round(rec.of / 60))];
    return [formatDuration(rec.at) || "0:00", rec.of ? formatDuration(rec.of) : "?"];
  },

  // showSpeed says in words what the slider means.
  showSpeed() {
    const limit = limitAt(Number($("record-speed").value));
    $("record-speed-text").textContent = limit === 0 ? msg("speedFull") : limit === 1 ? msg("speedReal")
      : msg("speedLimit", limit.toLocaleString(api.i18n.getUILanguage(), { maximumFractionDigits: 1 }));
  },

  async toggleRecording(more) {
    const button = $(more ? "record-more" : "record");
    button.disabled = true;
    const reply = await api.runtime.sendMessage({ type: "vc-record", tabId: this.tab.id, stop: !more && this.recording === true, more: more === true });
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
    const settings = await api.storage.local.get(["withCookies", "keepLogin", "recordLimit", "recordFast", "checkFound"]);
    $("record-speed").value = placeOf(recordLimit(settings));
    this.showSpeed();
    $("record-speed").addEventListener("input", () => this.showSpeed());
    $("record-speed").addEventListener("change", (e) => api.storage.local.set({ recordLimit: limitAt(Number(e.target.value)) }));
    $("record").addEventListener("click", () => this.toggleRecording());
    $("record-more").addEventListener("click", () => this.toggleRecording(true));
    $("with-cookies").checked = !!settings.withCookies;
    $("with-cookies").addEventListener("change", (e) => {
      api.storage.local.set({ withCookies: e.target.checked });
      this.showKeep();
      // With the login the answer may be another one.
      const no = Object.keys(this.checks).filter((u) => this.checks[u].state === "no");
      if (this.can("check") && !this.recording && no.length > 0) this.askCheck(no);
    });
    $("keep-login").checked = settings.keepLogin === true;
    $("keep-login").addEventListener("change", (e) => api.storage.local.set({ keepLogin: e.target.checked }));
    $("check-found").checked = settings.checkFound !== false;
    $("check-found").addEventListener("change", (e) => {
      api.storage.local.set({ checkFound: e.target.checked });
      this.showItems();
    });
    await this.readTarget();
    $("server-address").value = this.address;
    $("to-pc").addEventListener("click", () => this.setTarget({ toServer: false }));
    $("to-server").addEventListener("click", () => this.setTarget({ toServer: true }));
    $("server-form").addEventListener("submit", (e) => {
      e.preventDefault();
      this.saveServer();
    });
    for (const id of ["open-server", "sign-in-server"]) $(id).addEventListener("click", () => api.tabs.create({ url: this.address + "/" }));
    $("server-folder").addEventListener("change", (e) => api.storage.local.set({ serverFolder: e.target.value }));
    $("best").addEventListener("click", () => this.bestVideo && this.sendVideo(this.bestVideo, $("best"), $("best-result")));
    $("items").addEventListener("focusout", () => setTimeout(() => this.later && this.showItems(), 0));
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
      await api.storage.session.remove([tabKey(this.tab.id), checkKey(this.tab.id)]);
      api.action.setBadgeText({ tabId: this.tab.id, text: "" }).catch(() => {}); // the tab may be gone
      this.showItems();
    });
    api.storage.onChanged.addListener((changes, area) => {
      if (area !== "session" || !this.tab) return;
      if (tabKey(this.tab.id) in changes || checkKey(this.tab.id) in changes) this.showItems();
      if (recKey(this.tab.id) in changes) this.showRecording();
    });
    await Promise.all([this.showRecording(), this.checkAccess(), this.showItems()]);
    // Once more with what VideoCatcher-v2 can and wants.
    if (await this.checkConnection()) await this.showItems();
    $("check-part").hidden = !this.can("check");
    this.showKeep();
  },
};

globalThis.vcPopup = popup;
document.addEventListener("DOMContentLoaded", () => popup.start());
