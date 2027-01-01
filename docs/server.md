# VideoCatcher-v2 on a server

[← Back to the README](../README.md)

A small Linux server can run VideoCatcher-v2 day and night. You open its page from PC, tablet or phone
at a name of your own, over HTTPS and with a password. Downloads run on the server; a finished video
goes to the device you are holding when you want it there.

<img src="phone.png" alt="The page on a phone: the link at the top, the downloads that are loading below it with their progress, and the speed slider at the bottom" width="300">

## Before you start

- **Ubuntu 24.04 or 26.04, or Debian 12 or 13,** on x86_64 or ARM64, with or without a desktop.
- A **host name** that points to the server, such as `videos.example.org` (an A record with the server's
  IP at the provider of your domain). It must be a name of its own: other programs on the same server,
  also CryptBridge-v2, keep theirs.
- **Ports 80 and 443** reachable from the internet. A website on nginx or Apache can keep them; the setup
  then prints the site to add.
- A **normal user** on the server, not root (`sudo adduser NAME` makes one). Signing in to SSH as root is
  fine, the setup asks for the user. If the server has a desktop, take the user of that desktop.

## Setup

One command. It can be run again at any time: it changes or repairs, and keeps every answer.

```bash
curl -fLo videocatcher-v2 https://github.com/burnersen/videocatcher-v2/releases/latest/download/videocatcher-v2-linux-$(uname -m) && chmod +x videocatcher-v2 && ./videocatcher-v2 setup
```

