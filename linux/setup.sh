#!/usr/bin/env bash
# VideoCatcher-v2 (https://github.com/burnersen/videocatcher-v2)
# Copyright (C) 2026 burnersen
# SPDX-License-Identifier: GPL-3.0-only
#
# Turns an Ubuntu or Debian server into a VideoCatcher-v2 server: the program
# runs as a service and is reached from every device at a host name of your
# own over HTTPS, with a password.
#
#   browser -> https://HOST -> Caddy -> 127.0.0.1:47925 -> videocatcher-v2.service
#
# The program carries this script (package linux, install_other.go), so one
# file sets up a server; downloaded (ARM64: uname -m says aarch64):
#
#   curl -fsSLo videocatcher-v2 https://github.com/burnersen/videocatcher-v2/releases/latest/download/videocatcher-v2-linux-$(uname -m)
#   chmod +x videocatcher-v2 && ./videocatcher-v2 setup
#
#   ./videocatcher-v2 setup             set up, or change and update (keeps every answer)
#   videocatcher-v2 setup update        only the newest program, then a restart
#   videocatcher-v2 setup back          the program of before the last update again
#   videocatcher-v2 setup password      a new password for the page
#   videocatcher-v2 setup status        what runs
#   videocatcher-v2 uninstall           remove the service (videos and settings stay)
#
# It lives beside other programs of the same server, also beside
# CryptBridge-v2 (whose setup this one is modelled on): Caddy tells them
# apart by the host name, each has a site file and a line of its own.

set -Eeuo pipefail
# Tool output is parsed below; it must not depend on the system language.
export LC_ALL=C

# --- Files and folders ---------------------------------------------------
# VC2_TEST_ROOT moves every system path below a test folder; only the tests
# set it. In real use it is empty.
readonly ROOT="${VC2_TEST_ROOT:-}"
readonly CONF_DIR="$ROOT/etc/videocatcher-v2"
readonly SETTINGS_FILE="$CONF_DIR/settings"
readonly PROXY_EXAMPLE_DIR="$CONF_DIR/examples"
readonly BIN_PATH="/usr/local/bin/videocatcher-v2" # as written into units and launchers
readonly BIN="$ROOT$BIN_PATH"
# The key that seals logins and the second step on the disk (seal.go of the
# program): encrypted by systemd, opened for the service alone.
readonly SEAL_NAME="seal"
readonly SEAL_PATH="/etc/videocatcher-v2/$SEAL_NAME.cred" # as written into the unit
readonly SEAL="$ROOT$SEAL_PATH"
readonly UNIT_NAME="videocatcher-v2.service"
readonly UNIT="$ROOT/etc/systemd/system/$UNIT_NAME"
readonly CADDYFILE="$ROOT/etc/caddy/Caddyfile"
readonly CADDY_SITE="$ROOT/etc/caddy/videocatcher-v2.caddy"
readonly CADDY_IMPORT="import /etc/caddy/videocatcher-v2.caddy"
readonly F2B_FILTER="$ROOT/etc/fail2ban/filter.d/videocatcher-v2.conf"
readonly F2B_JAIL="$ROOT/etc/fail2ban/jail.d/videocatcher-v2.conf"
readonly MENU_ENTRY="$ROOT/usr/local/share/applications/videocatcher-v2.desktop"
readonly MENU_ICON="$ROOT/usr/local/share/icons/hicolor/512x512/apps/videocatcher-v2.png"
readonly LOG_FILE="$ROOT/var/log/videocatcher-v2-setup.log"
# The update from the page (install_update_helper): the program asks by
# putting a file into REQUESTS, systemd starts this script as root.
readonly HELPER_PATH="/var/lib/videocatcher-v2" # as written into the units, and known to the program
readonly HELPER_DIR="$ROOT$HELPER_PATH"
readonly HELPER_REQUESTS="$HELPER_DIR/requests"
readonly HELPER_RESULT="$HELPER_DIR/result"
readonly HELPER_UNIT="videocatcher-v2-update"
readonly MARKER="# Managed by VideoCatcher-v2"

# --- The program ---------------------------------------------------------
readonly RELEASES="${VC2_RELEASES:-https://github.com/burnersen/videocatcher-v2/releases}"
RELEASE="$RELEASES/latest/download" # update() names the exact one
# Where Caddy (or nginx, Apache) hands the requests to: only on this
# computer, never reachable from outside.
readonly REMOTE_ADDR="127.0.0.1:47925"
readonly MIN_PASSWORD_LENGTH=10 # the same as the program (minPassword in signin.go)
readonly SUPPORTED_SYSTEMS="ubuntu 24.04, ubuntu 26.04, debian 12, debian 13"

VC2_USER="${VC2_USER:-}"
VC2_HOST="${VC2_HOST:-}"
VC2_WEB="${VC2_WEB:-}"
VC2_FOLDER="${VC2_FOLDER:-}"

# ==========================================================================
# Output and questions
# ==========================================================================

if [[ -t 1 ]]; then
	BOLD=$'\e[1m' GREEN=$'\e[32m' YELLOW=$'\e[33m' RED=$'\e[31m' CYAN=$'\e[36m' RESET=$'\e[0m'
else
	BOLD="" GREEN="" YELLOW="" RED="" CYAN="" RESET=""
fi

step() { printf '\n%s==> %s%s\n' "$BOLD$CYAN" "$*" "$RESET"; }
ok() { printf '%s  ✓ %s%s\n' "$GREEN" "$*" "$RESET"; }
info() { printf '    %s\n' "$*"; }
warn() { printf '%s  ! %s%s\n' "$YELLOW" "$*" "$RESET" >&2; }
die() {
	printf '\n%s  ✗ %s%s\n' "$RED" "$*" "$RESET" >&2
	exit 1
}

trap 'die "Unexpected error in line $LINENO (command: $BASH_COMMAND). Run the setup again: every step can be repeated safely."' ERR

# All questions read from the terminal, so that a pipe in front does not matter.
TTY="${VC2_TTY:-/dev/tty}"

