# sibling-unlisted: verification

Found while porting the uijig sites (site dogfood gap 18): removing a
repository's root airframe.yaml left the site-entry ruling's @component and
@token refs unchecked behind a `sibling-unchecked` info, until gantry.yaml
gained `airframe: [website]`.

- New tests `TestSiblingUnlistedNamesAnUnlistedAirframeProject` and
  `TestSiblingUnlistedIsQuietWhenRefsAreChecked` failed first, then pass.
- `go test ./...` passes; docs/rules and rule IDs still match both ways.
- `gantry lint --strict` at the root and with `--dir website`: 0 errors,
  0 warnings, 0 infos (gantry.yaml already names `website`).
- Codex P2 follow-up: `core.Scope` keeps each nested `airframe.yaml` the rule looks for (shared predicate `lint.NestedAirframeConfig`) when gantry.yaml names no `airframe` roots and there is no root airframe.yaml, so the web app and VS Code, which lint only scoped files, warn too. New `TestScopeKeepsUnlistedAirframeConfigs` and `TestScopedLintWarnsOfAnUnlistedAirframeProject` (scope then lint; both failed before). `go test ./...` passes.
