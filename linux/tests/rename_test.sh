#!/usr/bin/env bash
# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# Tests how setup.sh gives a server of before 1.0.0 (VideoCatcher-v2) its
# names of today: the whole move, a move that fails at each of its steps (the
# server has to be as it was, file by file), and one cut off in the middle.
# Below a test folder, without root rights; the real thing with systemd runs
# in the CI (.github/ci/server-move.sh).
#
#   bash linux/tests/rename_test.sh

set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
VC_TEST_ROOT="$(mktemp -d)"
export VC_TEST_ROOT
trap 'rm -rf "${VC_TEST_ROOT:?}"' EXIT

# shellcheck source=../setup.sh
. "$here/../setup.sh"
set +e
trap - ERR
trap 'rm -rf "${VC_TEST_ROOT:?}" "${before:-/nonexistent}"' EXIT

failures=0
check() { # check "name" expected actual
	if [[ "$2" == "$3" ]]; then
		printf 'ok    %s\n' "$1"
	else
		printf 'FAIL  %s\n      expected: %q\n      actual:   %q\n' "$1" "$2" "$3"
		failures=$((failures + 1))
	fi
}
yes_no() { "$@" && echo yes || echo no; }

id() { if [[ "$*" == "-gn me" ]]; then echo me; else command id "$@"; fi; }
getent() { echo "me:x:1000:1000::/home/me:/bin/bash"; }
as_user() { "$@"; }
# The real one would make a key for this computer.
systemd-creds() {
	case "$1" in
	encrypt) { echo "encrypted:"; cat; } >"${*: -1}" ;;
	decrypt) grep -q '^encrypted:' "$3" ;;
	esac
}
# shellcheck disable=SC2034 # read by setup.sh
ARCH=x86_64
home="$VC_TEST_ROOT/home/me"

# program FILE VERSION-LINE [WORDS]: a program; one of 1.0.0 has the words
# before-1.0.0 in it.
program() {
	mkdir -p "$(dirname "$1")"
	printf '#!/bin/sh\n# %s\ncase "$1" in\n-version) echo "%s" ;;\nicon) echo icon ;;\nesac\n' "${3:-}" "$2" >"$1"
	chmod 0755 "$1"
}

# old_server: as the setup of beta 29 leaves a server with Caddy, a desktop
# and a phone.
old_server() {
	local d r="$VC_TEST_ROOT"
	find "$r" -mindepth 1 -delete
	for d in var/log var/lib/videocatcher-v2/requests etc/caddy etc/videocatcher-v2/examples etc/systemd/system etc/wireguard \
		"etc/systemd/system/wg-quick@wg-catcher.service.d" usr/share/xsessions usr/local/share/applications \
		usr/local/share/icons/hicolor/512x512/apps home/me/.config/videocatcher-v2 home/me/.config/autostart \
		home/me/.local/share/applications home/me/.local/state/videocatcher-v2/partial/7 home/me/.local/state/videocatcher-v2/cookies \
		home/me/VideoCatcher-v2; do mkdir -p "$r/$d"; done
	printf '# Managed by VideoCatcher-v2: the answers\nVC2_USER=me\nVC2_HOST=videos.example.org\nVC2_WEB=caddy\nVC2_FOLDER=/home/me/VideoCatcher-v2\n' >"$r/etc/videocatcher-v2/settings"
	printf 'encrypted:\nkey\n' >"$r/etc/videocatcher-v2/seal.cred"
	printf '[Service]\nExecStart=/usr/local/bin/videocatcher-v2 --service\n' >"$r/etc/systemd/system/videocatcher-v2.service"
	for d in update wireguard; do
		echo "path $d" >"$r/etc/systemd/system/videocatcher-v2-$d.path"
		echo "service $d" >"$r/etc/systemd/system/videocatcher-v2-$d.service"
	done
	program "$r/usr/local/bin/videocatcher-v2" "VideoCatcher-v2 1.0.0-beta.29"
	printf '# Managed by VideoCatcher-v2\nvideos.example.org {\n\treverse_proxy 127.0.0.1:47925\n}\n' >"$r/etc/caddy/videocatcher-v2.caddy"
	printf '# Managed by VideoCatcher-v2\nimport /etc/caddy/videocatcher-v2.caddy\nwww.example.org {\n}\n' >"$r/etc/caddy/Caddyfile"
	printf 'www.example.org {\n}\n' >"$r/etc/caddy/Caddyfile.before-videocatcher-v2"
	printf '# Managed by VideoCatcher-v2, from its page: changes by hand are lost\n# port 51820\n[Interface]\n[Peer]\nPublicKey = k\n' >"$r/etc/wireguard/wg-catcher.conf"
	printf '# Managed by VideoCatcher-v2\n[Service]\n' >"$r/etc/systemd/system/wg-quick@wg-catcher.service.d/videocatcher-v2.conf"
	echo "asked 1" >"$r/var/lib/videocatcher-v2/wireguard"
	echo log >"$r/var/log/videocatcher-v2-setup.log"
	: >"$r/usr/share/xsessions/xfce.desktop"
	echo entry >"$r/usr/local/share/applications/videocatcher-v2.desktop"
	echo icon >"$r/usr/local/share/icons/hicolor/512x512/apps/videocatcher-v2.png"
	echo key >"$home/.local/state/videocatcher-v2/page.key"
	echo '{"user":"me"}' >"$home/.local/state/videocatcher-v2/signin.json"
	echo half >"$home/.local/state/videocatcher-v2/partial/7/film.part"
	printf '#EXTM3U\nfile:///home/me/.local/state/videocatcher-v2/cookies/l-2.m3u8\n' >"$home/.local/state/videocatcher-v2/cookies/l-1.m3u8"
	echo started >"$home/.local/state/videocatcher-v2/videocatcher-v2.log"
	echo older >"$home/.local/state/videocatcher-v2/videocatcher-v2.log.1"
	echo 'downloadFolder=/home/me/VideoCatcher-v2' >"$home/.config/videocatcher-v2/videocatcher-v2.ini"
	printf '[Desktop Entry]\nName=VideoCatcher-v2\nExec="/usr/local/bin/videocatcher-v2" %%u\nIcon=videocatcher-v2\n' >"$home/.local/share/applications/videocatcher-v2-link.desktop"
	echo film >"$home/VideoCatcher-v2/film.mp4"
	program "$r/new-program" "VideoCatcher 1.0.0" before-1.0.0
	export VC_BINARY="$r/new-program"
}

