# shellcheck shell=bash
# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# Phones with the internet address of the server, over WireGuard. Part of
# setup.sh, which reads this file from beside itself.
#
# The page (wireguard.go) asks for it, as for an update: the program is a
# normal user and puts the file "wireguard" into REQUESTS, systemd starts
# "videocatcher setup phones" as root. The file is one line,
#
#   ID look | ID add KEY | ID remove KEY
#
# with the public key of a phone. It is read as the user of the program and
# taken only in exactly this form. The key that opens the way (the private
# one) is made by the program, shown on the page and never comes here.
#
# The first phone switches everything on, the last one that goes switches
# everything off again. Nothing of another WireGuard is touched.

readonly PHONES_IF="wg-catcher"
readonly PHONES_CONF="$ROOT/etc/wireguard/$PHONES_IF.conf"
readonly PHONES_REQUEST="$HELPER_REQUESTS/wireguard"
readonly PHONES_STATE="$HELPER_DIR/wireguard" # only public keys: everyone may read it
readonly PHONES_UNIT="videocatcher-wireguard"
readonly PHONES_FORWARD="$ROOT/etc/systemd/system/wg-quick@$PHONES_IF.service.d/videocatcher.conf"
readonly PHONES_MOST=20
# What went wrong, for the page (its words are in i18n.js).
readonly PHONES_NO_PACKAGES=10 PHONES_NO_KERNEL=11 PHONES_NO_PLACE=12 PHONES_TOO_MANY=13

install_phones_helper() {
	cat >"$(dirname "$UNIT")/$PHONES_UNIT.path" <<UNIT_END
$MARKER
# The page of the program asks for WireGuard by putting this file there.
[Unit]
Description=VideoCatcher: WireGuard for phones, asked for on the page

[Path]
PathExists=$HELPER_PATH/requests/wireguard
Unit=$PHONES_UNIT.service

[Install]
WantedBy=multi-user.target
UNIT_END
	cat >"$(dirname "$UNIT")/$PHONES_UNIT.service" <<UNIT_END
$MARKER
[Unit]
Description=VideoCatcher: WireGuard for phones, asked for on the page
# The page asks every few seconds while it waits for a phone.
StartLimitIntervalSec=0

[Service]
Type=oneshot
User=root
ExecStart=$BIN_PATH setup phones
UNIT_END
	[[ -n "$ROOT" ]] && return 0
	systemctl daemon-reload
	systemctl enable --now "$PHONES_UNIT.path" >>"$LOG_FILE" 2>&1 || warn "$PHONES_UNIT.path did not start: phones cannot be connected from the page."
}

# phones: started by systemd for the page. The work runs as a command of its
# own, so any error in it still ends in an answer.
phones() {
	need_setup
	local line="" id="" what="" key="" code=0 outcome=ok
	line="$(as_user timeout 5 head -c 200 -- "$PHONES_REQUEST" 2>/dev/null | head -n1 || true)"
	rm -f "$PHONES_REQUEST"
	if [[ "$line" =~ ^([0-9a-f]{16})\ (look|(add|remove)\ ([A-Za-z0-9+/]{42}[AEIMQUYcgkosw048]=))$ ]]; then
		id="${BASH_REMATCH[1]}" what="${BASH_REMATCH[3]:-look}" key="${BASH_REMATCH[4]}"
	else
		return 0 # not from the program
	fi
	bash "${HELPER_SELF:-$0}" phones-do "$what" "$key" >>"$LOG_FILE" 2>&1 || code=$?
	case "$code" in
	0) ;;
	"$PHONES_NO_PACKAGES") outcome="failed packages" ;;
	"$PHONES_NO_KERNEL") outcome="failed kernel" ;;
	"$PHONES_NO_PLACE") outcome="failed place" ;;
	"$PHONES_TOO_MANY") outcome="failed many" ;;
	*) outcome="failed other" ;;
	esac
	# What a failed try left behind goes at once.
	((code == 0)) || bash "${HELPER_SELF:-$0}" phones-do tidy "" >>"$LOG_FILE" 2>&1 || true
	phones_say "$id" "$outcome"
}

# phones_say writes the answer: what was asked, the outcome and all phones.
phones_say() {
	{
		printf 'asked %s\noutcome %s\n' "$1" "$2"
		if [[ -f "$PHONES_CONF" ]]; then
			printf 'server %s\n' "$(phones_note server)"
			printf 'endpoint %s:%s\n' "$(phones_address)" "$(phones_note port)"
			phones_list
		fi
	} >"$PHONES_STATE.new"
	chmod 0644 "$PHONES_STATE.new"
	mv -f "$PHONES_STATE.new" "$PHONES_STATE"
}

