// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The way from the page to the program: window.go.main.App.<Method>(...)
// calls the method of the same name in Go (server.go), and
// window.runtime.EventsOn(name, fn) hears what the program tells
// (events.go). A line that breaks (the PC slept, the phone changed its
// network, the program started again) is built anew, and the page reads the
// whole state again.
"use strict";

(() => {
  const listeners = new Map(); // event -> function
  const waiting = []; // events that came before the page had the state
  let since = -1; // events up to this number are part of the state; -1: no state yet
  let socket = null;
  let version = "";
  let tries = 0;
  let lastWord = 0; // when the program was last heard
  let reloading = false;
  let firstHello;
  const connected = new Promise((resolve) => { firstHello = resolve; });

  const fire = (name, data) => { const fn = listeners.get(name); if (fn) fn(data); };

  // reload: after an update the page is an old one; signed out, the program
  // shows the page with the password instead.
  function reload() {
    if (reloading) return;
    reloading = true;
    location.reload();
  }

  async function call(method, args) {
    let answer;
    try {
      answer = await fetch("api/call/" + method, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(args) });
    } catch (_) {
      throw new Error(globalThis.vcT("err.noBackend"));
    }
    if (answer.status === 401) {
      reload();
      return new Promise(() => {}); // the page goes away
    }
    let body = {};
    try {
      body = await answer.json();
    } catch (_) {
      body = { error: globalThis.vcT("err.noBackend") }; // the web server in front answered, not the program
    }
    if (!answer.ok) throw new Error(body.error || "Error " + answer.status);
    return body.value;
  }

  function hear(text) {
    lastWord = Date.now();
    let e;
    try {
      e = JSON.parse(text);
    } catch (_) {
      return;
    }
    if (e.name === "beat") return;
    if (e.name === "hello") {
      if (version && version !== e.data) return reload();
      const again = version !== "";
      version = e.data;
      tries = 0;
      fire("online", true);
      if (again) {
        since = -1;
        waiting.length = 0;
        fire("refresh");
      }
      firstHello();
      return;
    }
    if (since < 0) waiting.push(e);
    else if (e.seq > since) fire(e.name, e.data);
  }

  const say = () => { if (socket && socket.readyState === 1) socket.send(document.visibilityState === "visible" ? "visible" : "hidden"); };

  function connect() {
    if (reloading) return;
    const s = new WebSocket(location.origin.replace(/^http/, "ws") + "/api/events");
    socket = s;
    lastWord = Date.now();
    s.onopen = say;
    s.onmessage = (m) => { if (s === socket) hear(m.data); };
    s.onclose = () => {
      if (s !== socket) return;
      socket = null;
      tries++;
      if (tries > 1) fire("online", false);
      // Signed out looks like a broken line; the page itself tells the two apart.
      if (tries === 3) fetch("i18n.js", { cache: "no-store" }).then((r) => { if (r.status === 401) reload(); }).catch(() => {});
      setTimeout(() => { if (!socket) connect(); }, Math.min(8000, 400 * 2 ** Math.min(tries, 5)));
    };
  }

  // A phone that comes back may hold a line that is dead without knowing.
  function wake() {
    say();
    if (document.visibilityState === "visible" && Date.now() - lastWord > 45000) {
      const old = socket;
      socket = null;
      if (old) old.close();
      tries = 0;
      connect();
    }
  }
  document.addEventListener("visibilitychange", wake);
  window.addEventListener("online", wake);
  setInterval(wake, 30000);

  const here = {
    // Initial waits for the line first: nothing that happens in between is lost.
    async Initial() {
      await Promise.race([connected, new Promise((resolve) => { setTimeout(resolve, 3000); })]);
      return call("Initial", []);
    },
  };
  window.go = { main: { App: new Proxy(here, {
    get(own, name) {
      if (typeof name !== "string" || name === "then") return undefined;
      return own[name] || ((...args) => call(name, args));
    },
  }) } };
  window.runtime = {
    EventsOn(name, fn) { listeners.set(name, fn); },
    // EventsSince: the page has the state up to this event.
    EventsSince(seq) {
      since = seq || 0;
      for (const e of waiting.splice(0)) if (e.seq > since) fire(e.name, e.data);
    },
  };
  connect();
})();
