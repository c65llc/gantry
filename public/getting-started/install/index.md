---
title: "Install"
description: "Install the gantry binary from a release, checking its SHA-256, or with go install."
---

# Install

Gantry is one static binary, `gantry`, for macOS, Linux and Windows on amd64
and arm64. It needs `git`, and `git-lfs` if your project keeps screenshots
as evidence.

## With the desktop app

The desktop app for macOS, Windows and Linux carries the `gantry` command
too. [Download it](https://gantry.uijig.com/#download), open it, and choose
**Install Command Line Tools…** on its start screen, in the **Gantry** menu
on macOS or in the **Help** menu on Windows and Linux:
the command goes on your `PATH`, and each update of the app updates it. The
[desktop guide](/guides/desktop/#command-line-tools) says where it goes
on each system.

## From a release

Each [release](https://github.com/c65llc/gantry/releases) has an archive per
platform, `gantry_<version>_<os>_<arch>.tar.gz` (`.zip` for Windows), and a
`checksums.txt` of SHA-256 sums. Download both, check the archive, then
extract it:

```bash
v=0.21.0 os=linux arch=amd64   # os: linux | darwin | windows; arch: amd64 | arm64
base="https://github.com/c65llc/gantry/releases/download/v$v"
curl -fsSLO "$base/gantry_${v}_${os}_${arch}.tar.gz"
curl -fsSLO "$base/checksums.txt"
sha256sum -c --ignore-missing checksums.txt   # macOS: shasum -a 256 -c --ignore-missing checksums.txt
tar -xzf "gantry_${v}_${os}_${arch}.tar.gz" gantry && ./gantry version
```

Move `gantry` onto your `PATH`.

## With Go

```bash
go install github.com/c65llc/gantry/cmd/gantry@v0.21.0
```

## Check it

```bash
gantry version   # the release you installed
gantry --help    # every command and flag
```

`gantry doctor`, run inside a project, checks the rest of the environment:
`git`, the work tree, `gantry.yaml`, `.gitattributes`, `git-lfs` and its
filter.

Next: [your first project](/getting-started/first-project/). To have a coding agent do the
work, [get started with your agent](/agents/get-started/).
