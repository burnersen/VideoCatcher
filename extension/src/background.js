// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Watches what the pages load and keeps, per tab, the videos it saw: HLS
// and DASH streams and video files, also those inside embedded players
// (iframes), which a page link alone would not reveal. What the requests
// do not show comes from the pages themselves: page.js reads the answers a
// player gets (a stream behind a link and a type that say nothing),
// content.js the videos the page names. Nothing is sent
// anywhere until the user clicks: the list stays in the browser's session
// storage and is gone when the browser closes.
//
// Chrome and Edge run this as a service worker (common.js comes with
// importScripts); Firefox as a background page with all scripts listed in
// the manifest. A service worker may be stopped at any time, so the lists
// live in storage.session, not in variables.
"use strict";

if (typeof globalThis.vc === "undefined" && typeof importScripts === "function") {
  importScripts("common.js", "quality.js", "recorder.js", "check.js");
}
const { api, classify, addItem, pageItems, deliver, withLogin, withPass, messageFor, totalSize, header, sentHeaders, browserHeaders,
  traceLine, pageNotes, pageTexts, addTexts, tidyLink, leavePage, reportText, maxTrace, maxNotes, minFileBytes, tabKey, textKey, checkKey, recKey, browserKey, recordLimit } = globalThis.vc;
const recorder = globalThis.vcRecorder;
const checks = globalThis.vcChecks;

// What a request was sent with, by request id, until its answer comes: the
// Referer, and the headers a site may want to see again with the download
// (sentHeaders in common.js). Lost when the worker stops, which only costs
// the headers of a request that was running at that moment (the frame's
// address is the referer then).
const sent = new Map();

// As which browser and in which languages this browser asks, for links that
// are sent before the player asked for them (withBrowser in common.js). The
// same for all tabs. Only from requests whose headers a page cannot choose.
const plainTypes = new Set(["main_frame", "sub_frame", "script", "stylesheet", "image"]);
let lastBrowser = "";

// For "Copy a report" in the popup: the last requests of each tab,
// shortened (traceLine), and what page.js noted about the player. Only in
// memory, never stored and never sent: gone when the worker stops, the tab
// closes or goes to another page.
const traces = new Map();
function traceOf(tabId) {
  if (!traces.has(tabId)) traces.set(tabId, { requests: [], notes: [] });
  return traces.get(tabId);
}

// How big the files behind the last links are, for the finds of page.js: it
// sees that an answer is a video file, but not always how long it is, and
// the start of a stream looks the same.
const sizes = new Map();

// The sites whose frames a tab showed, to find the tab of a request a
// site's service worker makes: the browser names none.
const frameSites = new Map();

const originOf = (url) => {
  try {
    return new URL(url).origin;
  } catch (e) {
    return "";
  }
};

// Writes to storage are queued per tab: two answers arriving at the same
// time must not overwrite each other's item.
const queues = new Map();
function withTab(tabId, fn) {
  const next = (queues.get(tabId) || Promise.resolve()).then(fn, fn);
  queues.set(tabId, next.catch(() => {}));
  return next;
}

async function readTab(tabId) {
  const got = await api.storage.session.get(tabKey(tabId));
  return got[tabKey(tabId)] || { items: [] };
}

function showCount(tabId, n) {
  const recording = recorder.has(tabId);
  const text = recording ? "REC" : n > 0 ? String(Math.min(n, 99)) : "";
  api.action.setBadgeText({ tabId, text }).catch(() => {}); // the tab may be gone
  api.action.setBadgeBackgroundColor({ tabId, color: recording ? "#b3261e" : "#f2b705" }).catch(() => {});
  if (api.action.setBadgeTextColor) api.action.setBadgeTextColor({ tabId, color: recording ? "#ffffff" : "#0f2a33" }).catch(() => {});
}
recorder.onChange = (tabId) => readTab(tabId).then((tab) => showCount(tabId, tab.items.length));

