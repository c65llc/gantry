---
id: safe-area
noun: Safe area
status: ruled
owner: os
cells:
  web: "n/a: browsers inset their own chrome"
  ios: "Pin bars to the safe area, never to the screen edge."
  android: "n/a: the system insets the window"
assertions:
  - {kind: ui-test, ref: TabsUITests.testBarClearsTheHomeIndicator, platform: ios}
---
Anything pinned to an edge must clear what the device draws there.
