#!/usr/bin/env bash
# VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
# Copyright (C) 2026 burnersen
# SPDX-License-Identifier: GPL-3.0-only
#
# The whole setup of a server, for real: packages, service, Caddy, sign-in,
# a download with the logins of the user's Firefox, the way to the device,
# update, uninstall. ONLY on a computer to throw away (GitHub's runner): it
# changes the system.
#
#   bash linux/tests/server.sh PROGRAM NEXT_VERSION
#
# Both are built to look for releases at http://127.0.0.1:8098 (e2e.yml).

set -Eeuo pipefail
trap 'echo "FAILED in line $LINENO: $BASH_COMMAND"; sudo journalctl -u videocatcher-v2 -u caddy --no-pager -n 60; sudo ss -Htlnp; sudo tail -n 40 /var/log/videocatcher-v2-setup.log ~/.local/state/videocatcher-v2/videocatcher-v2.log' ERR
[[ "${CI:-}" == true ]] || { echo "Only on a computer to throw away (CI=true)."; exit 1; }
program="$(readlink -f "$1")"
next="$(readlink -f "$2")"
work="$(mktemp -d)"
host=videos.test other=vault.test
url="https://$host"
check() { if [[ "$2" == "$3" ]]; then echo "ok    $1"; else echo "FAIL  $1: expected '$2', got '$3'"; exit 1; fi; }

echo "--- a server that has Caddy with another site already"
sudo apt-get update -qq
sudo apt-get install -y -qq caddy ffmpeg sqlite3 >/dev/null
printf '127.0.0.1 %s %s\n' "$host" "$other" | sudo tee -a /etc/hosts >/dev/null
# Some of GitHub's computers have a proxy of their own on 127.0.0.2:443
# (actions/runner-images#15496): there Caddy takes 127.0.0.1 only, as on a
# server where it shares the port with a program on another address.
own=""
if [[ -n "$(sudo ss -Htlnp '( sport = :443 )' | grep -v '"caddy"' || true)" ]]; then
	echo "port 443 is taken on another address: Caddy gets 127.0.0.1"
	own=$'{\n\tdefault_bind 127.0.0.1\n}\n'
fi
printf '# Managed by CryptBridge-v2\n%simport /etc/caddy/cryptbridge-v2.caddy\n' "$own" | sudo tee /etc/caddy/Caddyfile >/dev/null
cp /etc/caddy/Caddyfile "$work/Caddyfile"
printf '%s {\n\ttls internal\n\trespond "the other program"\n}\n' "$other" | sudo tee /etc/caddy/cryptbridge-v2.caddy >/dev/null
sudo systemctl restart caddy
root=/var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt
for _ in $(seq 1 30); do sudo test -f "$root" && break; sleep 1; done
sudo cp "$root" /usr/local/share/ca-certificates/caddy-test.crt
sudo update-ca-certificates >/dev/null
sudo ufw allow 22/tcp >/dev/null
sudo ufw --force enable >/dev/null
# own_certificate: Let's Encrypt gives none for a name that does not exist, so
# after a setup the site gets one of Caddy's own.
own_certificate() {
	sudo sed -i "s/^$host {\$/&\n\ttls internal/" /etc/caddy/videocatcher-v2.caddy
	grep -q 'tls internal' /etc/caddy/videocatcher-v2.caddy
	sudo systemctl reload caddy
	for _ in $(seq 1 30); do curl -s -o /dev/null "$url/" && return; sleep 1; done
	return 1
}

echo "--- setup"
answers="$work/tty"
mkfifo "$answers"
exec 9<>"$answers"
printf '%s\n' "" "$HOME/Filme von mir" "$other" "$host" "kurz" "drei kleine Worte" "drei kleine Worte" >&9
sudo VC2_TTY="$answers" VC2_HTTPS_TRIES=2 "$program" setup
own_certificate
test -x /usr/local/bin/videocatcher-v2
check "the service runs as the user" "$USER" "$(ps -o user= -p "$(systemctl show -p MainPID --value videocatcher-v2)")"
check "the other site goes on" "the other program" "$(curl -sS "https://$other/")"
check "nothing listens to the outside" "" "$(sudo ss -Htlnp | grep videocatcher | grep -v '127.0.0.1:' || true)"

