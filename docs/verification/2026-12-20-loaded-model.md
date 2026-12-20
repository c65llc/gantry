# Loaded model projection verification

- **Related:** #207
- **Scope:** Second focused layer; actual MCP adoption follows separately

`ModelLoaded` projects the original loaded project and load findings together
with explicitly captured evidence-head bytes. The original `Model(Files)`
entry point delegates to the same projector. Consumer tests compare both
results, replace the loaded project's filesystem with a refusing adapter and
assert zero filesystem reads, verify captured evidence state, and retain the
original finding count and empty-model shape.

The complete unpublished feature's compiled base-only MCP fixture exposed the
original files-only reload losing inherited rulings when own directories were
empty. This projection layer supplies the required adapter; the actual MCP
loader change and that end-to-end regression remain in later layers. No fake
marker files or public FFI/WASM type changes are introduced.

Run the unchanged full `make ci` before publication and record the tested
commit in the PR. Existing CI/current-head clean automated review remain
required. This layer establishes no public provenance response, aggregate
Corten reader, generated shell, or native macOS/Android UI acceptance.
