# Same-project links verification

The macOS workspace defaults to search in the open app. Enable **Include
linked project records** to search records published by the other apps for
the same folder. A contextual reference offers a link when its record is
available in that catalog.

The native entry point scopes the cache with the opened-project handle.
Every destination belongs to one of the three installed apps. The receiving
app checks the pending record against its current model before navigating.
A project switch or close withdraws the departed project’s records before
the bridge publishes another catalog.

## Automated checks

- `make desktop-test` builds the desktop app and exercises its native
  permission rules, cache isolation, atomic handoff, expiry and host tests.
- Run `pnpm lint` from `web/` for ESLint and the workspace typechecks.
- Run `pnpm exec vitest run test/unit/suite-catalog.test.ts
  test/unit/shared-shell.test.ts test/unit/studio.test.ts
  test/unit/studio-titlebar.test.ts` from `web/app/` for serialized publishing,
  current-project search, Unicode bounds, late-result handling, closed-project
  withdrawal, and reopening a project while its withdrawal is pending.

## Native integration still to verify

Open the same disposable Greenhouse folder in the three installed macOS apps.
In the search palette, verify that peer records appear after enabling linked
records. Follow the Airframe Button component's Gantry ruling and confirm
that Gantry selects the matching ruling. Open another project and repeat
the search to confirm that Greenhouse records are absent. Complete this
walk through the installed apps’ normal bundle IDs.

Part of [UI Jig #37](https://github.com/c65llc/ui-jig/issues/37).
