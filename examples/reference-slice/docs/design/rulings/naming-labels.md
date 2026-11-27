---
id: naming-labels
noun: Naming labels
status: ruled
apps: all
owner: system
cells:
  web: "n/a: the web app is not part of this slice"
  macos: "Window titles use the short name, written as one word."
  ios: "Navigation titles use the short name, written as one word."
  android: "n/a: the Android app is not part of this slice"
  windows: "n/a: the Windows app is not part of this slice"
box: {compact: 44, standard: 28, relaxed: 28}
states: [rest]
touch: 44
dark-edge: None; a label has no edge.
tokens: [--label-font]
assertions:
  - {kind: ui-test, ref: NamingLabelsIOSTests.testChromeUsesTheShortName, platform: ios}
  - {kind: ui-test, ref: NamingLabelsMacTests.testWindowTitleUsesTheShortName, platform: macos}
---
Chrome uses the short name in one word. Prose a reader sees, such as an About
pane, spells the full name with spaces.