# picture: every file of the server with its content, without logs.
picture() {
	(cd "$VC_TEST_ROOT" && find . \( -type f -o -type l \) ! -path './var/log/*' ! -name new-program -printf '%p %m %l ' -exec sh -c '[ -L "$1" ] && echo || cksum <"$1"' _ {} \; | sort)
}

# --- the whole move -----------------------------------------------------------
old_server
# shellcheck disable=SC2034 # read by setup.sh
VC_USER=me
load_user # the paths of today, for the checks
(take_new_name) >"$VC_TEST_ROOT/out" 2>&1
check "move: ended well" 0 $?
state="$home/.local/state/videocatcher"
left="./home/me/.local/share/applications/videocatcher-v2-link.desktop
./home/me/.local/state/videocatcher/before-1.0.0/videocatcher-v2.ini
./home/me/.local/state/videocatcher/before-1.0.0/videocatcher-v2.log
./home/me/.local/state/videocatcher/before-1.0.0/videocatcher-v2.log.1
./home/me/VideoCatcher-v2"
names() { (cd "$VC_TEST_ROOT" && find . -iname '*videocatcher-v2*' | sort); }
check "move: of the old name only what the old script still uses, links and the folder of the videos" \
	"./etc/systemd/system/videocatcher-v2-update.service
./etc/systemd/system/videocatcher-v2-wireguard.service
$left
./var/lib/videocatcher-v2
./var/log/videocatcher-v2-setup.log" "$(names)"
check "move: nothing says the old name inside, but for the folder of the videos" "" \
	"$(cd "$VC_TEST_ROOT" && grep -rIi 'videocatcher-v2' --exclude-dir=before-1.0.0 etc usr home | grep -v '/home/me/VideoCatcher-v2$' || true)"
check "move: data, parts, settings" 'key {"user":"me"} half downloadFolder=/home/me/VideoCatcher-v2' \
	"$(cat "$state/"{page.key,signin.json,partial/7/film.part} "$home/.config/videocatcher/videocatcher.ini" | tr '\n' ' ' | sed 's/ $//')"
check "move: a list of a player" "file:///home/me/.local/state/videocatcher/cookies/l-2.m3u8" "$(tail -n1 "$state/cookies/l-1.m3u8")"
check "move: the log goes on" started "$(cat "$USER_LOG")"
check "move: answers and key" "key VC_USER=me VC_HOST=videos.example.org VC_WEB=caddy VC_FOLDER=/home/me/VideoCatcher-v2" \
	"$(tail -n1 "$SEAL") $(grep ^VC_ "$SETTINGS_FILE" | tr '\n' ' ' | sed 's/ $//')"
