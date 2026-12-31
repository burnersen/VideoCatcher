#!/usr/bin/env bash
# VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
# Copyright (C) 2026 burnersen
# SPDX-License-Identifier: GPL-3.0-only
#
# Tests the functions of setup.sh that need no root rights, with every
# system path below a test folder.
#
#   bash linux/tests/setup_test.sh
#
# With caddy and fail2ban installed it also checks the Caddyfile with Caddy
# and the fail2ban filter against a log line of the program. The whole setup
# runs in linux/tests/server.sh, on a computer to throw away.

set -uo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
VC2_TEST_ROOT="$(mktemp -d)"
export VC2_TEST_ROOT
mkdir -p "$VC2_TEST_ROOT/var/log" "$VC2_TEST_ROOT/etc/caddy" "$VC2_TEST_ROOT/etc/fail2ban/filter.d" \
	"$VC2_TEST_ROOT/etc/fail2ban/jail.d" "$VC2_TEST_ROOT/etc/systemd/system" "$VC2_TEST_ROOT/home/me"

# shellcheck source=../setup.sh
. "$here/../setup.sh"
set +e     # the tests check results themselves
trap - ERR # setup.sh's error trap would end the test run
trap 'rm -rf "$VC2_TEST_ROOT"' EXIT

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

# shellcheck disable=SC2034 # read by setup.sh
VC2_USER=me VC2_GROUP=me VC2_HOME=/home/me VC2_FOLDER="/home/me/Meine Filme" VC2_WEB=caddy
VC2_HOST=videos.example.org
# shellcheck disable=SC2034 # the same
USER_LOG="$VC2_TEST_ROOT$VC2_HOME/.local/state/videocatcher-v2/videocatcher-v2.log"

# --- host names -----------------------------------------------------------
check "host name" yes "$(yes_no valid_host videos.example.org)"
check "no IP address" no "$(yes_no valid_host 192.0.2.10)"
check "no single word" no "$(yes_no valid_host localhost)"
check "no port" no "$(yes_no valid_host videos.example.org:443)"

# --- the answers: kept and read back as values only -------------------------
VC2_WEB='caddy; touch /tmp/never'
save_settings
VC2_USER="" VC2_HOST="" VC2_WEB="" VC2_FOLDER=""
load_settings
check "answers read back" "me videos.example.org caddy; touch /tmp/never /home/me/Meine Filme" "$VC2_USER $VC2_HOST $VC2_WEB $VC2_FOLDER"
VC2_WEB=caddy

# --- Caddy: what is there stays -------------------------------------------
site='import /etc/caddy/videocatcher-v2.caddy'
write_caddy >/dev/null
check "a server without a Caddyfile" "$MARKER
$site" "$(cat "$CADDYFILE")"

# As the setup of CryptBridge-v2 leaves it.
cb2='# Managed by CryptBridge-v2
import /etc/caddy/cryptbridge-v2.caddy'
printf '%s\n' "$cb2" >"$CADDYFILE"
printf '# Managed by CryptBridge-v2\nvault.example.org {\n\treverse_proxy 127.0.0.1:47824\n}\n' >"$ROOT/etc/caddy/cryptbridge-v2.caddy"
write_caddy >/dev/null
check "beside CryptBridge-v2: our line first" "$MARKER
$site
$cb2" "$(cat "$CADDYFILE")"
# Its setup writes the file anew only when the first line is its mark, and
# adds its line only when it is not there.
check "its setup leaves the file alone" "no yes" "$([[ "$(head -n1 "$CADDYFILE")" == "# Managed by CryptBridge-v2" ]] && echo yes || echo no) $(yes_no grep -qxF 'import /etc/caddy/cryptbridge-v2.caddy' "$CADDYFILE")"
write_caddy >/dev/null
check "again: nothing doubled" 4 "$(wc -l <"$CADDYFILE")"
VC2_HOST=vault.example.org
check "a name another site has" yes "$(yes_no host_is_taken)"
VC2_HOST=lt.example.org
check "part of another name" no "$(yes_no host_is_taken)"
VC2_HOST=videos.example.org
check "our own name" no "$(yes_no host_is_taken)"
if command -v caddy >/dev/null; then
	sed "s|/etc/caddy|$ROOT/etc/caddy|" "$CADDYFILE" >"$ROOT/check"
	caddy validate --config "$ROOT/check" --adapter caddyfile >"$ROOT/out" 2>&1
	check "Caddy takes both sites" 0 $?
fi
remove_caddy
check "removed: only ours is gone" "$cb2" "$(cat "$CADDYFILE")"
check "removed: the site file" no "$(yes_no test -e "$CADDY_SITE")"

# Global options have to stay the first block.
printf '# my server\n{\n\temail me@example.org\n}\nshop.example.org {\n}' >"$CADDYFILE"
write_caddy >/dev/null
check "global options stay first" "{ $site" "$(grep -vE '^#' "$CADDYFILE" | sed -n '1p;$p' | paste -sd' ')"

