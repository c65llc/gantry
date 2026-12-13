# Site design rulings

The site's rulings all come from ui-jig's site-design base (gantry.yaml
`extends`); this folder holds none of its own yet. The tests that hold
the site to them are in e2e/site-design.spec.ts, named by each ruling's
assertion. `gantry generate` writes the ledger to generated/.
