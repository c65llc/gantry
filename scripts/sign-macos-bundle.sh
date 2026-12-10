#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# Signs the desktop app's macOS bundles with a Developer ID, notarises them
# and staples the tickets, so Gatekeeper opens a downloaded app without a
# prompt. Runs on macOS in release.yml's desktop-notarize job, on the
# bundles desktop-bundle built (ad hoc signed):
#   1. imports the Developer ID Application certificate into a throwaway
#      keychain (deleted on exit),
#   2. unpacks the .app from the updater's tarball and signs every nested
#      Mach-O (the bundled CLI) and then the app, with the hardened runtime
#      and a secure timestamp,
#   3. notarises the app and staples its ticket,
#   4. puts the signed app into the dmg in place of the unsigned one (the
#      dmg's window layout is kept), signs, notarises and staples the dmg,
#   5. checks both with codesign, spctl and stapler, then writes them back
#      over the inputs: DMG, and TARBALL with the stapled app.
#
# Usage: scripts/sign-macos-bundle.sh APP DMG TARBALL
# APP is the bundle's name without .app (Starboard). The credentials come
# from the environment, never from arguments (the team ID is read from the
# certificate):
#   MACOS_DEVELOPER_ID_CERT_BASE64    the Developer ID Application .p12, base64
#   MACOS_DEVELOPER_ID_CERT_PASSWORD  its password
#   MACOS_NOTARY_APPLE_ID             the Apple ID notarytool signs in with
#   MACOS_NOTARY_APP_PASSWORD         that Apple ID's app-specific password
set -eu

if [ "$#" -ne 3 ]; then
  echo "usage: $0 APP DMG TARBALL" >&2
  exit 2
fi
name=$1
dmg=$2
tarball=$3

missing=0
for v in MACOS_DEVELOPER_ID_CERT_BASE64 MACOS_DEVELOPER_ID_CERT_PASSWORD \
  MACOS_NOTARY_APPLE_ID MACOS_NOTARY_APP_PASSWORD; do
  eval "val=\${$v:-}"
  if [ -z "$val" ]; then
    echo "sign-macos-bundle: the $v secret is not set (docs/releasing.md)" >&2
    missing=1
  fi
done
[ "$missing" -eq 0 ] || exit 1
for f in "$dmg" "$tarball"; do
  [ -s "$f" ] || { echo "sign-macos-bundle: $f is missing or empty" >&2; exit 1; }
done

work=$(mktemp -d)
keychain="$work/signing.keychain-db"
old_keychains=$(security list-keychains -d user | tr -d '"')
cleanup() {
  hdiutil detach "$work/mnt" -force > /dev/null 2>&1 || true
  # shellcheck disable=SC2086 # the list is whitespace-separated paths
  security list-keychains -d user -s $old_keychains > /dev/null 2>&1 || true
  security delete-keychain "$keychain" > /dev/null 2>&1 || true
  rm -rf "$work"
}
trap cleanup EXIT

# 1. The certificate, in a keychain of its own that only codesign may use.
kpass=$(openssl rand -hex 24)
security create-keychain -p "$kpass" "$keychain"
security set-keychain-settings -lut 3600 "$keychain"
security unlock-keychain -p "$kpass" "$keychain"
printf '%s' "$MACOS_DEVELOPER_ID_CERT_BASE64" | base64 --decode > "$work/cert.p12"
security import "$work/cert.p12" -k "$keychain" -f pkcs12 \
  -P "$MACOS_DEVELOPER_ID_CERT_PASSWORD" -T /usr/bin/codesign > /dev/null
rm -f "$work/cert.p12"
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$kpass" "$keychain" > /dev/null
# shellcheck disable=SC2086 # the list is whitespace-separated paths
security list-keychains -d user -s "$keychain" $old_keychains
identity=$(security find-identity -v -p codesigning "$keychain" |
  awk -F'"' '/"Developer ID Application: / { print $2; exit }')
if [ -z "$identity" ]; then
  echo "sign-macos-bundle: MACOS_DEVELOPER_ID_CERT_BASE64 holds no valid Developer ID Application identity" >&2
  exit 1
fi
# The identity ends in the team ID: "Developer ID Application: Name (TEAMID)".
team=${identity##*(}
team=${team%)}
case $team in
  "" | *[!A-Z0-9]*)
    echo "sign-macos-bundle: no team ID in the identity '$identity'" >&2
    exit 1
    ;;
esac
echo "sign-macos-bundle: signing as $identity"

sign() {
  codesign --force --options runtime --timestamp --keychain "$keychain" --sign "$identity" "$@"
}