function remember(tabId, url, details, kind, was, size) {
  const referer = was && was.referer;
  // Firefox names the frame's page (documentUrl); Chrome only its origin
  // (initiator). The Referer header, where there is one, says it best.
  const frameUrl = details.frameId > 0 ? details.documentUrl || details.initiator || "" : "";
  const item = {
    url,
    kind,
    via: "net",
    size,
    referer: referer || details.documentUrl || "",
    headers: (was && was.headers) || {},
    frameUrl,
    time: Date.now(),
  };
  return withTab(tabId, async () => {
    const tab = await readTab(tabId);
    tab.items = addItem(tab.items, item);
    await api.storage.session.set({ [tabKey(tabId)]: tab });
    showCount(tabId, tab.items.length);
  });
}

// tabOfWorker finds the tab a service worker's request belongs to: one that
// shows the worker's site, itself or in a frame; the one in front first.
async function tabOfWorker(details) {
  const site = originOf(details.initiator || details.documentUrl || details.originUrl || "");
  if (!/^https?:/.test(site)) return -1;
  const tabs = (await api.tabs.query({})).filter((t) => originOf(t.url) === site || (frameSites.get(t.id) || new Set()).has(site));
  tabs.sort((a, b) => Number(b.active) - Number(a.active) || (b.lastAccessed || 0) - (a.lastAccessed || 0));
  return tabs.length > 0 ? tabs[0].id : -1;
}

function onSendHeaders(details) {
  if (sent.size > 2000) sent.clear(); // answers that never came
  sent.set(details.requestId, { referer: header(details.requestHeaders, "referer"), headers: sentHeaders(details.requestHeaders) });
  if (details.tabId >= 0 && plainTypes.has(details.type)) {
    const browser = browserHeaders(details.requestHeaders);
    const now = JSON.stringify(browser);
    if (now === lastBrowser || !browser["User-Agent"]) return;
    lastBrowser = now;
    api.storage.session.set({ [browserKey]: browser }).catch(() => { lastBrowser = ""; }); // the next request tries again
  }
}

function onHeadersReceived(details) {
  const was = sent.get(details.requestId);
  sent.delete(details.requestId);
  if (details.type === "sub_frame" && details.tabId >= 0) {
    if (!frameSites.has(details.tabId)) frameSites.set(details.tabId, new Set());
    frameSites.get(details.tabId).add(originOf(details.url));
  }
  if (details.tabId >= 0 && details.type !== "stylesheet" && details.type !== "font") {
    const t = traceOf(details.tabId);
    t.requests.push(traceLine(details));
    if (t.requests.length > maxTrace) t.requests.shift();
  }
  // A refusal is no video, and a link that leads on is followed by the
  // request it leads to.
  const status = details.statusCode || 200;
  if (status >= 400 || (status >= 300 && header(details.responseHeaders, "location"))) return;
  const url = tidyLink(details.url);
  const piece = url !== details.url; // the answer is a part of the file, and so is its size
  const size = piece ? 0 : totalSize(details.responseHeaders);
  if (size > 0) {
    if (sizes.size > 1000) sizes.clear();
    sizes.set(url, size);
  }
  const headers = piece ? (details.responseHeaders || []).filter((h) => !/^content-(length|range)$/i.test(h.name)) : details.responseHeaders;
  const kind = classify(url, details.type, headers);
  if (!kind) return;
  if (details.tabId >= 0) return void remember(details.tabId, url, details, kind, was, size);
  tabOfWorker(details).then((tabId) => { if (tabId >= 0) remember(tabId, url, details, kind, was, size); }, () => {}); // no tab, no list
}

