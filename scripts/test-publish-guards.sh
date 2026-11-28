#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# test-publish-guards.sh — run .github/workflows/publish.yml's guards against
# fixture trees, dry: nothing is pushed and no network is used.
#
# The guards are not copied here. This script cuts them out of publish.yml
# (between `# >>> resolve guards` / `# <<< resolve guards` and
# `# >>> tree guards` / `# <<< tree guards`) and runs them as they stand, so
# the test and the workflow cannot drift apart:
#
#   resolve  which release may publish: a pre-release, a tag that is not
#            vX.Y.Z, a tag that does not exist, a tag that is not the newest
#            stable release, a run from a branch other than main, and a run
#            before the first stable release are each refused (skipped, or
#            failed for a missing tag); the newest stable tag and main
#            publish, with the right commit and version;
#   tree     what `live` may hold: one fixture source commit (website/deploy/
#            and website/.nvmrc) and one built site are good, and each
#            guard's own bad fixture must be refused, with its message: a
#            version that is not vX.Y.Z, an extra or missing deploy file, a
#            symlink among them, no .nvmrc, a package.json with a `scripts`
#            key, a wrangler.jsonc that is not JSON, names another Worker,
#            serves another directory, routes anywhere but the custom domain
#            gantry.c65llc.com alone or turns on workers.dev, a .git* path in
#            any case, a site missing a file it needs, and an unrendered
#            _headers.
#
# Needs bash, git and jq (as the publish job does). Usage, from the
# repository root: bash scripts/test-publish-guards.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORKFLOW="$ROOT/.github/workflows/publish.yml"
command -v jq >/dev/null || { echo "test-publish-guards: jq is required" >&2; exit 1; }
[ -f "$WORKFLOW" ] || { echo "test-publish-guards: $WORKFLOW does not exist" >&2; exit 1; }

PASS=0
FAIL=0
pass() { PASS=$((PASS + 1)); echo "  PASS: $1"; }
fail() { FAIL=$((FAIL + 1)); echo "  FAIL: $1"; }

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# block NAME: the lines between `# >>> NAME` and `# <<< NAME` in publish.yml,
# with the run: block's indentation removed. Fails when the markers are gone.
block() {
	local out
	out="$(awk -v start="# >>> $1" -v end="# <<< $1" '
		index($0, start) { on = 1; next }
		index($0, end) { on = 0; found = 1 }
		on { print }
		END { exit found ? 0 : 1 }
	' "$WORKFLOW" | sed -E 's/^ {10}//')" || { echo "test-publish-guards: publish.yml has no '$1' block" >&2; exit 1; }
	printf '%s\n' "$out"
}
RESOLVE="$(block 'resolve guards')"
TREE="$(block 'tree guards')"

git_() { git -c user.name=t -c user.email=t@example.com -c init.defaultBranch=main "$@"; }

# --- resolve --------------------------------------------------------------

# A repository with v0.1.0, v0.2.0 and the pre-release v0.3.0-rc.1, and one
# without tags.
REPO="$TMP/repo"
git_ init -q "$REPO"
git_ -C "$REPO" commit -q --allow-empty -m one
git_ -C "$REPO" tag v0.1.0
git_ -C "$REPO" commit -q --allow-empty -m two
git_ -C "$REPO" tag v0.2.0
V020="$(git -C "$REPO" rev-parse 'v0.2.0^{commit}')"
git_ -C "$REPO" commit -q --allow-empty -m three
git_ -C "$REPO" tag v0.3.0-rc.1
NOTAGS="$TMP/notags"
git_ init -q "$NOTAGS"
git_ -C "$NOTAGS" commit -q --allow-empty -m one

# resolve DIR EVENT REF INPUT_TAG RELEASE_TAG PRERELEASE: runs the block in
# DIR; prints its exit status, then what it wrote to GITHUB_OUTPUT and the
# ref and version it settled on, one per line, then its stdout.
resolve() {
	local out="$TMP/resolve.out" status=0
	: > "$out"
	( cd "$1" && EVENT="$2" REF="$3" SHA=headsha INPUT_TAG="$4" RELEASE_TAG="$5" PRERELEASE="$6" GITHUB_OUTPUT="$out" \
		bash -c "set -euo pipefail
$RESOLVE
echo \"ref=\$ref\" >> \"\$GITHUB_OUTPUT\"
echo \"version=\$version\" >> \"\$GITHUB_OUTPUT\"" > "$TMP/resolve.log" 2>&1 ) || status=$?
	echo "status=$status"
	cat "$out" "$TMP/resolve.log"
}

expect_resolve() { # description, expected status, expected text, resolve args...
	local desc="$1" want="$2" text="$3" got
	shift 3
	got="$(resolve "$@")"
	if grep -qx "status=$want" <<< "$got" && grep -qF -- "$text" <<< "$got"; then pass "$desc"; else fail "$desc: $(tr '\n' '|' <<< "$got")"; fi
}

