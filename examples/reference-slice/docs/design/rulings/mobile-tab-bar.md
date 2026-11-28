---
id: mobile-tab-bar
noun: Mobile tab bar
status: ruled
apps: all
owner: split
cells:
  web: "n/a: the phone-width web app uses the bottom bar of the mobile shell"
  macos: "n/a: no compact width"
  ios: "App-drawn capsule of five destinations, with the accent circle for New to its right."
  android: "n/a: Android uses the system navigation bar"
  windows: "n/a: no compact width"
box: {compact: 54, standard: 54, relaxed: 54}
states: [rest, pressed, selected]
touch: 44
dark-edge: A 1px hairline at 12% white, so the capsule does not dissolve into a dark page.
tokens: [--tabbar-h, --tabbar-gap]
assertions:
  - {kind: ui-test, ref: TabBarIOSTests.testFiveDestinationsInOrder, platform: ios}
amendments:
  - date: 2026-09-15
    pass: "037"
    by: design
    summary: New is a prominent control to the right of the capsule.
    change: answer
    replaces: none
    assertions:
      - {kind: ui-test, ref: TabBarIOSTests.testFiveDestinationsInOrder, platform: ios}
---
The bar is one row of destinations. Putting New beside the capsule, not inside
it, keeps the five destinations a stable set that does not change position.
The bar is the Airframe component @component:tab-bar. Its height is
@token:tabbar-h and the space between destinations is @token:tabbar-gap.