// What a page reports about itself (content.js): streams found in the
// answers and the page's data, videos named in the markup, a video playing
// from memory (blob), a player in a frame, copy protection; and the pieces
// of a recording (recorder.js).
function onPageMessage(message, sender, sendResponse) {
  if (!message || sender.id !== api.runtime.id) return;
  if (message.type === "vc-report" && !sender.tab && Number.isInteger(message.tabId)) {
    // The popup asks for the report of its tab.
    Promise.all([readTab(message.tabId), api.storage.session.get(checkKey(message.tabId))]).then(([tab, got]) => {
      const t = traces.get(message.tabId) || { requests: [], notes: [] };
      sendResponse({ text: reportText({ version: api.runtime.getManifest().version, browser: globalThis.navigator && globalThis.navigator.userAgent,
        pageUrl: message.pageUrl, blob: tab.blob === true, locked: tab.locked === true, items: tab.items, checks: got[checkKey(message.tabId)], notes: t.notes, requests: t.requests }) });
    }, () => sendResponse({ text: "" }));
    return true; // the answer comes later
  }
  if (message.type === "vc-record" && !sender.tab && Number.isInteger(message.tabId)) {
    // The popup starts or ends a recording.
    (message.stop ? recorder.stop(message.tabId) : startRecording(message.tabId, { more: message.more === true })).then(sendResponse, (e) => sendResponse({ ok: false, error: String(e) }));
    return true;
  }
  if (message.type === "vc-check" && String(sender.url || "").startsWith(api.runtime.getURL("popup.html")) && Number.isInteger(message.tabId) && Array.isArray(message.urls)) {
    // The popup wants to know whether these can be loaded. Not beside a
    // recording, which needs the line for itself.
    if (recorder.has(message.tabId)) return;
    readTab(message.tabId).then((tab) => checks.start(message.tabId, tab.items.filter((x) => message.urls.includes(x.url)), message.cookies === true))
      .then(() => sendResponse({ ok: true }), () => sendResponse({ ok: false }));
    return true;
  }
  if (message.type === "vc-recording" && sender.tab) {
    // A page that is starting asks whether it is being recorded.
    sendResponse(recorder.about(sender.tab.id));
    return;
  }
  if (message.type !== "vc-found" || !sender.tab) return;
  const tabId = sender.tab.id;
  for (const n of pageNotes(message)) {
    const t = traceOf(tabId);
    if (t.notes.length < maxNotes && !t.notes.includes(n)) t.notes.push(n);
  }
  const items = pageItems(message, { url: sender.url || "", frameId: sender.frameId || 0 }, Date.now()).filter((item) => {
    if (!item.file) return true;
    delete item.file;
    item.size = sizes.get(item.url) || 0;
    // The sound of a video, in a file of its own, is small.
    return item.size === 0 || item.size >= (item.tracks === "a" ? minFileBytes / 8 : minFileBytes);
  });
  const texts = pageTexts(message);
  const blob = message.blob === true;
  const locked = message.locked === true;
  if (locked) recorder.locked(tabId);
  if (items.length === 0 && texts.length === 0 && !blob && !locked) return;
  withTab(tabId, async () => {
    if (texts.length > 0) {
      const key = textKey(tabId);
      try {
        const old = (await api.storage.session.get(key))[key];
        await api.storage.session.set({ [key]: addTexts(old, texts) });
      } catch (e) {
        // No room left in the session's storage: these are only a second way.
        await api.storage.session.remove(key);
      }
    }
    const tab = await readTab(tabId);
    for (const item of items) tab.items = addItem(tab.items, item);
    if (blob) tab.blob = true;
    if (locked) tab.locked = true;
    await api.storage.session.set({ [tabKey(tabId)]: tab });
    showCount(tabId, tab.items.length);
  });
}
api.runtime.onMessage.addListener(onPageMessage);

// startRecording records what the player of a tab gets to see. It loads the
// page anew: the start of a video is only there when it is watched from the
// first piece on. options.more goes on with the last recording of this tab,
// options.limit is the speed (recorder.js; else the one from the popup).
async function startRecording(tabId, options) {
  const tab = await api.tabs.get(tabId);
  const state = await readTab(tabId);
  if (state.locked) return { ok: false, code: "locked" };
  checks.stop(tabId);
  const { more, limit } = options || {};
  const earlier = more ? (await api.storage.session.get(recKey(tabId)))[recKey(tabId)] : null;
  if (more && !(earlier && earlier.recording)) return { ok: false, code: "gone" };
  const reply = await recorder.start(tab, { limit: Number.isFinite(limit) ? limit : recordLimit(await api.storage.local.get(["recordLimit", "recordFast"])), earlier });
  if (reply.ok) await api.tabs.reload(tabId);
  return reply;
}
globalThis.vcRecord = startRecording;

// A new page in the tab starts a new list.
function onBeforeRequest(details) {
  if (details.type !== "main_frame" || details.tabId < 0) return;
  traces.delete(details.tabId);
  frameSites.delete(details.tabId);
  recorder.newPage(details.tabId, details.requestId, details.url);
  checks.stop(details.tabId);
  withTab(details.tabId, async () => {
    await api.storage.session.remove([tabKey(details.tabId), textKey(details.tabId), checkKey(details.tabId)]);
    await api.storage.session.set({ [tabKey(details.tabId)]: { items: [], page: details.url } });
    showCount(details.tabId, 0);
  });
}

