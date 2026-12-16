# Gantry review design verification

The Starboard registry follows the Gantry review workflow through Ledger,
Defects, Passes, capture intake, and Compare. The Compare wireframe gives the
canvas its own expanding region and wraps its controls on narrow screens.
The shared project window shows the open folder and local search in its titlebar.

- Starboard v0.11.0 regenerated the app map, screen catalog, and narrow and
  wide wireframes. `starboard lint --strict` reported zero errors and
  warnings. `starboard generate --check` confirmed that the generated assets
  match the source.
- Gantry review pass 038 used the application’s review screens and verified
  four capture hashes. Its defects track the comparison wipe, capture
  metadata confirmation, and native Compare pane layout.
- Validation here covers the saved design model. Native file selection and
  shipped screenshots have their own application and marketing checks.