It asks for the user, the folder for the videos, the host name and a password (at least 10 characters).
Then it installs Caddy (HTTPS, with a free certificate of Let's Encrypt), a service that starts with the
server and again after a crash, the firewall rules, and fail2ban for the SSH sign-in of the server. What it did
is in `/var/log/videocatcher-v2-setup.log`.

**Beside other programs:** Caddy tells the programs apart by their host names. VideoCatcher-v2 has a site
file of its own and one line in the Caddyfile; everything else in there stays as it is.

## Using it

- Open `https://videos.example.org` and sign in. A device stays signed in for 30 days after you last used it.
- **To this device** saves a finished video on the device you are holding, **Play** plays it there, **Delete**
  removes it from the server (behind the **...**, asked twice). **Remove from list** behind the **...** of a download and **Clear finished** leave the file on
  the server.
- For iPhone and iPad choose **MP4 that every phone plays** at *File format*: they do not play MKV or WebM.
- On the iPhone, **Share**, **Add to Home Screen** gives the page a symbol of its own.
- A page from another device reaches only the folder for the videos and what is below it. It cannot switch
  the server off or change where the program looks for things.
- **Settings**, **General**, **Button at the top** puts a button at the top that opens it, for example
  CryptBridge-v2. It is only a shortcut: where videos are saved is said by **Default download folder**.

### Sending a video from the iPhone

**Settings**, **iPhone and phone** shows four ways, each with every step. The one that finds the most is
a **button in Safari**: with the free app [Userscripts](https://github.com/quoid/userscripts) pages with a video
show a small arrow at the bottom right. It sees what the player loads, also inside a player of another site, and
opens your page in a new tab. A new version of it comes from your server; the app looks for it.

There is also a script for the Shortcuts app, which then stands in
the share menu with a name and a symbol of your choice, or a bookmark for Safari (Safari shows no symbol for
that one). A second shortcut for other apps hands over the link they share. Tap it on a page with a video:
your page opens with what it found and asks before it downloads. You stay on your page: it shows how the
video is getting on, and when it is ready, **Save to this device** puts it on the iPhone. **Back to the
video** returns to the page you came from. It holds no password and no
key; without being signed in it does nothing.

### Sending a video from the browser of your PC

The [browser extension](../MANUAL.md#-browser-extension) can send what it finds straight to the server,
which then loads it itself:

1. Install the extension on the PC. VideoCatcher-v2 itself is not needed there.
2. Open the server's page in the same browser and sign in.
3. In the extension's window open **My own server**, type the address (`videos.example.org`) and click **Save**.

Now choose **My server** at the top of that window, and the folder below the one for the videos, if there
are any (make new ones on the page with **Choose ...** beside *Save to*). **Works** or **Does not work** beside
a video now means the server. With the tick **Send the site's login (cookies) along** the server gets the
login of that site for this one video; without it, it does not.

Some sites tie a link or a login to the internet address it was made for. Then the browser has to reach the
site with the address of the server, for example through an SSH tunnel to it.

### Videos behind a login

Besides the tick in the extension there are three ways, all kept on the server only:

- **Remember the login:** the second tick in the extension on your PC. Send one video of the site with both ticks,
  and the server uses this login for later videos of the site too, also from the phone. Sending again renews it.
- **The cookies of the site** in any form an extension of a browser gives them, pasted as text or added as a file under
  **Settings**, **Logins of sites**. On an iPhone an app such as Cookie Editor copies them. It is used for that site only.
- **Firefox on the server's desktop:** sign in there once and choose **Firefox** at *Logins from browser*
  (More options), then press **Always begin with these options**, so it counts for
  videos from the phone too. VideoCatcher-v2 runs as the same user and reads the logins anew for each download;
  Firefox may be open or closed. When a site asks for a login again, the download says so. It is off until you
  choose it. Whoever has the password of the page can then load what these logins can see. This also helps
  with sites that tie a login to an internet address, because the server's is the right one.

Some sites, YouTube above all, let servers in less gladly than a line at home. Then a login helps, or a
download on your own PC.

### A phone with the address of the server

Some sites make a link that works for one internet address only. What you look up on the phone, the server then
cannot load. Over WireGuard the phone goes into the internet through the server, and both have the same address.
It is off until you connect the first phone:

1. On the page: **Settings**, **iPhone and phone**, **Phone with the address of the server**. Type a name and the password of the page.
   The first time the setup installs WireGuard, which takes a minute or two.
2. On the phone you need the app WireGuard, or another one that takes its files, for example Passepartout. Scan the
   picture with it. If the page is open on the phone itself, use **Save the file** or **Copy the text** instead.
3. Allow the VPN configuration and switch it on. The page says when the phone is connected, and which address it has now.

Switch it off in the app and the phone is in the internet as before. Every phone gets an entry of its own, and
**Remove** shuts it out at once, **Keep only this one** shuts out all the others; with the last one WireGuard is switched off on the server. If a phone does not
connect, look at the firewall of your provider: the page names the port (UDP) that has to be open there. Only IPv4
goes through the server, and while a phone is connected to it downloads take IPv4 too, so that the addresses match.

### Signing in: name, password, second step

- **User name and password:** **Settings**, **Account and safety**, **Change user name and password**. Until you set a name there, every name is
  taken. The device in your hand stays signed in, every other one has to sign in again. A device stays signed in as
  long as you use it at least every 30 days.
- **Second step (2FA), if you like:** **Settings**, **Account and safety**, **Second step when signing in (2FA)**, **Switch on**. Scan the
  QR code with an authenticator app (Passwords on the iPhone, Google Authenticator, or any other for TOTP codes) or type
  its text; on the phone itself tap **Open in the app on this device**. Confirm with the number the app shows, and signing
  in asks for one from then on. Keep the eight spare codes somewhere else than on the phone: each works once in place of a code.
  **A code of your own:** below the QR code, **Use my own QR code or text** takes the one you use in another program
  already, so one entry in the app serves both: a picture of the QR code (a photo, a picture of the screen, or one entry of
  *Transfer accounts* in Google Authenticator) or the text, at least 16 characters, only A to Z and 2 to 7. Handy for
  programs of your own; whoever knows it has the numbers of all of them, so never share it with your mail, bank or clouds.

- **Passkeys (Face ID, a finger, Windows Hello), since 1.0.0-beta.24:** **Settings**, **Account and safety**, **Passkeys**,
  **Set up a passkey on this device**, once on each device. Then **Sign in with a passkey** on the sign-in page is enough,
  without name, password and code. It works only at the address of your server, so a fake page gets nothing. The password
  stays as the other way in. Deleting a passkey signs every other device out.

### What lies on the disk

- **The password:** only as a hash (Argon2id), which nobody can turn back into the password. The spare codes too.
- **Passkeys:** only the public key, which is no secret. The private one never leaves your device.
- **The key of the second step and the kept logins of sites:** encrypted (since 1.0.0-beta.23). The setup makes a key once
  and leaves it to systemd (`/etc/videocatcher-v2/seal.cred`, itself encrypted, only for root), which hands it to this
  service alone. A copy of your home folder is of no use without it. What was kept before is encrypted at the first start.
- **On another server** the key does not fit: sign in with a spare code (or set a new password with
  `videocatcher-v2 setup password` and say that the app is gone), switch the second step on anew and add the logins again.
- While a download waits or runs, the login it needs lies in a file of its own that only the user of the program can read,
  because yt-dlp takes it only that way. It is deleted when the download ends.
- Whoever is root on the server can read everything there, encrypted or not. That is so with every program.

### Forgotten the password, or the phone is gone

Whoever can use the server itself gets in again. Videos and settings stay. The sign-in page says this too.

**With a desktop (remote desktop),** without any command:

1. Go to the server's desktop as the user VideoCatcher-v2 runs as, and open `http://127.0.0.1:47924` in its browser.
   This page needs no password.
2. Open **Settings**, **Account and safety**, **Change user name and password**. The name is shown; the old password is not asked for.
3. Type a new password twice. If the phone with the codes is gone as well, and the spare codes too, tick **The phone with
   the codes is gone**: that switches the second step off and deletes the passkeys.
4. **Save**. All devices have to sign in again. Set the second step up anew if you want it.

**In a terminal (SSH):**

```bash
sudo videocatcher-v2 setup password
```

It asks for a new password, and whether you still have the app or a spare code; answer `n` to switch the second step off and to delete the passkeys.
At the end it says the user name.

## Commands

| Command | What it does |
|---|---|
| `videocatcher-v2 setup status` | What runs, where, and how many addresses are blocked |
| `videocatcher-v2 setup password` | A new password; every device has to sign in again. On the page: **Settings**, **Account and safety**, **Change user name and password** |
| `videocatcher-v2 setup update` | The newest version, checked against the checksums of the release. **Update now** on the page does the same, and with a tick in the settings it happens by itself |
| `systemctl restart videocatcher-v2` | Starts the program again, not the server. On the page, also from the phone: **Settings**, **General**, **Restart the program**. Running downloads go on afterwards |
| `videocatcher-v2 setup back` | The version of before the last update |
| `videocatcher-v2 setup` | The whole setup again, with your answers as suggestions |
| `videocatcher-v2 uninstall` | Removes the program; videos and settings stay |

Use `sudo` in front if you are not root; the command asks by itself otherwise.

## How it is protected

- The program itself listens on `127.0.0.1` only. From outside there is only Caddy with HTTPS.
- The password is kept as an Argon2id hash. Nobody is ever shut out: wrong tries only cost time. The first few are
  free, then each connection waits longer, half a minute at most, and the page goes on by itself. Whoever has the right
  password gets in, however many wrong ones came before, and strangers elsewhere do not hold you up.
- A device you signed in on before, and a passkey, have a way in of their own: wrong tries of others do not slow them
  down, not even from the same Wi-Fi. A new password makes the devices of before strangers again, until they sign in.
- Someone with a lot of patience gets about 2,900 tries a day for each connection. So choose a good password and switch
  2FA on. Whoever knows your password and guesses codes only makes the codes of the app slower for new devices, five
  minutes at most; spare codes, known devices and passkeys go on working. A code works only once.
- The page tells you when somebody had the right password but not the code, signed in after many wrong tries, or tried
  20 wrong passwords and more. It only tells, nobody is blocked. What was counted is in `signin-tries.json` in the data
  folder (numbers and addresses, never a password), a month at most.
- The secret of the second step is encrypted, the spare codes are kept as hashes.
- A passkey counts only at this address, over HTTPS, once per try, and only when the device has seen its owner. Making one asks for the password, and with 2FA on for a code.
- A download link for a device is made when you tap, is good for that one file, and for a limited time.
- The key of a phone for WireGuard is made when you connect it, shown once and written nowhere on the server. Making one
  needs the password again. The program itself asks root only for: look, add or remove the public key of a phone.
- Logins of sites are encrypted on the disk, also while a download waits. yt-dlp needs them in plain text: that file is
  in the memory of the server only, for the time of the download. They never go back to a page.

## When something does not work

- **The page does not open:** does the name point to the server, and are ports 80 and 443 open at your
  provider? `journalctl -u caddy` says why there is no certificate.
- **The service:** `journalctl -u videocatcher-v2`. The program's own log is
  `~/.local/state/videocatcher-v2/videocatcher-v2.log`.
- The update from the page: the program cannot replace itself, its file belongs to root. It can only ask: an empty file in
  `/var/lib/videocatcher-v2/requests` makes systemd run the update of the setup, which installs the newest release of
  VideoCatcher-v2 after checking it, and nothing else.
- **A phone does not connect:** `sudo wg show wg-catcher` shows whether anything arrives. Nothing does when the firewall of
  the provider blocks the port. What the setup did is in `/var/log/videocatcher-v2-setup.log`.
