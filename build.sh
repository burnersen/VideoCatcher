#!/usr/bin/env bash
# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2026 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# Builds the program for every system, on Linux or in Git Bash:
#
#   bash build.sh 1.2.3 [windows/amd64 ...]    into dist/
set -euo pipefail
version="${1:?usage: bash build.sh 1.2.3 [windows/amd64 ...]}"
shift
targets=("$@")
((${#targets[@]})) || targets=(windows/amd64 windows/arm64 linux/amd64 linux/arm64)
cd "$(dirname "$0")"
mkdir -p dist
# Icon and file properties of the Windows programs (rsrc_windows_*.syso,
# taken up by go build; not in the repository). Built for the system this
# runs on, whatever GOOS says.
numeric="${version%%-*}"
if [[ " ${targets[*]}" == *" windows/"* ]]; then
	env -u GOOS -u GOARCH go run github.com/tc-hib/go-winres@v0.3.3 make --in winres/winres.json --out rsrc --arch amd64,arm64 \
		--product-version "$numeric.0" --file-version "$numeric.0"
fi
for t in "${targets[@]}"; do
	os="${t%/*}" arch="${t#*/}" flags="-s -w -X main.version=$version"
	case "$t" in
	windows/amd64) out=videocatcher.exe ;;
	windows/arm64) out=videocatcher-arm64.exe ;;
	linux/amd64) out=videocatcher-linux-x86_64 ;; # what "uname -m" says
	linux/arm64) out=videocatcher-linux-aarch64 ;;
	*) echo "unknown target $t" >&2 && exit 2 ;;
	esac
	[[ "$os" != windows ]] || flags+=" -H windowsgui" # no console window
	CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags "$flags" -o "dist/$out" .
	echo "dist/$out"
done
