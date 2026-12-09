#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# Writes DIR/latest.json, the update manifest the desktop app's updater
# reads (tauri.conf.json's plugins.updater.endpoints point at the newest
# release's copy), from the signed update bundles in DIR: for each platform,
# the bundle's download address on the release of VERSION and the
# signature `tauri signer sign` wrote beside it (<bundle>.sig). macOS (Apple
# silicon only: there is no Intel build) updates from the .app.tar.gz,
# Windows from the NSIS setup and Linux from the AppImage. Fails if a
# bundle or a signature is missing or empty. Used by release.yml.
# Usage: scripts/desktop-latest-json.sh VERSION OWNER/REPO DIR
# VERSION is the bare version (0.7.0, no v).
set -eu

if [ "$#" -ne 3 ]; then
  echo "usage: $0 VERSION OWNER/REPO DIR" >&2
  exit 2
fi
version=$1
repo=$2
dir=$3

case $version in
  '' | v* | *[!0-9A-Za-z.+-]*)
    echo "desktop-latest-json: bad version '$version'" >&2
    exit 2
    ;;
esac

app="Gantry_${version}_aarch64.app.tar.gz"
exe="Gantry_${version}_x64-setup.exe"
appimage="Gantry_${version}_amd64.AppImage"

status=0
for f in "$app" "$exe" "$appimage"; do
  for g in "$f" "$f.sig"; do
    if [ ! -s "$dir/$g" ]; then
      echo "desktop-latest-json: $dir/$g is missing or empty" >&2
      status=1
    fi
  done
done
[ "$status" -eq 0 ] || exit 1

base="https://github.com/$repo/releases/download/v$version"
jq -n \
  --arg version "$version" \
  --arg notes "https://github.com/$repo/releases/tag/v$version" \
  --arg date "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  --arg app_url "$base/$app" --rawfile app_sig "$dir/$app.sig" \
  --arg exe_url "$base/$exe" --rawfile exe_sig "$dir/$exe.sig" \
  --arg img_url "$base/$appimage" --rawfile img_sig "$dir/$appimage.sig" \
  '{
    version: $version,
    notes: ("Release notes: " + $notes),
    pub_date: $date,
    platforms: {
      "darwin-aarch64": {url: $app_url, signature: ($app_sig | rtrimstr("\n"))},
      "windows-x86_64": {url: $exe_url, signature: ($exe_sig | rtrimstr("\n"))},
      "linux-x86_64": {url: $img_url, signature: ($img_sig | rtrimstr("\n"))}
    }
  }' > "$dir/latest.json"
echo "desktop-latest-json: wrote $dir/latest.json for $version"
