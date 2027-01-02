#!/usr/bin/env bash
# VideoCatcher (https://github.com/burnersen/VideoCatcher)
# Copyright (C) 2027 burnersen (name and origin: NOTICE.md)
# SPDX-License-Identifier: AGPL-3.0-only
#
# Fetches a file of 1.0.0-beta.29, the last version under the name
# VideoCatcher-v2, for the tests of the move to the name of today. Pinned by
# checksum.
#
#   old-release.sh FOLDER FILE
set -euo pipefail

to="${1:?which folder?}" file="${2:?which file?}"
case "$file" in
videocatcher-v2-linux-x86_64) sum=2bb1d1d775e663ad1ca6e0d56d44a38da1020b21c39653cd602d9cd49f7aa8e5 ;;
videocatcher-v2.exe) sum=b19532436dafedd61a0cbd2ee2d79f5e1421053f1a6e19670af6d60ed8179db7 ;;
*) echo "::error::no checksum for $file"; exit 1 ;;
esac
mkdir -p "$to"
# The address of before the repository was renamed: GitHub leads on.
curl -fsSL --retry 3 -o "$to/$file" "https://github.com/burnersen/videocatcher-v2/releases/download/v1.0.0-beta.29/$file"
echo "$sum *$to/$file" | sha256sum -c --quiet
chmod +x "$to/$file"
