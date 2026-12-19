# Figma citation validation and formatting

- **Status:** Reference layer verified locally
- **Related:** #103
- **Baseline:** `02b8d85f0d06ddd0884c11f53e474b3e98df6be7`

The first scanner regression found no Figma references and incorrectly counted a
bare defect ID within a malformed Figma identity. The new tests cover mixed
reference order, exact offsets, punctuation, code masking, malformed addresses,
opaque leading zeros and fixed-host links. Figma HTTPS URLs with credentials,
foreign hosts, unsupported query parameters, encoded keys and ambiguous node
IDs are refused without displaying their original input.

The config schema accepts the optional known file list. The ruling schema and
loader preserve `design` entries. The formatter normalizes validated standalone
Figma URLs in citation-bearing front matter while retaining comments and proving
its own data-preservation and idempotence check. The lint regression covers shape
errors, known and unknown file keys, optional config, valid Starboard comp
citations and redacted malformed URLs. `figma-file-unknown` is informational;
malformed addresses remain `ref-unresolved`.

The full local `make ci build` gate passes, including race tests, lint, WASM vet,
example lint, rule documentation and all package coverage gates. The reference
package has 99.3% statement coverage and lint has 97.9%. Existing formatter,
baseline and record fixtures passed without regenerating baselines.

This layer does not yet deliver design links in generated pages or the browser,
VS Code and desktop hosts. Those remain part of #103 in the next layers.
No remote existence check or Figma network access is introduced. Current-head
review and protected CI remain required before merge.
