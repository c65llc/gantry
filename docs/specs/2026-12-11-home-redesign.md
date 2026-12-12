# Gantry home page redesign

- Status: Implemented; pending review
- Related: #123

The approved comp leads with a real app screenshot, a separate foreground app
icon and supporting preview, and an app CTA. Command-line and CI checks form a
secondary strip. Below the fold, a linked three-tool diagram explains tokens →
screens → decisions and the feedback from rulings into the design system.

Screenshots and icons remain independent local assets. Motion plays once on
load and on pointer/keyboard entry, never loops while idle, and respects reduced
motion. Existing docs, downloads, release history and workflow sections remain.
The layout must work from 320px through desktop with visible keyboard focus and
no accessibility or CSP regressions. The approved comp is the visual reference.
