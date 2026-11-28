// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/c65llc/gantry/internal/config"
)

// DoctorCheck is the outcome of one environment check.
type DoctorCheck struct {
	Name   string
	OK     bool
	Detail string
}

// gitRunner runs git in dir and returns its stdout; runGit is the real one.
type gitRunner func(dir string, args ...string) ([]byte, error)

const notWorkTree = "not a git work tree"

// Doctor checks the environment gantry runs in, from dir: git on PATH, dir
// inside a work tree, gantry.yaml and .gitattributes at the work tree's root,
// git-lfs and its filter. The checks always run in that order, and one that fails does
// not stop the next.
func Doctor(dir string) []DoctorCheck { return doctor(dir, runGit) }

func doctor(dir string, run gitRunner) []DoctorCheck {
	gitCheck := DoctorCheck{Name: "git"}
	out, err := run(dir, "--version")
	gitCheck.OK, gitCheck.Detail = detail(out, err)

	tree := DoctorCheck{Name: "work tree"}
	out, err = run(dir, "rev-parse", "--show-toplevel")
	root := strings.TrimSpace(string(out))
	tree.OK, tree.Detail = err == nil && root != "", root
	if !tree.OK {
		tree.Detail = notWorkTree
	}

	checks := []DoctorCheck{gitCheck, tree}
	if tree.OK {
		proj, found := projectRoot(dir, root)
		cfg := configCheck(proj, found)
		checks = append(checks, cfg)
		if !found {
			proj = root // no gantry.yaml: judge the root's file against the default content
		}
		checks = append(checks, attributesCheck(root, proj))
	} else {
		checks = append(checks,
			DoctorCheck{Name: "gantry.yaml", Detail: notWorkTree},
			DoctorCheck{Name: ".gitattributes", Detail: notWorkTree})
	}

	lfs := DoctorCheck{Name: "git-lfs"}
	out, err = run(dir, "lfs", "version")
	lfs.OK, lfs.Detail = detail(out, err)
	return append(checks, lfs, filterCheck(dir, tree.OK, run))
}

// filterCheck passes when git has the LFS filter installed (git lfs install),
// which is what turns a staged blob into a pointer. It needs the work tree.
func filterCheck(dir string, inTree bool, run gitRunner) DoctorCheck {
	c := DoctorCheck{Name: "lfs filter"}
	if !inTree {
		c.Detail = notWorkTree
		return c
	}
	for _, key := range []string{"filter.lfs.process", "filter.lfs.clean"} {
		// An unset key makes git exit 1 with no output: both read as "not set".
		if out, err := run(dir, "config", "--get", key); err == nil {
			if v := strings.TrimSpace(string(out)); v != "" {
				c.OK, c.Detail = true, v
				return c
			}
		}
	}
	c.Detail = "run git lfs install"
	return c
}

// detail is a command's first line of output, or its error.
func detail(out []byte, err error) (bool, string) {
	if err != nil {
		return false, err.Error()
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return true, line
}

// projectRoot walks up from dir to the nearest directory holding gantry.yaml,
// stopping at the work-tree root (inclusive).
func projectRoot(dir, root string) (string, bool) {
	d, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	if r, err := filepath.EvalSymlinks(d); err == nil {
		d = r
	}
	for {
		if fi, err := os.Stat(filepath.Join(d, config.FileName)); err == nil && !fi.IsDir() {
			return d, true
		}
		parent := filepath.Dir(d)
		if d == root || parent == d {
			return "", false
		}
		d = parent
	}
}

func configCheck(proj string, found bool) DoctorCheck {
	c := DoctorCheck{Name: "gantry.yaml"}
	if !found {
		c.Detail = config.FileName + " not found"
		return c
	}
	// Slash form, like git's own paths in the other checks, on every platform.
	c.OK, c.Detail = true, filepath.ToSlash(filepath.Join(proj, config.FileName))
	return c
}

// hasLine reports which of lines the file at path holds, as a whole line.
func hasLine(path string, lines ...string) (string, bool) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: a path under the project
	if err != nil {
		return "", false
	}
	for _, l := range strings.Split(string(data), "\n") {
		l = strings.TrimSpace(l)
		for _, want := range lines {
			if l == want {
				return l, true
			}
		}
	}
	return "", false
}

// attributesCheck passes when the project's own .gitattributes has the LF
// line or the -text line init writes for the generated pages, or when the
// work tree's root .gitattributes has the LF line or that -text line
// prefixed with the project's subdirectory (patterns are relative to the
// file they sit in). The content directory comes from gantry.yaml, and is
// the default when it does not load.
func attributesCheck(root, proj string) DoctorCheck {
	c := DoctorCheck{Name: ".gitattributes"}
	content := config.DefaultContent
	if data, err := os.ReadFile(filepath.Join(proj, config.FileName)); err == nil { //nolint:gosec // G304: proj holds gantry.yaml
		if cfg, _ := config.Load(data); cfg != nil && cfg.Content != "" {
			content = cfg.Content
		}
	}
	const lf = "* text=auto eol=lf"
	own := content + "/generated/** -text"
	if l, ok := hasLine(filepath.Join(proj, ".gitattributes"), lf, own); ok {
		c.OK, c.Detail = true, l
		return c
	}
	if proj == root {
		c.Detail = "missing `" + lf + "` or `" + own + "`"
		return c
	}
	sub, err := filepath.Rel(root, proj)
	if err != nil {
		c.Detail = err.Error()
		return c
	}
	prefixed := filepath.ToSlash(sub) + "/" + own
	if l, ok := hasLine(filepath.Join(root, ".gitattributes"), lf, prefixed); ok {
		c.OK, c.Detail = true, l
		return c
	}
	c.Detail = "missing `" + lf + "` or `" + own + "` in the project's .gitattributes, or `" + prefixed +
		"` (patterns are relative to the file they sit in) in the repository root's"
	return c
}
