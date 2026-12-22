# Figma render evidence

- **Related:** #104, #103

A design render is an ordinary hashed piece of evidence with explicit
provenance. Existing manifests default to capture when `source` is absent.
For a Figma frame, `source: figma` requires a `figma` object with the exact file
key, canonical node ID and pinned file version. Optional scale records the
requested render factor. The frame can belong to a pass and appearance without
capture platform, device, app or commit metadata. Defect and ruling references
continue to cite a frame by its existing ID. Schema validation is offline and
refuses an incomplete or mismatched source record. Manifest formatting preserves
existing capture records and orders the nested design provenance.

The native CLI resolves a complete Figma citation or URL, obtains an immutable
file revision and batches the node renders per file and revision. Each image is
requested at that revision and validated before adding its hash to evidence.
The [Figma file endpoints](https://developers.figma.com/docs/rest-api/file-endpoints/)
accept explicit versions and a requested scale between 0.01 and 4. Tokens come
from the environment; image downloads receive no API credentials and must pass
origin, size and image validation. A failed render batch must leave the manifest
untouched. No browser account or remote credential is needed to load, lint or
view a previously committed design frame.
