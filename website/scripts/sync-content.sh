#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# sync-content.sh — copy what the site publishes from the repository into
# website/ before every build (prebuild) and dev server (predev). Nothing it
# writes is committed (.gitignore); the repository's own files are the only
# source:
#
#   docs/{getting-started,agents,tutorials,concepts,reference,guides}/*.md (and .mdx)
#                       -> src/content/docs/<section>/, each page given
#                          front matter (a page that opens with "# Title"
#                          has it moved into a title), an editUrl naming
#                          its source, the release's version in its pins,
#                          and its repository-relative links rewritten:
#                          to the page's URL on the site when the target is
#                          a published page, else to the file on GitHub
#   docs/rules/<id>.md  -> src/content/docs/rules/<id>.md, by rule-pages.mjs:
#                          titled <id>, described by the summary that the
#                          built binary's `gantry rules --json` gives
#   examples/<name>/<content>/generated/**/*.md
#                       -> src/content/docs/examples/<name>/, the pages
#                          `gantry generate` writes for each example
#   internal/schema/<kind>.schema.json
#                       -> public/schema/v1/<kind>.json, byte for byte (the
#                          schemas' $id URLs point there)
#   web/app/dist        -> public/app/, without dist/.vite (Vite's build
#                          metadata) or source maps, when the app has been built
#   CONTRIBUTING.md, SECURITY.md, CODE_OF_CONDUCT.md, where they exist
#                       -> src/content/docs/{contributing,security,code-of-conduct}.md,
#                          their # title moved into front matter
#   website/blog/<slug>/index.md
#                       -> src/content/docs/blog/<slug>/index.md (the blog,
#                          which starlight-blog publishes at /blog/ with its
#                          feed at /blog/rss.xml), with the files beside it
#                          and an editUrl naming its source
#   LICENSE             -> src/content/docs/agpl.md (the license page), after the explainer in
#                          src/agpl.md
#   docs/brand/         -> public/ (the favicon, the Apple touch icon, the
#                          lockup and the diagram the landing page shows, and
#                          the fonts' OFL licences under public/fonts/), and
#                          src/assets/ (the lockups Starlight shows and the
#                          fonts both stylesheets self-host)
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
WEBSITE_DIR="$(dirname "$SCRIPT_DIR")"
REPO_ROOT="$(dirname "$WEBSITE_DIR")"
CONTENT_DIR="$WEBSITE_DIR/src/content/docs"
PUBLIC_DIR="$WEBSITE_DIR/public"
ASSETS_DIR="$WEBSITE_DIR/src/assets"
GITHUB="https://github.com/c65llc/gantry"

# The docs sections the site publishes, each the directory of the same name
# under docs/; docs/rules is published too, by rule-pages.mjs. A link to a
# page in any other part of the repository goes to GitHub.
SECTIONS=(getting-started agents tutorials concepts reference guides)

echo "[sync-content] syncing docs, rules, examples, schemas, the app, the community pages, the license and the brand"

# The one version the site shows (scripts/version.mjs): GANTRY_VERSION,
# else the newest release tag, else "dev". It writes src/generated/version.json
# for the landing page.
VERSION="$(node "$SCRIPT_DIR/version.mjs" --write)"
echo "[sync-content] version: $VERSION"

rm -rf "${CONTENT_DIR:?}"
mkdir -p "$CONTENT_DIR"

# Every page this script publishes from the repository, as "<content page>
# TAB <its source in the repository> TAB <its editUrl>", for the pass below.
PAGES="$(mktemp)"
trap 'rm -f "$PAGES"' EXIT

