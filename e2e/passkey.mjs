// VideoCatcher (https://github.com/burnersen/VideoCatcher)
// Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
// SPDX-License-Identifier: AGPL-3.0-only
//
// Signing in with a passkey, the whole way: the real program as a server,
// HTTPS in front of it, and a phone whose Face ID Chromium plays (its answers
// are real ones). Linux: node e2e/passkey.mjs [FOLDER FOR PICTURES]
import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import fs from "node:fs";
import { createRequire } from "node:module";
import os from "node:os";
import path from "node:path";
import { openDoor, password } from "./server.mjs";

const root = path.join(import.meta.dirname, "..");
const { chromium } = createRequire(path.join(process.env.E2E_NODE_MODULES || import.meta.dirname, "x.js"))("playwright");
const pictures = process.argv[2] || "";
const run = fs.mkdtempSync(path.join(os.tmpdir(), "vc-passkey-"));
const program = path.join(run, "videocatcher"), home = path.join(run, "home");
fs.mkdirSync(home);
execFileSync("go", ["build", "-o", program, "."], { cwd: root, stdio: "inherit" });
const door = await openDoor(run);
fs.writeFileSync(path.join(home, "VideoCatcher.ini"), `downloadFolder = ${path.join(run, "videos")}\nlanguage = de\nbrowser = none\n${door.settings}`);
const env = { ...process.env, HOME: run, VIDEOCATCHER_HOME: home, VIDEOCATCHER_E2E: "1", DISPLAY: "", WAYLAND_DISPLAY: "", LC_ALL: "C.UTF-8", NO_PROXY: "127.0.0.1,localhost", no_proxy: "127.0.0.1,localhost" };
door.setPassword(program, { env });
// What strangers tried yesterday (tally.go): many passwords, and one of them was right.
const tried = Math.floor(Date.now() / 1000) - 86400, tries = path.join(home, "data", "signin-tries.json");
fs.writeFileSync(tries, JSON.stringify({ owner: { since: tried, last: tried + 600, tries: [
  { line: "198.51.100.4", who: "owner", wrong: 40 }, { line: "192.0.2.77", who: "owner", wrong: 3, coded: 3, first: tried, last: tried + 600 }] } }));
const child = spawn(program, ["--service"], { env, stdio: ["ignore", "ignore", "inherit"] });
const browser = await chromium.launch();

async function phone() {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 }, locale: "de-DE", ignoreHTTPSErrors: true, isMobile: true, hasTouch: true, deviceScaleFactor: pictures ? 2 : 1 });
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  const cdp = await context.newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  const { authenticatorId } = await cdp.send("WebAuthn.addVirtualAuthenticator", { options: { protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true } });
  return { context, page, face: (isUserVerified) => cdp.send("WebAuthn.setUserVerified", { authenticatorId, isUserVerified }) };
}

async function fits(page, what) {
  assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), what + " is wider than the phone");
  if (pictures) await page.screenshot({ path: path.join(pictures, what + ".png") });
}

