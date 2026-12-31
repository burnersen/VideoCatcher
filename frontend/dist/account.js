// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// Signing in to the page of a server (signin.go, totp.go): a new password,
// and the second step with a code from an app. At the server itself, where
// the page needs no password, a forgotten one is set anew without the old.
"use strict";

Object.assign(ui, {
  wireAccount(on) {
    on("password-form", "submit", (e) => this.changePassword(e));
    on("second-form", "submit", (e) => this.nextSecond(e));
    on("second-copy", "click", () => this.copyText(this.el("second-secret").textContent, this.el("second-copy")));
    on("spare-copy", "click", () => this.copyText(this.el("spare-list").textContent, this.el("spare-copy")));
    on("second-box", "toggle", () => { if (this.el("second-box").open && !this.secondStep) this.showSecond(); });
  },

  // showAccount opens the settings as if nobody had typed anything before.
  showAccount() {
    const forgot = !!this.init.server && !this.remote; // at the server itself
    this.el("password-box").hidden = !this.remote && !forgot;
    this.el("second-box").hidden = !this.remote;
    this.el("pw-old-box").hidden = forgot;
    this.el("pw-old").required = !forgot;
    this.el("pw-off-box").hidden = !forgot;
    this.el("pw-off").checked = false;
    this.el("pw-user").value = this.init.serverUser || "";
    this.el("pw-hint").textContent = t(forgot ? "pw.hintHere" : "pw.hint");
    for (const id of ["pw-old", "pw-new", "pw-again", "second-password", "second-code"]) this.el(id).value = "";
    for (const id of ["pw-says", "second-says"]) this.el(id).textContent = "";
    this.secondStep = "";
    for (const id of ["password-box", "second-box"]) this.el(id).open = false;
  },

  // askServer sends one request about the sign-in and gives the answer with
  // ok, or the reason in words.
  async askServer(where, what) {
    try {
      const r = await fetch(where, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what) });
      const a = await r.json();
      if (r.ok) return Object.assign(a, { ok: true });
      const key = { wrong: "pw.wrong", wait: "pw.wait", bad: "pw.bad", code: "second.needCode", badcode: "second.badCode", late: "second.late", badkey: "second.badKey" }[a.code];
      return { ok: false, code: a.code, why: t(key || "pw.error", { n: a.seconds }) };
    } catch (_) {
      return { ok: false, why: t("pw.error") };
    }
  },

  // changePassword: this device stays signed in, every other one is out.
  async changePassword(e) {
    e.preventDefault();
    const now = this.el("pw-new").value;
    const user = this.el("pw-user").value.trim();
    const says = this.el("pw-says");
    if (now !== this.el("pw-again").value) {
      says.textContent = t("pw.differ");
      return;
    }
    says.textContent = "";
    this.el("pw-go").disabled = true;
    let why = "";
    if (this.remote) {
      why = (await this.askServer("api/password", { user, old: this.el("pw-old").value, new: now })).why;
    } else {
      try {
        await this.backend().NewServerPassword(user, now, this.el("pw-off").checked);
      } catch (_) {
        why = t([...now].length < 10 || now.length > 200 ? "pw.bad" : "pw.error");
      }
    }
    if (!why) {
      for (const id of ["pw-old", "pw-new", "pw-again"]) this.el(id).value = "";
      if (user) this.init.serverUser = user;
    }
    says.textContent = why || t(this.remote ? "pw.done" : "pw.doneHere");
    this.el("pw-go").disabled = false;
  },

  // The second step goes: off, scan (picture and first code), codes (the
  // spare ones, shown once); or on, and off again.
  async showSecond(step, a) {
    if (!step) {
      a = await this.askServer("api/second", { what: "state" });
      step = a.ok ? (a.on ? "on" : "off") : "";
      this.el("second-says").textContent = a.why || "";
    }
    this.secondStep = step;
    const show = (id, on) => { this.el(id).hidden = !on; };
    show("second-form", !!step);
    show("second-scan", step === "scan");
    show("second-spare", step === "codes");
    show("second-password-box", step === "off" || step === "on");
    show("second-code-box", step === "scan" || step === "on");
    show("second-own-box", step === "off");
    this.el("second-password").required = step === "off" || step === "on";
    this.el("second-code").required = step === "scan" || step === "on";
    this.el("second-password").value = this.el("second-code").value = this.el("second-own").value = "";
    this.el("second-text").textContent = step ? t("second.text." + (a.own ? "own" : step), { n: a.spare }) : "";
    this.el("second-go").textContent = step ? t("second.go." + step) : "";
    if (step === "scan") {
      this.el("second-picture").src = "data:image/svg+xml," + encodeURIComponent(a.picture);
      this.el("second-picture").alt = t("second.picture");
      this.el("second-link").href = a.link;
      this.el("second-secret").textContent = a.secret.replace(/(.{4})(?=.)/g, "$1 ");
    }
    this.el("spare-list").textContent = step === "codes" ? a.codes.join("\n") : "";
  },

  async nextSecond(e) {
    e.preventDefault();
    const step = this.secondStep;
    const says = this.el("second-says");
    says.textContent = "";
    if (step === "codes") return this.showSecond();
    const what = { off: "begin", scan: "on", on: "off" }[step];
    this.el("second-go").disabled = true;
    // One key for several programs, so the app has one entry for all.
    const own = what === "begin" ? this.el("second-own").value.trim() : "";
    const a = await this.askServer("api/second", { what, password: this.el("second-password").value, code: this.el("second-code").value, secret: own });
    if (own) a.own = true;
    this.el("second-go").disabled = false;
    if (a.code === "changed") return this.showSecond();
    if (!a.ok) {
      says.textContent = a.why;
      return null;
    }
    return this.showSecond({ begin: "scan", on: "codes", off: "off" }[what], a);
  },
});