# Docs sections: only their Markdown pages (.mdx where a page needs a
# component, such as the tutorials' index of cards).
shopt -s nullglob
for section in "${SECTIONS[@]}"; do
	mkdir -p "$CONTENT_DIR/$section"
	for src in "$REPO_ROOT/docs/$section"/*.md "$REPO_ROOT/docs/$section"/*.mdx; do
		name="$(basename "$src")"
		cp "$src" "$CONTENT_DIR/$section/$name"
		printf '%s\t%s\t%s\n' "$CONTENT_DIR/$section/$name" "docs/$section/$name" "$GITHUB/edit/main/docs/$section/$name" >> "$PAGES"
	done
done
shopt -u nullglob

# The rule pages, /rules/<id>/: titled by ID and described by the summary
# `gantry rules --json` gives, from the built binary (rule-pages.mjs).
node "$SCRIPT_DIR/rule-pages.mjs"
for page in "$CONTENT_DIR"/rules/*.md; do
	name="$(basename "$page")"
	printf '%s\t%s\t%s\n' "$page" "docs/rules/$name" "" >> "$PAGES"
done

# The examples: each project under examples/ publishes the pages `gantry
# generate` writes for it, its ledger, defect index and platform pages, at
# /examples/<name>/<page>/. They are generated output, so they have no "Edit
# page" link, and a page's title names its project ("reference-slice:
# Ledger") while its sidebar label is the page's own heading.
for dir in "$REPO_ROOT"/examples/*/; do
	name="$(basename "$dir")"
	[ -f "$dir/gantry.yaml" ] || continue
	content="$(sed -n 's/^content:[[:space:]]*//p' "$dir/gantry.yaml" | head -n 1 | tr -d "\"'\r")"
	generated="$dir${content:-docs/design}/generated"
	[ -d "$generated" ] || continue
	while IFS= read -r -d '' src; do
		rel="${src#"$generated"/}"
		mkdir -p "$(dirname "$CONTENT_DIR/examples/$name/$rel")"
		NAME="$name" perl -0pe '
			s/\A(?:<!--.*?-->\s*)*# ([^\n]+)\n+//s or die "$ARGV: a generated page opens with its # heading\n";
			my $h = $1; (my $q = $h) =~ s/(["\\])/\\$1/g;
			$_ = "---\ntitle: \"$ENV{NAME}: $q\"\nsidebar:\n  label: \"$q\"\neditUrl: false\n---\n\n$_";
		' "$src" > "$CONTENT_DIR/examples/$name/$rel"
		printf '%s\t%s\t%s\n' "$CONTENT_DIR/examples/$name/$rel" "examples/$name/${content:-docs/design}/generated/$rel" "" >> "$PAGES"
	done < <(find "$generated" -name '*.md' -print0)
done

# Each published page, in place:
#   - a page with no front matter that opens with "# Title" gets that title
#     as front matter (Starlight requires one, and shows it as the H1);
#   - its "Edit page" link opens its source (Starlight's editLink.baseUrl
#     points into website/), unless it already says where;
#   - its links relative to its place in the repository become site URLs
#     when they name a page the site publishes (docs/guides/app.md ->
#     /guides/app/, docs/rules/<id>.md -> /rules/<id>/, an example's
#     generated/ledger.md -> /examples/<name>/ledger/), else GitHub URLs
#     (blob for a file, tree for a directory), so docs/ reads correctly both
#     on GitHub and on the site;
#   - every pinned release names the one the site was built for: the
#     Action's `version: vX.Y.Z`, `cmd/gantry@vX.Y.Z`, `release download
#     vX.Y.Z` and a download snippet's `v=X.Y.Z`. docs/ itself keeps its own
#     pins.
published="$(IFS='|'; echo "${SECTIONS[*]}|rules")"
while IFS=$'\t' read -r page src edit; do
	SRC="$src" EDIT_URL="$edit" REPO_ROOT="$REPO_ROOT" CONTENT_DIR="$CONTENT_DIR" GITHUB="$GITHUB" PUBLISHED="$published" \
		perl -0pi -e '
			use strict; use warnings;
			my $src = $ENV{SRC};
			if (!/\A---\n/) {
				s/\A# ([^\n]+)\n+// or die "$src: a page needs front matter or a first line \"# Title\"\n";
				my $title = $1; $title =~ s/\\/\\\\/g; $title =~ s/"/\\"/g;
				$_ = "---\ntitle: \"$title\"\n---\n\n$_";
			}
			s/\A---\n/---\neditUrl: $ENV{EDIT_URL}\n/ if $ENV{EDIT_URL} ne "" && !/\A---\n(?:(?!---\n).*\n)*?editUrl:/;
			(my $dir = $src) =~ s{/[^/]+$}{};
			my $resolve = sub {
				my ($target) = @_;
				return undef if $target =~ m{^(?:[a-z][a-z0-9+.-]*:|#|/)}i;
				my ($path, $frag) = $target =~ /^([^#]*)(#.*)?$/;
				$frag //= "";
				my @parts;
				for my $p (split m{/}, "$dir/$path") {
					next if $p eq "" || $p eq ".";
					if ($p eq "..") { die "$src: link $target leaves the repository\n" unless @parts; pop @parts; next }
					push @parts, $p;
				}
				my $repo = join "/", @parts;
				if ($repo =~ m{^docs/($ENV{PUBLISHED})/([^/]+)\.md$}) {
					my ($section, $name) = ($1, $2);
					return "/$section/$name/$frag" if -e "$ENV{CONTENT_DIR}/$section/$name.md";
				}
				if ($repo =~ m{^examples/([^/]+)/.+?/generated/(.+)\.md$}) {
					my ($example, $page) = ($1, $2);
					return "/examples/$example/$page/$frag" if -e "$ENV{CONTENT_DIR}/examples/$example/$page.md";
				}
				die "$src: link $target names $repo, which is not in the repository\n" unless -e "$ENV{REPO_ROOT}/$repo";
				my $kind = -d "$ENV{REPO_ROOT}/$repo" ? "tree" : "blob";
				return "$ENV{GITHUB}/$kind/main/$repo$frag";
			};
			# Inline links and images, outside fenced code.
			my @chunks = split /(^```.*?^```[^\n]*\n)/ms, $_;
			for my $c (@chunks) {
				next if $c =~ /^```/;
				$c =~ s{\]\(([^)\s]+)\)}{ my $t = $1; my $r = $resolve->($t); "](" . ($r // $t) . ")" }ge;
			}
			$_ = join "", @chunks;
		' "$page"
	if [ "$VERSION" != dev ]; then
		GANTRY_VERSION="$VERSION" perl -pi -e '
			my $v = $ENV{GANTRY_VERSION}; (my $bare = $v) =~ s/^v//;
			s/(\bversion: )v\d+\.\d+\.\d+\b/$1$v/g;
			s{(\bcmd/gantry\@)v\d+\.\d+\.\d+\b}{$1$v}g;
			s/(\brelease download )v\d+\.\d+\.\d+\b/$1$v/g;
			s/(\bv=)\d+\.\d+\.\d+\b/$1$bare/g;
		' "$page"
	fi
done < "$PAGES"

# JSON Schemas, byte for byte: each internal/schema/<kind>.schema.json at
# /schema/v1/<kind>.json, where its $id points.
rm -rf "$PUBLIC_DIR/schema"
mkdir -p "$PUBLIC_DIR/schema/v1"
for f in "$REPO_ROOT"/internal/schema/*.schema.json; do
	kind="$(basename "$f" .schema.json)"
	cp "$f" "$PUBLIC_DIR/schema/v1/$kind.json"
done

# Brand assets (docs/brand/README.md).
mkdir -p "$ASSETS_DIR" "$PUBLIC_DIR/fonts"
for f in favicon.svg gantry-icon.svg gantry-icon-180.png gantry-logo.svg gantry-diagram.svg; do
	cp "$REPO_ROOT/docs/brand/$f" "$PUBLIC_DIR/$f"
done
# The 1200 x 630 social card, from the shared site kit (ui-jig site-design).
cp "$WEBSITE_DIR/node_modules/@uijig/site-kit/src/social/gantry.png" "$PUBLIC_DIR/social-card.png"
for f in gantry-logo.svg gantry-logo-light.svg inter.woff2 jetbrains-mono.woff2; do
	cp "$REPO_ROOT/docs/brand/$f" "$ASSETS_DIR/$f"
done
cp "$REPO_ROOT/docs/brand/inter-OFL.txt" "$REPO_ROOT/docs/brand/jetbrains-mono-OFL.txt" "$PUBLIC_DIR/fonts/"

# The web app, served from /app/.
rm -rf "$PUBLIC_DIR/app"
if [ -d "$REPO_ROOT/web/app/dist" ]; then
	cp -R "$REPO_ROOT/web/app/dist" "$PUBLIC_DIR/app"
	rm -rf "$PUBLIC_DIR/app/.vite"
	# Source maps are for debugging a local build, not for publishing.
	find "$PUBLIC_DIR/app" -name '*.map' -delete
else
	echo "[sync-content] web/app/dist is missing: /app/ will not be published (make wasm, then cd web && pnpm build)" >&2
fi

# The community pages: each file's text below its "# Title" line, which
# becomes the page title; "Edit page" opens the file itself. A file the
# repository does not have has no page (astro.config.mjs leaves it out of
# the sidebar too).
community() {
	local file="$1" slug="$2" description="$3" title
	[ -f "$REPO_ROOT/$file" ] || return 0
	# The first line less "# " and any CR (a CRLF checkout), written as a
	# YAML double-quoted string with backslashes and quotes escaped.
	title="$(head -n 1 "$REPO_ROOT/$file" | tr -d '\r' | sed -n 's/^# //p')"
	if [ -z "$title" ]; then
		echo "[sync-content] $file must open with a # title line" >&2
		exit 1
	fi
	{
		echo '---'
		printf 'title: "%s"\n' "$(printf '%s' "$title" | sed -e 's/\\/\\\\/g' -e 's/"/\\"/g')"
		echo "description: $description"
		echo "editUrl: $GITHUB/edit/main/$file"
		echo '---'
		tail -n +2 "$REPO_ROOT/$file" | tr -d '\r'
	} > "$CONTENT_DIR/$slug.md"
}
community CONTRIBUTING.md contributing "How to report a problem or ask for a feature, and the license your contributions are under."
community SECURITY.md security "How to report a vulnerability in Gantry privately, through GitHub, and what to expect after you do."
community CODE_OF_CONDUCT.md code-of-conduct "The code of conduct for everyone taking part in Gantry's community, and how it is enforced."

# The license page: the explainer, then the license text.
{
	cat "$WEBSITE_DIR/src/agpl.md"
	echo
	echo '## The license text'
	echo
	echo "This is the [LICENSE]($GITHUB/blob/main/LICENSE) file in the repository, unchanged."
	echo
	# `wrap`: the licence lines are wider than a phone, and a code block
	# that scrolls sideways is a scrollable region axe requires to be
	# keyboard-focusable. Wrapped, it never scrolls.
	# `preserveIndent=false`: the licence's indentation only centres its
	# headings, and kept as a hanging indent it is wider than a phone and
	# widens every line of the block with it.
	echo '```text wrap preserveIndent=false'
	cat "$REPO_ROOT/LICENSE"
	echo '```'
} > "$CONTENT_DIR/agpl.md"

# The blog: each post's directory, its index.md as blog/<slug>.md (the pass
# below moves it back to blog/<slug>/index.md), "Edit page" opening its source.
for dir in "$WEBSITE_DIR"/blog/*/; do
	[ -f "$dir/index.md" ] || continue
	slug="$(basename "$dir")"
	mkdir -p "$CONTENT_DIR/blog/$slug"
	cp -R "$dir". "$CONTENT_DIR/blog/$slug/"
	rm "$CONTENT_DIR/blog/$slug/index.md"
	rmdir "$CONTENT_DIR/blog/$slug" 2>/dev/null || true
	EDIT_URL="$GITHUB/edit/main/website/blog/$slug/index.md" perl -0pe 's/\A---\n/---\neditUrl: $ENV{EDIT_URL}\n/ unless /\A---\n(?:(?!---\n).*\n)*?editUrl:/' \
		"$dir/index.md" > "$CONTENT_DIR/blog/$slug.md"
done

# Sagegrouse checks the published front matter in <slug>/index.md files.
# Starlight derives the same route from an index file as from <slug>.md.
find "$CONTENT_DIR" -type f -name '*.md' -print0 > "$PAGES"
while IFS= read -r -d '' page; do
	slug="${page%.md}"
	mkdir -p "$slug"
	mv "$page" "$slug/index.md"
done < "$PAGES"

echo "[sync-content] done"
