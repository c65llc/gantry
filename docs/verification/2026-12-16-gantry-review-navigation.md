# Gantry review navigation verification

Gantry’s integrated browser run covered 72 tests in Chromium, WebKit, and
Firefox. It exercised the redesigned workspaces together with the native
shell through the desktop bridge fixture.

- Ledger restored its status, app, text filter, and selected ruling when
  Back returned from Compare. The amendment shortcut opened the correct
  ruling, and typing in the filter stayed within the field.
- Passes opened New pass from a focused workspace and returned focus after
  Cancel. The existing CLI parity test verified that filing writes the
  same record as `gantry new pass`.
- Compare handled mode, backdrop, and discrepancy shortcuts in the work
  area. Focus in the project toolbar kept those keys available to the
  toolbar. A desktop bridge case exercised local palette search, the
  expanded Compare canvas, and pane restoration after Back.
- The workspace and evidence routes passed axe checks in both themes.
  The evidence checks included a recorded pass with previewable images,
  a missing-pass route, and a comparison selected by frame and by label.

Packaged operating-system menu and picker interaction were outside this
browser verification.
