# Fair shared browser admission

- **Related:** c65llc/starboard#171; #142
- **Status:** Integration under verification

Registered gates sharing a resource port receive ordered admission across
Starboard, Airframe and Gantry worktrees. A delayed older waiter keeps priority
over later registrations. Preserve the existing exclusive resource port, nested
owner identity, command exit status and descendant cleanup on interruption.
Do not stop a live job because it is slow or temporarily unobservable.

Keep the registration through command cleanup. Close the gate's own accepted
identity connections when releasing the resource so an idle peer cannot retain
a completed command's lease. Report original connection errors without killing
a healthy owner. The foundation owns waiter registration and probe cleanup.

Mixed versions remain exclusive; fair order applies among updated registered
gates. This is not a process supervisor and does not reclaim SIGKILL-orphaned
children. No dependency, timeout, capability or pixel baseline change is needed.

The user approved adding the lightweight process/coverage check to the existing
macOS/Linux/Windows jobs on 2026-12-13. Use the existing runner matrix and Node
pin, with a matching local Make target. Add no new runner jobs.
