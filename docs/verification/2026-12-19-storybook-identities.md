# Storybook static identity foundation

- **Related:** #112, c65llc/starboard#118
- **Status:** Lexical and identity foundation

The lexer keeps strings and templates intact, skips comments, and checks
balanced delimiters without executing a source file. Source size, UTF-8 and
nesting are bounded. Identity normalization and plain-root automatic titles
follow the observed Storybook 10.6.10 CSF behavior, including camel case,
acronyms, numbers, explicit identity and repeated folder/index names.

The exact version's published package was inspected to cross-check
normalization and automatic titles; no package dependency was introduced or
installed in this workspace. Reference behavior is also recorded in the
existing committed Storybook fixtures and the
[CSF utility documentation](https://github.com/ComponentDriven/csf).
The resolver, integration of real index fixtures, assertion lint, links and
require-play behavior remain in later layers.

## Automated review corrections

Two failing-first lexical regressions identified nested template interpolation
boundaries and Go/JavaScript escape differences. Template scanning now
preserves nested template and quoted-string contexts, balanced interpolation
braces, comments and line continuations within the existing depth bound.
Static literal decoding follows JavaScript escapes, including identity
escapes, hexadecimal and Unicode escapes, surrogate pairs and line
continuations, with malformed and unsupported numeric or lone-surrogate
escapes refused.

Focused race tests pass at 100% statement coverage, with vet and lint clean.
The full exact-head gate and updated automated review are required before
these corrections merge.

The next review found valid CSF render/play bodies containing regular-expression
literals and JSX text with apostrophes. Failing-first regressions now cover both,
including regex escapes, class delimiters and flags, division and increment,
JSX fragments, nested tags, quoted attributes, spread attributes and embedded
JavaScript expressions. The scanner treats those bodies as opaque lexical tokens
and enforces balanced delimiters and nesting limits inside their expressions.
The focused race suite retains 100% statement coverage; vet and lint pass.

The subsequent review reproduced generic TSX component type arguments and
TypeScript postfix non-null assertions followed by division. The failing-first
regressions exercise nested and function types, quoted generic type arguments,
component nesting, ordinary division, prefix negation and comparison followed
by a regex. The focused race suite passes at 100% statement coverage.

The next review reproduced unconstrained generic arrow helpers in `.stories.ts`
and localized story IDs that differed from JavaScript. The failing-first tests
now recognize a complete `<T>(...) => ...` sequence while retaining ordinary JSX
text as markup. Locale-neutral full Unicode casing uses the project's existing
`golang.org/x/text` dependency. Node 24's actual lowercase output confirmed
Turkish dotted I expansion and Greek final sigma behavior. The full Storybook
race suite passes with 100% statement coverage, zero lint findings and passing
vet.
