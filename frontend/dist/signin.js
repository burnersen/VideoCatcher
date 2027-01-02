// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// The page with the password, on a server (signin.go).
"use strict";

const german = String(navigator.language || "").toLowerCase().startsWith("de");
const words = german ? {
  label0: "Benutzername", label: "Passwort", go: "Anmelden", wrong: "Benutzername oder Passwort stimmt nicht.", wait: "Zu viele falsche Versuche. In {n} Sekunden geht es von selbst weiter.",
  none: "Auf dem Server ist noch kein Passwort gesetzt. Dort im Terminal: videocatcher password", error: "Das hat nicht geklappt. Versuch es gleich noch einmal.",
  sent: "Nach dem Anmelden geht es mit deinem Video weiter.",
  label2: "Code aus der App oder ein Ersatzcode", code: "Noch der Code aus deiner Authenticator-App.", badcode: "Der Code stimmt nicht oder war schon benutzt. Warte auf den nächsten.",
  passkey: "Mit Passkey anmelden", passkeyHint: "Face ID, Fingerabdruck oder Windows Hello",
  nopasskey: "Diesen Passkey kennt das Programm nicht. Vielleicht wurde er gelöscht. Melde dich mit dem Passwort an.", device: "Das Gerät konnte das nicht. Schau, ob dort Face ID, Fingerabdruck oder eine Bildschirmsperre eingerichtet ist.",
  forgot: "Passwort vergessen oder Handy weg?",
  steps: ["Geh an den Server selbst, zum Beispiel per Remotedesktop, mit dem Benutzer, unter dem VideoCatcher läuft.", "Öffne dort im Browser http://127.0.0.1:47924",
    "Geh auf Einstellungen, dann auf „Benutzername und Passwort ändern“. Das alte Passwort brauchst du dort nicht, und der Name steht da.", "Ist auch das Handy mit den Codes weg, setz dort noch den Haken für den zweiten Schritt."],
  terminal: "Ohne Bildschirm geht es im Terminal des Servers: sudo videocatcher setup password",
} : {
  label0: "User name", label: "Password", go: "Sign in", wrong: "The user name or the password is not right.", wait: "Too many wrong tries. It goes on by itself in {n} seconds.",
  none: "No password is set on the server yet. There, in a terminal: videocatcher password", error: "That did not work. Please try again in a moment.",
  sent: "After signing in it goes on with your video.",
  label2: "Code from the app, or a spare code", code: "Now the code from your authenticator app.", badcode: "The code is not right, or it was used already. Wait for the next one.",
  passkey: "Sign in with a passkey", passkeyHint: "Face ID, fingerprint or Windows Hello",
  nopasskey: "This passkey is not known here. Perhaps it was deleted. Sign in with the password.", device: "The device could not do that. Check that Face ID, the fingerprint or a screen lock is set up on it.",
  forgot: "Forgot the password, or lost the phone?",
  steps: ["Go to the server itself, for example over remote desktop, as the user VideoCatcher runs as.", "Open http://127.0.0.1:47924 in the browser there.",
    "Go to Settings, then to \"Change user name and password\". The old password is not needed there, and the name is shown.", "If the phone with the codes is gone too, tick the box for the second step there."],
  terminal: "Without a screen, in a terminal of the server: sudo videocatcher setup password",
};

// wirePasskey offers it when there is one for this address (passkeydoor.go).
async function wirePasskey(el) {
  const send = async (what) => {
    const r = await fetch("/api/passkey", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(what) });
    return Object.assign(await r.json(), { ok: r.ok });
  };
  el("passkey").addEventListener("click", async () => {
    el("passkey").disabled = true;
    el("error").textContent = el("error").className = "";
    let why = "";
    try {
      const q = await send({ what: "begin" });
      const answer = q.ok && await Passkey.get(q);
      const a = answer && await send({ what: "answer", challenge: q.challenge, answer });
      if (a && a.ok) {
        location.reload(); // what stands behind the "#" stays
        return;
      }
      if (!q.ok || a) why = words[(a || q).code] || words.error;
    } catch (err) {
      why = words[err.message] || words.error;
    }
    el("error").textContent = why;
    el("passkey").disabled = false;
  });
  try {
    if (Passkey.known()) el("passkey").hidden = el("passkey-hint").hidden = !(await send({ what: "have" })).have;
  } catch (_) {
    // stays hidden, the password works
  }
}

document.addEventListener("DOMContentLoaded", () => {
  const el = (id) => document.getElementById(id);
  document.documentElement.lang = german ? "de" : "en";
  el("label0").textContent = words.label0;
  el("label").textContent = words.label;
  el("go").textContent = words.go;
  el("label2").textContent = words.label2;
  const help = el("forgot");
  help.querySelector("summary").textContent = words.forgot;
  for (const text of [...words.steps, words.terminal]) {
    const li = document.createElement("li");
    li.textContent = text;
    help.querySelector("ol").append(li);
  }
  el("passkey").textContent = words.passkey;
  el("passkey-hint").textContent = words.passkeyHint;
  wirePasskey(el);
  if (location.hash.length > 1) el("note").textContent = words.sent;
  // After wrong tries the program asks to wait, half a minute at most; then
  // the page sends the same again by itself, until somebody types.
  let timer = 0;
  const stopWaiting = () => { clearInterval(timer); timer = 0; };
  const wait = (seconds) => {
    const until = Date.now() + seconds * 1000;
    const typed = el("code").value;
    const show = () => {
      const left = Math.ceil((until - Date.now()) / 1000);
      if (left > 0) {
        el("error").textContent = words.wait.replace("{n}", String(left));
        return;
      }
      stopWaiting();
      if (typed && seconds > 15) { // a code of before is not good any more
        el("code").value = "";
        el("error").textContent = words.code;
        el("error").className = "ask";
        el("code").focus();
        return;
      }
      send();
    };
    timer = setInterval(show, 250);
    show();
  };
  for (const id of ["username", "password", "code"]) el(id).addEventListener("input", () => {
    if (timer) el("error").textContent = "";
    stopWaiting();
  });
  const send = async () => {
    stopWaiting();
    el("go").disabled = true;
    el("error").textContent = el("error").className = "";
    let code = "error";
    let seconds = 0;
    try {
      const r = await fetch("/api/signin", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ user: el("username").value, password: el("password").value, code: el("code").value }) });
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
    el("go").disabled = false;
    if (code === "wait") {
      wait(seconds);
      return;
    }
    el("error").textContent = words[code] || words.error;
    // The second step (totp.go) shows only after the right password.
    el("error").className = code === "code" ? "ask" : "";
    if (code === "code" || code === "badcode") {
      el("step2").hidden = false;
      el("code").required = true;
      el("code").focus();
      el("code").select();
    } else {
      el("password").select();
    }
  };
  el("form").addEventListener("submit", (e) => {
    e.preventDefault();
    send();
  });
});
