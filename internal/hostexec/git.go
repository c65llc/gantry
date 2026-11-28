// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package hostexec runs the host's commands on Gantry's behalf. It is, with
// osfs, the only package allowed to import os/exec. Today that is git: it
// reads a project as it was at a ref.
package hostexec

import (
	"archive/tar"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
)

// ErrRefUnavailable is returned when git cannot resolve a ref: it does not
// exist, or the clone is too shallow to hold it. The error matches it with
// errors.Is, and its text is git's own message.
var ErrRefUnavailable = errors.New("ref unavailable")

// refError is git's refusal to resolve a ref. Its text is git's message.
type refError struct{ msg string }

func (e *refError) Error() string        { return e.msg }
func (e *refError) Is(target error) bool { return target == ErrRefUnavailable }

// Snapshot returns the files under paths (files or directories, slash paths
// relative to dir) as they were at ref in the git repository containing dir.
// It runs `git archive --format=tar` and reads the tar in-process. A path
// that does not exist at ref contributes nothing: the base simply lacks it.
// A ref git cannot resolve is ErrRefUnavailable; every ref follows
// --end-of-options, so one that starts with a dash is never read as an
// option. Run from a subdirectory,
// git archive names files relative to it, so a project in a subdirectory of
// its repository works.
func Snapshot(dir, ref string, paths []string) (project.MemFS, error) {
	if _, err := runGit(dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}"); err != nil {
		if errors.As(err, new(*gitError)) {
			return nil, &refError{err.Error()}
		}
		return nil, err
	}
	snap := project.MemFS{}
	for _, p := range paths {
		// After --end-of-options, archive reads "--" as a path, so there is
		// none: every argument after the ref is a path.
		out, err := runGit(dir, "archive", "--format=tar", "--end-of-options", ref, p)
		var ge *gitError
		if errors.As(err, &ge) && strings.Contains(ge.stderr, "did not match any") {
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := untar(out, snap); err != nil {
			return nil, fmt.Errorf("reading git archive of %s: %w", p, err)
		}
	}
	return snap, nil
}

// ErrNoMergeBase is returned by MergeBase when the two commits share no
// history.
var ErrNoMergeBase = errors.New("no merge base")

// MergeBase returns the commit SHA that a and b last had in common, from the
// repository containing dir. Unrelated histories are ErrNoMergeBase, and a
// ref git cannot resolve (one starting with a dash included: it follows
// --end-of-options) is ErrRefUnavailable.
func MergeBase(dir, a, b string) (string, error) {
	out, err := runGit(dir, "merge-base", "--end-of-options", a, b)
	var ge *gitError
	switch {
	case errors.As(err, &ge) && strings.TrimSpace(ge.stderr) == "":
		return "", ErrNoMergeBase
	case errors.As(err, &ge):
		return "", &refError{err.Error()}
	case err != nil:
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// ErrNotWorkTree is returned by Head when dir is not inside a git work tree.
// It is evidence.ErrNotWorkTree, which the pure capture package matches
// without importing this OS-facing one.
var ErrNotWorkTree = evidence.ErrNotWorkTree

// ErrNoCommits is returned by Head in a work tree whose HEAD names no commit
// yet. It is evidence.ErrNoCommits.
var ErrNoCommits = evidence.ErrNoCommits

// Head returns the commit SHA HEAD names in the git work tree containing
// dir, and whether tracked files differ from it (untracked files do not
// count). Outside a work tree it returns ErrNotWorkTree, and before the first
// commit ErrNoCommits.
func Head(dir string) (sha string, dirty bool, err error) { return head(dir, runGit) }

func head(dir string, run gitRunner) (sha string, dirty bool, err error) {
	out, err := run(dir, "rev-parse", "HEAD")
	var ge *gitError
	switch {
	case errors.As(err, &ge) && strings.Contains(ge.stderr, "unknown revision"):
		return "", false, ErrNoCommits
	case errors.As(err, &ge) && (strings.Contains(ge.stderr, "not a git repository") || strings.Contains(ge.stderr, "work tree")):
		return "", false, ErrNotWorkTree
	case err != nil:
		return "", false, err
	}
	sha = strings.TrimSpace(string(out))
	status, err := run(dir, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return "", false, err
	}
	return sha, len(bytes.TrimSpace(status)) > 0, nil
}

// gitError is git exiting non-zero; stderr is what it said.
type gitError struct {
	args   string
	stderr string
}

func (e *gitError) Error() string {
	msg := strings.TrimSpace(e.stderr)
	if msg == "" {
		msg = "git " + e.args + " failed"
	}
	return msg
}

// runGit runs git in dir and returns its stdout. A non-zero exit is a
// *gitError; a git that cannot be run at all is a plain error.
func runGit(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...) //nolint:gosec // G204: the program is git, and every ref follows --end-of-options
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, &gitError{args: args[0], stderr: stderr.String()}
		}
		return nil, fmt.Errorf("running git: %w", err)
	}
	return stdout.Bytes(), nil
}

// untar adds every regular file of the tar to snap.
func untar(data []byte, snap project.MemFS) error {
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue // directories, symlinks and git's global pax header
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if err := snap.WriteFile(path.Clean(h.Name), body); err != nil {
			return err
		}
	}
}

// ErrNoLFS is returned by LFSPull when git has no lfs command.
var ErrNoLFS = errors.New("git-lfs is not installed; install it, then run git lfs install")

// lfsBatch is the most paths one `git lfs pull` is given, to stay under
// the host's command-line limit.
const lfsBatch = 100

// LFSPull runs `git lfs pull --include=<paths> --exclude=` in dir; the
// empty exclude clears an inherited lfs.fetchexclude, which -I does not. include holds
// slash paths relative to the root of dir's repository, which is how git-lfs
// reads them. Git's stderr is wrapped in the error; a git without lfs is
// ErrNoLFS.
func LFSPull(dir string, include []string) error { return lfsPull(dir, include, runGit) }

func lfsPull(dir string, include []string, run gitRunner) error {
	total := len(include)
	for len(include) > 0 {
		n := min(lfsBatch, len(include))
		_, err := run(dir, "lfs", "pull", "--include="+strings.Join(include[:n], ","), "--exclude=")
		var ge *gitError
		switch {
		case errors.As(err, &ge) && strings.Contains(ge.stderr, "is not a git command"):
			return ErrNoLFS
		case err != nil:
			return fmt.Errorf("git lfs pull: %w (%d of %d paths were pulled before it failed)", err, total-len(include), total)
		}
		include = include[n:]
	}
	return nil
}

// Prefix returns the slash path of dir inside its git work tree, with a
// trailing slash, or "" when dir is the root. Outside a work tree it
// returns ErrNotWorkTree.
func Prefix(dir string) (string, error) { return prefix(dir, runGit) }

func prefix(dir string, run gitRunner) (string, error) {
	out, err := run(dir, "rev-parse", "--show-prefix")
	var ge *gitError
	switch {
	case errors.As(err, &ge) && strings.Contains(ge.stderr, "not a git repository"):
		return "", ErrNotWorkTree
	case err != nil:
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