# phones_list: "peer KEY ADDRESS LAST", LAST is when it was connected last
# (seconds since 1970, 0: never since the server started).
phones_list() {
	local key address last
	while read -r key address; do
		last="$(wg show "$PHONES_IF" latest-handshakes 2>/dev/null | awk -v k="$key" '$1 == k { print $2 }' || true)"
		printf 'peer %s %s %s\n' "$key" "$address" "${last:-0}"
	done < <(awk '$1 == "PublicKey" { k = $3 } $1 == "AllowedIPs" { sub("/32", "", $3); print k, $3 }' "$PHONES_CONF")
}

# phones_note NAME: what this script noted at the top of its own file.
phones_note() { awk -v n="$1" '$1 == "#" && $2 == n { print $3; exit }' "$PHONES_CONF"; }

is_private() {
	[[ "$1" =~ ^(0\.|10\.|127\.|169\.254\.|192\.168\.|172\.(1[6-9]|2[0-9]|3[01])\.|100\.(6[4-9]|[7-9][0-9]|1[01][0-9]|12[0-7])\.) ]]
}

# phones_address: where a phone finds the server: its own public IPv4, else
# (behind a router) what its host name says, else the name itself.
phones_address() {
	local ip
	ip="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* src \([0-9.]*\).*/\1/p' | head -n1 || true)"
	if [[ -z "$ip" ]] || is_private "$ip"; then
		ip="$(getent ahostsv4 "$VC_HOST" 2>/dev/null | awk 'NR == 1 { print $1 }' || true)"
	fi
	if [[ -z "$ip" ]] || is_private "$ip"; then ip="$VC_HOST"; fi
	printf '%s\n' "$ip"
}

phones_do() {
	need_setup
	umask 077
	case "$1" in
	look)
		phones_tidy
		[[ ! -f "$PHONES_CONF" ]] || phones_running
		;;
	tidy) phones_tidy ;;
	add)
		[[ -f "$PHONES_CONF" ]] || phones_on
		phones_add "$2"
		;;
	remove)
		[[ -f "$PHONES_CONF" ]] || return 0
		phones_remove "$2"
		;;
	esac
}

phones_fail() {
	warn "$2"
	exit "$1"
}

# phones_running: up, and the server passes things on. Another program that
# went may have switched that off.
phones_running() {
	phones_forward
	[[ -n "$ROOT" ]] && return 0
	systemctl is-active --quiet "wg-quick@$PHONES_IF" || systemctl restart "wg-quick@$PHONES_IF"
	[[ "$(sysctl -n net.ipv4.ip_forward)" == 1 ]] || sysctl -q -w net.ipv4.ip_forward=1
}

# phones_forward: the server passes things on, also after a start of it.
# systemd does it: AppArmor on Ubuntu 26.04 keeps wg-quick from it, silently.
phones_forward() {
	[[ -f "$PHONES_FORWARD" ]] && return 0
	mkdir -p "$(dirname "$PHONES_FORWARD")"
	printf '%s\n[Service]\nExecStartPre=%s -q -w net.ipv4.ip_forward=1\n' "$MARKER" "$(command -v sysctl)" >"$PHONES_FORWARD"
	chmod 0644 "$PHONES_FORWARD"
	[[ -n "$ROOT" ]] || systemctl daemon-reload
}

phones_on() {
	step "WireGuard"
	if ! command -v wg-quick >/dev/null || ! command -v iptables >/dev/null || ! command -v sysctl >/dev/null; then
		export DEBIAN_FRONTEND=noninteractive NEEDRESTART_SUSPEND=1
		apt-get -o DPkg::Lock::Timeout=240 update -qq || true
		apt-get -o DPkg::Lock::Timeout=240 install -y -qq --no-install-recommends wireguard-tools iptables procps ||
			phones_fail "$PHONES_NO_PACKAGES" "The packages for WireGuard could not be installed."
	fi
	local port="" net="" way key try
	for try in {51820..51839}; do
		if [[ -z "$(ss -Hlun "sport = :$try")" ]]; then
			port="$try"
			break
		fi
	done
	local taken
	taken="$(ip -4 route show table all)"
	for try in 10.66.77 10.77.66 10.88.99 172.29.77; do
		if [[ "$taken" != *"$try."* ]]; then
			net="$try"
			break
		fi
	done
	way="$(ip -4 route get 1.1.1.1 2>/dev/null | sed -n 's/.* dev \([^ ]*\).*/\1/p' | head -n1 || true)"
	[[ -n "$port" && -n "$net" && -n "$way" ]] || phones_fail "$PHONES_NO_PLACE" "No free port or network, or no way to the internet over IPv4."
	key="$(wg genkey)"
	install -d -m 0700 "$(dirname "$PHONES_CONF")"
	cat >"$PHONES_CONF" <<CONF_END
$MARKER, from its page: changes by hand are lost
# server $(wg pubkey <<<"$key")
# port $port
# net $net
# forward-before $(sysctl -n net.ipv4.ip_forward)
[Interface]
Address = $net.1/24
ListenPort = $port
PrivateKey = $key
MTU = 1280
PostUp = iptables -w -t nat -A POSTROUTING -s $net.0/24 -o $way -j MASQUERADE
PostUp = iptables -w -I FORWARD -i $PHONES_IF -o $way -j ACCEPT
PostUp = iptables -w -I FORWARD -i $way -o $PHONES_IF -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
PostDown = iptables -w -t nat -D POSTROUTING -s $net.0/24 -o $way -j MASQUERADE
PostDown = iptables -w -D FORWARD -i $PHONES_IF -o $way -j ACCEPT
PostDown = iptables -w -D FORWARD -i $way -o $PHONES_IF -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT
CONF_END
	phones_forward
	if [[ -z "$ROOT" ]] && ! systemctl enable --now "wg-quick@$PHONES_IF"; then
		journalctl -u "wg-quick@$PHONES_IF" --no-pager -n 20 || true
		phones_off
		phones_fail "$PHONES_NO_KERNEL" "WireGuard does not start on this server."
	fi
	# ufw keeps the rule also while it is off.
	if command -v ufw >/dev/null; then ufw allow "$port/udp" comment "VideoCatcher WireGuard"; fi
	ok "WireGuard runs on port $port (UDP)"
}

