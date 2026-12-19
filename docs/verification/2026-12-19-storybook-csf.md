# Storybook static CSF resolver

- **Related:** #112, c65llc/starboard#118
- **Status:** Offline CSF identity and play evidence

Failing-first tests resolve the existing committed React and Web Components
Storybook 10.6.10 sources and compare every story ID, title, export and play
tag with their real indexes. Both CSF 3 and factory forms resolve. Display
names remain independent from IDs; explicit meta IDs and literal include and
exclude arrays are respected. The tests also verify conservative failures for
computed metadata, unsupported exports, ambiguous IDs, mutations, spreads,
malformed syntax and unproved dynamic play inheritance.

The full local domain package race tests passed at 97.9% statement coverage
before the standalone lexer tests were added. Package vet and security lint
pass. Lint integration, source globs, rule page, generated links, and actual
assertion/require-play end-to-end evidence remain subsequent layers. Arbitrary
JavaScript execution and dynamic exports are outside this static CSF subset.