echo "--- the page of another device"
check "without a password" 401 "$(curl -s -o /dev/null -w '%{http_code}' "$url/")"
post() { curl -sS -b "$work/jar" -c "$work/jar" -H "Origin: $url" -H 'Content-Type: application/json' -d "$2" "$url/api/$1"; }
check "a wrong password" '{"code":"wrong"}' "$(post signin '{"password":"geraten geraten"}')"
# Whoever has the right password gets in, however many wrong ones came before.
for _ in $(seq 1 12); do post signin '{"password":"geraten geraten"}' >/dev/null; done
check "then it waits, half a minute at most" yes "$(post signin '{"password":"geraten geraten"}' | jq -r 'if .code == "wait" and .seconds <= 30 then "yes" else tostring end')"
for _ in $(seq 1 40); do
	answer="$(post signin '{"password":"drei kleine Worte"}')"
	[[ "$answer" == '{}' ]] && break
	sleep 1
done
check "the right one" '{}' "$answer"
check "no rule of fail2ban for the page" 0 "$(sudo fail2ban-client status 2>/dev/null | grep -c videocatcher || true)"
check "logins for yt-dlp go into memory" "tmpfs 700 $USER" "$(stat -f -c %T /run/videocatcher-v2) $(stat -c '%a %U' /run/videocatcher-v2)"
check "the page" 200 "$(curl -s -b "$work/jar" -o /dev/null -w '%{http_code}' "$url/")"
check "the line for its events, through Caddy" "101" "$(curl -s --http1.1 -m 3 -b "$work/jar" -o "$work/events" -w '%{http_code}' -H "Origin: $url" -H 'Connection: Upgrade' -H 'Upgrade: websocket' \
	-H 'Sec-WebSocket-Version: 13' -H 'Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==' "$url/api/events" || true)"
grep -aq '"hello"' "$work/events"
for _ in $(seq 1 90); do
	[[ "$(post call/Initial '[]' | jq '[.value.tools[] | select(.state == "ready")] | length')" == 3 ]] && break
	sleep 2
done
check "yt-dlp, FFmpeg and Deno are there" 3 "$(post call/Initial '[]' | jq '[.value.tools[] | select(.state == "ready")] | length')"

echo "--- a kept login is never in plain text, and still there after a start"
kept="$HOME/.local/state/videocatcher-v2/logins.json"
post call/SaveLogins '["sid=very-private-value", "example.org"]' >/dev/null
check "kept, sealed with the key of the service" "0 1" "$(grep -c very-private "$kept" || true) $(grep -c '"sealed":"sealed:service:' "$kept")"
sudo systemctl restart videocatcher-v2
for _ in $(seq 1 30); do [[ "$(post call/Logins '[]' | jq -r '.value[0].site')" == example.org ]] && break; sleep 1; done
check "read again after a start" "example.org 1" "$(post call/Logins '[]' | jq -r '.value[0] | "\(.site) \(.cookies)"')"
check "the key is only for root" "root 600" "$(sudo stat -c '%U %a' /etc/videocatcher-v2/seal.cred)"

echo "--- a film only for somebody who is signed in, with the logins of Firefox"
ffmpeg -loglevel error -f lavfi -i testsrc2=size=320x180:rate=24:duration=5 -c:v libx264 -pix_fmt yuv420p "$work/film.mp4"
profile="$HOME/.mozilla/firefox/abcd.default-release"
mkdir -p "$profile"
printf '[Profile0]\nName=default-release\nIsRelative=1\nPath=abcd.default-release\nDefault=1\n' >"$HOME/.mozilla/firefox/profiles.ini"
sqlite3 "$profile/cookies.sqlite" "CREATE TABLE moz_cookies (id INTEGER PRIMARY KEY, originAttributes TEXT NOT NULL DEFAULT '', name TEXT, value TEXT, host TEXT, path TEXT, expiry INTEGER, lastAccessed INTEGER, creationTime INTEGER, isSecure INTEGER, isHttpOnly INTEGER);
	INSERT INTO moz_cookies (name, value, host, path, expiry, isSecure, isHttpOnly) VALUES ('session', 'mine', '127.0.0.1', '/', 4102444800, 0, 1);"
