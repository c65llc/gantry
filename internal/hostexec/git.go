// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

// Package hostexec runs the host's commands on Gantry's behalf. It is, with
// osfs, the only package allowed to import os/exec. Today that is git: it
// reads a project as it was at a ref, without letting the checkout's own
// config run a command (see execGit).
package hostexec

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/c65llc/gantry/internal/evidence"
	"github.com/c65llc/gantry/internal/project"
)

// ErrRefUnavailable is returned when git cannot resolve a ref: it does not
// exist, or the clone is too shallow to hold it. The error matches it with
// errors.Is, and its text is git's own message.
var ErrRefUnavailable = errors.New("ref unavailable")

// DenyEnv names the environment variable that turns git off for Gantry
// (and the other uijig CLIs, which honour the same name): set to anything
// but "" or "0", no git command runs. The desktop apps set it on the CLI
// they start when Git access is off in their Settings.
const DenyEnv = "UIJIG_DENY_GIT"

// ErrGitDenied is returned instead of running git while DenyEnv is set.
var ErrGitDenied = errors.New("git access is turned off (" + DenyEnv + " is set, as a desktop app does when Git access is off in its Settings); turn Git access on in Settings, or unset " + DenyEnv + ", and retry")

// GitDenied reports whether DenyEnv turns git off.
func GitDenied() bool {
	v := os.Getenv(DenyEnv)
	return v != "" && v != "0"
}

// refError is git's refusal to resolve a ref. Its text is git's message.
type refError struct{ msg string }

func (e *refError) Error() string        { return e.msg }
func (e *refError) Is(target error) bool { return target == ErrRefUnavailable }

// Snapshot returns the files under paths (files or directories, slash paths
// relative to dir) as they were at ref in the git repository containing dir.
// It lists them with `git ls-tree` and reads their blobs with `git cat-file
// --batch`: the bytes committed, never through a filter. (`git archive`
// would run the repository's own filter.<driver>.smudge commands, which a
// checkout's .git/config can name.) A path
// that does not exist at ref contributes nothing: the base simply lacks it.
// A ref git cannot resolve is ErrRefUnavailable; every ref follows
// --end-of-options, so one that starts with a dash is never read as an
// option. Run from a subdirectory,
// git ls-tree names files relative to it, so a project in a subdirectory of
// its repository works. Only regular files are read: a symlink or submodule
// contributes nothing.
func Snapshot(dir, ref string, paths []string) (project.MemFS, error) {
	if _, err := runGit(dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}"); err != nil {
		if errors.As(err, new(*gitError)) {
			return nil, &refError{err.Error()}
		}
		return nil, err
	}
	var names, oids []string
	for _, p := range paths {
		// After --end-of-options every argument after the ref is a path. A
		// path the ref lacks lists nothing: the base simply lacks it.
		out, err := runGit(dir, "ls-tree", "-r", "-z", "--end-of-options", ref, p)
		if err != nil {
			return nil, err
		}
		n, o, err := treeBlobs(out)
		if err != nil {
			return nil, fmt.Errorf("reading git ls-tree of %s: %w", p, err)
		}
		names, oids = append(names, n...), append(oids, o...)
	}
	snap := project.MemFS{}
	if len(oids) == 0 {
		return snap, nil
	}
	out, err := runGitInput(dir, []byte(strings.Join(oids, "\n")+"\n"), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	if err := readBatch(out, names, oids, snap); err != nil {
		return nil, fmt.Errorf("reading git cat-file: %w", err)
	}
	return snap, nil
}

