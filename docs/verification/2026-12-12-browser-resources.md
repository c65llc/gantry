# Cooperative local browser resources

Part of c65llc/starboard#139.

Public web, browser, website and VS Code integration test commands acquire the
same cooperative loopback resource (127.0.0.1:43897) as Starboard. Nested commands
verify inherited ownership; independent checkouts wait without stopping another
process. Both scripts are byte-identical across all three apps and checked by
the existing shared-shell manifest. No dependency, lockfile, assertion, timeout,
capability guard, retry or test catalog changes.

The native-entry regression failed before the wrapper existed. All eight
subprocess tests pass on Node 24/macOS. At `b5656d3`, full `make ci web-test`
passed: Go race/coverage/lint/WASM/example checks, CLI/WASM/production/embed
builds, lint/type checks, 50 core + 512 app + 172 extension units, and 207
browser passes with 12 existing capability skips. All three shared-shell
manifests are byte-identical. The full gate waited until Airframe finished
before starting, demonstrating independent cross-repository ownership.
The website and native VS Code integration gates were not run locally;
current-head Codex review and all required cloud CI remain required.
Windows whole-tree cleanup and native desktop interaction are not locally
verified. Old checkouts and commands that bypass these entry points do not
cooperate. SIGKILL orphan supervision is outside this protocol.

Codex found an interrupted Make/pnpm child could exit before its descendants.
A regression reproduced the next gate entering during a grandchild's delayed
SIGTERM cleanup. The coordinator now retains the lease until the interrupted
Unix process group exits. All nine subprocess tests and 19 shared-shell hash
checks pass after this fix; the same files and hashes are applied in all apps.
The application builds/browser evidence above precedes this signal-only fix.

The subsequent Linux review reproduced a container PID 1 retaining an exited
zombie, so kill(group, 0) alone could wait forever. Linux now reads /proc state
and ignores Z/X members while retaining live descendants. Parser regressions
cover live/stopped/sleeping processes, zombies, unrelated groups and command
names containing parentheses. All ten subprocess/state tests and 21 manifest
checks pass locally; actual Linux /proc behavior awaits cloud verification.
No system command or third-party dependency is added.
