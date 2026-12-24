#!/usr/bin/env bash
# Package repair of VideoCatcher, CryptBridge-v2 and ShrinkForge
# Copyright (C) 2026 burnersen (https://github.com/burnersen)
# SPDX-License-Identifier: GPL-3.0-only
#
# Keeps the copies of this folder in the three programs level. None of them
# needs another one: what cannot be reached is passed over.
#
#   bash compare.sh          says which copies on GitHub are older or newer;
#                            ends with 1 when this one is behind
#   bash compare.sh --take   takes the newest copy over, whole and checked
#                            against its SHA256SUMS (then run the tests)
#   bash compare.sh --seal   after a change here: raises VERSION and writes
#                            SHA256SUMS
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")"

places=(
  "VideoCatcher repair"
  "cryptbridge-v2 internal/repair"
  "ShrinkForge shrinkforge/repair"
)
base="${REPAIR_COPIES:-https://raw.githubusercontent.com/burnersen}" # another place only for a test

get() { curl -fsSL --retry 2 --max-time 30 "$base/$1/HEAD/$2"; }

# The same sums on every system, however git wrote the line ends.
sums() {
  local f
  for f in *; do
    [ -f "$f" ] && [ "$f" != SHA256SUMS ] && printf '%s  %s\n' "$(tr -d '\r' < "$f" | sha256sum | cut -d' ' -f1)" "$f"
  done | LC_ALL=C sort -k2
}

number() { tr -dc '0-9' <<< "$1"; }

seal() {
  local v; v="$(number "$(cat VERSION)")"
  echo $((v + 1)) > VERSION
  sums > SHA256SUMS
  echo "Version $((v + 1)). Now take it over in the other programs: bash compare.sh --take there, once this is in main."
}

mine="$(number "$(cat VERSION)")"
newest="$mine" from="" at="" behind=0

look() {
  local place repo dir v
  for place in "${places[@]}"; do
    read -r repo dir <<< "$place"
    if ! v="$(get "$repo" "$dir/VERSION" 2> /dev/null)" || [ -z "$(number "$v")" ]; then
      echo "$repo: not reachable or without this package, passed over"
      continue
    fi
    v="$(number "$v")"
    if [ "$v" -gt "$mine" ]; then
      echo "$repo: version $v, newer than this one ($mine)"
      behind=1
      if [ "$v" -gt "$newest" ]; then newest="$v" from="$repo" at="$dir"; fi
    elif [ "$v" -lt "$mine" ]; then
      echo "$repo: version $v, older than this one ($mine)"
    elif [ "$(get "$repo" "$dir/SHA256SUMS" 2> /dev/null | tr -d '\r')" != "$(sums)" ]; then
      echo "$repo: version $v like this one, but not the same: two changes at once, bring them together by hand"
      behind=1
    else
      echo "$repo: version $v, the same"
    fi
  done
}

take() {
  if [ -z "$from" ]; then echo "Nothing newer to take."; return; fi
  local sum name; new="$(mktemp -d)"
  trap 'rm -rf "$new"' EXIT
  get "$from" "$at/SHA256SUMS" | tr -d '\r' > "$new/SHA256SUMS"
  while read -r sum name; do
    [[ "$name" =~ ^[A-Za-z0-9_]+(\.[A-Za-z0-9]+)?$ ]] || { echo "Not a name of this package: $name" >&2; exit 2; }
    get "$from" "$at/$name" | tr -d '\r' > "$new/$name"
    [ "$(sha256sum < "$new/$name" | cut -d' ' -f1)" = "$sum" ] || { echo "$name of $from does not match its list, nothing taken" >&2; exit 2; }
  done < "$new/SHA256SUMS"
  [ -s "$new/repair.go" ] || { echo "The copy of $from is not whole, nothing taken" >&2; exit 2; }
  rm -f -- *
  cp "$new"/* .
  echo "Version $newest taken from $from. Now run the tests."
}

case "${1:-}" in
  "")
    look
    if [ "$behind" = 1 ]; then
      [ -z "${GITHUB_ACTIONS:-}" ] || echo "::warning::The package repair is newer or different in another program: bash compare.sh --take"
      exit 1
    fi
    ;;
  --take) look; take ;;
  --seal) seal ;;
  *) sed -n '6,15p' "$0"; exit 2 ;;
esac