// treeBlobs is the regular files in `git ls-tree -r -z` output: their
// names, cleaned, and blob IDs. Symlinks (120000) and submodules (160000)
// are left out.
func treeBlobs(out []byte) (names, oids []string, err error) {
	for _, rec := range bytes.Split(bytes.TrimSuffix(out, []byte{0}), []byte{0}) {
		if len(rec) == 0 {
			continue
		}
		meta, name, ok := bytes.Cut(rec, []byte{'\t'})
		f := strings.Fields(string(meta))
		if !ok || len(f) != 3 {
			return nil, nil, fmt.Errorf("unexpected entry %q", rec)
		}
		if f[1] != "blob" || (f[0] != "100644" && f[0] != "100755") {
			continue
		}
		names, oids = append(names, path.Clean(string(name))), append(oids, f[2])
	}
	return names, oids, nil
}

// readBatch adds to snap each blob of `git cat-file --batch` output, in the
// order oids asked for them, under the matching name.
func readBatch(out []byte, names, oids []string, snap project.MemFS) error {
	for i, oid := range oids {
		header, rest, ok := bytes.Cut(out, []byte{'\n'})
		f := strings.Fields(string(header))
		if !ok || len(f) != 3 || f[0] != oid || f[1] != "blob" {
			return fmt.Errorf("unexpected header %q for %s", header, oid)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil || size < 0 || size+1 > len(rest) || rest[size] != '\n' {
			return fmt.Errorf("blob %s: bad size %q", oid, f[2])
		}
		if err := snap.WriteFile(names[i], rest[:size]); err != nil {
			return err
		}
		out = rest[size+1:]
	}
	if len(out) != 0 {
		return errors.New("more output than blobs asked for")
	}
	return nil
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
	// status hashes a file whose stat changed through its clean filter, a
	// command the checkout's config names: every driver is emptied first.
	off, err := filtersOff(dir, run)
	if err != nil {
		return "", false, err
	}
	// A submodule has a config of its own, filters included: status does
	// not look inside one.
	status, err := run(dir, append(off, "status", "--porcelain", "--untracked-files=no", "--ignore-submodules=all")...)
	if err != nil {
		return "", false, err
	}
	return sha, len(bytes.TrimSpace(status)) > 0, nil
}

// ErrUnsafeFilter is returned by Head when the checkout's config names a
// filter driver whose name cannot be passed to -c exactly: Gantry would not
// be able to turn it off, so it does not run git status at all.
var ErrUnsafeFilter = errors.New("the repository's git config names a filter driver gantry cannot turn off")

// driverName is the filter driver names filtersOff can pass to -c exactly.
var driverName = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

// filtersOff is the -c options that empty every filter driver dir's config
// names (filter.<driver>.clean, .smudge and .process, and .required off),
// so no command of the checkout's runs. Reading config runs nothing. A
// driver name -c could misread (one holding "=", say) is ErrUnsafeFilter.
func filtersOff(dir string, run gitRunner) ([]string, error) {
	out, err := run(dir, "config", "--name-only", "-z", "--get-regexp", `^filter\.`)
	var ge *gitError
	if errors.As(err, &ge) && strings.TrimSpace(ge.stderr) == "" {
		return nil, nil // exit 1 and no message: no filter is configured
	}
	if err != nil {
		return nil, err
	}
	var args []string
	seen := map[string]bool{}
	for _, key := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		at := strings.LastIndexByte(key, '.')
		if !strings.HasPrefix(key, "filter.") || at < len("filter.") {
			continue // not filter.<driver>.<key>: no driver to turn off
		}
		driver := key[len("filter."):at]
		if !driverName.MatchString(driver) { // an empty name too: filter..clean
			return nil, fmt.Errorf("%w: %q", ErrUnsafeFilter, driver)
		}
		if seen[driver] {
			continue
		}
		seen[driver] = true
		for _, k := range []string{"clean=", "smudge=", "process=", "required=false"} {
			args = append(args, "-c", "filter."+driver+"."+k)
		}
	}
	return args, nil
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

// A checkout's own .git/config is not trusted to run commands: a
// repository received as an archive or copied from someone else, rather
// than cloned, can set any of it. Every git Gantry runs turns off
// core.fsmonitor (a command `git status` runs) and drops the variables that
// point git at another repository or inject config. A read (runGit) also
// refuses every transport, so a partial clone's missing blob cannot make git
// fetch and run core.sshCommand: GIT_ALLOW_PROTOCOL=none stops that on every
// git, where GIT_NO_LAZY_FETCH exists only from 2.44. alias.lfs is
// emptied, so where git-lfs is not installed the checkout's alias of that
// name does not run in its place. Only `git lfs pull`, which the user runs
// to fetch, keeps the network, and it trusts the checkout as `git lfs pull`
// itself does: its transfer agents, ssh command and credential helper are
// the repository's (docs/guides/evidence.md says so).

// safeArgs come before every git command's own.
var safeArgs = []string{"-c", "core.fsmonitor=false", "-c", "alias.lfs="}

// dropped are the variables removed from git's environment: each points git
// elsewhere or carries config from outside the repository's files.
var dropped = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
	"GIT_COMMON_DIR", "GIT_NAMESPACE", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT",
	"GIT_EXTERNAL_DIFF", "GIT_SSH", "GIT_SSH_COMMAND", "GIT_PROXY_COMMAND", "GIT_ASKPASS", "GIT_EXEC_PATH",
}