# ask VAR "Question" "default"
ask() {
	local __var="$1" prompt="$2" default="${3:-}" answer
	if [[ -n "$default" ]]; then
		read -r -p "    $prompt [$default]: " answer <"$TTY"
		answer="${answer:-$default}"
	else
		read -r -p "    $prompt: " answer <"$TTY"
	fi
	printf -v "$__var" '%s' "$answer"
}

# ask_secret VAR "Question": the input is not shown
ask_secret() {
	local __var="$1" prompt="$2" answer
	read -r -s -p "    $prompt: " answer <"$TTY"
	printf '\n' >&2
	printf -v "$__var" '%s' "$answer"
}

# confirm "Question" [y|n]: returns 0 for yes
confirm() {
	local prompt="$1" default="${2:-y}" answer hint="[Y/n]"
	[[ "$default" == "n" ]] && hint="[y/N]"
	read -r -p "    $prompt $hint: " answer <"$TTY"
	answer="${answer:-$default}"
	[[ "$answer" =~ ^[YyJj] ]]
}

# run_logged "description" command...: keeps long tool output out of sight
run_logged() {
	local description="$1"
	shift
	info "$description …"
	if ! "$@" >>"$LOG_FILE" 2>&1; then
		die "$description failed. Details: $LOG_FILE"
	fi
}

# Phones over WireGuard, asked for on the page.
# shellcheck source=wireguard.sh
. "$(dirname "${BASH_SOURCE[0]}")/wireguard.sh"

# ==========================================================================
# Basics: root, system, settings, user
# ==========================================================================

require_root() {
	[[ $EUID -eq 0 || -n "$ROOT" ]] || die "Please run:  ./videocatcher-v2 setup"
}

check_system() {
	[[ -r "$ROOT/etc/os-release" ]] || die "Cannot identify this system (/etc/os-release missing)."
	local ID="" VERSION_ID=""
	# shellcheck disable=SC1091
	. "$ROOT/etc/os-release"
	local system="${ID:-?} ${VERSION_ID:-?}"
	if [[ ", $SUPPORTED_SYSTEMS," != *", $system,"* ]]; then
		warn "This system ($system) has not been tested. Tested: $SUPPORTED_SYSTEMS."
		confirm "Continue anyway?" n || exit 1
	fi
	command -v systemctl >/dev/null || die "systemd is required."
	case "$(uname -m)" in
	x86_64) ARCH="x86_64" ;;
	aarch64) ARCH="aarch64" ;;
	*) die "Unsupported processor: $(uname -m) (x86_64 and aarch64 are supported)" ;;
	esac
	ok "System: $system ($ARCH)"
}

# load_settings: the answers of the last run; an answer given in the
# environment goes first.
load_settings() {
	[[ -r "$SETTINGS_FILE" ]] || return 0
	local user="$VC2_USER" host="$VC2_HOST" web="$VC2_WEB" folder="$VC2_FOLDER"
	# shellcheck disable=SC1090
	. "$SETTINGS_FILE"
	VC2_USER="${user:-$VC2_USER}" VC2_HOST="${host:-$VC2_HOST}" VC2_WEB="${web:-$VC2_WEB}" VC2_FOLDER="${folder:-$VC2_FOLDER}"
}

save_settings() {
	install -d -m 0755 "$CONF_DIR"
	{
		echo "$MARKER: the answers of the last setup run (no secrets here)"
		local name
		for name in VC2_USER VC2_HOST VC2_WEB VC2_FOLDER; do
			printf '%s=%q\n' "$name" "${!name}"
		done
	} >"$SETTINGS_FILE"
	chmod 0644 "$SETTINGS_FILE"
}

choose_user() {
	step "User"
	info "The program runs as a normal user of this server. Take the one you use on its desktop, if it has"
	info "one: the program can then use the logins of that user's Firefox for sites you are signed in to."
	local default="${VC2_USER:-${SUDO_USER:-}}"
	while true; do
		ask VC2_USER "Linux user the program runs as" "$default"
		if [[ "$VC2_USER" == "root" ]]; then
			warn "Not as root, please: name your normal user (or make one with: adduser NAME)."
			continue
		fi
		if [[ ! "$VC2_USER" =~ ^[a-z_][a-z0-9_.-]*$ ]]; then
			warn "Please type the user's name."
			continue
		fi
		id "$VC2_USER" >/dev/null 2>&1 && break
		warn "User '$VC2_USER' does not exist."
	done
	load_user
	ok "The program runs as $VC2_USER"
}

load_user() {
	VC2_GROUP="$(id -gn "$VC2_USER")"
	VC2_HOME="$(getent passwd "$VC2_USER" | cut -d: -f6)"
	[[ -n "$VC2_HOME" && -d "$ROOT$VC2_HOME" ]] || die "The home folder of $VC2_USER is missing."
	# As the program finds them for this user (paths.go).
	USER_LOG="$ROOT$VC2_HOME/.local/state/videocatcher-v2/videocatcher-v2.log"
	USER_PASSWORD="$ROOT$VC2_HOME/.local/state/videocatcher-v2/signin.json"
	USER_AUTOSTART="$ROOT$VC2_HOME/.config/autostart/videocatcher-v2.desktop"
}

# as_user COMMAND...: runs as the user of the program, with that user's home.
as_user() {
	if [[ -n "$ROOT" ]]; then
		"$@"
	else
		runuser -u "$VC2_USER" -- env -u XDG_CONFIG_HOME -u XDG_DATA_HOME -u XDG_STATE_HOME HOME="$VC2_HOME" "$@"
	fi
}

