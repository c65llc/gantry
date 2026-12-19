# Offline Storybook assertion implementation

- **Related:** #112, c65llc/starboard#118
- **Spec:** [Verified Storybook 10.6.10 contract](../specs/2026-12-13-storybook.md)

1. Read the committed CSF 3 and factory source forms without executing JavaScript.
   Compare the resulting export IDs and statically known play functions against
   the recorded React and Web Components Storybook indexes. Reject unsupported
   dynamic identity and export expressions with a located diagnostic.
2. Add the shared story configuration, schema and lint assertion kind. Reuse
   the resolver in the same offline core across native CLI/MCP and web WASM.
   Preserve normal test-symbol assertions. Report ambiguous IDs and unavailable
   or unproved play functions.
3. Generate links from the configured Storybook URL, add the rule page, usage
   and example, and verify the complete local and protected CI gates.