// gitEnv is environ without dropped (nor GIT_CONFIG_KEY_<n>/VALUE_<n>), with
// C messages, no prompt and no optional locks; offline adds the refusal of
// every transport.
func gitEnv(environ []string, offline bool) []string {
	out := make([]string, 0, len(environ)+5)
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		if slices.Contains(dropped, name) || strings.HasPrefix(name, "GIT_CONFIG_KEY_") || strings.HasPrefix(name, "GIT_CONFIG_VALUE_") {
			continue
		}
		out = append(out, kv)
	}
	out = append(out, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	if offline {
		out = append(out, "GIT_ALLOW_PROTOCOL=none", "GIT_NO_LAZY_FETCH=1")
	}
	return out
}

// runGit runs git in dir, offline, and returns its stdout. A non-zero exit
// is a *gitError; a git that cannot be run at all is a plain error.
func runGit(dir string, args ...string) ([]byte, error) { return execGit(dir, nil, true, args) }

// runGitInput is runGit with input on git's stdin.
func runGitInput(dir string, input []byte, args ...string) ([]byte, error) {
	return execGit(dir, input, true, args)
}

// runGitNetwork is runGit for the one command that fetches: git lfs pull.
func runGitNetwork(dir string, args ...string) ([]byte, error) { return execGit(dir, nil, false, args) }

func execGit(dir string, input []byte, offline bool, args []string) ([]byte, error) {
	if GitDenied() {
		return nil, ErrGitDenied
	}
	full := append(append([]string{"-C", dir}, safeArgs...), args...)
	cmd := exec.Command("git", full...) //nolint:gosec // G204: the program is git, and every ref follows --end-of-options
	cmd.Env = gitEnv(os.Environ(), offline)
	if input != nil {
		cmd.Stdin = bytes.NewReader(input)
	}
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
func LFSPull(dir string, include []string) error { return lfsPull(dir, include, runGitNetwork) }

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

// Changed lists the files, relative to dir, that differ between the work
// tree (tracked files, committed or not) and where HEAD forked from base:
// what a pull request from this checkout into base changes. No filter,
// external diff or textconv command of the checkout's config runs.
func Changed(dir, base string) ([]string, error) { return changed(dir, base, runGit) }

func changed(dir, base string, run gitRunner) ([]string, error) {
	fork, err := MergeBase(dir, base, "HEAD")
	if err != nil {
		return nil, err
	}
	off, err := filtersOff(dir, run)
	if err != nil {
		return nil, err
	}
	out, err := run(dir, append(off, "diff", "--name-only", "-z", "--relative", "--no-ext-diff", "--no-textconv",
		"--ignore-submodules=all", "--end-of-options", fork)...)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, n := range strings.Split(string(out), "\x00") {
		if n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}
