#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# Builds the gantry CLI that the desktop app carries (tauri.conf.json's
# bundle.externalBin) into web/desktop/src-tauri/binaries/, named as Tauri
# looks for it: gantry-<target triple>[.exe]. File → Install Command Line
# Tools… puts it on the user's PATH (web/desktop/src-tauri/src/cli.rs).
# It is built as GoReleaser builds the release's CLI archives: CGO off,
# -trimpath, -s -w and the version stamped in.
# Usage: scripts/build-desktop-cli.sh VERSION [TRIPLE]
# VERSION is the bare version (0.7.0, no v) or dev. TRIPLE is a Rust target
# triple (default: rustc's host); universal-apple-darwin builds both Apple
# targets and joins them with lipo, and keeps each arch's own copy too,
# which tauri-build looks for while it compiles each.
set -eu

if [ "$#" -lt 1 ] || [ "$#" -gt 2 ]; then
  echo "usage: $0 VERSION [TRIPLE]" >&2
  exit 2
fi
version=$1
triple=${2:-$(rustc -vV | sed -n 's/^host: //p')}
root=$(cd "$(dirname "$0")/.." && pwd)
out="$root/web/desktop/src-tauri/binaries"
mkdir -p "$out"

build() { # build TRIPLE
  case $1 in
    x86_64-apple-darwin) goos=darwin goarch=amd64 ext= ;;
    aarch64-apple-darwin) goos=darwin goarch=arm64 ext= ;;
    x86_64-unknown-linux-gnu) goos=linux goarch=amd64 ext= ;;
    aarch64-unknown-linux-gnu) goos=linux goarch=arm64 ext= ;;
    x86_64-pc-windows-msvc) goos=windows goarch=amd64 ext=.exe ;;
    aarch64-pc-windows-msvc) goos=windows goarch=arm64 ext=.exe ;;
    *)
      echo "build-desktop-cli: no Go target for $1" >&2
      exit 2
      ;;
  esac
  (cd "$root" && CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath \
    -ldflags "-s -w -X github.com/c65llc/gantry/internal/version.Version=$version" \
    -o "$out/gantry-$1$ext" ./cmd/gantry)
  echo "build-desktop-cli: $out/gantry-$1$ext"
}

if [ "$triple" = universal-apple-darwin ]; then
  build aarch64-apple-darwin
  build x86_64-apple-darwin
  lipo -create -output "$out/gantry-universal-apple-darwin" \
    "$out/gantry-aarch64-apple-darwin" "$out/gantry-x86_64-apple-darwin"
  echo "build-desktop-cli: $out/gantry-universal-apple-darwin"
else
  build "$triple"
fi
