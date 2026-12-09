#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# Checks the desktop app's bundles for one version: each expected file exists
# and is not empty. Usage: scripts/check-desktop-bundles.sh VERSION DIR [KIND...]
# VERSION is the bare version (0.7.0, no v). KIND is dmg, exe, appimage or app
# (the updater's macOS bundle: the .app as a tarball) and names the bundles
# one build leg makes; with none, all four are expected, with the updater's
# signatures of app, exe and appimage (<bundle>.sig), and
# DIR must hold nothing else named Gantry_* (a stray file would be attached to
# the release by its glob). The macOS bundle is aarch64 only: GitHub retired
# its Intel macOS runners.
set -eu

if [ "$#" -lt 2 ]; then
  echo "usage: $0 VERSION DIR [dmg|exe|appimage|app ...]" >&2
  exit 2
fi
version=$1
dir=$2
shift 2

all=0
if [ "$#" -eq 0 ]; then
  all=1
  set -- dmg exe appimage app
fi

if [ ! -d "$dir" ]; then
  echo "check-desktop-bundles: $dir is not a directory" >&2
  exit 1
fi

status=0
expected=""
for kind in "$@"; do
  case $kind in
    dmg) name="Gantry_${version}_aarch64.dmg" ;;
    exe) name="Gantry_${version}_x64-setup.exe" ;;
    appimage) name="Gantry_${version}_amd64.AppImage" ;;
    app) name="Gantry_${version}_aarch64.app.tar.gz" ;;
    *)
      echo "check-desktop-bundles: unknown kind '$kind'" >&2
      exit 2
      ;;
  esac
  expected="$expected $name"
  if [ ! -f "$dir/$name" ]; then
    echo "check-desktop-bundles: $dir/$name is missing" >&2
    status=1
  elif [ ! -s "$dir/$name" ]; then
    echo "check-desktop-bundles: $dir/$name is empty" >&2
    status=1
  fi
  # The updater's signature: expected beside each bundle it installs.
  if [ "$all" -eq 1 ] && [ "$kind" != dmg ]; then
    expected="$expected $name.sig"
    if [ ! -s "$dir/$name.sig" ]; then
      echo "check-desktop-bundles: $dir/$name.sig is missing or empty" >&2
      status=1
    fi
  fi
done

if [ "$all" -eq 1 ]; then
  for f in "$dir"/Gantry_*; do
    [ -e "$f" ] || continue
    base=${f##*/}
    case " $expected " in
      *" $base "*) ;;
      *)
        echo "check-desktop-bundles: unexpected $base in $dir" >&2
        status=1
        ;;
    esac
  done
fi

if [ "$status" -eq 0 ]; then
  echo "check-desktop-bundles: $version ok:$expected"
fi
exit "$status"