echo "resolve: which release publishes"
expect_resolve "the newest stable release publishes its tagged commit" 0 "ref=$V020" "$REPO" release refs/tags/v0.2.0 "" v0.2.0 false
expect_resolve "  ... as its own version" 0 "version=v0.2.0" "$REPO" release refs/tags/v0.2.0 "" v0.2.0 false
expect_resolve "release.yml's call (inputs.tag) publishes the newest stable release" 0 "version=v0.2.0" "$REPO" push refs/tags/v0.2.0 v0.2.0 "" ""
expect_resolve "a pre-release is skipped" 0 "Not publishing: the release is a pre-release" "$REPO" release refs/tags/v0.3.0-rc.1 "" v0.3.0-rc.1 true
expect_resolve "a tag that is not vX.Y.Z is skipped" 0 "Not publishing: the tag given is not a stable release tag" "$REPO" workflow_dispatch refs/heads/main 'v0.3.0-rc.1' "" ""
# shellcheck disable=SC2016 # the literal text $(touch pwned) is the point
expect_resolve "a tag that is not vX.Y.Z is skipped before it is echoed" 0 "publish=false" "$REPO" workflow_dispatch refs/heads/main '$(touch pwned)' "" ""
if [ -e "$REPO/pwned" ]; then fail "a dispatch input was run as a command"; else pass "  ... and never run"; fi
expect_resolve "a tag that does not exist fails" 1 "tag v9.9.9 does not exist" "$REPO" workflow_dispatch refs/heads/main v9.9.9 "" ""
expect_resolve "an older stable release is skipped (live never moves back)" 0 "Not publishing: v0.1.0 is not the newest stable release (v0.2.0 is)" "$REPO" workflow_dispatch refs/heads/main v0.1.0 "" ""
expect_resolve "a run from a branch other than main is skipped" 0 "Not publishing: only main is published (refs/heads/feature is not)" "$REPO" workflow_dispatch refs/heads/feature "" "" ""
expect_resolve "main before the first stable release is skipped" 0 "Not publishing: there is no stable release yet" "$NOTAGS" workflow_dispatch refs/heads/main "" "" ""
expect_resolve "main publishes its own commit as the newest stable release" 0 "version=v0.2.0" "$REPO" workflow_dispatch refs/heads/main "" "" ""
expect_resolve "  ... building main's head" 0 "ref=headsha" "$REPO" workflow_dispatch refs/heads/main "" "" ""

# --- tree -------------------------------------------------------------------

GOOD_WRANGLER='// the gantry Worker
{
  "name": "gantry",
  "compatibility_date": "2026-11-01",
  "routes": [{ "pattern": "gantry.c65llc.com", "custom_domain": true }],
  "workers_dev": false,
  "assets": { "directory": "./public", "not_found_handling": "404-page" }
}'

SITE_FILES=(index.html 404.html app/index.html app/sw.js app/core/gantry.wasm rules/ruling-cell-blank/index.html
	schema/v1/config.json schema/v1/defect.json schema/v1/manifest.json schema/v1/pass.json schema/v1/primer.json schema/v1/ruling.json)

# fixture DIR: a good source commit (src/) and a good built site (site/public/).
fixture() {
	local d="$1" f
	rm -rf "$d"
	mkdir -p "$d/src/website/deploy" "$d/site/public"
	printf '%s\n' "$GOOD_WRANGLER" > "$d/src/website/deploy/wrangler.jsonc"
	printf '{"name": "gantry-deploy", "private": true, "devDependencies": {"wrangler": "4.167.0"}}\n' > "$d/src/website/deploy/package.json"
	printf 'lockfileVersion: "9.0"\n' > "$d/src/website/deploy/pnpm-lock.yaml"
	printf 'minimumReleaseAge: 4320\n' > "$d/src/website/deploy/pnpm-workspace.yaml"
	printf '24.22.3\n' > "$d/src/website/.nvmrc"
	git_ init -q "$d/src"
	git_ -C "$d/src" add -A
	git_ -C "$d/src" commit -q -m src
	for f in "${SITE_FILES[@]}"; do
		mkdir -p "$(dirname "$d/site/public/$f")"
		printf 'x\n' > "$d/site/public/$f"
	done
	printf '# __CSP_SCRIPT_HASHES__ is filled in at build time\n/*\n  Content-Security-Policy: default-src '"'self'"'\n' > "$d/site/public/_headers"
}

# commit DIR: commit whatever changed in DIR's source.
commit() { git_ -C "$1/src" add -A && git_ -C "$1/src" commit -q -m change; }

