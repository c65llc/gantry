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
// and git-lfs. The checks always run in that order, and one that fails does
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
		checks = append(checks, configCheck(root), attributesCheck(root))
	} else {
		checks = append(checks,
			DoctorCheck{Name: "gantry.yaml", Detail: notWorkTree},
			DoctorCheck{Name: ".gitattributes", Detail: notWorkTree})
	}

	lfs := DoctorCheck{Name: "git-lfs"}
	out, err = run(dir, "lfs", "version")
	lfs.OK, lfs.Detail = detail(out, err)
	return append(checks, lfs)
}

// detail is a command's first line of output, or its error.
func detail(out []byte, err error) (bool, string) {
	if err != nil {
		return false, err.Error()
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return true, line
}

func configCheck(root string) DoctorCheck {
	c := DoctorCheck{Name: "gantry.yaml"}
	if _, err := os.Stat(filepath.Join(root, config.FileName)); err != nil {
		c.Detail = config.FileName + " not found"
		return c
	}
	c.OK, c.Detail = true, filepath.Join(root, config.FileName)
	return c
}

// attributesCheck passes when .gitattributes at root has the LF line or the
// -text line init writes for the generated pages. The content directory
// comes from gantry.yaml, and is the default when it does not load.
func attributesCheck(root string) DoctorCheck {
	c := DoctorCheck{Name: ".gitattributes"}
	content := config.DefaultContent
	if data, err := os.ReadFile(filepath.Join(root, config.FileName)); err == nil { //nolint:gosec // G304: root is git's own answer
		if cfg, _ := config.Load(data); cfg != nil {
			content = cfg.Content
		}
	}
	want := []string{"* text=auto eol=lf", content + "/generated/** -text"}
	data, err := os.ReadFile(filepath.Join(root, ".gitattributes")) //nolint:gosec // G304: root is git's own answer
	if err == nil {
		for _, l := range strings.Split(string(data), "\n") {
			l = strings.TrimSpace(l)
			if l == want[0] || l == want[1] {
				c.OK, c.Detail = true, l
				return c
			}
		}
	}
	c.Detail = "missing `" + want[0] + "` or `" + want[1] + "`"
	return c
}
