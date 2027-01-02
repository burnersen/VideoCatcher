// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The window for a whole list of links: pasted, from a text file, or dropped
// on the page. It shows what was found, without a tick what the list of
// downloads has already, and all begin with the options the user keeps as
// the standard (AddList in page.go), not with those of the form.
"use strict";

/* global t, esc, ui, hostOf */

const mostLinks = 200; // vcLinksIn takes one more, so what does not fit is noticed

// sameLink: the same link, however it is written ("https://a.org" and
// "https://a.org/").
function sameLink(link) {
  try {
    return new URL(link).href;
  } catch (_) {
    return link;
  }
}

// linkName: the part of a link that tells it from the others. The name of a
// file says it alone; "watch?v=..." needs what is behind the question mark.
function linkName(link) {
  const rest = link.replace(/^https?:\/\/[^/?#]+\/?/i, "");
  const last = rest.replace(/[?#].*$/, "").split("/").filter(Boolean).pop() || "";
  const name = /\.[a-z0-9]{2,5}$/i.test(last) || !/[?]/.test(rest) ? last : last + rest.slice(rest.indexOf("?"));
  try {
    return decodeURIComponent(name) || hostOf(link);
  } catch (_) {
    return name || hostOf(link); // a % that stands for nothing
  }
}

Object.assign(ui, {
  links: [], // { link, on, known }

  wireLinks(on) {
    on("open-links", "click", () => this.openLinks([]));
    on("ll-cancel", "click", () => this.el("links").close());
    on("links", "click", (e) => { if (e.target === this.el("links")) this.el("links").close(); }); // beside it
    on("ll-paste", "click", () => this.linksFromClipboard());
    on("ll-file", "change", () => this.linksFromFile());
    // A phone may paste without the page seeing it; what is typed counts
    // when the field is left.
    on("ll-text", "input", (e) => { if (/^insertFrom|^insertReplacement/.test((e && e.inputType) || "")) this.linksTyped(); });
    on("ll-text", "change", () => this.linksTyped());
    on("ll-list", "change", (e) => {
      const at = e.target && e.target.dataset ? this.links[Number(e.target.dataset.at)] : null;
      if (at) at.on = !!e.target.checked;
      this.showLinkCount();
    });
    on("ll-go", "click", () => this.addLinks());
  },

  openLinks(links) {
    if (!this.init) return; // the program has not answered yet
    this.links = [];
    this.clearError("ll-error");
    this.el("ll-says").textContent = "";
    this.el("ll-text").value = "";
    this.el("ll-usual").textContent = t("ll.usual", { o: this.standardWords() });
    this.moreLinks(links);
    if (!this.el("links").open) this.el("links").showModal();
  },

  // standardWords says what every link of the list begins with.
  standardWords() {
    const s = this.init.settings;
    const folder = (s.downloadDir || this.init.defaultDir).split(/[\\/]/).filter(Boolean).pop();
    return [this.optionWords(s.defaults), folder].filter(Boolean).join(", ");
  },

  // moreLinks puts links to those that are there, each once.
  moreLinks(links) {
    const there = new Set(this.links.map((l) => sameLink(l.link)));
    const jobs = new Map();
    for (const j of this.jobs.values()) {
      if (j.status !== "failed" && j.status !== "cancelled") jobs.set(sameLink(j.url), j.status);
    }
    let full = false;
    for (const link of links) {
      const same = sameLink(link);
      if (there.has(same)) continue;
      if (this.links.length >= mostLinks) { full = true; break; }
      there.add(same);
      const known = jobs.get(same) || "";
      this.links.push({ link, known, on: !known });
    }
    this.el("ll-says").textContent = full ? t("ll.full", { n: mostLinks }) : "";
    this.renderLinks();
  },

  renderLinks() {
    const any = this.links.length > 0;
    this.el("ll-title").textContent = any ? t("ll.found", { n: this.links.length }) : t("ll.title");
    this.el("ll-hint").textContent = t(any ? "ll.hint" : "ll.start");
    this.el("ll-text").hidden = any;
    this.el("ll-list").hidden = !any;
    this.el("ll-list").innerHTML = this.links.map((l, i) => {
      const state = l.known ? t(l.known === "done" ? "ll.knownDone" : "ll.known") + ", " : "";
      return `<li><label title="${esc(l.link)}"><input type="checkbox" data-at="${i}"${l.on ? " checked" : ""}><span><b>${esc(linkName(l.link))}</b><small>${esc(state + hostOf(l.link))}</small></span></label></li>`;
    }).join("");
    this.showLinkCount();
  },

  showLinkCount() {
    const n = this.links.filter((l) => l.on).length;
    this.el("ll-go").disabled = n === 0;
    this.el("ll-go-text").textContent = n > 1 ? t("ll.go", { n }) : t(n === 1 ? "ll.goOne" : "ll.goNone");
  },

  // linksPasted: pasting anywhere while the window is open.
  linksPasted(e, text) {
    const links = globalThis.vcLinksIn(text);
    if (links.length === 0) return; // into the field, as any text
    if (e.preventDefault) e.preventDefault();
    this.moreLinks(links);
  },

  linksTyped() {
    const links = globalThis.vcLinksIn(this.el("ll-text").value);
    if (links.length === 0) return;
    this.el("ll-text").value = "";
    this.moreLinks(links);
  },

  async linksFromClipboard() {
    let links;
    try {
      links = globalThis.vcLinksIn(await navigator.clipboard.readText());
    } catch (_) {
      // Firefox and a page that may not read it: the user pastes.
      this.el("ll-says").textContent = t("ll.pasteSelf");
      this.el("ll-text").hidden = false;
      this.el("ll-text").focus();
      return;
    }
    if (links.length === 0) this.el("ll-says").textContent = t("ll.none");
    else this.moreLinks(links);
  },

  async linksFromFile() {
    const input = this.el("ll-file");
    const file = (input.files || [])[0];
    if (!file) return;
    try {
      const links = file.size < 1 << 20 ? globalThis.vcLinksIn(await file.text()) : [];
      if (links.length === 0) this.el("ll-says").textContent = t("ll.noneFile");
      else this.moreLinks(links);
    } catch (_) {
      this.el("ll-says").textContent = t("ll.noneFile"); // gone meanwhile, or not readable
    } finally {
      input.value = ""; // the same file can be chosen again
    }
  },

  async addLinks() {
    const links = this.links.filter((l) => l.on).map((l) => l.link);
    if (links.length === 0) return;
    this.clearError("ll-error");
    this.el("ll-go").disabled = true;
    try {
      const r = await this.backend().AddList(links);
      this.el("links").close();
      this.el("add-status").textContent = r.added > 0 ? t("ll.added", { n: r.added }) : "";
      if (r.failed > 0) this.showError(t("ll.failed", { n: r.failed }) + "\n" + globalThis.vcError(r.error).replace(/\n/g, " "));
    } catch (err) {
      this.showError(err, "ll-error");
    } finally {
      this.showLinkCount();
    }
  },
});
