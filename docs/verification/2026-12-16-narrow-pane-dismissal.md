# Narrow pane verification

Part of c65llc/airframe#319. Shared AppShell and its corresponding manifest entry updated identically
in all three isolated sibling checkouts. Gantry has pre-existing newer studio
and suite-catalog entries; those unrelated manifest entries are preserved. Airframe's original authoring regression
failed before the shared fix. No dependencies, policy exceptions or jobs added.

Local full web build/lint/unit gate passed. Focused shared-pane dismissal and
existing shell checks: 32 passed, zero skipped/flaky/unexpected, in the
repository's Chromium and WebKit projects, including Axe and focus assertions.
The existing Firefox project does not select these specs; no Firefox acceptance
is claimed for this sibling. Airframe independently exercises all three browsers.

Gantry full web-test also ran its existing complete E2E lane: 257 passed, 12
existing capability skips. No skip or timeout was added by this change.

Evidence: /private/tmp/corten-buildout.8CY781/native-contract-validation/
gantry-narrow-full-web-test.log and gantry-narrow-e2e-results.json.
Browser plugin not available; used the existing production-build Playwright lane.

Not verified: packaged native windows/file pickers or every sibling editing flow.
