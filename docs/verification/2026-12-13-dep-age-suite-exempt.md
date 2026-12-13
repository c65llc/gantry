# Dependency age: suite packages exempt

The maintainer decided on 2026-12-13 that packages published from the
c65llc and dalbrecht repositories skip the 3-day `minimumReleaseAge` rule
in every uijig repository: `@sagegrouse/*`, `@uijig/*` and `@c65llc/*`.
They ship in step with these repositories, and pnpm 12 enforces the age
rule even on a `--frozen-lockfile` install, so each release would otherwise
block installs for three days.

Change: `minimumReleaseAgeExclude` beside every `minimumReleaseAge: 4320`
except `website/pnpm-workspace.yaml`, which the Sagegrouse site port
changes in its own PR, and `website/deploy/pnpm-workspace.yaml`, the
hash-pinned deploy project (`publish.yml` refuses any unreviewed change), which
installs only wrangler and none of the suite's packages. The 3-day rule is unchanged for every other package.

Verified: `pnpm install --frozen-lockfile --ignore-scripts` passes in each
changed project, and no lockfile changes.
