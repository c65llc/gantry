# Pending changes toolbar reachability

Related: c65llc/airframe#363. Airframe's existing real-browser regression fails after 900px open/Escape
and a resize to 390px: WebKit hit testing repeatedly meets the controls scrollport
and the eventual click leaves the download panel closed.

Design: keep the read-only pending action as a fixed-width trailing sibling of the
scrolling controls, like the project picker outside the other end. Keep the same
native button, panel, Escape/outside dismissal, focus restoration and download
transaction. Use existing toolbar spacing and panel tokens. The narrow panel keeps
its viewport anchor; wide placement remains anchored to the trailing action.

This gives up a little horizontal view-switcher space in read-only sessions to keep
the persistence/download action reachable. The shared app-design chrome-toolbar
ruling and current project-window flow still own the same controls; no new source
vocabulary or native implementation is introduced. The existing pointer/download
assertions and deadlines remain the regression evidence across all three browsers.
