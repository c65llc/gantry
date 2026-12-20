# Penpot reference verification

Related #107.

The provider-independent Go reference identity, Penpot instance configuration,
formatter, offline lint, web-core model and generated Markdown links are tested.

- Known and unknown file IDs, case-normalized UUIDs, optional page identity,
  typed references and the recorded Penpot 2.20 workspace query route.
- Legacy workspace fragment links, self-hosted origins including ports,
  local loopback HTTP, invalid and ambiguous URLs and redacted errors.
- Canonical formatting preserves source prose and page identity. Generated
  ledger and platform pages link to the configured instance.
- Existing Figma citation tests and all Gantry Go tests passed, including
  the baseline, schema, core, formatting and manifest tests.
- Every new provider parser function reached 100% statement coverage in
  the race-tested reference package (99.3% package-wide).

Actual Penpot rendering, evidence provenance, comments, and host-specific
native link opening belong to the subsequent provider layers. A two-part
citation leaves page selection to the Penpot host; retain the page suffix
from a copied workspace link to navigate directly to a non-default page.
No network or credentials were used by these reference tests.