# notarise FILE: submits FILE, waits, fails with Apple's log unless accepted.
notarise() {
  out="$work/notary.json"
  xcrun notarytool submit "$1" \
    --apple-id "$MACOS_NOTARY_APPLE_ID" \
    --password "$MACOS_NOTARY_APP_PASSWORD" \
    --team-id "$team" \
    --wait --timeout 45m --output-format json > "$out" || true
  status=$(plutil -extract status raw -o - "$out" 2>/dev/null || echo unknown)
  id=$(plutil -extract id raw -o - "$out" 2>/dev/null || echo "")
  echo "sign-macos-bundle: notarisation of ${1##*/}: $status ${id:+($id)}"
  if [ "$status" != "Accepted" ]; then
    cat "$out" >&2 || true
    if [ -n "$id" ]; then
      xcrun notarytool log "$id" \
        --apple-id "$MACOS_NOTARY_APPLE_ID" \
        --password "$MACOS_NOTARY_APP_PASSWORD" \
        --team-id "$team" >&2 || true
    fi
    exit 1
  fi
}

# 2. The app: nested code first, then the bundle itself (never --deep).
mkdir "$work/app"
tar -xzf "$tarball" -C "$work/app"
app="$work/app/$name.app"
[ -d "$app" ] || { echo "sign-macos-bundle: $tarball holds no $name.app" >&2; exit 1; }
main=$(/usr/libexec/PlistBuddy -c 'Print :CFBundleExecutable' "$app/Contents/Info.plist")
find "$app/Contents" -type f ! -path "$app/Contents/MacOS/$main" | while IFS= read -r f; do
  if file -b "$f" | grep -q '^Mach-O'; then
    echo "sign-macos-bundle: signing ${f#"$work/app/"}"
    sign "$f"
  fi
done
sign "$app"
codesign --verify --strict --deep --verbose=2 "$app"

# 3. Notarise the app and staple its ticket (the updater's tarball carries it).
ditto -c -k --keepParent "$app" "$work/app.zip"
notarise "$work/app.zip"
xcrun stapler staple "$app"

# 4. The dmg: a writable copy, grown for the signatures, with the signed app
# in place of the unsigned one; its .DS_Store (the window layout) is kept.
hdiutil convert "$dmg" -quiet -format UDRW -o "$work/rw.dmg"
# -limits prints "min cur max" in sectors, on some macOS versions under a
# header row: take the current size from the numeric row.
sectors=$(hdiutil resize -limits "$work/rw.dmg" | awk '$1 ~ /^[0-9]+$/ && $2 ~ /^[0-9]+$/ { cur = $2 } END { print cur }')
case $sectors in
  "" | *[!0-9]*)
    echo "sign-macos-bundle: could not read the dmg's size from hdiutil resize -limits" >&2
    exit 1
    ;;
esac
hdiutil resize -quiet -sectors $((sectors + 131072)) "$work/rw.dmg"
mkdir "$work/mnt"
hdiutil attach -quiet -nobrowse -noverify -noautoopen -mountpoint "$work/mnt" "$work/rw.dmg"
[ -d "$work/mnt/$name.app" ] || { echo "sign-macos-bundle: $dmg holds no $name.app" >&2; exit 1; }
rm -rf "$work/mnt/$name.app"
ditto "$app" "$work/mnt/$name.app"
hdiutil detach -quiet "$work/mnt"
hdiutil convert "$work/rw.dmg" -quiet -format UDZO -imagekey zlib-level=9 -o "$work/signed.dmg"
sign "$work/signed.dmg"
notarise "$work/signed.dmg"
xcrun stapler staple "$work/signed.dmg"

# 5. Check what Gatekeeper will see, then replace the inputs.
spctl --assess --type execute --verbose=2 "$app"
xcrun stapler validate "$app"
spctl --assess --type open --context context:primary-signature --verbose=2 "$work/signed.dmg"
xcrun stapler validate "$work/signed.dmg"
hdiutil attach -quiet -nobrowse -readonly -noautoopen -mountpoint "$work/mnt" "$work/signed.dmg"
codesign --verify --strict --deep --verbose=2 "$work/mnt/$name.app"
spctl --assess --type execute --verbose=2 "$work/mnt/$name.app"
hdiutil detach -quiet "$work/mnt"

cp "$work/signed.dmg" "$dmg"
rm -f "$tarball"
COPYFILE_DISABLE=1 tar -czf "$tarball" -C "$work/app" "$name.app"
echo "sign-macos-bundle: $name signed, notarised and stapled: ${dmg##*/}, ${tarball##*/}"
