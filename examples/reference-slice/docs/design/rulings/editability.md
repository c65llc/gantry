---
id: editability
noun: Editability
status: ruled
apps: all
owner: os
cells:
  web: "n/a: the web app is not part of this slice"
  macos: "Click the text to edit it in place."
  ios: "Tap the text to edit it in place."
  android: "n/a: the Android app is not part of this slice"
  windows: "n/a: the Windows app is not part of this slice"
box: {compact: 44, standard: 32, relaxed: 32}
states: [reading, editing]
touch: 44
dark-edge: No edge; the field has no border in either appearance.
tokens: [--field-h]
assertions:
  - {kind: ui-test, ref: EditabilityIOSTests.testTapEntersEditing, platform: ios}
  - {kind: ui-test, ref: EditabilityMacTests.testClickEntersEditing, platform: macos}
---
Text that can be edited should look like text. The platform's own gesture
(a tap, a click) starts editing, and no separate edit mode is needed.