// Many sites go to the next film without loading a page: the address and
// the title change, the tab stays. What was found before keeps the name it
// was found under, and goes to the end of the list.
const samePage = (a, b) => String(a || "").split("#")[0] === String(b || "").split("#")[0];
function onTabUpdated(tabId, change, info) {
  if (!change.url && !change.title) return;
  withTab(tabId, async () => {
    const tab = await readTab(tabId);
    const url = change.url || (info && info.url) || "";
    if (tab.page && url && !samePage(tab.page, url)) {
      tab.items = leavePage(tab.items, tab.page, tab.title || "");
      tab.title = "";
      tab.blob = false;
    }
    if (url) tab.page = url;
    if (change.title) tab.title = change.title;
    await api.storage.session.set({ [tabKey(tabId)]: tab });
    if (recorder.has(tabId)) showCount(tabId, tab.items.length); // a new page took the mark away
  });
}

const filter = { urls: ["<all_urls>"] };
// Chrome shows the Referer, Origin and Authorization to extensions only
// with "extraHeaders"; Firefox
// does not know the option and refuses the listener with it.
try {
  api.webRequest.onSendHeaders.addListener(onSendHeaders, filter, ["requestHeaders", "extraHeaders"]);
} catch (e) {
  api.webRequest.onSendHeaders.addListener(onSendHeaders, filter, ["requestHeaders"]);
}
api.webRequest.onHeadersReceived.addListener(onHeadersReceived, filter, ["responseHeaders"]);
api.webRequest.onBeforeRequest.addListener(onBeforeRequest, { urls: ["<all_urls>"], types: ["main_frame"] });

api.tabs.onUpdated.addListener(onTabUpdated);
api.tabs.onRemoved.addListener((tabId) => {
  traces.delete(tabId);
  frameSites.delete(tabId);
  recorder.stop(tabId);
  checks.stop(tabId);
  api.storage.session.remove([tabKey(tabId), textKey(tabId), checkKey(tabId), recKey(tabId)]).catch(() => {}); // already gone is fine
});

// --- right-click menu ---

api.runtime.onInstalled.addListener(() => {
  api.contextMenus.removeAll(() => {
    const m = (id, contexts, key) => api.contextMenus.create({ id, contexts, title: api.i18n.getMessage(key) });
    m("vc-page", ["page"], "menuPage");
    m("vc-link", ["link"], "menuLink");
    m("vc-media", ["video", "audio"], "menuMedia");
  });
});

api.contextMenus.onClicked.addListener(async (info, tab) => {
  if (!tab) return;
  const withCookies = !!(await api.storage.local.get("withCookies")).withCookies;
  let msg;
  if (info.menuItemId === "vc-link" && info.linkUrl) {
    msg = { type: "add", url: info.linkUrl, pageUrl: tab.url, title: "", referer: tab.url, fileName: "", headers: {} };
    await (withCookies ? withLogin : withPass)(msg, tab, { frameUrl: info.frameUrl });
  } else {
    msg = await messageFor(tab, info.menuItemId === "vc-media" ? await clickedVideo(tab, info) : null, withCookies);
  }
  const reply = await deliver(msg);
  if (!reply.ok) {
    showCount(tab.id, 0);
    api.action.setBadgeText({ tabId: tab.id, text: "!" }).catch(() => {});
    api.action.setBadgeBackgroundColor({ tabId: tab.id, color: "#b3261e" }).catch(() => {});
  }
});

// clickedVideo is the video that was right-clicked. One the page builds in
// memory (blob:) has no link of its own: then it is the best that was found
// for that player. Nothing found: the page goes instead (null).
async function clickedVideo(tab, info) {
  const { items } = await readTab(tab.id);
  if (/^https?:/i.test(info.srcUrl || "")) {
    return items.find((x) => x.url === tidyLink(info.srcUrl)) || { url: info.srcUrl, referer: info.frameUrl || tab.url };
  }
  const seen = items.filter((x) => x.kind !== "embed" && x.via !== "named" && !x.page);
  return seen.find((x) => (x.frameUrl || "") === (info.frameId > 0 ? info.frameUrl || "" : "")) || seen[0] || null;
}
