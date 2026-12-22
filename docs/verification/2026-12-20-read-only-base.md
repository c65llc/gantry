# Read-only base contract verification

- **Related:** #207
- **Scope:** First focused delivery layer; complete provenance feature remains open

The optional `project.BaseReader` capability separates read-only base selection
from legacy fetching. Tests exercise cached pins, uncached refusal without cache
creation, local overrides, same-repository pins and shallow fallback, provider
selection changes and original missing-provider causes. Vendored reads retain
original stat failures. Returned filesystem ownership also applies on failure.
These tests were developed before the implementation in the retained unpublished
feature checkpoints; this layer composes those qualified changes for review.

Run the unchanged `make ci` on this layer before publication. Record its exact
commit and results in the PR evidence table. Required existing CI and a clean
current-head automated review remain merge conditions.

Not established by this layer: filesystem observation snapshots, MCP
`includeInputs`, coordinator cleanup/alias mapping, six compiled platform
controls, Corten reader adoption, code generation or native outliner acceptance.
Legacy callers continue using `Base`; they do not acquire a new metadata payload.
No dependency, lockfile, CI, runner or cloud-feature change is included.
