#!/bin/bash
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# Functional tests for scripts/site-check.mjs: it must fail, naming each
# problem, on a copy of the built site (website/dist) broken in the ways
# its checks exist for:
#   - a rule page deleted, and a page for no rule added (the rule pages are
#     exactly the rule IDs);
#   - a schema corrupted (byte-equal at its $id, and JSON);
#   - the /app/* CSP widened (a directive's sources differ from the app's
#     meta tag) and extended (a directive the meta tag lacks, beyond the
#     header-only four).
# It first checks the untouched copy passes, so a failure below is the
# breakage's, not the build's. Needs the built site and bin/gantry: run
# after `pnpm build` (make site-test does).
# Usage: bash website/scripts/test-site-check.sh
set -eu

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
CHECK="$SCRIPT_DIR/site-check.mjs"
DIST="$(dirname "$SCRIPT_DIR")/dist"
[ -d "$DIST" ] || { echo "test-site-check: $DIST does not exist: build the site first" >&2; exit 1; }

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); echo "  PASS: $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL: $1"; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
COPY="$TMP/dist"
cp -R "$DIST" "$COPY"

echo "site-check: the untouched build passes"
if node "$CHECK" --dist "$COPY" > "$TMP/out" 2>&1; then pass "exit 0"; else fail "exit $? on the untouched build: $(cat "$TMP/out")"; fi

echo "site-check: a broken build fails, naming each problem"
rm -r "$COPY/rules/gate-failed"
mkdir -p "$COPY/rules/no-such-rule"
printf '<!doctype html><title>no-such-rule | Gantry</title>\n' > "$COPY/rules/no-such-rule/index.html"
printf 'x' >> "$COPY/schema/v1/ruling.json"
# Widen the app's connect-src, and add a directive its meta tag does not have.
node -e '
  const fs = require("node:fs");
  const p = process.argv[1];
  const lines = fs.readFileSync(p, "utf8").split("\n");
  let inApp = false;
  const out = lines.map((l) => {
    if (/^\S/.test(l)) inApp = l.trim() === "/app/*";
    if (inApp && /^\s+Content-Security-Policy:/.test(l)) {
      return l.replace("connect-src '\''self'\''", "connect-src '\''self'\'' https://evil.example") + "; script-src-attr '\''unsafe-inline'\''";
    }
    return l;
  });
  fs.writeFileSync(p, out.join("\n"));
' "$COPY/_headers"

if node "$CHECK" --dist "$COPY" > "$TMP/out" 2>&1; then fail "exit 0 on a broken build"; else pass "exit 1"; fi
# shellcheck disable=SC2016 # the backticks are site-check's own text
for want in \
	'rule gate-failed has no page at /rules/gate-failed/' \
	'/rules/no-such-rule/ is not a rule `gantry rules` lists, nor a finding the CLI reports itself' \
	'/schema/v1/ruling.json differs from internal/schema/ruling.schema.json' \
	'/schema/v1/ruling.json differs from `gantry schema ruling`' \
	'/schema/v1/ruling.json is not JSON' \
	"/app/* CSP connect-src is \"'self' https://evil.example\", not the app's \"'self'\"" \
	"/app/* CSP has script-src-attr, which the app's own CSP (its meta tag) does not"; do
	if grep -qF -- "$want" "$TMP/out"; then pass "names: $want"; else fail "does not name: $want: $(cat "$TMP/out")"; fi
done

echo
echo "test-site-check: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
