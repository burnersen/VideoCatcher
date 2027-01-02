// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Passkeys (passkeydoor.go): what the browser and the device do. The page
// with the password (signin.js) and the settings (account.js) both use it,
// so it is served without the sign-in and holds no texts.
"use strict";

const Passkey = (() => {
  const known = () => !!(window.PublicKeyCredential && navigator.credentials);
  const bytes = (text) => Uint8Array.from(atob(text.replace(/-/g, "+").replace(/_/g, "/")), (c) => c.charCodeAt(0));
  const base64 = (buffer) => btoa(Array.from(new Uint8Array(buffer), (b) => String.fromCharCode(b)).join(""));

  // ask lets the device do its part; null when the user closed its window.
  // Else it throws an Error whose message is a code: "have" or "device".
  async function ask(what) {
    try {
      return await what();
    } catch (err) {
      if (err.name === "NotAllowedError" || err.name === "AbortError") return null;
      throw new Error(err.name === "InvalidStateError" ? "have" : "device");
    }
  }

  // get answers q, the challenge of a sign-in.
  async function get(q) {
    const c = await ask(() => navigator.credentials.get({ publicKey: { challenge: bytes(q.challenge), rpId: q.host, userVerification: "required", timeout: q.timeout } }));
    return c && { id: c.id, client: base64(c.response.clientDataJSON), data: base64(c.response.authenticatorData), signature: base64(c.response.signature) };
  }

  // create makes a new one for q.
  async function create(q) {
    const c = await ask(() => navigator.credentials.create({ publicKey: {
      challenge: bytes(q.challenge), rp: { id: q.host, name: "VideoCatcher" },
      user: { id: bytes(q.user), name: q.name, displayName: q.name },
      pubKeyCredParams: q.algorithms.map((alg) => ({ type: "public-key", alg })),
      excludeCredentials: q.exclude.map((id) => ({ type: "public-key", id: bytes(id) })),
      authenticatorSelection: { residentKey: "required", requireResidentKey: true, userVerification: "required" },
      attestation: "none", timeout: q.timeout,
    } }));
    if (!c) return null;
    const a = c.response, key = a.getPublicKey && a.getPublicKey();
    if (!key) throw new Error("device"); // an old browser
    return { id: c.id, client: base64(a.clientDataJSON), data: base64(a.getAuthenticatorData()), key: base64(key) };
  }

  // here is a name for this device.
  function here() {
    const kinds = [[/iPhone/, "iPhone"], [/iPad/, "iPad"], [/Android/, "Android"], [/Windows/, "Windows"], [/Mac/, navigator.maxTouchPoints > 1 ? "iPad" : "Mac"], [/Linux/, "Linux"]];
    return (kinds.find(([re]) => re.test(navigator.userAgent)) || ["", ""])[1];
  }

  return { known, get, create, here };
})();
