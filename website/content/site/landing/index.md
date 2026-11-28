---
title: Gantry — Design decisions that hold
description: Keep design rulings and defects in Git and enforce your cross-platform design process in CI with Gantry.
hero:
  firstLine: Design
  secondLine: decisions
  emphasis: that hold.
  summary: Gantry keeps design rulings and defects in Git, and checks that every platform follows the same process.
  diagramAlt: Diagram of an overhead gantry labeled Ruling, Defect, and Check.
features:
  title: One record of what was decided.
  records:
    title: Keep decisions in Git
    summary: Record platform rulings, defects, primers, and design passes in Markdown. Gantry checks that their references resolve.
  defects:
    title: Make fixes stick
    summary: Closing a defect requires a follow-up that can prevent it from recurring, such as a check or an update to a platform primer.
  checks:
    title: Run checks in CI
    beforeCommand: Lint the records, check that generated pages are current, and run your configured project checks with
workflow:
  title: From ruling
  emphasis: to check.
  summary: Set up a project, lint the records, and generate the ledger, defect index, and platform pages.
---
