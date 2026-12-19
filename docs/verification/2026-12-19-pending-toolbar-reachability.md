# Pending toolbar verification

Related: c65llc/airframe#363. The original Airframe full browser run failed in
WebKit at 390px after open/Escape/resize. Its trace records scrollport pointer
interception and a closed panel after the eventual click. The candidate passes
the unchanged real interaction case in Chromium, WebKit and Firefox.

All three baseline shared manifests and every listed source digest were verified
before rollout. The identical shared AppShell delta moves the pending action out
of the controls scrollport. Matching styles retain narrow viewport anchoring.
The original pointer/download checks remain; subsequent keyboard checks verify
Escape, focus restoration and Enter reopening. Full exact-head gate evidence is
recorded per PR, including existing capability skips and any original failures.

Not verified by the focused browser result: complete packaged desktop/VS Code
interaction, assistive technologies, all locales/directions or broad environment
acceptance. Numeric constraint qualification remains separate in Airframe #362.