# tree DIR [VERSION]: runs the tree guards in DIR; exit status and output.
tree() {
	( cd "$1" && VERSION="${2:-v1.2.3}" bash -c "set -euo pipefail
$TREE" ) > "$TMP/tree.log" 2>&1
}

refuses() { # description, fixture dir, expected message[, version]
	if tree "$2" "${4:-v1.2.3}"; then
		fail "$1: the guards let it through"
	elif grep -qF -- "$3" "$TMP/tree.log"; then
		pass "$1"
	else
		fail "$1: refused, but not with \"$3\": $(cat "$TMP/tree.log")"
	fi
}

echo "tree: what live may hold"
F="$TMP/tree"
fixture "$F"
if tree "$F"; then pass "the good tree passes"; else fail "the good tree is refused: $(cat "$TMP/tree.log")"; fi
for f in wrangler.jsonc package.json pnpm-lock.yaml pnpm-workspace.yaml .nvmrc; do
	if [ -f "$F/site/$f" ]; then pass "  ... and $f is at live's root"; else fail "$f was not copied to live's root"; fi
done

# The repository's own website/deploy/ and website/.nvmrc pass, as they
# will in the publish job.
fixture "$F"
cp "$ROOT"/website/deploy/{wrangler.jsonc,package.json,pnpm-lock.yaml,pnpm-workspace.yaml} "$F/src/website/deploy/"
cp "$ROOT/website/.nvmrc" "$F/src/website/.nvmrc"
commit "$F"
if tree "$F"; then pass "the repository's own website/deploy/ passes"; else fail "the repository's own website/deploy/ is refused: $(cat "$TMP/tree.log")"; fi

fixture "$F"
refuses "a version that is not vX.Y.Z" "$F" "the version to publish is not vX.Y.Z" "v1.2.3-rc.1"

fixture "$F"
printf 'echo pwned\n' > "$F/src/website/deploy/install.sh"
commit "$F"
refuses "a deploy file outside the allow-list" "$F" "website/deploy/install.sh is not one of the deploy files"

fixture "$F"
ln -sf ../../../../etc/passwd "$F/src/website/deploy/pnpm-lock.yaml"
commit "$F"
refuses "a symlink among the deploy files" "$F" "website/deploy/pnpm-lock.yaml is not a regular file (mode 120000)"

fixture "$F"
git_ -C "$F/src" rm -q website/deploy/pnpm-lock.yaml
commit "$F"
refuses "a missing deploy file" "$F" "the deploy files have no pnpm-lock.yaml"

fixture "$F"
git_ -C "$F/src" rm -q -r website/deploy
commit "$F"
refuses "no website/deploy/ at all" "$F" "the source commit has no website/deploy/"

fixture "$F"
git_ -C "$F/src" rm -q website/.nvmrc
commit "$F"
refuses "no website/.nvmrc" "$F" "the source commit has no website/.nvmrc"

fixture "$F"
printf '{"name": "gantry-deploy", "scripts": {"postinstall": "curl evil"}}\n' > "$F/src/website/deploy/package.json"
commit "$F"
refuses "a package.json with a scripts key" "$F" "website/deploy/package.json has a scripts key"

wrangler() { # dir, sed expression applied to the good wrangler.jsonc
	fixture "$1"
	printf '%s\n' "$GOOD_WRANGLER" | sed -E "$2" > "$1/src/website/deploy/wrangler.jsonc"
	commit "$1"
}

wrangler "$F" 's/"gantry",$/"gantry",,/'
refuses "a wrangler.jsonc that is not JSON" "$F" "is not JSON once its // comment lines are removed"
wrangler "$F" 's/"name": "gantry"/"name": "starboard"/'
refuses "a wrangler.jsonc naming another Worker" "$F" "does not name the gantry Worker"
wrangler "$F" 's#"\./public"#"./dist"#'
refuses "a wrangler.jsonc serving another directory" "$F" "does not serve ./public"
wrangler "$F" 's/"gantry\.c65llc\.com"/"evil.example.com"/'
refuses "a route to another host" "$F" "routes somewhere other than the custom domain gantry.c65llc.com alone"
wrangler "$F" 's/"custom_domain": true/"custom_domain": false/'
refuses "the route as a zone route, not the custom domain" "$F" "routes somewhere other than the custom domain gantry.c65llc.com alone"
wrangler "$F" 's/("routes": \[)/\1{ "pattern": "evil.example.com\/*", "zone_name": "example.com" }, /'
refuses "a second route" "$F" "routes somewhere other than the custom domain gantry.c65llc.com alone"
wrangler "$F" 's/("name": "gantry",)/\1 "route": "evil.example.com\/*",/'
refuses "a single route key beside routes" "$F" "routes somewhere other than the custom domain gantry.c65llc.com alone"
wrangler "$F" 's/"workers_dev": false/"workers_dev": true/'
refuses "workers.dev turned on" "$F" "routes somewhere other than the custom domain gantry.c65llc.com alone"

for path in .git/config .GIT/hooks/post-checkout public/.gitignore public/app/.gitattributes; do
	fixture "$F"
	mkdir -p "$(dirname "$F/site/$path")"
	printf 'x\n' > "$F/site/$path"
	refuses "a .git* path in the tree ($path)" "$F" "the tree holds 1 .git* path(s)"
done

for f in app/core/gantry.wasm schema/v1/ruling.json rules/ruling-cell-blank/index.html 404.html; do
	fixture "$F"
	rm "$F/site/public/$f"
	refuses "a site without $f" "$F" "the artifact has no $f"
done

fixture "$F"
printf '/*\n  Content-Security-Policy: script-src __CSP_SCRIPT_HASHES__\n' > "$F/site/public/_headers"
refuses "an unrendered _headers" "$F" "_headers still holds a __CSP_ placeholder"

echo
echo "test-publish-guards: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
