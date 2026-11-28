#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# Checks a packaged VS Code extension: the bundle, the record panel's page
# and the license are inside, and nothing that should stay out is (node_modules, source maps,
# the TypeScript sources). Usage: scripts/check-vsix.sh [file.vsix]
# With no argument it checks web/vscode/gantry-vscode-*.vsix, which must be
# exactly one file. Needs unzip.
set -eu

if [ "$#" -gt 1 ]; then
  echo "usage: $0 [file.vsix]" >&2
  exit 2
fi

if [ "$#" -eq 1 ]; then
  vsix=$1
else
  set -- web/vscode/gantry-vscode-*.vsix
  if [ "$#" -ne 1 ] || [ ! -f "$1" ]; then
    echo "check-vsix: want exactly one web/vscode/gantry-vscode-*.vsix, found: $*" >&2
    exit 1
  fi
  vsix=$1
fi

if [ ! -f "$vsix" ]; then
  echo "check-vsix: $vsix does not exist" >&2
  exit 1
fi

list=$(unzip -Z1 "$vsix")
status=0

require() {
  if ! printf '%s\n' "$list" | grep -q -E "$1"; then
    echo "check-vsix: $vsix lacks $2" >&2
    status=1
  fi
}

forbid() {
  found=$(printf '%s\n' "$list" | grep -E "$1" || true)
  if [ -n "$found" ]; then
    echo "check-vsix: $vsix holds $2:" >&2
    printf '%s\n' "$found" | head -5 >&2
    status=1
  fi
}

require '^extension/dist/extension\.js$' 'extension/dist/extension.js'
require '^extension/dist/worker\.js$' 'extension/dist/worker.js'
require '^extension/dist/gantry\.wasm$' 'extension/dist/gantry.wasm'
require '^extension/dist-embed/.' 'extension/dist-embed/ (the record panel'"'"'s page)'
require '^extension/package\.json$' 'extension/package.json'
require '^extension/LICENSE(\.txt)?$' 'extension/LICENSE'
forbid '(^|/)node_modules/' 'node_modules'
forbid '\.map$' 'source maps'
forbid '^extension/src/' 'the extension sources (src/)'

if [ "$status" -eq 0 ]; then
  echo "check-vsix: $vsix ok"
fi
exit "$status"
