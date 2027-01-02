# Where the project stands

For whoever goes on with it, person or AI. How it is built and which rules count is in `CLAUDE.md`.

**VideoCatcher** (until 1.0.0-beta.29 VideoCatcher-v2) for Windows, Linux desktops and Linux servers: a
program in the background (Go, no cgo), a page in the browser (plain HTML, CSS, JavaScript), an extension
for Firefox, Chrome and Edge. The first VideoCatcher (Windows only, up to 0.13) is retired, its repository is
`burnersen/VideoCatcher-v1`. Until 2027-03-02 both names count: `CLAUDE.md`, "The old name".

| | |
|---|---|
| Version | 1.0.0 |
| Began | 27.12.2026, from the source of VideoCatcher 0.13.0 |
| Models | CryptCentral (page, server, setup), dev-starterkit (rules) |

## Decided

- No Wails, no window of its own. Stability comes first: neither a closed nor a crashed browser ends a download.
- Server: one account with a password, a host name of its own beside CryptCentral, HTTPS by Caddy.
- A finished video can be saved on the device that has the page open; it stays on the server until it is deleted.
- The iPhone sends videos with a button in Safari (`userscript.go`), a Shortcut or a bookmark, none with a key in it. Logins of sites are kept on the server.
- Phones get the internet address of the server over WireGuard, from the page (`wireguard.go`), off until the first one is connected.
- The extension sends videos to the program on the same computer or to the user's server (`extension.go`), which loads
  them itself: signed in browser, no key in the extension, the login of a site only with the tick.
- The page at this computer opens in every browser of the user at its plain address, without a token (`peer_*.go`).
- Updates of the program: a click on the page, or by itself with a tick (off at first); on a server through the setup.
- The page looks and works like a download manager (table, tabs, toolbar; `list.js`, `settings.js`); what began first is always at the top, the newest finished one first below.
- It takes the place of the first VideoCatcher: same name, folders and extension IDs; what that one kept goes aside, nothing is deleted.
- AGPL-3.0-only with terms about name and origin (`NOTICE.md`), as CryptCentral.
- Nothing secret in plain text on the disk (`seal.go`): the key of the second step, the kept logins and those of waiting downloads are sealed; yt-dlp's plain copy is in memory where possible.
- The right login always gets in, and nobody can shut the user out (`gate.go`): wrong tries cost time, never the way in. No fail2ban at the sign-in. Instead the page tells when somebody tries to get in (`tally.go`).
- Passkeys beside password and codes, never instead of them (`passkeydoor.go`); one opens the door alone, making one needs password and code.

## Must not change by accident

- `plugin/` and `repair/` are shared with CryptCentral and ShrinkForge.
- Copy protection ends a recording. Downloads never overwrite a file and never leave the chosen folder.
- What a page from afar may do (`remotepage.go`), and that the program listens on 127.0.0.1 only.

## Open

- Ideas the user has not decided on: a list of the signed-in devices, a message about a new one, yt-dlp and FFmpeg in a sandbox.
- To be tried by the user: Windows, Ubuntu desktop, the server, a real iPhone (WireGuard, button in Safari, bookmark, saving to Files).
- Seen once on GitHub: the case `record-asks` hung in Firefox (no job after 143 s); the test now writes down the state.
- The extension does not update itself; Firefox could, with an `update_url` in its manifest.
- Recording straight to a server is not possible (the pieces go to the helper on the same computer).
