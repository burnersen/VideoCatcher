// VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
// Copyright (C) 2026 burnersen
// SPDX-License-Identifier: GPL-3.0-only
//
// The page with the password, on a server (signin.go).
"use strict";

const german = String(navigator.language || "").toLowerCase().startsWith("de");
const words = german ? {
  label: "Passwort", go: "Anmelden", wrong: "Das Passwort stimmt nicht.", wait: "Zu viele Versuche. Bitte warte noch {n} Sekunden.",
  none: "Auf dem Server ist noch kein Passwort gesetzt. Dort im Terminal: videocatcher-v2 password", error: "Das hat nicht geklappt. Versuch es gleich noch einmal.",
  sent: "Nach dem Anmelden geht es mit deinem Video weiter.",
} : {
  label: "Password", go: "Sign in", wrong: "The password is not right.", wait: "Too many tries. Please wait {n} more seconds.",
  none: "No password is set on the server yet. There, in a terminal: videocatcher-v2 password", error: "That did not work. Please try again in a moment.",
  sent: "After signing in it goes on with your video.",
};

document.addEventListener("DOMContentLoaded", () => {
  const el = (id) => document.getElementById(id);
  document.documentElement.lang = german ? "de" : "en";
  el("label").textContent = words.label;
  el("go").textContent = words.go;
  if (location.hash.length > 1) el("note").textContent = words.sent;
  el("form").addEventListener("submit", async (e) => {
    e.preventDefault();
    el("go").disabled = true;
    el("error").textContent = "";
    let code = "error";
    let seconds = 0;
    try {
      const r = await fetch("/api/signin", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ password: el("password").value }) });
      if (r.ok) {
        location.reload(); // what stands behind the "#" stays
        return;
      }
      const a = await r.json();
      code = a.code;
      seconds = a.seconds;
    } catch (_) {
      // stays "error"
    }
    el("error").textContent = (words[code] || words.error).replace("{n}", String(seconds));
    el("go").disabled = false;
    el("password").select();
  });
});