try {
  const { context, page, face } = await phone();
  for (let i = 0; ; i++) { // until the program answers
    const r = await page.goto(door.url).catch(() => null);
    if (r && r.status() === 401) break;
    assert.ok(i < 60, "the program does not answer");
    await page.waitForTimeout(250);
  }
  const passkeys = async () => {
    // The settings open only once the program has answered the page.
    await page.waitForFunction(() => typeof ui !== "undefined" && ui.init && ui.remote);
    await page.evaluate(() => { ui.openSettings("account"); });
    await page.evaluate(() => { document.getElementById("passkey-box").open = true; });
    await page.waitForSelector("#passkey-form:not([hidden])");
  };
  assert.ok(await page.isHidden("#passkey"), "offered although there is none");
  await page.fill("#username", "ich");
  await page.fill("#password", password);
  await page.click("#go");

  // The page says what was tried, and leads to the password; closed it stays closed.
  await page.waitForSelector("#tries-banner.bad:not([hidden])");
  assert.match(await page.textContent("#tries-banner"), /Jemand hatte das richtige Passwort, aber nicht den Code\. Zuletzt am .*20\d\d/);
  await fits(page, "0-tries");
  await page.click("#tries-account");
  await page.waitForSelector("#settings[open] #password-box", { state: "attached" });
  await page.evaluate(() => document.getElementById("settings").close());
  await page.click("#tries-close");
  await page.waitForSelector("#tries-banner", { state: "hidden" });
  await page.reload();
  await page.waitForFunction(() => typeof ui !== "undefined" && ui.init && ui.remote);
  await page.waitForTimeout(500);
  assert.ok(await page.isHidden("#tries-banner"), "the notice came back");

  // One is made: the password once more, then the face.
  await passkeys();
  await fits(page, "1-list");
  await page.click("#passkey-go");
  await page.fill("#passkey-name", "Mein Handy");
  await page.fill("#passkey-password", "falsch falsch");
  await page.click("#passkey-go");
  await page.waitForFunction(() => document.getElementById("passkey-says").textContent);
  await page.fill("#passkey-password", password);
  await fits(page, "2-new");
  await page.click("#passkey-go");
  await page.waitForFunction(() => /Face ID/.test(document.getElementById("passkey-go").textContent) && document.getElementById("passkey-new").hidden);
  await fits(page, "3-face");
  await page.click("#passkey-go");
  await page.waitForSelector("#passkey-list li");
  assert.match(await page.textContent("#passkey-list"), /Mein Handy.*noch nicht benutzt/);
  await fits(page, "4-made");

  // Signed out, one tap is enough; not with a face that does not fit.
  await context.clearCookies();
  await page.goto(door.url);
  await page.waitForSelector("#passkey:not([hidden])");
  await fits(page, "5-door");
  await face(false);
  await page.click("#passkey");
  await page.waitForFunction(() => !document.getElementById("passkey").disabled);
  assert.ok(await page.isVisible("#passkey"), "in without a face");
  await face(true);
  await page.click("#passkey");

  // Deleted, it opens nothing.
  await passkeys();
  assert.match(await page.textContent("#passkey-list"), /zuletzt benutzt/);
  await page.click("#passkey-list button");
  await page.click("#passkey-list button.sure");
  await page.waitForFunction(() => document.getElementById("passkey-list").hidden && document.getElementById("passkey-says").textContent);
  await context.clearCookies();
  await page.goto(door.url);
  await page.waitForTimeout(500);
  assert.ok(await page.isHidden("#passkey"), "offered although it was deleted");
  await page.evaluate(() => { document.getElementById("passkey").hidden = false; });
  await page.click("#passkey");
  await page.waitForFunction(() => /kennt das Programm nicht/.test(document.getElementById("error").textContent));

  // Wrong again and again: the page counts down, and the right password goes
  // in by itself as soon as the wait is over (gate.go).
  await page.reload();
  const says = () => page.textContent("#error");
  const counts = () => /In \d+ Sekunden geht es von selbst weiter/.test(document.getElementById("error").textContent);
  await page.fill("#username", "ich");
  for (let i = 0; !(await page.evaluate(counts)); i++) {
    assert.ok(i < 9, "nothing slows wrong passwords down: " + await says());
    await page.fill("#password", "wrong wrong " + i);
    await page.click("#go");
    await page.waitForFunction(() => !document.getElementById("go").disabled && document.getElementById("error").textContent);
  }
  await fits(page, "6-wait");
  await page.fill("#password", password);
  assert.equal(await says(), "", "goes on counting for the password of before");
  await page.click("#go");
  await page.waitForFunction(counts);
  await page.waitForFunction(() => typeof ui !== "undefined" && ui.init && ui.remote); // nobody pressed anything
  console.log("passkey: ok");
} finally {
  await browser.close();
  child.kill();
  door.close();
  await new Promise((ok) => (child.exitCode !== null || child.signalCode ? ok() : child.once("exit", ok)));
  fs.rmSync(run, { recursive: true, force: true });
}
