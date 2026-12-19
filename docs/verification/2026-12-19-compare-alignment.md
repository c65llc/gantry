# Comparison canvas alignment

- **Related:** #187

The existing comparison end-to-end test failed during #103's local gate: equal
image widths but heights differing by 25.94 px. The deterministic wrapped-label
regression on `02b8d85` then failed on the vertical origin (17.94 px difference).
The comparison columns each had independent flexible canvas heights.

Shared CSS grid tracks now align caption, canvas, dimensions and score rows
across the two figures while preserving their semantics and narrow stacked
layout. Existing zoom and scroll-sync code is untouched. The original and new
wrapped-caption/stacked cases passed in Chromium and WebKit (four cases),
including axe/CSP checks. The existing fidelity-score scenario also asserts
that different metadata does not move either canvas. The full gate verifies the
remaining comparison modes and all app routes.