# --- nginx and Apache ------------------------------------------------------
write_proxy_example nginx >/dev/null
check "nginx: the line for the events of the page" yes "$(yes_no grep -qF 'proxy_set_header Upgrade $http_upgrade;' "$PROXY_EXAMPLE_DIR/nginx-$VC2_HOST.conf")"
write_proxy_example apache >/dev/null
check "Apache: the same" yes "$(yes_no grep -qF 'upgrade=websocket' "$PROXY_EXAMPLE_DIR/apache-$VC2_HOST.conf")"

# --- the service -----------------------------------------------------------
# The real one would make a key for this computer.
systemd-creds() {
	case "$1" in
	encrypt) { echo "encrypted:"; cat; } >"${*: -1}" ;;
	decrypt) grep -q '^encrypted:' "$3" ;;
	esac
}
write_unit >/dev/null
sealed="$(cat "$SEAL")"
check "the key of the logins: 32 bytes, only for root" "32 600" "$(sed 1d "$SEAL" | base64 -d | wc -c) $(stat -c %a "$SEAL")"
check "the service gets it" "LoadCredentialEncrypted=seal:/etc/videocatcher-v2/seal.cred" "$(grep ^LoadCredential "$UNIT")"
write_unit >/dev/null
check "it stays the same" yes "$(yes_no test "$sealed" = "$(cat "$SEAL")")"
echo "of another server" >"$SEAL"
write_unit >/dev/null 2>&1
check "one of another server is kept beside, a new one made" "of another server yes" "$(cat "$SEAL.bak") $(yes_no grep -q '^encrypted:' "$SEAL")"
systemd-creds() { return 1; }
rm -f "$SEAL"
write_unit >/dev/null 2>&1
check "without systemd-creds the service starts too" "0 no" "$(grep -c ^LoadCredential "$UNIT") $(yes_no test -e "$SEAL")"
check "the service runs as the user" "User=me" "$(grep ^User= "$UNIT")"
check "the service starts as a service" "ExecStart=/usr/local/bin/videocatcher-v2 --service" "$(grep ^ExecStart= "$UNIT")"

# --- the update from the page ----------------------------------------------
install_update_helper >/dev/null 2>&1
check "helper: watches the request of the program" "PathExists=/var/lib/videocatcher-v2/requests/update" "$(grep '^PathExists=' "$ROOT/etc/systemd/system/$HELPER_UNIT.path")"
check "helper: runs only the setup, as helper" "ExecStart=/usr/local/bin/videocatcher-v2 setup helper" "$(grep '^ExecStart=' "$ROOT/etc/systemd/system/$HELPER_UNIT.service")"
check "helper: a folder for the requests, for the user only" 700 "$(stat -c %a "$HELPER_REQUESTS")"
fake="$ROOT/fake-setup"
printf 'echo updated\n' >"$fake"
: >"$HELPER_REQUESTS/update"
HELPER_SELF="$fake" helper >/dev/null 2>&1
check "helper: request gone, outcome ok" "no ok" "$(yes_no test -e "$HELPER_REQUESTS/update") $(cut -d' ' -f2 "$HELPER_RESULT")"
printf 'printf "  \\033[31m✗ No way.\\033[0m\\n" >&2; exit 1\n' >"$fake"
(HELPER_SELF="$fake" helper >/dev/null 2>&1) || true
check "helper: a failure with its reason, without colours" "failed No way." "$(cut -d' ' -f2- "$HELPER_RESULT")"

# --- who has the ports ------------------------------------------------------
ss() { printf '%s\n' "$listens"; }
ps() { case "$2 $4" in "comm= 1") echo caddy ;; "comm= 2") echo outbound-proxy ;; "comm= 3") echo nginx ;; *) echo x.service ;; esac; }
listens='LISTEN 0 4096 127.0.0.2:443 0.0.0.0:* users:(("outbound-proxy",pid=2,fd=4))'
check "another program has 443" "outbound-proxy x.service 443" "$(web_port_users)"
listens+=$'\nLISTEN 0 4096 127.0.0.1:443 0.0.0.0:* users:(("caddy",pid=1,fd=4))'
check "Caddy answers there beside it" "" "$(web_port_users)"
listens=$'LISTEN 0 4096 *:80 *:* users:(("nginx",pid=3,fd=4))\nLISTEN 0 4096 *:443 *:* users:(("nginx",pid=3,fd=5))'
check "nginx has both" "nginx x.service 80 and 443" "$(web_port_users)"
listens=$'LISTEN 0 4096 *:80 *:* users:(("caddy",pid=1,fd=4))\nLISTEN 0 4096 *:443 *:* users:(("nginx",pid=3,fd=5))'
check "Caddy on 80 only is not enough" "nginx x.service 443" "$(web_port_users)"
unset -f ss ps

