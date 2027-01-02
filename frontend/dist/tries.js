// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// A notice when somebody tries to get in at the sign-in of a server
// (tally.go). Nothing is blocked for it: it says what happened and what to
// do, if anything.
"use strict";

Object.assign(ui, {
  // askTries asks the program; until closes the notice that was made then.
  async askTries(until) {
    if (!this.remote && !this.init.server) return;
    if (!this.triesClock) this.triesClock = setInterval(() => { if (document.visibilityState === "visible") this.askTries(); }, 10 * 60 * 1000);
    const a = await this.askServer("api/tries", until ? { until } : {});
    if (a.ok) this.showTries(a.notice, a.second);
  },

  showTries(n, second) {
    this.tries = n || null;
    this.el("tries-banner").hidden = !n;
    if (!n) return;
    const time = (s) => new Date(s * 1000).toLocaleString(globalThis.vcLang(), { dateStyle: "medium", timeStyle: "short" });
    const bad = !!(n.in || n.coded);
    let title, text;
    if (n.in) {
      title = t("tries.in");
      text = t("tries.in.hint", { when: time(n.in) });
    } else if (n.coded) {
      title = t("tries.coded");
      text = t("tries.coded.hint", { when: time(n.coded) });
    } else {
      title = t("tries.many", { n: n.wrong, when: time(n.since) });
      text = n.own ? t("tries.own") : t(n.places > 1 ? "tries.places" : "tries.place", { n: n.places }) + " " + t(second ? "tries.safe" : "tries.second");
    }
    this.el("tries-banner").className = "banner tries" + (bad ? " bad" : "");
    this.el("tries-title").textContent = title;
    this.el("tries-text").textContent = text;
    this.el("tries-account").hidden = !bad && (second || n.own);
  },

  wireTries(on) {
    on("tries-close", "click", () => this.tries && this.askTries(this.tries.until));
    on("tries-account", "click", () => this.openSettings("account"));
  },
});
