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
