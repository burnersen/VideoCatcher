// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// check_harness.js runs the page's own scripts without a browser.
//
// It loads the shipped scripts of dist/, not copies: a copy
// would drift and then prove nothing. Elements are stand-ins that remember
// what was written to them, so a check can read back what the page would
// show. Run a check with "node app_check.js"; it ends with exit code 1 on
// the first failure.
"use strict";
const fs = require("fs");
const path = require("path");
const vm = require("vm");

const dist = path.join(__dirname, "dist");

function fakeElement(id) {
  const el = {
    id, textContent: "", value: "", hidden: false, disabled: false, checked: false,
    innerHTML: "", outerHTML: "", placeholder: "", src: "", name: "",
    className: "", dataset: {}, listeners: {}, open: false, style: {},
    addEventListener(type, fn) { (el.listeners[type] = el.listeners[type] || []).push(fn); },
    fire(type, event) { return Promise.all((el.listeners[type] || []).map((fn) => fn(event || { target: el }))); },
    click() { return el.fire("click"); },
    showModal() { el.open = true; },
    close() { el.open = false; },
    closest() { return null; },
    focus() {}, scrollIntoView() {}, pause() {}, load() {}, play() { return Promise.resolve(); },
    removeAttribute(name) { el[name] = ""; },
    classList: { add() {}, remove() {} },
    querySelectorAll() { return el.found || []; },
  };
  return el;
}

// target builds a click target like a button inside the job list.
function target(dataset) {
  const t = { dataset };
  t.closest = () => t;
  return t;
}

// loadPage runs the page scripts with a fake document and the given Go
// backend (an object with the methods of App in app.go, or null).
// opts: hash (what stands behind the "#"), clipboard (its text).
function loadPage(backend, language, opts) {
  opts = opts || {};
  const elements = {};
  const docListeners = {};
  const document = {
    getElementById: (id) => (elements[id] = elements[id] || fakeElement(id)),
    querySelectorAll: () => [],
    addEventListener: (type, fn) => { docListeners[type] = fn; },
  };
  const events = {};
  const window = backend ? { go: { main: { App: backend } } } : {};
  const place = { hash: opts.hash || "", href: "https://videos.example.org/", origin: "https://videos.example.org", pathname: "/", reload() {} };
  const copied = [];
  const opened = [];
  window.open = (u) => { opened.push(u); };
  window.addEventListener = () => {};
  window.runtime = { EventsOn: (name, fn) => { events[name] = fn; } };
  const timers = [];
  const context = vm.createContext({
    document, window, console, URL, location: place, history: { replaceState() { place.hash = ""; }, back() {}, length: 2 },
    navigator: { language: language || "en-US", userAgent: "Mozilla/5.0 (X11; Linux x86_64)", platform: "Linux x86_64", clipboard: {
      readText: async () => { if (opts.clipboard === undefined) throw new Error("not allowed"); return opts.clipboard; },
      writeText: async (s) => { copied.push(s); } } },
    setTimeout: (fn) => { timers.push(fn); return timers.length; },
    clearTimeout: () => {},
    setInterval: () => 1,
    getSelection: () => ({ removeAllRanges() {} }),
  });
  for (const file of ["i18n.js", "icons.js", "app.js", "jobs.js", "list.js", "settings.js", "repair.js", "picker.js", "links.js", "device.js", "account.js", "tries.js", "wireguard.js", "send.js"]) {
    vm.runInContext(fs.readFileSync(path.join(dist, file), "utf8"), context, { filename: file });
  }
  const runTimers = async () => { while (timers.length) await timers.shift()(); };
  return {
    ui: context.kitUI, formatSize: context.kitFormatSize, esc: context.vcEsc, t: context.vcT,
    texts: context.vcTexts, formatDuration: context.vcFormatDuration, baseName: context.vcBaseName, clipLong: context.vcClipLong, linksIn: context.vcLinksIn, formatWhen: context.vcFormatWhen, bookmarkText: context.vcBookmarkText, shortcutText: context.vcShortcutText, readSent: context.vcReadSent, copied, opened, place, document,
    elements, el: document.getElementById, docListeners, events, runTimers,
  };
}

let failures = 0;
function check(name, ok, detail) {
  if (ok) {
    console.log("ok    " + name);
  } else {
    console.log("FAIL  " + name + (detail === undefined ? "" : "\n      " + JSON.stringify(detail)));
    failures++;
  }
}

function done() {
  if (failures > 0) {
    console.log(failures + " check(s) failed");
    process.exit(1);
  }
}

module.exports = { loadPage, check, done, dist, target };
