#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC
#
# sync-content.sh — copy what the site publishes from the repository into
# website/ before every build (prebuild) and dev server (predev). Nothing it
# writes is committed (.gitignore); the repository's own files are the only
# source:
#
#   docs/{getting-started,concepts,reference,guides}/*.md
#                       -> src/content/docs/<section>/, each page given
#                          front matter (a page that opens with "# Title"
#                          has it moved into a title), an editUrl naming
#                          its source, the release's version in its pins,
#                          and its repository-relative links rewritten:
#                          to the page's URL on the site when the target is
#                          a published page, else to the file on GitHub
#   web/app/dist        -> public/app/, without dist/.vite (Vite's build
#                          metadata) or source maps, when the app has been built
#   CONTRIBUTING.md, SECURITY.md, CODE_OF_CONDUCT.md, where they exist
#                       -> src/content/docs/{contributing,security,code-of-conduct}.md,
#                          their # title moved into front matter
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
# under docs/. A link to a page in any other part of the repository goes to
# GitHub.
SECTIONS=(getting-started concepts reference guides)

echo "[sync-content] syncing docs, the app, the community pages, the license and the brand"

# The one version the site shows (scripts/version.mjs): GANTRY_VERSION,
# else the newest release tag, else "dev". It writes src/generated/version.json
# for the landing page.
VERSION="$(node "$SCRIPT_DIR/version.mjs" --write)"
echo "[sync-content] version: $VERSION"

mkdir -p "$CONTENT_DIR"

# Docs sections: only their Markdown pages.
for section in "${SECTIONS[@]}"; do
	rm -rf "${CONTENT_DIR:?}/$section"
	mkdir -p "$CONTENT_DIR/$section"
	find "$REPO_ROOT/docs/$section" -maxdepth 1 -name '*.md' -exec cp {} "$CONTENT_DIR/$section/" \;
done

# Each synced page, in place:
#   - a page with no front matter that opens with "# Title" gets that title
#     as front matter (Starlight requires one, and shows it as the H1);
#   - its "Edit page" link opens its source under docs/ (Starlight's
#     editLink.baseUrl points into website/);
#   - its links relative to its place in the repository become site URLs
#     (docs/guides/app.md -> /guides/app/) when they name a published page,
#     else GitHub URLs (blob for a file, tree for a directory), so docs/
#     reads correctly both on GitHub and on the site;
#   - every pinned release names the one the site was built for: the
#     Action's `version: vX.Y.Z`, `cmd/gantry@vX.Y.Z`, `release download
#     vX.Y.Z` and a download snippet's `v=X.Y.Z`. docs/ itself keeps its own
#     pins.
published="$(IFS='|'; echo "${SECTIONS[*]}")"
while IFS= read -r -d '' page; do
	rel="${page#"$CONTENT_DIR"/}"
	SRC="docs/$rel" EDIT_URL="$GITHUB/edit/main/docs/$rel" REPO_ROOT="$REPO_ROOT" GITHUB="$GITHUB" PUBLISHED="$published" \
		perl -0pi -e '
			use strict; use warnings;
			my $src = $ENV{SRC};
			if (!/\A---\n/) {
				s/\A# ([^\n]+)\n+// or die "$src: a page needs front matter or a first line \"# Title\"\n";
				my $title = $1; $title =~ s/\\/\\\\/g; $title =~ s/"/\\"/g;
				$_ = "---\ntitle: \"$title\"\n---\n\n$_";
			}
			s/\A---\n/---\neditUrl: $ENV{EDIT_URL}\n/ unless /\A---\n(?:(?!---\n).*\n)*?editUrl:/;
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
				return "/$1/$2/$frag" if $repo =~ m{^docs/($ENV{PUBLISHED})/([^/]+)\.md$};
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
done < <(for section in "${SECTIONS[@]}"; do find "$CONTENT_DIR/$section" -name '*.md' -print0; done)

# Brand assets (docs/brand/README.md).
mkdir -p "$ASSETS_DIR" "$PUBLIC_DIR/fonts"
for f in favicon.svg gantry-icon-180.png gantry-logo.svg gantry-diagram.svg; do
	cp "$REPO_ROOT/docs/brand/$f" "$PUBLIC_DIR/$f"
done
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
	rm -f "$CONTENT_DIR/$slug.md"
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

echo "[sync-content] done"