check "move: the service" "ExecStart=/usr/local/bin/videocatcher --service" "$(grep ^ExecStart= "$UNIT")"
check "move: the program" "VideoCatcher 1.0.0" "$("$BIN" -version)"
check "move: a Caddyfile of one's own keeps the rest" "$MARKER
$CADDY_IMPORT
www.example.org {
}" "$(cat "$CADDYFILE")"
check "move: the site" "$MARKER" "$(head -n1 "$CADDY_SITE")"
check "move: the phones" "$MARKER, from its page: changes by hand are lost|asked 1|$MARKER" \
	"$(head -n1 "$PHONES_CONF")|$(cat "$PHONES_STATE")|$(head -n1 "$PHONES_FORWARD")"
check "move: links of the browser" 'Exec="/usr/local/bin/videocatcher" %u' "$(grep ^Exec= "$home/.local/share/applications/videocatcher-v2-link.desktop")"
check "move: start menu" yes "$(yes_no test -f "$MENU_ENTRY")"
check "move: no second time" no "$(yes_no old_name_here)"
sweep_old_name
check "sweep: nothing but links, copies and videos" "$left" "$(names)"
check "sweep: the old log is kept in the new one" yes "$(yes_no grep -qx log "$LOG_FILE")"

# --- a failure at every step: as it was before ---------------------------------
before="$(mktemp)"
for at in install_program keep_small_files rename_home save_settings rename_caddy install_update_helper install_phones_helper write_unit; do
	old_server
	picture >"$before"
	# "after" the step itself: what it did has to be undone too.
	out="$(
		eval "real_$(declare -f "$at")"
		eval "$at() { real_$at \"\$@\"; die 'made to fail'; }"
		take_new_name 2>&1
	)"
	check "fails after $at: says so" "1 yes" "$? $(yes_no grep -q 'made to fail' <<<"$out")"
	check "fails after $at: everything as it was" "" "$(picture | diff "$before" -)"
done

# A command that fails by itself, and Ctrl+C.
old_server
picture >"$before"
(
	set -Eeuo pipefail
	save_settings() { false; }
	take_new_name
) >/dev/null 2>&1
check "an error nobody caught: everything as it was" "1 " "$? $(picture | diff "$before" -)"
old_server
(
	write_unit() { kill -INT "$BASHPID"; sleep 1; }
	take_new_name
) >/dev/null 2>&1
check "stopped by hand: everything as it was" "130 " "$? $(picture | diff "$before" -)"

# --- the update put the new program in the old place already --------------------
updated_server() {
	old_server
	mv "$V2_BIN" "$V2_BIN.bak"
	cp "$VC_TEST_ROOT/new-program" "$V2_BIN"
	unset VC_BINARY
}
updated_server
(
	write_unit() { die "made to fail"; }
	finish_update
) >/dev/null 2>&1
check "update that fails: the version of before is back" "1 " "$? $(picture | diff "$before" -)"
updated_server
(finish_update) >/dev/null 2>&1
check "update: moved" "0 VideoCatcher 1.0.0 no no" "$? $("$BIN" -version) $(yes_no test -e "$V2_BIN") $(yes_no test -e "$V2_BIN.bak")"

# --- cut off in the middle (power) -----------------------------------------------
for at in rename_home save_settings rename_caddy write_unit install_update_helper drop_old_files; do
	updated_server
	(
		eval "$at() { kill -9 \"\$BASHPID\"; }"
		take_new_name
	) >/dev/null 2>&1
	(take_new_name) >"$VC_TEST_ROOT/out" 2>&1
	check "cut off at $at: the next run ends it" "0 no key" "$? $(yes_no old_name_here) $(cat "$state/page.key")"
	updated_server
	(
		eval "$at() { kill -9 \"\$BASHPID\"; }"
		take_new_name
	) >/dev/null 2>&1
	(
		write_unit() { die "made to fail"; }
		take_new_name
	) >/dev/null 2>&1
	check "cut off at $at, then a failure: as it was before" "1 " "$? $(picture | diff "$before" -)"
done

# --- data under both names: nothing is touched -------------------------------------
old_server
mkdir -p "$state"
echo other >"$state/page.key"
picture >"$before"
(take_new_name) >/dev/null 2>&1
check "data under both names: nothing touched" "1 " "$? $(picture | diff "$before" -)"

# --- an old program without a server setup ----------------------------------------
old_server
rm -f "${V2_CONF_DIR:?}/settings" "${V2_UNIT:?}"
take_old_home >/dev/null 2>&1
check "old folders without a setup: taken over, with the key" 'key key no' "$(cat "$state/page.key") $(tail -n1 "$SEAL") $(yes_no test -e "$V2_KEEP")"

if ((failures)); then
	printf '\n%d test(s) failed\n' "$failures"
	exit 1
fi
printf '\nall tests passed\n'
