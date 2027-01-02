// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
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
    on("second-own-open", "click", () => (this.secondOffer.own ? this.takeOwn({}) : this.showSecond("own", this.secondOffer)));
    on("second-back", "click", () => this.showSecond(this.secondStep === "own" ? "scan" : "", this.secondOffer));
    on("second-own-pick", "click", () => this.el("second-own-file").click());
    on("second-own-file", "change", () => this.pickOwn());
    on("spare-copy", "click", () => this.copyText(this.el("spare-list").textContent, this.el("spare-copy")));
    on("passkey-form", "submit", (e) => this.nextPasskey(e));
    on("passkey-back", "click", () => this.showPasskeys());
    on("passkey-list", "click", (e) => { const b = e.target.closest("button"); if (b) this.deletePasskey(b); });
    on("passkey-box", "toggle", () => { if (this.el("passkey-box").open && !this.passkeyStep) this.showPasskeys(); });
    on("second-box", "toggle", () => { if (this.el("second-box").open && !this.secondStep) this.showSecond(); });
  },

  // showAccount opens the settings as if nobody had typed anything before.
  showAccount() {
    const forgot = !!this.init.server && !this.remote; // at the server itself
    this.el("password-box").hidden = !this.remote && !forgot;
    this.el("second-box").hidden = this.el("passkey-box").hidden = !this.remote;
    this.el("pw-old-box").hidden = forgot;
    this.el("pw-old").required = !forgot;
    this.el("pw-off-box").hidden = !forgot;
    this.el("pw-off").checked = false;
    this.el("pw-user").value = this.init.serverUser || "";
    this.el("pw-hint").textContent = t(forgot ? "pw.hintHere" : "pw.hint");
    for (const id of ["pw-old", "pw-new", "pw-again", "second-password", "second-code"]) this.el(id).value = "";
    for (const id of ["pw-says", "second-says", "passkey-says"]) this.el(id).textContent = "";
    this.secondStep = this.passkeyStep = "";
    this.secondOffer = null;
    for (const id of ["password-box", "second-box", "passkey-box"]) this.el(id).open = false;
  },

  // askServer sends one request about the sign-in and gives the answer with
  // ok, or the reason in words.
  async askServer(where, what) {
    try {
      const r = await fetch(where, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what) });
      const a = await r.json();
      if (r.ok) return Object.assign(a, { ok: true });
      const key = { wrong: "pw.wrong", wait: "pw.wait", bad: "pw.bad", code: "second.needCode", badcode: "second.badCode", late: "second.late", badkey: "second.badKey", noqr: "second.noQR", badqr: "second.badQR", manykeys: "second.manyKeys",
        manypasskeys: "passkey.many", badpasskey: "passkey.bad", badname: "passkey.badName" }[a.code];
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

  // The second step goes: off, scan (the QR code and its text, and the number
  // of the app), codes (the spare ones, shown once); or on, and off again.
  // From scan the user can put a QR code or text of their own in its place
  // (own): one entry in the app then serves several programs.
  async showSecond(step, a) {
    let why = "";
    if (!step) {
      a = await this.askServer("api/second", { what: "state" });
      step = a.ok ? (a.on ? "on" : "off") : "";
      why = a.why || "";
    }
    this.el("second-says").textContent = why;
    this.secondStep = step;
    this.secondOffer = step === "scan" || step === "own" ? a : null;
    const show = (id, on) => { this.el(id).hidden = !on; };
    show("second-form", !!step);
    show("second-scan", step === "scan");
    show("second-spare", step === "codes");
    show("second-password-box", step === "off" || step === "on");
    show("second-code-box", step === "scan" || step === "on");
    show("second-own-box", step === "own");
    show("second-back", step === "scan" || step === "own");
    this.el("second-password").required = step === "off" || step === "on";
    this.el("second-code").required = step === "scan" || step === "on";
    this.el("second-own").required = step === "own";
    this.el("second-password").value = this.el("second-code").value = this.el("second-own").value = "";
    this.el("second-text").textContent = step ? t("second.text." + (step === "scan" && a.own ? "taken" : step), { n: a.spare }) : "";
    this.el("second-go").textContent = step ? t("second.go." + step) : "";
    this.el("second-code-label").textContent = t(step === "scan" ? "second.number" : "second.code");
    if (step === "scan") {
      this.el("second-picture").src = "data:image/svg+xml," + encodeURIComponent(a.picture);
      this.el("second-picture").alt = t("second.picture");
      this.el("second-link").href = a.link;
      this.el("second-secret").textContent = a.secret.replace(/(.{4})(?=.)/g, "$1 ");
      this.el("second-own-open").textContent = t(a.own ? "second.ownNot" : "second.own");
    }
    this.el("spare-list").textContent = step === "codes" ? a.codes.join("\n") : "";
  },

  async nextSecond(e) {
    e.preventDefault();
    const step = this.secondStep;
    if (step === "codes") return this.showSecond();
    if (step === "own") return this.takeOwn({ secret: this.el("second-own").value.trim() });
    const what = { off: "begin", scan: "on", on: "off" }[step];
    const a = await this.askSecond({ what, password: this.el("second-password").value, code: this.el("second-code").value });
    return a && this.showSecond({ begin: "scan", on: "codes", off: "off" }[what], a);
  },

  // askSecond sends one step; an answer that is no yes is said here.
  async askSecond(what) {
    const says = this.el("second-says");
    const buttons = ["second-go", "second-own-open", "second-own-pick"].map((id) => this.el(id));
    says.textContent = "";
    for (const b of buttons) b.disabled = true;
    const a = await this.askServer("api/second", what);
    for (const b of buttons) b.disabled = false;
    if (a.ok) return a;
    if (a.code === "changed") this.showSecond();
    else says.textContent = a.why;
    return null;
  },

  // The passkeys go: list, new (name, password, code), face (one more tap:
  // Safari shows Face ID only right after one), and the list again.
  async showPasskeys(step, a) {
    let why = "";
    if (!step) {
      a = await this.askServer("api/passkeys", { what: "list" });
      step = a.ok ? "list" : "";
      why = a.why || "";
    }
    const can = Passkey.known() && !!a.host;
    this.el("passkey-says").textContent = why;
    this.passkeyStep = step;
    this.passkeyOffer = a;
    this.el("passkey-form").hidden = !step;
    this.el("passkey-list").hidden = step !== "list" || !a.passkeys.length;
    this.el("passkey-new").hidden = step !== "new";
    this.el("passkey-back").hidden = step === "list";
    this.el("passkey-go").hidden = step === "list" && !can;
    this.el("passkey-name").required = this.el("passkey-password").required = step === "new";
    this.el("passkey-text").textContent = step ? t("passkey.text." + (step === "list" && !can ? "cannot" : step)) : "";
    this.el("passkey-go").textContent = step ? t("passkey.go." + step) : "";
    if (step === "list") {
      const day = (s) => new Date(s * 1000).toLocaleDateString(document.documentElement.lang);
      this.el("passkey-list").innerHTML = a.passkeys.map((p) => `<li><span>${esc(p.name)}<small>${esc(p.used ? t("passkey.used", { day: day(p.used) }) : t("passkey.unused"))}</small></span>` +
        `<button type="button" class="ghost small" data-id="${esc(p.id)}">${esc(t("passkey.delete"))}</button></li>`).join("");
    }
    if (step === "new") {
      this.el("passkey-name").value = Passkey.here();
      this.el("passkey-code-box").hidden = !a.second;
      this.el("passkey-code").required = !!a.second;
    }
    if (step !== "face") this.el("passkey-password").value = this.el("passkey-code").value = "";
  },

  async nextPasskey(e) {
    e.preventDefault();
    const says = this.el("passkey-says"), go = this.el("passkey-go"), step = this.passkeyStep;
    if (step === "list") return this.showPasskeys("new", this.passkeyOffer);
    says.textContent = "";
    go.disabled = true;
    try {
      if (step === "new") {
        const a = await this.askServer("api/passkeys", { what: "begin", password: this.el("passkey-password").value, code: this.el("passkey-code").value });
        if (a.ok) await this.showPasskeys("face", a);
        else says.textContent = a.why;
        return;
      }
      const q = this.passkeyOffer;
      const answer = await Passkey.create(q);
      if (!answer) return; // closed: one more tap asks again
      const a = await this.askServer("api/passkeys", { what: "add", challenge: q.challenge, name: this.el("passkey-name").value.trim(), answer });
      await this.showPasskeys();
      says.textContent = a.ok ? t("passkey.done") : a.why;
    } catch (err) {
      says.textContent = t(err.message === "have" ? "passkey.have" : "passkey.device");
    } finally {
      go.disabled = false;
    }
  },

  // deletePasskey: the second click on the button deletes it.
  async deletePasskey(button) {
    if (!button.classList.contains("sure")) {
      button.classList.add("sure");
      button.textContent = t("passkey.sure");
      return;
    }
    button.disabled = true;
    const a = await this.askServer("api/passkeys", { what: "remove", id: button.dataset.id });
    await this.showPasskeys();
    this.el("passkey-says").textContent = a.ok ? t("passkey.deleted") : a.why;
  },

  // takeOwn puts the user's own text (secret) or QR code (picture) in the
  // place of the one that is offered; nothing given has a new one made.
  async takeOwn(own) {
    const a = await this.askSecond({ what: "own", was: this.secondOffer.secret, ...own });
    if (a) this.showSecond("scan", Object.assign(a, { own: !!(own.secret || own.picture) }));
  },

  async pickOwn() {
    const input = this.el("second-own-file");
    const file = input.files[0];
    input.value = "";
    if (!file) return;
    let picture;
    try {
      picture = await this.smallPicture(file);
    } catch (_) {
      this.el("second-says").textContent = t("second.noPicture");
      return;
    }
    await this.takeOwn({ picture });
  },

  // smallPicture gives a picture as a JPEG of 1200 pixels at most, in base64.
  async smallPicture(file) {
    const img = new Image();
    img.src = await new Promise((ok, no) => { const r = new FileReader(); r.onload = () => ok(r.result); r.onerror = no; r.readAsDataURL(file); });
    await img.decode();
    const by = Math.min(1, 1200 / Math.max(img.naturalWidth, img.naturalHeight));
    const c = document.createElement("canvas");
    c.width = Math.max(1, Math.round(img.naturalWidth * by));
    c.height = Math.max(1, Math.round(img.naturalHeight * by));
    const ctx = c.getContext("2d");
    ctx.fillStyle = "#fff"; // where it is transparent
    ctx.fillRect(0, 0, c.width, c.height);
    ctx.drawImage(img, 0, 0, c.width, c.height);
    return c.toDataURL("image/jpeg", 0.85).split(",")[1];
  },
});
