# Fair admission integration delivery

1. Keep #142 as the independently checked queue API foundation.
2. Prove a delayed older contender loses on the original gate, then integrate
   registration priority without changing inherited ownership or interruption.
3. Add real-process controls for inherited-peer resets and idle resource peers.
   Retain original failures and destroy only connections owned by this gate.
4. Add the approved process check to existing OS jobs, mirror it locally, and
   guard that the workflow runs the actual suite and unchanged module line floor.
5. Run full local builds/gates, fresh platform CI and automated review. Publish
   as layer 2, then merge bottom-up only with all current checks passing.

The controlled original gate admits the later waiter first. Its peer-reset
control exits the owner unexpectedly; its idle-peer control needs external
cleanup to release the lease. The corrected integration passes all 23 process
cases. The cross-OS governance control first fails because no process check is
configured; the user explicitly approved the prepared CI/Makefile patch.
