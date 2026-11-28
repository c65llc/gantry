---
name: gantry
description: Use before changing or reviewing any UI in a project that has a gantry.yaml, so the change follows the ruled pattern, the platform primer and the open defects, and every edit to the design records stays formatted and lint-clean.
---

# Gantry

Gantry keeps a product's UI rulings, defects, design passes and platform primers as plain text in the repo, and lints them. This runbook is how to read that record before a UI change and how to change it safely.

## When to use

- Before any UI change, on any platform, when the project has a `gantry.yaml`
- Before filing a UI defect, amending a ruling or closing a defect
- When `gantry lint` reports findings, locally or in CI
- Together with `gantry-file`, `gantry-close`, `gantry-pass`, `gantry-amend` and `gantry-adopt` once they are installed

## Workflow

1. **Find the record.** `gantry.yaml` sits at the project root. Its `content` key names the content directory (the minimal profile uses `docs/design`), which holds:
   - `rulings/<id>.md`: one ruling per UI pattern, with the answer for each platform
   - `defects/<id>.md`: one defect per file
   - `primers/<platform>.md`: what a ruling becomes on that platform, and what has already gone wrong there
   - `passes/<nnn>-<slug>/pass.md`: the design passes
   - `evidence/`: the manifest and the screenshot blobs
   - `generated/`: the ledger, the defect list and the per-platform pages, written by `gantry generate`

2. **Read the ruling for the pattern.** Name the pattern, then look it up:

   ```bash
   gantry query 'rulings'          # every ruling ID
   gantry show <ruling-id>         # the ruling: its owner, cells and amendments
   ```

   No ruling for the pattern means stop and file a stub with `gantry new ruling <id> --noun "<pattern>"`; do not use your own judgement in its place.

3. **Read the platform cell.** A ruling answers per platform in its `cells`. Find the cell for the platform you are changing. A blank cell is a gap in the ruling; raise it, do not fill it in silently.

4. **Read the platform primer.** `gantry show <platform>` prints the primer for that platform: what the ruling becomes there and what has already gone wrong.

5. **Read the open defects.** List the ones that touch the pattern or the platform:

   ```bash
   gantry query 'defects status=open'
   gantry show <defect-id>
   ```

   A fix owes something before the defect can close (an assertion, a primer line, a gate or an amendment); what each class owes is set under `defects.classes` in `gantry.yaml`, and `gantry lint` reports `defect-closed-owing` when a closed defect has not discharged it.

6. **Make the UI change.** Follow the ruling's answer for the platform and the primer. If the change disagrees with the ruling, the ruling is what changes, through an amendment, never silently.

7. **Edit the record with the commands, not by hand.**

   ```bash
   gantry new defect --title "<what is wrong>" --class <class> --severity <severity> --ruling <ruling-id> --platform <platform>
   gantry amend <ruling-id> --summary "<what changes>" --replaces none
   gantry close <defect-id> --owes assertion:<kind>:<platform>:<symbol>
   ```

   `gantry close` exits 1 when the owes given do not discharge the defect's class. `gantry new pass <slug> --title "<title>"` opens a design pass.

8. **Format, then lint, then act on `rule`.** After every edit to the record:

   ```bash
   gantry fmt            # canonical form for gantry.yaml and every record
   gantry lint --json    # versioned report of findings
   ```

   Each finding carries a `rule`, a `severity`, the `file` and a `message`. Act on the `rule`, not on the wording of the message. `gantry rules` lists every rule, and `gantry explain <rule-id>` says what one checks.

9. **Fix by rule.** The usual ones:
   - `generated-stale`: run `gantry generate`.
   - `not-formatted`: run `gantry fmt`.
   - `ref-unresolved`, `frame-unresolved` and `defect-ruling-missing`: a reference names a record that does not exist. Fix the ID or write the record.
   - `ruling-edited-without-amendment`: a ruling changed without an amendment. Use `gantry amend`.
   - `defect-closed-owing`: a closed defect has not discharged what its class owes. Add the owe, then `gantry close`.
   - `unknown-platform`, `unknown-class` and `unknown-severity`: the value is not declared in `gantry.yaml`.
   - `schema-invalid`: run `gantry schema <kind>` to see the exact grammar.

10. **Repeat** steps 8 and 9 until `gantry lint` exits 0. With `gantry lint --strict`, warnings fail too.

## Rules

- Never hand-edit `generated/`; run `gantry generate`.
- Never skip `gantry lint` after an edit to the record, and never report a change as done while it fails.
- No ruling for a pattern means stop and file a stub row; it does not mean use your judgement.
- A defect is an address: never renumber or reuse an ID.
- A fix owes a gate, a primer line, an assertion or an amendment before its defect closes; do not close one without it.
- Do not change a rule's severity in `gantry.yaml` to silence a finding unless the person asks.
- Screenshots are evidence: add them with `gantry evidence add`, and pull LFS blobs with `gantry evidence pull`.
- Compiling is not seeing: a UI change is not done on passing headless checks alone; look at it on the platform.
