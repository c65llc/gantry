---
id: tabs
noun: Tabs
status: ruled
owner: system
cells:
  web: "The selected tab is underlined."
  ios: "The selected tab is filled."
  android: "The selected tab has an indicator pill."
assertions:
  - {kind: unit-test, ref: "tabs › shows the selected tab", platform: web}
  - {kind: ui-test, ref: TabsUITests.testSelectedTabIsMarked, platform: ios}
  - {kind: ui-test, ref: TabsTest.selectedTabIsMarked, platform: android}
---
Whichever tab is showing must be the one that looks selected.