choose_folder() {
	step "Folder for the videos"
	info "Finished videos go there and stay until you delete them. The page of other devices reaches only this"
	info "folder and what is below it."
	while true; do
		ask VC2_FOLDER "Folder" "${VC2_FOLDER:-$VC2_HOME/VideoCatcher-v2}"
		VC2_FOLDER="${VC2_FOLDER%/}"
		if [[ ! "$VC2_FOLDER" =~ ^/[^/] || "$VC2_FOLDER/" == */../* ]]; then
			warn "Please type a full path, such as $VC2_HOME/Videos."
			VC2_FOLDER=""
			continue
		fi
		as_user mkdir -p -- "$ROOT$VC2_FOLDER" 2>/dev/null && as_user test -w "$ROOT$VC2_FOLDER" && break
		warn "$VC2_USER cannot write into $VC2_FOLDER. Take another folder, or give it to $VC2_USER first (chown)."
		VC2_FOLDER=""
	done
	ok "Videos go to $VC2_FOLDER"
}

# ==========================================================================
# Host name and ports 80 and 443
# ==========================================================================

public_ipv4() {
	ip -4 route get 1.1.1.1 2>/dev/null | awk '{for (i = 1; i < NF; i++) if ($i == "src") print $(i + 1)}'
}

# public_dns_ipv4 HOST: the IPv4 addresses of HOST in the PUBLIC DNS, which
# is what Let's Encrypt sees (the server's own /etc/hosts maps its name to
# 127.0.1.1, and the provider's resolver may fail).
public_dns_ipv4() {
	curl -fsS --max-time 10 -H 'accept: application/dns-json' \
		"https://1.1.1.1/dns-query?name=$1&type=A" 2>/dev/null |
		grep -o '"type":1,"TTL":[0-9]*,"data":"[0-9.]*"' | sed 's/.*"data":"//; s/"$//'
}

# valid_host NAME: a host name such as videos.example.org (no IP address,
# no scheme, no port).
valid_host() {
	[[ "$1" =~ ^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$ ]]
}

# host_is_taken: another site of Caddy has this name.
host_is_taken() {
	[[ -d "$ROOT/etc/caddy" ]] || return 1
	local files
	files="$(grep -rlsE "^([^#]*[[:space:],/])?${VC2_HOST//./\\.}(:[0-9]+)?([[:space:],{]|$)" "$ROOT/etc/caddy" --exclude='*.before-*' --exclude='*.bak' |
		grep -vxF "$CADDY_SITE" || true)"
	[[ -n "$files" ]]
}

choose_host() {
	step "Host name of this server"
	info "Your devices reach the page at a name of your own, over HTTPS; the certificate comes free from"
	info "Let's Encrypt. The name must point to this server (an A record of your domain), and nothing else may"
	info "use it: CryptBridge-v2 on the same server keeps its own."
	local mine resolved
	mine="$(public_ipv4 || true)"
	while true; do
		# No suggestion on the first run: every server has its own name.
		ask VC2_HOST "Host name (for example videos.example.org)" "$VC2_HOST"
		VC2_HOST="${VC2_HOST,,}"
		VC2_HOST="${VC2_HOST#https://}"
		VC2_HOST="${VC2_HOST%/}"
		if ! valid_host "$VC2_HOST"; then
			warn "Please type only the name, such as videos.example.org (no IP address, no https://, no port)."
		elif host_is_taken; then
			warn "Caddy answers at $VC2_HOST for another program already. Every program needs a name of its own."
		else
			break
		fi
	done
	resolved="$(public_dns_ipv4 "$VC2_HOST" || true)"
	if [[ -z "$resolved" ]]; then
		info "Could not look up $VC2_HOST in the public DNS; the HTTPS check at the end shows whether it works."
	elif [[ -n "$mine" && $'\n'"$resolved"$'\n' != *$'\n'"$mine"$'\n'* ]]; then
		warn "$VC2_HOST points to $(tr '\n' ' ' <<<"$resolved")but this server is $mine."
		warn "The certificate fails until the name points to this server (behind a router: forward 80 and 443)."
		confirm "Continue anyway?" n || exit 1
	else
		ok "$VC2_HOST points to this server ($mine)"
	fi
}

# web_port_users: who (other than Caddy) listens on 80 or 443: "program unit ports".
# Nobody, when Caddy answers on 443 already: then the other one has an address
# of its own and is not in the way.
web_port_users() {
	command -v ss >/dev/null || return 0
	ss -Htlnp '( sport = :80 or sport = :443 )' 2>/dev/null |
		while read -r _ _ _ local_address _ process; do
			local port="${local_address##*:}" pid program unit
			for pid in $(grep -o 'pid=[0-9]*' <<<"$process" | cut -d= -f2 || true); do
				program="$(ps -o comm= -p "$pid" 2>/dev/null || true)"
				unit="$(ps -o unit= -p "$pid" 2>/dev/null || true)"
				printf '%s %s %s\n' "$port" "${program:--}" "${unit:--}"
			done
		done |
		awk '$2 == "caddy" { if ($1 == 443) there = 1; next } { line[++n] = $0 } END { if (!there) for (i = 1; i <= n; i++) print line[i] }' |
		sort -u | sort -n |
		# "if", not "?:": mawk creates ports[key] before it looks at the right side.
		awk '{ key = $2 " " $3; if (key in ports) ports[key] = ports[key] " and " $1; else ports[key] = $1 }
			END { for (key in ports) print key, ports[key] }'
}

web_server_kind() {
	case "$1 $2" in
	nginx*) echo nginx ;;
	apache2* | httpd*) echo apache ;;
	esac
}

choose_web() {
	step "Ports 80 and 443 (HTTPS)"
	local users program unit ports kind=""
	users="$(web_port_users)"
	if [[ -z "$users" ]]; then
		VC2_WEB="caddy"
		ok "Caddy answers there and fetches the certificate"
		return
	fi
	while read -r program unit ports; do
		info "Port $ports: $program"
		if [[ -z "$kind" ]]; then kind="$(web_server_kind "$program" "$unit")"; fi
	done <<<"$users"
	if [[ -n "$kind" ]]; then
		VC2_WEB="$kind"
		ok "Your $kind keeps the ports and its websites; you add one site for $VC2_HOST to it (shown below)"
		return
	fi
	VC2_WEB="none"
	warn "That is no web server the setup knows. Free the ports and run the setup again; until then the"
	warn "page opens only on this server itself."
}

# ==========================================================================
# Packages, program, settings, service
# ==========================================================================

apt_update() {
	info "Updating package lists …"
	# A broken source unrelated to VideoCatcher-v2 must not stop the setup;
	# only a package that cannot be installed does.
	apt-get update >>"$LOG_FILE" 2>&1 || warn "Some package sources could not be updated; continuing."
}

install_packages() {
	step "Packages"
	export DEBIAN_FRONTEND=noninteractive
	apt_update
	local package status packages="ca-certificates curl ufw fail2ban"
	[[ "$VC2_WEB" == caddy ]] && packages+=" caddy"
	for package in $packages; do
		status="$(dpkg-query -W -f='${Status}' "$package" 2>/dev/null || true)"
		[[ "$status" == "install ok installed" ]] || run_logged "Installing $package" apt-get install -y "$package"
	done
	ok "Packages ready"
}

install_program() {
	step "The program"
	local tmp name want got
	tmp="$(mktemp -d)"
	name="videocatcher-v2-linux-$ARCH"
	if [[ -n "${VC2_BINARY:-}" ]]; then
		cp -- "$VC2_BINARY" "$tmp/$name"
	else
		curl -fsSL --retry 3 -o "$tmp/$name" "$RELEASE/$name" || die "Could not download $RELEASE/$name"
		curl -fsSL --retry 3 -o "$tmp/SHA256SUMS.txt" "$RELEASE/SHA256SUMS.txt" || die "Could not download the checksums of the release"
		want="$(awk -v n="$name" '$2 == n || $2 == "*" n { print $1 }' "$tmp/SHA256SUMS.txt")"
		got="$(sha256sum "$tmp/$name" | awk '{print $1}')"
		[[ -n "$want" && "$want" == "$got" ]] || die "The download does not match the checksum of the release. Nothing was changed."
	fi
	chmod 0755 "$tmp/$name"
	"$tmp/$name" -version >/dev/null 2>&1 || die "The program does not start on this server."
	local old=""
	[[ -x "$BIN" ]] && old="$("$BIN" -version 2>/dev/null || true)"
	# The program of before stays for "back" (not when it is the same file again).
	if [[ -f "$BIN" ]] && ! cmp -s "$tmp/$name" "$BIN"; then
		cp -p "$BIN" "$BIN.bak"
	fi
	install -D -m 0755 "$tmp/$name" "$BIN"
	rm -rf "$tmp"
	local new
	new="$("$BIN" -version)"
	if [[ -n "$old" && "$old" != "$new" ]]; then
		ok "$old → $new"
	else
		ok "$new"
	fi
}

# choose_password: asked for only when there is none yet.
choose_password() {
	if [[ -f "$USER_PASSWORD" ]]; then
		ok "Password of the page kept (a new one: videocatcher-v2 setup password)"
		return
	fi
	new_password
}

new_password() {
	step "Password of the page"
	info "Every device asks for it once. At least $MIN_PASSWORD_LENGTH characters; a few words in a row are good."
	local one two
	while true; do
		ask_secret one "Password"
		if ((${#one} < MIN_PASSWORD_LENGTH)); then
			warn "At least $MIN_PASSWORD_LENGTH characters, please."
			continue
		fi
		ask_secret two "The same again"
		[[ "$one" == "$two" ]] && break
		warn "The two were not the same."
	done
	# A second step (the code from an app) stays, unless its phone is gone.
	local more=()
	if grep -q '"secret":"' "$USER_PASSWORD" 2>/dev/null; then
		info "Signing in also asks for a code from your authenticator app."
		confirm "Do you still have that app or a spare code?" y || more=(--second-off)
	fi
	# Through a pipe: never in the list of processes.
	printf '%s\n' "$one" | as_user "$BIN" password --password-stdin "${more[@]}" >>"$LOG_FILE" 2>&1 || die "The password could not be kept. Details: $LOG_FILE"
	one="" two=""
	ok "Password kept (as a hash, not the words)"
	local name
	name="$(sed -n 's/.*"user":"\([^"\\]*\)".*/\1/p' "$USER_PASSWORD" 2>/dev/null || true)"
	if [[ -n "$name" ]]; then info "User name of the page: $name"; fi
}

# write_settings_of_program: the program changes its own settings file; the
# user's other lines and comments stay.
write_settings_of_program() {
	as_user "$BIN" set serverAddress="$REMOTE_ADDR" serverHosts="$VC2_HOST" \
		downloadFolder="$VC2_FOLDER" serverFolder="$VC2_FOLDER" >>"$LOG_FILE" 2>&1 || die "The settings could not be written. Details: $LOG_FILE"
	# The service starts by itself: not a second time with the desktop.
	rm -f "$USER_AUTOSTART"
	as_user mkdir -p "$(dirname "$USER_LOG")"
	as_user touch "$USER_LOG"
}

# make_seal: the key is made once and stays, also when the program is removed
# (uninstall): without it nobody can open the kept logins and the second step.
# With the key of this server (/var/lib/systemd/credential.secret, only for
# root), not with a TPM: that would refuse after a change of the firmware, and
# then the service would not start.
make_seal() {
	if [[ -s "$SEAL" ]]; then
		systemd-creds decrypt --name="$SEAL_NAME" "$SEAL" - >/dev/null 2>>"$LOG_FILE" && return 0
		# Made on another server: systemd would not start the service with it.
		warn "The key of the kept logins is of another server. A new one is made; add the logins again,"
		warn "and sign in with a spare code if the second step is on. The old key: $SEAL.bak"
		mv -f "$SEAL" "$SEAL.bak"
	fi
	install -d -m 0755 "$CONF_DIR"
	if ! head -c 32 /dev/urandom | base64 | systemd-creds encrypt --with-key=host --name="$SEAL_NAME" - "$SEAL.new" >>"$LOG_FILE" 2>&1; then
		rm -f "$SEAL.new"
		warn "systemd-creds could not make a key: the program keeps one itself, in a file only $VC2_USER can read."
		return 1
	fi
	chmod 0600 "$SEAL.new"
	mv -f "$SEAL.new" "$SEAL"
	ok "Logins and the second step are kept encrypted"
}

write_unit() {
	step "Service"
	local credential="# no key of systemd (systemd-creds failed)"
	if make_seal; then credential="LoadCredentialEncrypted=$SEAL_NAME:$SEAL_PATH"; fi
	cat >"$UNIT" <<EOF
$MARKER
# The program of $VC2_USER, started at boot and again after any end.
[Unit]
Description=VideoCatcher-v2 (download manager for videos)
Wants=network-online.target
After=network-online.target

[Service]
Type=simple
User=$VC2_USER
Group=$VC2_GROUP
ExecStart=$BIN_PATH --service
Restart=always
RestartSec=5
# The program ends its downloads itself (they go on after the start).
KillMode=mixed
TimeoutStopSec=60
NoNewPrivileges=true
$credential
# A folder in memory only (/run): logins yt-dlp has to read as a file never
# reach the disk (ramdir.go).
RuntimeDirectory=${UNIT_NAME%.service}
RuntimeDirectoryMode=0700
# Making films must not slow down what else the server does.
Nice=5
CPUWeight=50

[Install]
WantedBy=multi-user.target
EOF
	[[ -n "$ROOT" ]] && return
	# A program the user started by hand holds the place of the service.
	if ! systemctl is-active --quiet "$UNIT_NAME" && as_user "$BIN" status >>"$LOG_FILE" 2>&1; then
		die "The program of $VC2_USER runs already, started by hand. End it (Settings > Quit on its page) and run the setup again."
	fi
	systemctl daemon-reload
	systemctl enable "$UNIT_NAME" >>"$LOG_FILE" 2>&1
	restart_program
}

restart_program() {
	[[ -n "$ROOT" ]] && return
	systemctl restart "$UNIT_NAME" >>"$LOG_FILE" 2>&1 || die "The service did not start. See: journalctl -u $UNIT_NAME"
	local i
	for i in $(seq 1 30); do
		if as_user "$BIN" status >>"$LOG_FILE" 2>&1; then
			ok "Runs as $UNIT_NAME and starts with the server"
			return
		fi
		sleep 1
	done
	die "The program does not answer after $i seconds. See: journalctl -u $UNIT_NAME  and  $USER_LOG"
}

has_desktop() {
	compgen -G "$ROOT/usr/share/xsessions/*.desktop" >/dev/null ||
		compgen -G "$ROOT/usr/share/wayland-sessions/*.desktop" >/dev/null
}

# setup_desktop: an entry in the start menu that opens the page. It is a
# second start of the program, which only opens the page of the service.
setup_desktop() {
	has_desktop || return 0
	install -d -m 0755 "$(dirname "$MENU_ENTRY")" "$(dirname "$MENU_ICON")"
	"$BIN" icon >"$MENU_ICON" || die "The icon could not be written."
	cat >"$MENU_ENTRY" <<EOF
[Desktop Entry]
Version=1.0
Type=Application
Name=VideoCatcher-v2
Comment=Catch videos from almost any site
Comment[de]=Videos von fast jeder Seite laden
Exec=$BIN_PATH
Icon=videocatcher-v2
Terminal=false
Categories=AudioVideo;Network;
EOF
	chmod 0644 "$MENU_ENTRY" "$MENU_ICON"
	ok "In the start menu of the desktop: VideoCatcher-v2 (for $VC2_USER)"
}

# ==========================================================================
# Caddy, nginx, Apache
# ==========================================================================

# put_import FILE: the line for our site at the top of the Caddyfile, and
# nowhere else in it: what is there stays as it is. At the top, because the
# setup of CryptBridge-v2 writes a Caddyfile anew that begins with ITS mark;
# with our line in front it only looks that its own line is there. Only a
# block of global options has to be the first in a Caddyfile: then our line
# goes to the end.
put_import() {
	local file="$1" new
	new="$(mktemp)"
	{ grep -vxF -e "$MARKER" -e "$CADDY_IMPORT" "$file" || true; } >"$new"
	if awk '/^[[:space:]]*(#|$)/ { next } { found = /^[[:space:]]*\{/; exit } END { exit !found }' "$new"; then
		[[ -z "$(tail -c1 "$new")" ]] || echo >>"$new" # its last line without a line break
		printf '%s\n%s\n' "$MARKER" "$CADDY_IMPORT" >>"$new"
		cat "$new" >"$file"
	else
		{
			printf '%s\n%s\n' "$MARKER" "$CADDY_IMPORT"
			cat "$new"
		} >"$file"
	fi
	rm -f "$new"
}

write_caddy() {
	step "Caddy (HTTPS)"
	install -d -m 0755 "$(dirname "$CADDYFILE")"
	[[ -f "$CADDYFILE" ]] || : >"$CADDYFILE"
	[[ -e "$CADDYFILE.before-videocatcher-v2" ]] || cp -p "$CADDYFILE" "$CADDYFILE.before-videocatcher-v2"
	local before
	before="$(mktemp -d)"
	cp "$CADDYFILE" "$before/Caddyfile"
	[[ ! -f "$CADDY_SITE" ]] || cp "$CADDY_SITE" "$before/site"
	cat >"$CADDY_SITE" <<EOF
$MARKER
$VC2_HOST {
	reverse_proxy $REMOTE_ADDR {
		# Films go out as they come.
		flush_interval -1
	}
	# No HTTP/3: the firewall opens 443 for TCP only, and Safari, told that
	# HTTP/3 is there, keeps trying it for every piece of a film.
	header Alt-Svc clear
}
EOF
	put_import "$CADDYFILE"
	if [[ -z "$ROOT" ]] && ! caddy validate --config "$CADDYFILE" --adapter caddyfile >>"$LOG_FILE" 2>&1; then
		# What else Caddy serves must go on: everything back as it was.
		cat "$before/Caddyfile" >"$CADDYFILE"
		if [[ -f "$before/site" ]]; then cat "$before/site" >"$CADDY_SITE"; else rm -f "$CADDY_SITE"; fi
		die "Caddy does not accept the configuration; it was put back as it was. Details: $LOG_FILE"
	fi
	rm -rf "$before"
	[[ -n "$ROOT" ]] && return
	systemctl enable caddy >>"$LOG_FILE" 2>&1
	systemctl reload-or-restart caddy >>"$LOG_FILE" 2>&1 || die "Caddy did not start. See: journalctl -u caddy"
	ok "https://$VC2_HOST → the program"
}

# remove_caddy: our site and our line go, the rest stays as it is.
remove_caddy() {
	[[ -f "$CADDY_SITE" ]] || return 0
	if [[ -f "$CADDYFILE" ]]; then
		local new
		new="$(mktemp)"
		{ grep -vxF -e "$MARKER" -e "$CADDY_IMPORT" "$CADDYFILE" || true; } >"$new"
		cat "$new" >"$CADDYFILE"
		rm -f "$new"
	fi
	rm -f "$CADDY_SITE"
	[[ -n "$ROOT" ]] || systemctl reload caddy >>"$LOG_FILE" 2>&1 || true
}

# write_proxy_example KIND: the site for nginx or Apache, to add by hand.
write_proxy_example() {
	local kind="$1" file
	install -d -m 0755 "$PROXY_EXAMPLE_DIR"
	step "$kind (HTTPS)"
	if [[ "$kind" == nginx ]]; then
		file="$PROXY_EXAMPLE_DIR/nginx-$VC2_HOST.conf"
		cat >"$file" <<EOF
$MARKER: a site for nginx. Copy it to /etc/nginx/sites-available/, link it
# into sites-enabled, then: sudo certbot --nginx -d $VC2_HOST
server {
    listen 80;
    server_name $VC2_HOST;
    client_max_body_size 0;
    location / {
        proxy_pass http://$REMOTE_ADDR;
        proxy_http_version 1.1;
        proxy_set_header Host \$host;
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_set_header Upgrade \$http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_buffering off;
        proxy_request_buffering off;
        proxy_read_timeout 1h;
    }
}
EOF
		info "nginx keeps its websites. Add this site and get its certificate:"
		info "  sudo cp $file /etc/nginx/sites-available/videocatcher-v2"
		info "  sudo ln -s /etc/nginx/sites-available/videocatcher-v2 /etc/nginx/sites-enabled/"
		info "  sudo nginx -t && sudo systemctl reload nginx"
		info "  sudo apt install certbot python3-certbot-nginx && sudo certbot --nginx -d $VC2_HOST"
	else
		file="$PROXY_EXAMPLE_DIR/apache-$VC2_HOST.conf"
		cat >"$file" <<EOF
$MARKER: a site for Apache. Copy it to /etc/apache2/sites-available/, then:
# sudo a2enmod proxy proxy_http headers && sudo a2ensite videocatcher-v2
# sudo certbot --apache -d $VC2_HOST
<VirtualHost *:80>
    ServerName $VC2_HOST
    ProxyPreserveHost On
    ProxyPass / http://$REMOTE_ADDR/ upgrade=websocket flushpackets=on timeout=3600
    ProxyPassReverse / http://$REMOTE_ADDR/
    RequestHeader set X-Forwarded-Proto expr=%{REQUEST_SCHEME}
</VirtualHost>
EOF
		info "Apache keeps its websites. Add this site and get its certificate:"
		info "  sudo cp $file /etc/apache2/sites-available/videocatcher-v2.conf"
		info "  sudo a2enmod proxy proxy_http headers && sudo a2ensite videocatcher-v2"
		info "  sudo systemctl reload apache2"
		info "  sudo apt install certbot python3-certbot-apache && sudo certbot --apache -d $VC2_HOST"
	fi
	info "Only once certbot made it HTTPS does the page open (the password never goes without HTTPS)."
	ok "Example: $file"
}

# ==========================================================================
# Firewall and fail2ban
# ==========================================================================

# admin_ports: SSH and remote desktop ports, which must stay open.
admin_ports() {
	local ports=() line
	[[ -n "${VC2_SSH_PORT:-}" ]] && ports+=("$VC2_SSH_PORT")
	# SSH by socket activation (Ubuntu 22.10 and later).
	while read -r line; do
		[[ "$line" =~ :([0-9]+)\ \(Stream\) ]] && ports+=("${BASH_REMATCH[1]}")
	done < <(systemctl show ssh.socket -p Listen --value 2>/dev/null || true)
	while read -r line; do
		[[ "$line" =~ :([0-9]+)[[:space:]].*\"(sshd|xrdp|Xvnc|x11vnc)\" ]] && ports+=("${BASH_REMATCH[1]}")
	done < <(ss -Htlnp 2>/dev/null || true)
	((${#ports[@]})) && printf '%s\n' "${ports[@]}" | sort -un
	return 0
}

setup_firewall() {
	step "Firewall (ufw)"
	local ports port status
	mapfile -t ports < <(admin_ports)
	if [[ "$VC2_WEB" != none ]]; then
		# Allowed first: ufw keeps rules while it is off and applies them
		# once it is switched on, also later by hand.
		ufw allow 80/tcp comment "VideoCatcher-v2 HTTPS certificate" >>"$LOG_FILE"
		ufw allow 443/tcp comment "VideoCatcher-v2 HTTPS" >>"$LOG_FILE"
		info "Open: 80 and 443 (HTTPS). The program itself is reachable only through them."
	fi
	status="$(ufw status 2>/dev/null | head -n1 || true)"
	if [[ "$status" == *"active"* && "$status" != *"inactive"* ]]; then
		ok "Firewall active"
		return
	fi
	if ((${#ports[@]} == 0)); then
		warn "No SSH or remote desktop port found. Switching on the firewall could lock you out."
		confirm "Leave the firewall off (recommended in this case)?" y && return
	else
		info "ufw is off. Before switching it on, these ports for your own access stay open:"
		for port in "${ports[@]}"; do info "  $port/tcp"; done
		confirm "Switch on the firewall with these rules?" y || {
			warn "Firewall left off."
			return
		}
	fi
	for port in "${ports[@]}"; do ufw allow "$port/tcp" comment "admin access (VideoCatcher-v2 setup)" >>"$LOG_FILE"; done
	ufw --force enable >>"$LOG_FILE"
	ok "Firewall active"
}

# Up to beta 25 fail2ban shut an address out after 8 wrong passwords, and with
# it everybody behind that router who knew the right one. The program slows
# wrong tries down itself (gate.go). fail2ban stays for SSH.
drop_fail2ban_rule() {
	[[ -e "$F2B_JAIL" || -e "$F2B_FILTER" ]] || return 0
	rm -f "$F2B_JAIL" "$F2B_FILTER"
	[[ -n "$ROOT" ]] && return 0
	# The restart takes the jail and its blocks away at once.
	systemctl reload-or-restart fail2ban >>"$LOG_FILE" 2>&1 || warn "fail2ban did not start again. See: journalctl -u fail2ban"
	ok "Wrong passwords at the page no longer block an address; the program slows them down itself"
}

protect_ssh() {
	step "Protection of SSH (fail2ban)"
	drop_fail2ban_rule
	[[ -n "$ROOT" ]] && return
	if systemctl enable --now fail2ban >>"$LOG_FILE" 2>&1 && fail2ban-client status sshd >>"$LOG_FILE" 2>&1; then
		ok "fail2ban watches the SSH sign-in of this server"
	else
		info "fail2ban does not watch SSH here. The page of the program does not need it."
	fi
}

# ==========================================================================
# The end: the HTTPS check and what to do next
# ==========================================================================

check_https() {
	[[ "$VC2_WEB" == caddy ]] || return 0
	step "HTTPS check"
	info "Waiting for the certificate of $VC2_HOST (up to two minutes) …"
	# VC2_HTTPS_TRIES: linux/tests/server.sh has a name that never gets one.
	local i
	for i in $(seq 1 "${VC2_HTTPS_TRIES:-24}"); do
		if curl -sS --max-time 10 -o /dev/null "https://$VC2_HOST/" 2>/dev/null; then
			ok "https://$VC2_HOST/ answers"
			return
		fi
		sleep 5
	done
	warn "https://$VC2_HOST/ does not answer yet. Usual causes:"
	warn "  the name does not point to this server ($(public_ipv4 || echo '?')), or not yet (DNS takes time)"
	warn "  ports 80 and 443 are closed at the provider or the router"
	warn "Caddy tries again by itself. Details: journalctl -u caddy"
}

next_steps() {
	step "Done"
	if [[ "$VC2_WEB" == none ]]; then
		info "The program runs, for now only on this server itself."
	else
		info "Open https://$VC2_HOST/ on your PC or phone and type the password."
		info "On an iPhone: Share > Add to Home Screen makes it an app. The settings on the page have the"
		info "bookmark that sends videos from Safari."
	fi
	info "Videos: $VC2_FOLDER"
	info "Later: videocatcher-v2 setup (change), setup update, setup password, setup status, uninstall."
}

# ==========================================================================
# Commands
# ==========================================================================

setup() {
	install -d -m 0755 "$(dirname "$LOG_FILE")"
	check_system
	load_settings
	choose_user
	choose_folder
	choose_host
	choose_web
	save_settings
	install_packages
	install_program
	choose_password
	write_settings_of_program
	protect_ssh
	install_update_helper
	install_phones_helper
	write_unit
	case "$VC2_WEB" in
	caddy) write_caddy ;;
	nginx | apache) write_proxy_example "$VC2_WEB" ;;
	esac
	setup_firewall
	setup_desktop
	check_https
	next_steps
}

need_setup() {
	load_settings
	[[ -n "$VC2_USER" ]] || die "Not set up yet. Run:  ./videocatcher-v2 setup"
	load_user
}

update() {
	need_setup
	check_system
	# The program knows which release is newer, also from one beta to the next.
	if [[ -z "${VC2_BINARY:-}" ]]; then
		local tag
		tag="$("$BIN" newest 2>>"$LOG_FILE")" || die "Could not ask GitHub for the newest version. Nothing was changed."
		if [[ -z "$tag" ]]; then
			ok "$("$BIN" -version) is the newest"
			return 0
		fi
		[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9a-z.]+)?$ ]] || die "The newest version has an odd name. Nothing was changed."
		RELEASE="$RELEASES/download/$tag"
	fi
	install_program
	# The rest is done by the script inside the new program: a new release
	# may bring steps this one does not know.
	[[ -n "$ROOT" ]] || exec env -u VC2_BINARY "$BIN" setup finish-update
	finish_update
}

finish_update() {
	need_setup
	drop_fail2ban_rule
	install_update_helper
	install_phones_helper
	write_unit
	setup_desktop
}

# --------------------------------------------------------------------------
# The update from the page (as in CryptBridge-v2)
#
# The program runs as a normal user and its file belongs to root, so it
# cannot replace itself. It puts an empty file "update" into REQUESTS (the
# one folder there that belongs to its user), a systemd path unit sees it
# and starts this script as root with "helper". Nothing in the file is read,
# so the program can ask for this one thing and nothing else: the newest
# release of this program, checked. The outcome goes into RESULT.

install_update_helper() {
	install -d -m 0755 "$HELPER_DIR"
	install -d -m 0700 "$HELPER_REQUESTS"
	[[ -n "$ROOT" ]] || chown "$VC2_USER:$VC2_GROUP" "$HELPER_REQUESTS"
	cat >"$(dirname "$UNIT")/$HELPER_UNIT.path" <<EOF
$MARKER
# The page of the program asks for an update by putting this file there.
[Unit]
Description=VideoCatcher-v2: update asked for on the page

[Path]
PathExists=$HELPER_PATH/requests/update
Unit=$HELPER_UNIT.service

[Install]
WantedBy=multi-user.target
EOF
	cat >"$(dirname "$UNIT")/$HELPER_UNIT.service" <<EOF
$MARKER
[Unit]
Description=VideoCatcher-v2: update, asked for on the page

[Service]
Type=oneshot
User=root
ExecStart=$BIN_PATH setup helper
EOF
	[[ -n "$ROOT" ]] && return 0
	systemctl daemon-reload
	systemctl enable --now "$HELPER_UNIT.path" >>"$LOG_FILE" 2>&1 || warn "$HELPER_UNIT.path did not start: the update from the page stays off (sudo videocatcher-v2 setup update works)."
}

# helper: started by systemd for the page. The request goes first (the path
# unit would start this again), then the work runs as a command of its own,
# and its outcome is kept for the page: "TIME ok" or "TIME failed REASON".
helper() {
	local out state=ok reason=""
	rm -f "$HELPER_REQUESTS/update"
	if ! out="$(bash "${HELPER_SELF:-$0}" update 2>&1)"; then
		state=failed
		# The line of die, without colours.
		reason="$(printf '%s\n' "$out" | grep '✗' | tail -n1 | sed -e 's/\x1b\[[0-9;]*m//g' -e 's/^[[:space:]]*✗[[:space:]]*//' | cut -c1-300 || true)"
	fi
	printf '%s\n' "$out" >>"$LOG_FILE"
	printf '%s %s %s\n' "$(date +%s)" "$state" "$reason" >"$HELPER_RESULT.new"
	chmod 0644 "$HELPER_RESULT.new"
	mv -f "$HELPER_RESULT.new" "$HELPER_RESULT"
	[[ "$state" == ok ]] || exit 1
}

# back: the program of before the last update again; the one of now is
# kept in its place, so "back" once more undoes it.
back() {
	need_setup
	[[ -f "$BIN.bak" ]] || die "There is no version from before an update."
	local old
	old="$("$BIN.bak" -version 2>/dev/null)" || die "The version from before does not start on this server. Nothing was changed."
	mv -f "$BIN" "$BIN.swap"
	mv -f "$BIN.bak" "$BIN"
	mv -f "$BIN.swap" "$BIN.bak"
	ok "Back to $old"
	restart_program
}

password() {
	need_setup
	new_password
	info "Every device has to sign in again."
}

status() {
	need_setup
	printf '%s\n' "$("$BIN" -version 2>/dev/null || echo 'VideoCatcher-v2: program missing')"
	printf 'Service:   %s\n' "$(systemctl is-active "$UNIT_NAME" 2>/dev/null || true)"
	printf 'User:      %s\n' "$VC2_USER"
	printf 'Videos:    %s\n' "$VC2_FOLDER"
	printf 'Address:   https://%s/ (%s)\n' "$VC2_HOST" "$VC2_WEB"
	if [[ "$VC2_WEB" == caddy ]]; then printf 'Caddy:     %s\n' "$(systemctl is-active caddy 2>/dev/null || true)"; fi
	if [[ -f "$PHONES_CONF" ]]; then printf 'Phones:    %s, WireGuard %s\n' "$(phones_list | wc -l)" "$(systemctl is-active "wg-quick@$PHONES_IF" 2>/dev/null || true)"; fi
	printf 'Log:       %s\n' "$USER_LOG"
}

uninstall() {
	load_settings
	step "Uninstall"
	info "Removes the service, the program and its Caddy site."
	info "Stays: your videos, and settings, logins and log of the program in the home of ${VC2_USER:-its user}"
	info "(~/.config/videocatcher-v2, ~/.local/state/videocatcher-v2), and the key that opens the logins"
	info "($SEAL_PATH). Caddy and other programs run on."
	confirm "Uninstall VideoCatcher-v2?" n || exit 0
	if [[ -z "$ROOT" ]]; then
		systemctl disable --now "$HELPER_UNIT.path" "$PHONES_UNIT.path" >>"$LOG_FILE" 2>&1 || true
		systemctl disable --now "$UNIT_NAME" >>"$LOG_FILE" 2>&1 || true
	fi
	rm -f "$(dirname "$UNIT")/$HELPER_UNIT.path" "$(dirname "$UNIT")/$HELPER_UNIT.service" \
		"$(dirname "$UNIT")/$PHONES_UNIT.path" "$(dirname "$UNIT")/$PHONES_UNIT.service"
	phones_off >>"$LOG_FILE" 2>&1
	rm -rf "$HELPER_DIR"
	rm -f "$UNIT"
	drop_fail2ban_rule
	if [[ -z "$ROOT" ]]; then
		systemctl daemon-reload || true
	fi
	remove_caddy
	if [[ -d "$CONF_DIR" ]]; then
		find "$CONF_DIR" -mindepth 1 -maxdepth 1 ! -name "$SEAL_NAME.cred" -exec rm -rf {} +
		rmdir "$CONF_DIR" 2>/dev/null || true # only when there was no key
	fi
	rm -f "$BIN" "$BIN.bak" "$MENU_ENTRY" "$MENU_ICON"
	ok "VideoCatcher-v2 removed"
	info "The ports 80 and 443 stay open in the firewall: other programs may need them."
}

usage() {
	sed -n -e '/^#   videocatcher-v2/p' -e '/^#   \.\/videocatcher-v2 setup/p' "${BASH_SOURCE[0]}" | sed 's/^#//'
}

main() {
	local command="${1:-setup}"
	case "$command" in
	setup | update | helper | back | password | status | uninstall | phones) ;;
	phones-do)
		require_root
		phones_do "${2:-look}" "${3:-}"
		return
		;;
	finish-update) command=finish_update ;;
	-h | --help | help)
		usage
		return
		;;
	*)
		usage >&2
		exit 2
		;;
	esac
	require_root
	"$command"
}

# Sourced by the tests: only the functions.
if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
	main "$@"
fi