phones_add() {
	local net number
	grep -qxF "PublicKey = $1" "$PHONES_CONF" && return 0
	(($(grep -c '^\[Peer\]' "$PHONES_CONF" || true) < PHONES_MOST)) || phones_fail "$PHONES_TOO_MANY" "There are $PHONES_MOST phones already."
	net="$(phones_note net)"
	for number in {2..254}; do
		grep -qxF "AllowedIPs = $net.$number/32" "$PHONES_CONF" || break
	done
	phones_tell "$1" allowed-ips "$net.$number/32"
	printf '\n[Peer]\nPublicKey = %s\nAllowedIPs = %s.%s/32\n' "$1" "$net" "$number" >>"$PHONES_CONF"
	ok "A phone may connect: $net.$number"
}

# phones_drop KEY: takes a phone out of the file.
phones_drop() {
	local rest
	rest="$(mktemp)"
	awk -v key="$1" '
		function out() { if (!drop) printf "%s", block; block = ""; drop = 0 }
		/^\[Peer\]/ { out() }
		{ block = block $0 "\n" }
		$1 == "PublicKey" && $3 == key { drop = 1 }
		END { out() }' "$PHONES_CONF" >"$rest"
	cat "$rest" >"$PHONES_CONF"
	rm -f "$rest"
}

phones_remove() {
	phones_drop "$1"
	if grep -q '^\[Peer\]' "$PHONES_CONF"; then
		phones_tell "$1" remove
		ok "The phone is out"
	else
		phones_off
	fi
}

# phones_tidy takes away what a failed try left behind: phones in the file that
# the running WireGuard does not know, and WireGuard itself without a phone.
# While it does not run nothing says which phones are good: they all stay.
phones_tidy() {
	[[ -f "$PHONES_CONF" ]] || return 0
	local known key
	if known="$(wg show "$PHONES_IF" peers 2>/dev/null)"; then
		while read -r key; do
			grep -qxF "$key" <<<"$known" || phones_drop "$key"
		done < <(awk '$1 == "PublicKey" { print $3 }' "$PHONES_CONF")
	fi
	grep -q '^\[Peer\]' "$PHONES_CONF" || phones_off
}

# phones_tell KEY WHAT...: tells the running WireGuard about one phone, without
# cutting off the others. Never through a file (wg syncconf): AppArmor on
# Ubuntu 26.04 lets wg read none outside of /etc/wireguard.
phones_tell() {
	[[ -n "$ROOT" ]] && return 0
	phones_running
	wg set "$PHONES_IF" peer "$@"
}

# phones_off: everything as before; only the packages stay.
phones_off() {
	[[ -f "$PHONES_CONF" ]] || return 0
	if [[ -z "$ROOT" ]]; then
		systemctl disable --now "wg-quick@$PHONES_IF" || true
		systemctl reset-failed "wg-quick@$PHONES_IF" 2>/dev/null || true
		if command -v ufw >/dev/null; then ufw delete allow "$(phones_note port)/udp" || true; fi
		# Another WireGuard or containers may need it by now.
		if [[ "$(phones_note forward-before)" == 0 && -z "$(wg show interfaces)" && ! -e /sys/class/net/docker0 ]]; then
			sysctl -q -w net.ipv4.ip_forward=0 || true
		fi
	fi
	rm -f "$PHONES_CONF" "$PHONES_FORWARD"
	rmdir "$(dirname "$PHONES_FORWARD")" 2>/dev/null || true
	[[ -n "$ROOT" ]] || systemctl daemon-reload
	ok "WireGuard is off, everything is as before"
}