# --- phones over WireGuard --------------------------------------------------
key() { printf '%042dA=' "$1"; }
install_phones_helper >/dev/null 2>&1
check "phones: watches the request of the program" "PathExists=/var/lib/videocatcher-v2/requests/wireguard" "$(grep '^PathExists=' "$ROOT/etc/systemd/system/$PHONES_UNIT.path")"
(
	# shellcheck disable=SC2317,SC2329 # called by wireguard.sh
	ss() { [[ "$2" == *:51820 ]] && echo taken || true; }
	# shellcheck disable=SC2317,SC2329
	ip() { case "$*" in *"get 1.1.1.1") echo "1.1.1.1 via 203.0.113.1 dev eth0 src ${public:-203.0.113.7} uid 0" ;; *) echo "10.66.77.0/24 dev other" ;; esac; }
	# shellcheck disable=SC2317,SC2329
	wg() { case "$1" in genkey) echo private ;; pubkey) echo public ;; show) if [[ "$3" == peers ]]; then printf '%s\n' "$loaded"; else printf '%s\t1700000000\n' "$(key 2)"; fi ;; esac; }
	# shellcheck disable=SC2317,SC2329
	sysctl() { echo 0; }
	# shellcheck disable=SC2317,SC2329
	ufw() { :; }
	# shellcheck disable=SC2317,SC2329
	need_setup() { :; }
	# shellcheck disable=SC2317,SC2329
	command() { :; }
	phones_do add "$(key 1)" >/dev/null
	check "phones: another port and network when they are taken" "51821 10.77.66" "$(phones_note port) $(phones_note net)"
	check "phones: passes on after a start too" 1 "$(grep -c 'ExecStartPre=.*ip_forward=1$' "$PHONES_FORWARD")"
	check "phones: the file is only for root" 600 "$(stat -c %a "$PHONES_CONF")"
	phones_do add "$(key 2)" >/dev/null
	phones_do add "$(key 2)" >/dev/null
	check "phones: each once, with its address" "peer $(key 1) 10.77.66.2 0 peer $(key 2) 10.77.66.3 1700000000" "$(phones_list | paste -sd' ')"
	phones_do remove "$(key 1)" >/dev/null
	check "phones: one removed, the other stays" "peer $(key 2) 10.77.66.3 1700000000" "$(phones_list)"
	check "phones: the settings above them stay" 1 "$(grep -c '^PrivateKey = private$' "$PHONES_CONF")"
	phones_do add "$(key 3)" >/dev/null
	check "phones: a free address is used again" "10.77.66.2" "$(phones_list | awk -v k="$(key 3)" '$2 == k { print $3 }')"
	loaded="$(key 2)"
	phones_do look "" >/dev/null
	check "phones: what a failed try left is gone, the good one stays" "$(key 2)" "$(phones_list | cut -d' ' -f2 | paste -sd' ')"
	fake="$ROOT/fake-phones"
	echo 'exit 11' >"$fake"
	echo "0123456789abcdef add $(key 4)" >"$PHONES_REQUEST"
	HELPER_SELF="$fake" phones
	check "phones: the answer names the request and the reason" "asked 0123456789abcdef outcome failed kernel server public endpoint 203.0.113.7:51821" "$(head -n4 "$PHONES_STATE" | paste -sd' ')"
	check "phones: the request is gone" no "$(yes_no test -e "$PHONES_REQUEST")"
	for bad in "0123456789abcdef add \$(id)" "0123456789abcdef add $(key 5) x" "0123456789abcdef off" "x look"; do
		echo "echo touched >'$ROOT/touched'" >"$fake"
		echo "$bad" >"$PHONES_REQUEST"
		HELPER_SELF="$fake" phones
	done
	check "phones: nothing else is taken" no "$(yes_no test -e "$ROOT/touched")"
	public=10.0.0.4 VC2_HOST=localhost
	check "phones: behind a router the name of the server" localhost "$(phones_address)"
	phones_do remove "$(key 2)" >/dev/null
	check "phones: off with the last one" no "$(yes_no test -e "$PHONES_CONF")"
	check "phones: and nothing of it is left" no "$(yes_no test -e "$(dirname "$PHONES_FORWARD")")"
	loaded=""
	phones_do add "$(key 4)" >/dev/null
	phones_do tidy "" >/dev/null
	check "phones: nothing but a failed try, off again" no "$(yes_no test -e "$PHONES_CONF")"
	exit "$failures"
)
failures=$?

# --- fail2ban --------------------------------------------------------------
setup_fail2ban >/dev/null
check "fail2ban reads the log of the program" "logpath  = /home/me/.local/state/videocatcher-v2/videocatcher-v2.log" "$(grep ^logpath "$F2B_JAIL")"
if command -v fail2ban-regex >/dev/null; then
	now="$(date -u +%Y-%m-%dT%H:%M:%S)"
	printf 'time=%s.123Z level=WARN msg="sign-in refused client=203.0.113.9"\ntime=%s.123Z level=INFO msg="signed in" client=203.0.113.9\ntime=%s.5Z level=WARN msg="sign-in refused client=2001:db8::1"\n' "$now" "$now" "$now" >"$ROOT/log"
	check "fail2ban counts wrong passwords only" 2 "$(fail2ban-regex "$ROOT/log" "$F2B_FILTER" 2>/dev/null | sed -n 's/^Failregex: \([0-9]*\) total/\1/p')"
fi

if ((failures)); then
	printf '\n%d checks failed\n' "$failures"
	exit 1
fi
printf '\nall good\n'
