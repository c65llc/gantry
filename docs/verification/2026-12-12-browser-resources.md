# Cooperative local browser resources

Part of c65llc/starboard#139.

Public web, browser, website and VS Code integration test commands acquire the
same cooperative loopback resource (127.0.0.1:43897) as Starboard. Nested commands
verify inherited ownership; independent checkouts wait without stopping another
process. Both scripts are byte-identical across all three apps and checked by
the existing shared-shell manifest. No dependency, lockfile, assertion, timeout,
capability guard, retry or test catalog changes.

The native-entry regression failed before the wrapper existed. All eight
subprocess tests now pass on Node 24/macOS. Full project gates are pending.
Windows whole-tree cleanup and native desktop interaction are not locally
verified. Old checkouts and commands that bypass these entry points do not
cooperate. SIGKILL orphan supervision is outside this protocol.
