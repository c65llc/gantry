# SPDX-License-Identifier: AGPL-3.0-only
# Copyright 2026 C65 LLC

SHELL := /bin/bash

COVERAGE_MIN  ?= 95
COVERPROFILE  := coverage.out
# golangci-lint from PATH, else where `go install` puts it.
GOLANGCI_LINT ?= $(or $(shell command -v golangci-lint 2>/dev/null),$(shell go env GOPATH)/bin/golangci-lint)

.DEFAULT_GOAL := help

.PHONY: help ci test cover lint wasm-vet wasm web-install web-test web-e2e web-e2e-run vscode-test vscode-package desktop-cli desktop-app desktop-test desktop-build desktop-bundle fmt-check tidy-check spdx build examples-check app-chrome-check design-check site site-test

help: ## Show this help message
	@echo "Available targets:"
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-20s\033[0m %s\n", $$1, $$2}'

ci: browser-gate-check merge-queue-check fmt-check spdx lint wasm-vet test cover tidy-check examples-check ## The Go gate; mirrors ci.yml's test and lint jobs (the web job is make web-test, which runs the e2e too)

test: ## Run every test with the race detector and write coverage.out
	go test -race -coverprofile=$(COVERPROFILE) ./...

# Each package's share of coverage.out is fed to `go tool cover -func`, whose
# "total:" line is that package's statement-weighted coverage. Then every
# package `go list` reports with non-test Go files but that is absent from
# coverage.out is instrumented on its own: if that profile has any block, the
# package has statements nobody measured, and fails; if not (only
# declarations), it has nothing to cover and is skipped.
cover: test ## Fail if any package is under $(COVERAGE_MIN)% statement coverage
	@set -euo pipefail; \
	tmp=$$(mktemp -d); trap 'rm -rf "$$tmp"' EXIT; \
	mode=$$(head -n 1 $(COVERPROFILE)); \
	pkgs=$$(tail -n +2 $(COVERPROFILE) | sed -E 's|/[^/]+\.go:.*||' | sort -u); \
	fail=0; \
	for pkg in $$pkgs; do \
		{ echo "$$mode"; tail -n +2 $(COVERPROFILE) | awk -v pkg="$$pkg" '{ d = $$1; sub(/:.*/, "", d); sub(/\/[^\/]+$$/, "", d); if (d == pkg) print }'; } > "$$tmp/p.out"; \
		pct=$$(go tool cover -func="$$tmp/p.out" | awk '/^total:/ { sub(/%/, "", $$NF); print $$NF }'); \
		if awk -v p="$$pct" -v m="$(COVERAGE_MIN)" 'BEGIN { exit !(p + 0 < m + 0) }'; then \
			printf 'FAIL %6s%%  %s\n' "$$pct" "$$pkg"; fail=1; \
		else \
			printf 'ok   %6s%%  %s\n' "$$pct" "$$pkg"; \
		fi; \
	done; \
	listed=$$(go list -f '{{if .GoFiles}}{{.ImportPath}}{{end}}' ./...); \
	for pkg in $$listed; do \
		if printf '%s\n' "$$pkgs" | grep -qxF -- "$$pkg"; then continue; fi; \
		go test -count=1 -run '^$$' -coverprofile="$$tmp/m.out" "$$pkg" > /dev/null; \
		if [ -n "$$(tail -n +2 "$$tmp/m.out")" ]; then \
			printf 'FAIL  absent  %s (has statements, but is not in $(COVERPROFILE))\n' "$$pkg"; fail=1; \
		else \
			printf 'ok         -  %s (no statements)\n' "$$pkg"; \
		fi; \
	done; \
	if [ "$$fail" -ne 0 ]; then echo "cover: packages above are under $(COVERAGE_MIN)% or unmeasured" >&2; exit 1; fi

lint: ## golangci-lint with .golangci.yml; any finding fails
	$(GOLANGCI_LINT) run

fmt-check: ## Fail if gofmt would change any file, or cannot read one
	@set -euo pipefail; \
	files=(); \
	while IFS= read -r -d '' f; do if [ -f "$$f" ]; then files+=("$$f"); fi; done \
		< <(git ls-files -z --cached --others --exclude-standard -- '*.go'); \
	if [ "$${#files[@]}" -eq 0 ]; then exit 0; fi; \
	out=$$(gofmt -l -- "$${files[@]}") || { echo "fmt-check: gofmt failed" >&2; exit 1; }; \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

tidy-check: ## Fail if go.mod or go.sum is untidy, uncommitted or untracked
	@set -euo pipefail; \
	go mod tidy -diff || { echo "tidy-check: run go mod tidy" >&2; exit 1; }; \
	st=$$(git status --porcelain -- go.mod go.sum); \
	if [ -n "$$st" ]; then echo "tidy-check: go.mod or go.sum is not committed:"; echo "$$st"; exit 1; fi

spdx: ## Fail if any Go or TypeScript file lacks the SPDX and copyright header
	./scripts/check-spdx.sh

build: ## Build the CLI to bin/gantry
	go build -o bin/gantry ./cmd/gantry

# Each example is a real project: it must lint clean under --strict and its
# generated pages must be current.
examples-check: build ## Lint --strict and generate --check every project under examples/
	@set -euo pipefail; \
	for d in examples/*/; do \
		echo "examples-check: $$d"; \
		./bin/gantry --dir "$$d" lint --strict > /dev/null || { ./bin/gantry --dir "$$d" lint --strict; exit 1; }; \
		./bin/gantry --dir "$$d" generate --check; \
	done

# The app's chrome (web/app/airframe.yaml) extends Airframe's app-design base
# by path (extends.path), pinned at the same release's commit.
AIRFRAME_APP := go run github.com/c65llc/airframe/cmd/airframe@v0.25.0

app-chrome-check: ## Check the app's chrome tokens: lint, and web/app/src/generated/chrome.css current
	$(AIRFRAME_APP) --root web/app lint --strict
	$(AIRFRAME_APP) --root web/app build --check

# GANTRY_BASE is what gantry lint's history rules compare with (--base),
# such as ruling-edited-without-amendment: origin/main by default, the
# pull request's base or the push's previous commit in CI. A base this
# checkout does not have (a shallow clone, a new branch's first push) is
# said and skipped rather than failing as base-unavailable.
GANTRY_BASE ?= origin/main

design-check: build app-chrome-check ## Check the website's tokens and rulings (ui-jig site-design), the screen registry and rulings in this repository (history rules against GANTRY_BASE)
	airframe --root website lint --strict
	airframe --root website build --check
	./bin/gantry --dir website lint --strict
	starboard lint --strict
	@base='$(GANTRY_BASE)'; \
	if [ -n "$$base" ] && git rev-parse --verify --quiet "$$base^{commit}" >/dev/null; then \
	  echo "./bin/gantry lint --strict --base $$base"; \
	  ./bin/gantry lint --strict --base "$$base"; \
	else \
	  echo "design-check: no base $${base:-given} in this checkout, so gantry lint runs without --base (the history rules are skipped)"; \
	  ./bin/gantry lint --strict; \
	fi

WASM_DIST := web/core/dist
WASM_ENV := GOOS=js GOARCH=wasm GOEXPERIMENT=nojsonv2

# The js/wasm entry point builds only for GOOS=js, so the plain `go vet`
# in golangci-lint never sees it. The bridge uses the smaller classic JSON
# implementation, as Airframe does. Test its linked packages with that same
# implementation and keep the native CLI on the default compiler settings.
wasm-vet: ## Vet the WebAssembly entry point and test its linked packages with classic JSON
	$(WASM_ENV) go vet ./cmd/gantry-wasm/...
	@! $(WASM_ENV) go list -deps ./cmd/gantry-wasm | grep -E '^encoding/json/(v2|jsontext)$$' \
		|| { echo "gantry.wasm links json/v2; build it with WASM_ENV" >&2; exit 1; }
	GOEXPERIMENT=nojsonv2 go test $$($(WASM_ENV) go list -deps -f '{{if not .Standard}}{{.ImportPath}}{{end}}' ./cmd/gantry-wasm | grep -E '^github.com/c65llc/gantry/(core|internal/)')

# wasm_exec.js is the JavaScript half of Go's js/wasm ABI, so it is copied
# from the same toolchain that builds gantry.wasm. Optimize the module with
# Binaryen using only the Wasm features emitted by Go. Keep O1 with the first
# shrink level: higher shrink levels reduce raw bytes but grow the compressed
# Go module. This combination meets both existing transfer-size budgets.
wasm: web-install ## Build and optimize gantry.wasm and copy the matching wasm_exec.js
	@mkdir -p $(WASM_DIST)
	@set -e; \
	raw="$(WASM_DIST)/gantry.raw.wasm"; \
	trap 'rm -f "$$raw"' EXIT; \
	$(WASM_ENV) go build -trimpath -ldflags="-s -w" -o "$$raw" ./cmd/gantry-wasm; \
	(cd web && pnpm exec wasm-opt \
	  --enable-bulk-memory --enable-nontrapping-float-to-int --enable-mutable-globals --enable-sign-ext \
	  -O1 --shrink-level=1 ../"$$raw" -o ../$(WASM_DIST)/gantry.wasm)
	cp "$$(go env GOROOT)/lib/wasm/wasm_exec.js" $(WASM_DIST)/wasm_exec.js

web-install: ## Install web/ dependencies from the committed lockfile
	cd web && pnpm install --frozen-lockfile

# The core tests compare the bundle against the CLI, so they need
# bin/gantry as well as the bundle. pnpm runs from inside web/: corepack
# picks the pnpm version from web/package.json there. The app's and the
# VS Code extension's unit tests drive the built core, so build comes
# before test. This, with web-e2e, is what the CI job `web` runs.
web-test: ## Lint, build and test the web/ workspace (with web/vscode's unit tests), then web/app's Playwright e2e
	node scripts/browser-gate.mjs -- $(MAKE) browser-web-test

browser-web-test: build wasm
	cd web && pnpm lint
	cd web && pnpm build
	cd web && pnpm test
	$(MAKE) web-e2e-run

# Playwright against `vite preview` of web/app's production build, in
# Chromium, WebKit and Firefox; the browsers are installed first.
web-e2e: ## Build web/ and run only web/app's Playwright e2e
	node scripts/browser-gate.mjs -- $(MAKE) browser-web-e2e

browser-web-e2e: build wasm
	cd web && pnpm build
	$(MAKE) web-e2e-run

web-e2e-run:
	cd web/app && pnpm exec playwright install chromium webkit firefox
	cd web/app && pnpm e2e

# The extension's integration tests, in VS Code 1.105.0 (engines.vscode's
# floor), which @vscode/test-electron downloads to web/vscode/.vscode-test/
# on the first run. VS Code needs a display: CI runs this under xvfb-run.
vscode-test: ## Build web/vscode and run its integration tests in VS Code 1.105.0
	node scripts/browser-gate.mjs -- $(MAKE) browser-vscode-test

browser-vscode-test: build wasm
	cd web/vscode && pnpm run test:integration

# The extension as web/vscode/gantry-vscode-$(VERSION).vsix, with its SHA-256
# in web/vscode/gantry-vscode.sha256 (a line `sha256sum -c` reads). release.yml
# passes the tag without its v; `vsce package <version>` stamps it into the
# .vsix without touching the committed package.json. --no-dependencies:
# esbuild bundles everything. The root LICENSE is copied in (gitignored) so
# the .vsix carries it. scripts/check-vsix.sh checks the result.
VERSION ?= 0.0.0-dev
vscode-package: build wasm ## Package web/vscode as gantry-vscode-$(VERSION).vsix, with its SHA-256
	rm -f web/vscode/gantry-vscode-*.vsix web/vscode/gantry-vscode.sha256
	cd web/vscode && pnpm run build
	cp LICENSE web/vscode/LICENSE
	cd web/vscode && pnpm exec vsce package $(VERSION) --no-dependencies --no-update-package-json --no-git-tag-version --out gantry-vscode-$(VERSION).vsix
	cd web/vscode && (sha256sum gantry-vscode-$(VERSION).vsix 2>/dev/null || shasum -a 256 gantry-vscode-$(VERSION).vsix) > gantry-vscode.sha256

# The desktop app (web/desktop): Tauri serves web/app's PWA build from
# web/app/dist, and tauri::generate_context! embeds it when the Rust
# compiles, so the PWA is built (with web/core, through pnpm's `...`)
# before any cargo command. The Rust is pinned in Cargo.lock: --locked.
DESKTOP_CRATE := web/desktop/src-tauri/Cargo.toml

# The gantry CLI the app carries (bundle.externalBin), which File →
# Install Command Line Tools… puts on PATH, built for this machine at
# VERSION.
desktop-cli: ## Build the CLI the desktop app carries into web/desktop/src-tauri/binaries
	sh scripts/build-desktop-cli.sh $(VERSION)

desktop-app: wasm desktop-cli
	cd web && pnpm --filter "@c65llc/gantry-app..." build

desktop-test: desktop-app ## Test the desktop app: cargo test in web/desktop/src-tauri, then the tauri host's and the Ingest prompt's Vitest in web/app
	cargo test --locked --manifest-path $(DESKTOP_CRATE)
	cd web/app && pnpm exec vitest run test/unit/host-tauri.test.ts test/unit/tauri-messages.test.ts test/unit/ingest.test.ts test/unit/badge.test.ts

desktop-build: desktop-app ## Build the desktop app's bundles for this OS (pnpm tauri build), unsigned
	cd web/desktop && pnpm tauri build

# One bundle kind (BUNDLES: dmg, nsis or appimage) at VERSION, which overrides
# tauri.conf.json's version for this build only, so a release commits no
# version bump. The bundle lands in web/desktop/src-tauri/target/release/bundle/.
# release.yml and CI's desktop-bundle job run this; unsigned.
desktop-bundle: desktop-app ## Build one desktop bundle: make desktop-bundle BUNDLES=dmg|nsis|appimage VERSION=x.y.z
	cd web/desktop && pnpm tauri build --bundles $(BUNDLES) --config '{"version":"$(VERSION)"}'

# The website (gantry.uijig.com): Astro and Starlight in website/, its own
# pnpm project (pnpm runs inside website/). The web app is built first
# because the site publishes it at /app/; scripts/sync-content.sh copies the
# docs, the app and the brand in before `astro build`, and
# scripts/csp-postbuild.mjs renders the CSP after it.
site: build wasm ## Build gantry.uijig.com into website/dist
	cd web && pnpm build
	cd website && pnpm install --frozen-lockfile
	cd website && pnpm build

# The site's checks: publish.yml's guards against fixture trees, the CSP and
# link checkers' own tests, the unit tests,
# site-check (the site against bin/gantry and the repository) and its own
# test on a broken copy of the build, check-links
# (every internal link and image) and the Playwright e2e in Chromium.
site-test: ## Build the site, then run its checks and its Playwright e2e (Chromium)
	node scripts/browser-gate.mjs -- $(MAKE) browser-site-test

browser-site-test: site
	bash scripts/test-publish-guards.sh
	bash website/scripts/test-csp-postbuild.sh
	bash website/scripts/test-check-links.sh
	cd website && pnpm test:unit
	node website/scripts/site-check.mjs
	bash website/scripts/test-site-check.sh
	node website/scripts/check-links.mjs
	cd website && pnpm exec playwright install chromium
	cd website && pnpm e2e

.PHONY: browser-web-test browser-web-e2e browser-vscode-test browser-site-test

.PHONY: merge-queue-check
merge-queue-check: ## Verify merge-group events and routing
	node --test scripts/merge-queue.test.mjs

.PHONY: browser-gate-check
browser-gate-check: ## Verify shared resource lifecycle and module coverage
	cd web && node --test --experimental-test-coverage --test-coverage-include=../scripts/browser-queue.mjs --test-coverage-lines=95 ../scripts/browser-gate.test.mjs
