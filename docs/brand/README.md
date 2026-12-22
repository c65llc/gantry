# Gantry brand assets

The logo, icons, diagram and fonts of Gantry's brand. The website
([`website/`](../../website/)) publishes them from here:
`website/scripts/sync-content.sh` copies them in at build time, so this
directory is their only source. Run `make site` to build the site, and
`cd website && pnpm dev` to preview it.

| Asset | Use |
| --- | --- |
| [gantry-logo.svg](gantry-logo.svg) | Horizontal lockup for dark surfaces. |
| [gantry-logo-light.svg](gantry-logo-light.svg) | Horizontal lockup for light surfaces. |
| [gantry-mark.svg](gantry-mark.svg) | Standalone gantry beam for dark surfaces. |
| [gantry-icon.svg](gantry-icon.svg) | Scalable app icon on a midnight tile. |
| [gantry-icon-1024.png](gantry-icon-1024.png) | Full-resolution app icon export. |
| [gantry-icon-180.png](gantry-icon-180.png) | Apple touch icon. |
| [favicon.svg](favicon.svg) | App icon with the mark drawn larger, for browser tabs. |
| [gantry-diagram.svg](gantry-diagram.svg) | The landing page's diagram: the beam over Ruling, Defect and Check. |
| [inter.woff2](inter.woff2), [jetbrains-mono.woff2](jetbrains-mono.woff2) | Inter and JetBrains Mono, self-hosted by the site, under the SIL Open Font License ([inter-OFL.txt](inter-OFL.txt), [jetbrains-mono-OFL.txt](jetbrains-mono-OFL.txt)). |

The mark is an overhead beam, bent down at its centre, over two supports. In the app icon it is `#ABCAFF` on midnight. In the site diagram, it carries the decision record and connects rulings, defects, and checks. Gantry shares Starboard’s midnight `#101E30`, mist `#F5F7F8`, and mint `#68DBC6`. Gantry’s powder blue `#A9CBFF` gives it a distinct accent alongside Airframe’s ember. Use `#285E9C` on light backgrounds.

The web app's icons (`web/app/public/`) are rendered from these SVGs by
`pnpm icons` in `web/app`.