cat >"$work/site.py" <<'PY'
import http.server, sys
film = open(sys.argv[1], "rb").read()
class Site(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        ok = "session=mine" in self.headers.get("Cookie", "")
        body = film if ok else b"please sign in"
        self.send_response(200 if ok else 403)
        self.send_header("Content-Type", "video/mp4" if ok else "text/plain")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        if self.command == "GET":
            self.wfile.write(body)
    do_HEAD = do_GET
http.server.ThreadingHTTPServer(("127.0.0.1", 8099), Site).serve_forever()
PY
python3 -I "$work/site.py" "$work/film.mp4" 2>/dev/null &
site=$!
sleep 1
options="$(post call/Initial '[]' | jq -c '.value.settings.defaults')"
load() { # load OPTIONS: the state of the download at its end
	local id state
	id="$(post call/Add "$(jq -nc --argjson o "$1" '["http://127.0.0.1:8099/film.mp4", $o, "Mein Film"]')" | jq -r .value.id)"
	for _ in $(seq 1 60); do
		state="$(post call/Jobs '[]' | jq -r --arg id "$id" '.value[] | select(.id == $id) | .status')"
		[[ "$state" == "done" || "$state" == failed ]] && break
		sleep 1
	done
	echo "$id $state"
}
check "without a login" failed "$(load "$options" | cut -d' ' -f2)"
read -r id state <<<"$(load "$(jq -c '.cookies = "firefox"' <<<"$options")")"
check "with the login of Firefox" "done" "$state"
ls -l "$HOME/Filme von mir"
link="$(post call/FileLink "[\"$id\", 0, false]" | jq -r .value)"
curl -sS -o "$work/phone.mp4" "$url$link" # not signed in: as Safari behind the app on the home screen
check "the film on the device" 0 "$(ffprobe -v error "$work/phone.mp4" >/dev/null 2>&1; echo $?)"
kill "$site"

echo "--- a phone with the address of the server, over a real WireGuard"
sudo apt-get install -y -qq librsvg2-bin zbar-tools >/dev/null
phones() { post phones "$1"; }
check "phones: none yet" "true 0" "$(phones '{"what":"state"}' | jq -r '"\(.can) \(.phones | length)"')"
check "phones: not without the password" wrong "$(phones '{"what":"add","name":"iPhone","password":"nicht dieses"}' | jq -r .code)"
token="$(phones '{"what":"add","name":"iPhone","password":"drei kleine Worte"}' | jq -r .token)"
for _ in $(seq 1 90); do
	phones "{\"what\":\"made\",\"token\":\"$token\"}" >"$work/phone.json"
	[[ "$(jq -r .busy "$work/phone.json")" == true ]] || break
	sleep 2
done
jq -r '.code // "no error"' "$work/phone.json"
# As the app: what the camera reads in the picture is what counts.
jq -r .picture "$work/phone.json" >"$work/phone.svg"
rsvg-convert -w 560 "$work/phone.svg" -o "$work/phone.png"
zbarimg -q --raw "$work/phone.png" | sed '/^$/d' >"$work/read.conf"
check "phones: the picture says the same as the file" "$(jq -r .config "$work/phone.json" | sed '/^$/d')" "$(cat "$work/read.conf")"
port="$(jq -r .port "$work/phone.json")"
key="$(jq -r .key "$work/phone.json")"
# The phone is a network of its own that reaches only the server.
sudo ip netns add phone
sudo ip link add to-phone type veth peer name eth0 netns phone
sudo ip addr add 192.0.2.1/24 dev to-phone
sudo ip link set to-phone up
sudo ip -n phone addr add 192.0.2.2/24 dev eth0
sudo ip -n phone link set eth0 up
sudo ip -n phone link set lo up
sudo mkdir -p /etc/netns/phone
echo 'nameserver 9.9.9.9' | sudo tee /etc/netns/phone/resolv.conf >/dev/null
on_phone() { sudo ip netns exec phone "$@"; }
# Only what a test in one computer needs differs: where the server is.
sed -e "s/^Endpoint = .*/Endpoint = 192.0.2.1:$port/" -e '/^DNS = /d' "$work/read.conf" | sudo tee /etc/wireguard/videocatcher.conf >/dev/null
check "phones: no internet before" no "$(on_phone curl -4 -s -m 5 -o /dev/null https://github.com && echo yes || echo no)"
on_phone wg-quick up videocatcher
surf() { on_phone curl -4 -sS -m 20 --retry 4 --retry-all-errors -o /dev/null -w '%{http_code}' https://github.com; }
check "phones: into the internet through the server" 200 "$(surf)"
mine="$(curl -4 -sS --retry 4 https://checkip.amazonaws.com)"
check "phones: with the address of the server" "$mine" "$(on_phone curl -4 -sS -m 20 --retry 4 --retry-all-errors https://checkip.amazonaws.com)"
check "phones: the page sees it is connected" "iPhone true" "$(phones '{"what":"state"}' | jq -r '.phones[] | "\(.name) \(.last > 0)"')"
videocatcher-v2 setup status | grep '^Phones:'
# A second one comes and goes; the first is not cut off.
token="$(phones '{"what":"add","name":"iPad","password":"drei kleine Worte"}' | jq -r .token)"
for _ in $(seq 1 30); do
	phones "{\"what\":\"made\",\"token\":\"$token\"}" >"$work/second.json"
	[[ "$(jq -r .busy "$work/second.json")" == true ]] || break
	sleep 1
done
phones "$(jq -c '{what: "remove", key: .key}' "$work/second.json")" >/dev/null
check "phones: the second one is gone, the first goes on" "iPhone 200" "$(phones '{"what":"state"}' | jq -r '.phones[].name') $(surf)"

# What a failed try leaves: in the file, unknown to WireGuard.
printf '\n[Peer]\nPublicKey = %s\nAllowedIPs = 10.66.77.99/32\n' "$(wg genkey | wg pubkey)" | sudo tee -a /etc/wireguard/wg-catcher.conf >/dev/null
check "phones: what a failed try left is gone" "0 200" "$(phones '{"what":"state"}' >/dev/null; sudo grep -c 77.99 /etc/wireguard/wg-catcher.conf || true) $(surf)"
# As after a start of the server: everything comes back by itself.
sudo systemctl stop wg-quick@wg-catcher
sudo sysctl -q -w net.ipv4.ip_forward=0
sudo systemctl start wg-quick@wg-catcher
check "phones: after a new start of the server" "1 200" "$(sysctl -n net.ipv4.ip_forward) $(surf)"

echo "--- crash, restart, update, back"
sudo kill -9 "$(systemctl show -p MainPID --value videocatcher-v2)"
for _ in $(seq 1 30); do sleep 1; videocatcher-v2 status >/dev/null && break; done
videocatcher-v2 status
check "still signed in, the list is there" "done" "$(post call/Jobs '[]' | jq -r --arg id "$id" '.value[] | select(.id == $id) | .status')"
pid=$(systemctl show -p MainPID --value videocatcher-v2)
post call/Restart '[]' >/dev/null
for _ in $(seq 1 30); do
  sleep 1
  now=$(systemctl show -p MainPID --value videocatcher-v2)
  [[ "$now" != 0 && "$now" != "$pid" ]] && videocatcher-v2 status >/dev/null && break
done
check "started again from the page of another device" "yes done" "$([[ "$now" != "$pid" ]] && echo yes || echo no) $(post call/Jobs '[]' | jq -r --arg id "$id" '.value[] | select(.id == $id) | .status')"
printf '\n\n\n' >&9 # user, folder, host as they are
sudo VC2_TTY="$answers" VC2_HTTPS_TRIES=2 "$program" setup
own_certificate
check "setup once more: nothing doubled" "$(($(wc -l <"$work/Caddyfile") + 2))" "$(wc -l </etc/caddy/Caddyfile)"

echo "--- a new version, installed from the page of another device"
name="videocatcher-v2-linux-$(uname -m)"
release="$work/web/releases/download/v0.0.2"
mkdir -p "$release"
cp "$next" "$release/$name"
printf '%064d  %s\n' 0 "$name" >"$release/SHA256SUMS.txt" # first a wrong checksum
cat >"$work/releases.py" <<'PY'
import functools, http.server, sys
class Releases(http.server.SimpleHTTPRequestHandler):
    def do_GET(self):
        if self.path == "/releases/latest":
            self.send_response(302)
            self.send_header("Location", "/releases/tag/v0.0.2")
            self.end_headers()
            return
        super().do_GET()
http.server.ThreadingHTTPServer(("127.0.0.1", 8098), functools.partial(Releases, directory=sys.argv[1])).serve_forever()
PY
python3 -I "$work/releases.py" "$work/web" 2>/dev/null &
releases=$!
sleep 1
state() { post call/Initial '[]' | jq -r "$1"; }
post call/CheckUpdates '[]' >/dev/null
for _ in $(seq 1 60); do [[ "$(state .value.update.version)" == 0.0.2 ]] && break; sleep 1; done
check "the page names the new version, and can install it" "0.0.2 true" "$(state '.value.update | "\(.version) \(.can)"')"
post call/InstallUpdate '[]' >/dev/null
for _ in $(seq 1 60); do [[ "$(state .value.update.busy)" == false ]] && break; sleep 1; done
check "a wrong checksum: refused, the old one goes on" 0.0.1 "$(state .value.version)"
grep -q "does not match the checksum" /var/lib/videocatcher-v2/result
(cd "$release" && sha256sum "$name" >SHA256SUMS.txt)
post call/InstallUpdate '[]' >/dev/null
for _ in $(seq 1 90); do [[ "$(state .value.version 2>/dev/null || true)" == 0.0.2 ]] && break; sleep 1; done
check "the new version runs, still signed in" 0.0.2 "$(state .value.version)"
check "the list is still there" "done" "$(post call/Jobs '[]' | jq -r --arg id "$id" '.value[] | select(.id == $id) | .status')"
for _ in $(seq 1 30); do [[ "$(cut -d' ' -f2 /var/lib/videocatcher-v2/result)" == ok ]] && break; sleep 1; done
check "the setup says it worked" ok "$(cut -d' ' -f2 /var/lib/videocatcher-v2/result)"
check "the phone still goes through the server" 200 "$(surf)"
phones "{\"what\":\"remove\",\"key\":\"$key\"}" >/dev/null
check "phones: removed is out" no "$(on_phone curl -4 -s -m 6 -o /dev/null https://github.com && echo yes || echo no)"
check "phones: nothing is left with the last one" "no 0 0" "$(sudo test -e /etc/wireguard/wg-catcher.conf && echo yes || echo no) $(sudo iptables-save | grep -c wg-catcher || true) $(sudo ufw status | grep -c "$port/udp" || true)"
sudo videocatcher-v2 setup back
check "back" "VideoCatcher-v2 0.0.1" "$(videocatcher-v2 -version)"
# The rule of before beta 26 goes with an update.
sudo touch /etc/fail2ban/jail.d/videocatcher-v2.conf /etc/fail2ban/filter.d/videocatcher-v2.conf
sudo videocatcher-v2 setup update
check "the old rule of fail2ban is gone" "" "$(ls /etc/fail2ban/*/videocatcher-v2.conf 2>/dev/null || true)"
check "the update in the terminal" "VideoCatcher-v2 0.0.2" "$(videocatcher-v2 -version)"
sudo videocatcher-v2 setup update | grep -q "is the newest"
kill "$releases"

printf 'ein neues Passwort\nein neues Passwort\n' >&9
sudo VC2_TTY="$answers" videocatcher-v2 setup password
check "after a new password" 401 "$(curl -s -b "$work/jar" -o /dev/null -w '%{http_code}' "$url/")"
videocatcher-v2 setup status

echo "--- uninstall"
printf 'y\n' >&9
sudo VC2_TTY="$answers" videocatcher-v2 uninstall
check "the helper is gone" no "$(test -e /var/lib/videocatcher-v2 -o -e /etc/systemd/system/videocatcher-v2-update.path && echo yes || echo no)"
check "the program is gone" no "$(test -e /usr/local/bin/videocatcher-v2 && echo yes || echo no)"
check "the other site still goes on" "the other program" "$(curl -sS "https://$other/")"
check "the Caddyfile is as before" "$(cat "$work/Caddyfile")" "$(cat /etc/caddy/Caddyfile)"
test -n "$(ls "$HOME/Filme von mir")"
check "the key of the kept logins stays with them" seal.cred "$(sudo ls /etc/videocatcher-v2)"
echo "all good"
