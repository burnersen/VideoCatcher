#!/usr/bin/env bash
# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# The move of a real server to the name of today, as the user's update does
# it: 1.0.0-beta.29 (VideoCatcher-v2) sets this computer up, with Caddy, the
# firewall, a download, a kept login and a phone; then the update is asked
# for as its page asks for it. First with a program that does not start:
# everything has to be back and work as before. Then with this one.
# Wants systemd and sudo and changes the computer, so only on GitHub.
set -euo pipefail
[[ "${GITHUB_ACTIONS:-}" == true ]] || { echo "only on a computer of GitHub"; exit 1; }

work="$(mktemp -d)"
chmod 755 "$work"
here="$(cd "$(dirname "$0")/../.." && pwd)"
user=films home=/home/films host=videos.test
far="https://$host" near=http://127.0.0.1:47924
password="drei kleine Worte"
declare -i failures=0
say() { printf '\n== %s\n' "$*"; }
check() { # check "what" command...
	local what="$1"
	shift
	if "$@" >"$work/check.out" 2>&1; then echo "ok    $what"; else
		echo "::error::$what"
		tail -n 5 "$work/check.out" | cut -c1-300
		failures+=1
	fi
}
there() { sudo test -e "$1"; }
gone() { ! sudo test -e "$1" && ! sudo test -L "$1"; }
says() { grep -q -- "$1"; } # its input
as_films() { sudo -u "$user" -H "$@"; }
# post PATH JSON: as the browser of another device, call METHOD ARGS: a method of the page there
post() { curl -fsS --max-time 60 -b "$work/jar" -c "$work/jar" -H "Origin: $far" -H 'Content-Type: application/json' -d "$2" "$far/api/$1"; }
call() { post "call/$1" "${2:-[]}"; }
wait_for() { # wait_for SECONDS command...
	local i seconds="$1"
	shift
	for ((i = 0; i < seconds; i++)); do
		"$@" >/dev/null 2>&1 && return 0
		sleep 1
	done
	return 1
}
logs() {
	local code=$?
	[[ $code == 0 && $failures == 0 ]] && return
	for f in /var/log/videocatcher-v2-setup.log /var/log/videocatcher-setup.log "$home"/.local/state/*/videocatcher*.log; do
		echo "::group::$f"
		sudo tail -n 120 "$f" 2>/dev/null || true
		echo "::endgroup::"
	done
	sudo journalctl --no-pager -n 120 -u 'videocatcher*' -u caddy || true
}
trap logs EXIT

say "the programs"
bash "$here/.github/ci/old-release.sh" "$work/old" videocatcher-v2-linux-x86_64
mkdir "$work/new" "$work/broken"
(cd "$here" && go build -trimpath -ldflags "-s -w -X main.version=1.0.0-test" -o "$work/new/program" .)
# One that says its name and carries the setup, and then does not start.
cat >"$work/broken/program" <<END
#!/bin/sh
# knows before-1.0.0
case "\$1" in -version | setup) exec "$work/new/program" "\$@" ;; esac
exit 1
END
chmod 755 "$work"/*/*

say "a server of 1.0.0-beta.29"
sudo useradd -m -s /bin/bash "$user"
printf '127.0.0.1 %s\n' "$host" | sudo tee -a /etc/hosts >/dev/null
# Some of GitHub's computers have a proxy on 127.0.0.2:443 (linux/tests/server.sh).
own=""
[[ -z "$(sudo ss -Htlnp '( sport = :443 )' | grep -v '"caddy"' || true)" ]] || own=$'{\n\tdefault_bind 127.0.0.1\n}\n'
printf '%s:8098 {\n\trespond "my own site"\n}\nown.test {\n\ttls internal\n}\n' "$own" | sudo tee /etc/caddy/Caddyfile >/dev/null
sudo systemctl restart caddy
root=/var/lib/caddy/.local/share/caddy/pki/authorities/local/root.crt
wait_for 30 sudo test -f "$root"
sudo cp "$root" /usr/local/share/ca-certificates/caddy-test.crt
sudo update-ca-certificates >/dev/null
sudo ufw allow 22/tcp >/dev/null
sudo ufw --force enable >/dev/null
mkfifo "$work/answers"
exec 9<>"$work/answers"
printf '%s\n' "$user" "$home/Filme" "$host" "$password" "$password" >&9
sudo timeout 400 env VC2_TTY="$work/answers" VC2_HTTPS_TRIES=2 "$work/old/videocatcher-v2-linux-x86_64" setup | tail -n 30
# Let's Encrypt gives no certificate for a name that does not exist.
sudo sed -i "s/^$host {\$/&\n\ttls internal/" /etc/caddy/videocatcher-v2.caddy
sudo systemctl reload caddy
own_site() { curl -fsS http://127.0.0.1:8098/ | says "my own site"; }
sign_in() { post signin "{\"password\":\"$password\"}"; }
check "before: signed in from another device" wait_for 30 sign_in
ready() { [[ "$(call Initial | jq '[.value.tools[] | select(.state == "ready")] | length')" == 3 ]]; }
check "before: yt-dlp and the rest are there" wait_for 180 ready
call SaveLogins '["sid=very-private-value", "example.org"]' >/dev/null
ffmpeg="$(sudo find "$home/.local/state/videocatcher-v2/bin" -name ffmpeg -type f | head -n 1)"
sudo "$ffmpeg" -loglevel error -f lavfi -i testsrc2=size=320x180:rate=24:duration=5 -c:v libx264 -pix_fmt yuv420p "$work/film.mp4"
sudo chmod 644 "$work/film.mp4"
python3 -m http.server 8099 --bind 127.0.0.1 --directory "$work" >/dev/null 2>&1 &
sleep 1
options="$(call Initial | jq -c '.value.settings.defaults')"
call Add "$(jq -nc --argjson o "$options" '["http://127.0.0.1:8099/film.mp4", $o, "Mein Film"]')" >/dev/null
# the_job: the download in the list, and the film where it was put
the_job() { [[ "$(call Jobs | jq -r '.value[0].status')" == "done" ]] && [[ -n "$(sudo find "$home/Filme" -name '*.mp4')" ]]; }
check "before: a download" wait_for 60 the_job
the_login() { call Logins | jq -e '.value[0] | .site == "example.org" and .cookies == 1'; }
check "before: a kept login" the_login
# A phone in the WireGuard of the server.
token="$(post phones "{\"what\":\"add\",\"name\":\"iPhone\",\"password\":\"$password\"}" | jq -r .token)"
made() { post phones "{\"what\":\"made\",\"token\":\"$token\"}" | jq -e '.busy != true'; }
check "before: a phone is made" wait_for 180 made
phones() { [[ "$(sudo wg show wg-catcher peers | wc -l)" == 1 ]] && [[ "$(post phones '{"what":"state"}' | jq -r '.phones[].name')" == iPhone ]]; }
check "before: the phone" wait_for 20 phones
link_of() { cat /sys/class/net/wg-catcher/ifindex; }
phone_link="$(link_of)"

# the_program DIR UNIT VARIABLE: what the update installs, instead of asking GitHub.
the_program() {
	sudo mkdir -p "/etc/systemd/system/$2.service.d"
	printf '[Service]\nEnvironment=%s=%s\n' "$3" "$1/program" | sudo tee "/etc/systemd/system/$2.service.d/test.conf" >/dev/null
	sudo systemctl daemon-reload
}
# ask_update FOLDER: what the button of the page does.
ask_update() {
	sudo rm -f "$1/result"
	as_films touch "$1/requests/update"
	wait_for 240 there "$1/result" || echo "::error::no outcome of the update"
	sudo cat "$1/result" || true
}
near_page() { as_films curl -fsS -c "$home/near.jar" -b "$home/near.jar" -o /dev/null "$near/"; }

say "an update that fails"
the_program "$work/broken" videocatcher-v2-update VC2_BINARY
ask_update /var/lib/videocatcher-v2 | tee "$work/outcome"
check "failed: the page is told" says ' failed ' <"$work/outcome"
check "failed: the version of before runs" bash -c '/usr/local/bin/videocatcher-v2 -version | grep -qx "VideoCatcher-v2 1.0.0-beta.29" && systemctl is-active --quiet videocatcher-v2'
check "failed: another device is still signed in, the download is there" wait_for 30 the_job
check "failed: the kept login" the_login
check "failed: the page at the server itself" wait_for 10 near_page
check "failed: the phone, never cut off" phones
check "failed: the same connection of it" [ "$(link_of)" == "$phone_link" ]
check "failed: the site beside it" own_site
check "failed: the update can be asked for again" systemctl is-active --quiet videocatcher-v2-update.path
for f in /usr/local/bin/videocatcher /etc/videocatcher /etc/systemd/system/videocatcher.service /etc/caddy/videocatcher.caddy \
	/var/lib/videocatcher /var/lib/videocatcher-move "$home/.local/state/videocatcher" "$home/.config/videocatcher"; do
	check "failed: nothing left at $f" gone "$f"
done

say "the update"
the_program "$work/new" videocatcher-v2-update VC2_BINARY
ask_update /var/lib/videocatcher-v2 | tee "$work/outcome"
check "the page is told" says ' ok' <"$work/outcome"
check "the program" bash -c '/usr/local/bin/videocatcher -version | grep -qx "VideoCatcher 1.0.0-test" && systemctl is-active --quiet videocatcher'
check "starts with the server" systemctl is-enabled --quiet videocatcher
check "another device is still signed in, the download is there" wait_for 30 the_job
check "the kept login, sealed with the key of before" the_login
check "a new sign-in with the same password" sign_in
check "the page at the server itself" wait_for 10 near_page
check "yt-dlp and the rest moved along" wait_for 20 ready
check "the phone, never cut off" phones
check "the same connection of it" [ "$(link_of)" == "$phone_link" ]
check "the site beside it" own_site
check "no errors in the log" bash -c "! sudo grep 'level=ERROR' '$home/.local/state/videocatcher/videocatcher.log'"
check "the rules of the firewall" bash -c 'sudo ufw show added | grep -q "443/tcp comment .*VideoCatcher" && ! sudo ufw show added | grep -q VideoCatcher-v2'
check "the command" sudo videocatcher setup status
sudo systemctl stop videocatcher-sweep.timer
check "the last files of the old name go" sudo /usr/local/bin/videocatcher setup sweep-old-name
sudo rm -rf /etc/systemd/system/videocatcher-v2-update.service.d
{ sudo find /etc /usr/local /var/lib /var/log "$home" -xdev -iname "*videocatcher-v2*" ! -path "*/before-1.0.0/*" ! -path "/var/lib/systemd/*" || true; } | tee "$work/left"
check "nothing of it is left" [ ! -s "$work/left" ]
check "nor inside a file of the system" bash -c '! sudo grep -rIl videocatcher-v2 /etc --exclude-dir=ssl'

say "a start, and the next update"
sudo systemctl restart videocatcher
check "after a start" wait_for 60 the_job
the_program "$work/new" videocatcher-update VC_BINARY
ask_update /var/lib/videocatcher | tee "$work/outcome"
check "the next update" says ' ok' <"$work/outcome"
check "the download after it" wait_for 60 the_job
check "the phone after it" phones

((failures == 0)) || { echo "$failures failed"; exit 1; }
echo "all passed"
