// SPDX-License-Identifier: AGPL-3.0-only
// Copyright 2026 C65 LLC

package hostexec

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/c65llc/gantry/internal/config"
	"github.com/c65llc/gantry/internal/diag"
	"github.com/c65llc/gantry/internal/project"
)

// The environment variables the git source reads. ExtendsDirEnv names a
// checkout of the base's repository whose working tree is read in place of
// the pin (developing the base and a project together); OfflineEnv=1
// forbids fetching; CacheEnv moves the cache.
const (
	ExtendsDirEnv = "GANTRY_EXTENDS_DIR"
	OfflineEnv    = "GANTRY_OFFLINE"
	CacheEnv      = "GANTRY_CACHE"
)

// ThisRepo is the repo that names the git repository the project is in.
const ThisRepo = "."

// ErrOffline is returned when GANTRY_OFFLINE=1 and the cache lacks the
// commit.
var ErrOffline = errors.New(OfflineEnv + "=1 forbids fetching, and the commit is not in the cache")

// ErrNoSuchCommit is returned when the repository was reached but has no
// such commit.
var ErrNoSuchCommit = errors.New("the repository has no such commit")

// netTimeout bounds each git command that reaches the network, so an
// unreachable host or a prompt nobody answers cannot hang a run. Tests
// shorten it.
var netTimeout = 2 * time.Minute

// shaRE is a full SHA-1 or SHA-256 commit name.
var shaRE = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

// unsafeRE is a run of characters a cache directory name leaves out.
var unsafeRE = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// rooted is an app file system that knows the directory it reads, as
// osfs.Dir does.
type rooted interface{ Root() string }

// ExtendsSource is the git-backed project.BaseSource the gantry CLI uses: the
// base's repository at its pinned commit, read from a bare cache that is
// fetched when it lacks the commit, or from the project's own repository
// for repo ".", or the working tree GANTRY_EXTENDS_DIR names. Offline
// serves only what the cache holds, as GANTRY_OFFLINE=1 does.
type ExtendsSource struct{ Offline bool }

var _ project.BaseSource = ExtendsSource{}

// Base returns the base's repository from its root (the loader descends
// into e.Path). A failure is one extends-unavailable error naming the repo,
// commit and cause.
func (s ExtendsSource) Base(app fs.FS, e *config.Extends) (fs.FS, project.BaseInfo, []diag.Diagnostic) {
	files, info, ds, err := s.base(app, e, false)
	if err != nil {
		return nil, project.BaseInfo{}, []diag.Diagnostic{Unavailable(e, err)}
	}
	return files, info, ds
}

// ReadBase reads the same selected provider and pin as Base, but never fetches
// or initializes a cache. A missing cached pin returns ErrOffline. Explicit
// local overrides and repo "." retain their ordinary working-tree fallback.
// app supplies the project root and e the validated extends settings. The
// returned FS has the same ownership rules as Base; failures retain their
// original cause instead of reducing it to a diagnostic string.
func (s ExtendsSource) ReadBase(app fs.FS, e *config.Extends) (project.BaseRead, error) {
	selection := []string{os.Getenv(ExtendsDirEnv), os.Getenv(CacheEnv), os.Getenv(OfflineEnv)}
	files, info, ds, err := s.base(app, e, true)
	selected, identityError := baseReadIdentity(files, info)
	err = errors.Join(err, identityError)
	provider := "git-tree"
	if info.Local != "" {
		provider = "local-directory"
	}
	return project.BaseRead{FS: files, Info: info, Diagnostics: ds, Provider: provider, Revalidate: func() error {
		current := []string{os.Getenv(ExtendsDirEnv), os.Getenv(CacheEnv), os.Getenv(OfflineEnv)}
		if !slices.Equal(selection, current) {
			return project.ErrBaseReadChanged
		}
		// Re-resolve without fetching: relative settings, the default cache root,
		// local overrides and a shallow clone's fallback can select another FS
		// even when their environment strings have not changed.
		latest, latestInfo, _, readError := s.base(app, e, true)
		if readError != nil {
			return readError
		}
		identity, identityError := baseReadIdentity(latest, latestInfo)
		if identityError != nil {
			return identityError
		}
		if identity != selected {
			return project.ErrBaseReadChanged
		}
		return nil
	}}, err
}

// The resolved host identity is kept private; portable records identify the
// source role and pin, never an absolute host path.
func baseReadIdentity(files fs.FS, info project.BaseInfo) (string, error) {
	if info.Local != "" {
		return "local:" + info.Local, nil
	}
	if tree, ok := files.(*treeFS); ok {
		dir, err := filepath.Abs(tree.dir)
		return "git:" + dir + ":" + tree.commit, err
	}
	return "", nil
}

func (s ExtendsSource) base(app fs.FS, e *config.Extends, readOnly bool) (fs.FS, project.BaseInfo, []diag.Diagnostic, error) {
	appDir := ""
	if r, ok := app.(rooted); ok {
		appDir = r.Root()
	}
	if local := os.Getenv(ExtendsDirEnv); local != "" {
		abs, err := filepath.Abs(local)
		if err == nil {
			var fi os.FileInfo
			if fi, err = os.Stat(abs); err == nil && !fi.IsDir() { //nolint:gosec // G703: the user names the folder to read in GANTRY_EXTENDS_DIR
				err = fmt.Errorf("%s is not a directory", abs)
			}
		}
		if err != nil {
			return nil, project.BaseInfo{}, nil, fmt.Errorf("%s=%s cannot be read: %w", ExtendsDirEnv, local, err)
		}
		return os.DirFS(abs), project.BaseInfo{Local: abs}, []diag.Diagnostic{project.OnExtends(e, project.ExtendsLocal, diag.Warn,
			fmt.Sprintf("%s is read from the working tree at %s (%s), not from the pinned commit %s of %s", e.Label(), abs, ExtendsDirEnv, e.Commit, e.Repo))}, nil
	}
	if e.Repo == ThisRepo {
		return readThisRepo(e, appDir)
	}
	loc, err := RepoLocation(e.Repo, appDir)
	if err != nil {
		return nil, project.BaseInfo{}, nil, err
	}
	dir, err := fetch(loc, e.Commit, s.Offline || readOnly)
	if err != nil {
		return nil, project.BaseInfo{}, nil, err
	}
	return &treeFS{dir: dir, commit: e.Commit}, project.BaseInfo{}, nil, nil
}

// readThisRepo serves the actual pinned tree or the existing shallow-clone
// fallback without losing the original error before ReadBase can retain it.
func readThisRepo(e *config.Extends, appDir string) (fs.FS, project.BaseInfo, []diag.Diagnostic, error) {
	if appDir == "" {
		return nil, project.BaseInfo{}, nil, errors.New("repo . is the repository the project is in, and the project's folder is unknown here")
	}
	top, pre, err := workTree(appDir)
	if err != nil {
		return nil, project.BaseInfo{}, nil, err
	}
	if e.Path == strings.TrimSuffix(pre, "/") {
		return nil, project.BaseInfo{}, []diag.Diagnostic{project.OnExtends(e, config.ExtendsInvalid, diag.Error,
			fmt.Sprintf("%s: repo . with path %q is this project; a project cannot extend itself", e.Label(), e.Path))}, nil
	}
	if _, err := runGit(top, "cat-file", "-e", "--end-of-options", e.Commit+"^{commit}"); err != nil {
		return os.DirFS(top), project.BaseInfo{Local: top}, []diag.Diagnostic{project.OnExtends(e, project.ExtendsLocal, diag.Warn,
			fmt.Sprintf("%s is read from the working tree at %s: this clone of the repository (repo .) does not have the pinned commit %s; fetch it (a full clone, or git fetch origin %s) to read the pin", e.Label(), top, e.Commit, e.Commit))}, nil
	}
	return &treeFS{dir: top, commit: e.Commit}, project.BaseInfo{}, nil, nil
}

// workTree is the root of the git work tree holding dir, and dir's slash
// path inside it ("" at the root, else with a trailing slash).
func workTree(dir string) (top, prefix string, err error) {
	out, err := runGit(dir, "rev-parse", "--show-toplevel", "--show-prefix")
	if err != nil {
		return "", "", fmt.Errorf("repo . names the git repository the project is in: %w", err)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	top = lines[0]
	if len(lines) > 1 {
		prefix = lines[1]
	}
	return top, prefix, nil
}

// RepoLocation is where git finds repo for the project in appDir. "." is
// the root of the work tree appDir is in. A URL (scheme://… or scp-style
// [user@]host:path) or an absolute path is itself. A relative path is the
// project's, not the working directory's, so it is joined to appDir.
func RepoLocation(repo, appDir string) (string, error) {
	if repo == ThisRepo && appDir != "" {
		top, _, err := workTree(appDir)
		return top, err
	}
	if strings.Contains(repo, "://") || filepath.IsAbs(repo) || scpLike(repo) {
		return repo, nil
	}
	if appDir == "" {
		return "", fmt.Errorf("repo %s is a relative path, which needs the project's folder to resolve against, and it is unknown here", repo)
	}
	abs, err := filepath.Abs(appDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(abs, filepath.FromSlash(repo)), nil
}

// scpLike reports whether repo is git's scp-like syntax, [user@]host:path:
// a colon before any slash, and not a Windows drive letter.
func scpLike(repo string) bool {
	colon := strings.IndexByte(repo, ':')
	if colon <= 0 {
		return false
	}
	if slash := strings.IndexAny(repo, `/\`); slash >= 0 && slash < colon {
		return false
	}
	return colon != 1 || filepath.VolumeName(repo) == ""
}

// Unavailable is the extends-unavailable error for the base e names, which
// could not be read because of cause.
func Unavailable(e *config.Extends, cause error) diag.Diagnostic {
	note := ""
	if e.Path != "" {
		note = ", path " + e.Path
	}
	return project.OnExtends(e, project.ExtendsUnavailable, diag.Error,
		fmt.Sprintf("base %q (%s at commit %s%s) is unavailable: %v", e.Name, e.Repo, e.Commit, note, cause))
}

// CacheDir is the bare repository caching repo: under $GANTRY_CACHE when
// set, otherwise os.UserCacheDir()/gantry/extends, named for the URL made
// filesystem-safe plus the first 12 hex digits of its SHA-256, so two
// URLs never share a cache.
func CacheDir(repo string) (string, error) {
	root := os.Getenv(CacheEnv)
	if root == "" {
		user, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("no cache directory (set %s): %w", CacheEnv, err)
		}
		root = filepath.Join(user, "gantry", "extends")
	}
	name := strings.Trim(unsafeRE.ReplaceAllString(repo, "-"), "-.")
	for strings.Contains(name, "..") {
		name = strings.ReplaceAll(name, "..", ".")
	}
	if len(name) > 64 {
		name = strings.TrimRight(name[:64], "-.")
	}
	sum := sha256.Sum256([]byte(repo))
	key := hex.EncodeToString(sum[:])[:12]
	if name != "" {
		key = name + "-" + key
	}
	return filepath.Join(root, key+".git"), nil
}

// Cached reports whether the cache for repo already holds commit.
func Cached(repo, commit string) bool {
	dir, err := CacheDir(repo)
	if err != nil || !shaRE.MatchString(commit) {
		return false
	}
	_, err = runGit(dir, "cat-file", "-e", "--end-of-options", commit+"^{commit}")
	return err == nil
}

// Fetch makes sure the bare cache for repo holds commit and returns the
// cache's path. A commit already cached is never fetched again, so this
// works offline. Otherwise, unless GANTRY_OFFLINE=1 (ErrOffline), it
// fetches the commit alone and, if the server refuses that, every branch.
// A repository that has no such commit gives ErrNoSuchCommit.
func Fetch(repo, commit string) (string, error) { return fetch(repo, commit, false) }

func fetch(repo, commit string, offline bool) (string, error) {
	if !shaRE.MatchString(commit) {
		return "", fmt.Errorf("commit %q is not a full lowercase commit SHA", commit)
	}
	if repo == "" || strings.HasPrefix(repo, "-") || strings.ContainsRune(repo, 0) {
		return "", fmt.Errorf("repo %q is not a repository URL", repo)
	}
	if GitDenied() {
		return "", ErrGitDenied
	}
	dir, err := CacheDir(repo)
	if err != nil {
		return "", err
	}
	if Cached(repo, commit) {
		return dir, nil
	}
	if offline || os.Getenv(OfflineEnv) == "1" {
		return "", ErrOffline
	}
	if err := initCache(dir); err != nil {
		return "", err
	}
	_, ferr := gitNet(dir, "fetch", "--depth=1", "--no-tags", "--", repo, commit)
	if ferr != nil && errors.Is(ferr, context.DeadlineExceeded) {
		return "", fmt.Errorf("git fetch %s: %w", repo, ferr)
	}
	if ferr != nil || !Cached(repo, commit) {
		// The server would not serve the commit by its SHA: fetch every
		// branch, with the history a shallow cache has cut off.
		args := []string{"fetch", "--no-tags"}
		if _, err := os.Stat(filepath.Join(dir, "shallow")); err == nil {
			args = append(args, "--unshallow")
		}
		if _, err := gitNet(dir, append(args, "--", repo, "+refs/heads/*:refs/remotes/origin/*")...); err != nil {
			return "", fmt.Errorf("git fetch %s: %w", repo, err)
		}
		if !Cached(repo, commit) {
			return "", ErrNoSuchCommit
		}
	}
	// A ref keeps the commit reachable, so git gc never prunes it.
	if _, err := runGit(dir, "update-ref", "refs/gantry/pins/"+commit, commit); err != nil {
		return "", fmt.Errorf("pin %s in the cache: %w", commit, err)
	}
	return dir, nil
}

// initCache creates the bare repository at dir if it is missing, in a
// temporary directory beside it renamed into place, so a concurrent run
// never sees a half-made cache.
func initCache(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o750); err != nil {
		return fmt.Errorf("create cache: %w", err)
	}
	tmp, err := os.MkdirTemp(parent, ".tmp-"+filepath.Base(dir)+"-")
	if err != nil {
		return fmt.Errorf("create cache: %w", err)
	}
	if _, err := runGit(tmp, "init", "--quiet", "--bare"); err != nil {
		_ = os.RemoveAll(tmp)
		return fmt.Errorf("git init --bare: %w", err)
	}
	if err := os.Rename(tmp, dir); err != nil {
		_ = os.RemoveAll(tmp)
		if _, serr := os.Stat(dir); serr == nil {
			return nil // another run made it first
		}
		return fmt.Errorf("create cache: %w", err)
	}
	return nil
}

// gitNet runs git in the cache dir for a command that reaches the network:
// with the user's credentials but only the https, ssh and file transports,
// no hooks and no prompt, stopped after netTimeout.
func gitNet(dir string, args ...string) ([]byte, error) {
	if GitDenied() {
		return nil, ErrGitDenied
	}
	ctx, cancel := context.WithTimeout(context.Background(), netTimeout)
	defer cancel()
	full := append(append([]string{"-C", dir, "-c", "core.hooksPath=" + os.DevNull}, safeArgs...), args...)
	cmd := exec.CommandContext(ctx, "git", full...) //nolint:gosec // G204: the program is git; repo and refs follow --
	cmd.Env = append(gitEnv(os.Environ(), false), "GIT_ALLOW_PROTOCOL=https:ssh:file")
	cmd.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		if ctx.Err() != nil {
			return nil, fmt.Errorf("timed out after %s: %w", netTimeout, ctx.Err())
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, errors.New(msg)
	}
	return stdout.Bytes(), nil
}

// Resolve names the commit ref is at in the base's repository repo (as
// RepoLocation gives it; ThisRepo's is the work tree's root). A full commit
// SHA is itself. In the project's own repository (local) any ref git can
// resolve is looked up there; elsewhere git ls-remote looks up HEAD (for
// ""), a full ref name, or refs/heads/<ref> and refs/tags/<ref>. A ref
// matching two commits is ambiguous. GANTRY_OFFLINE=1 forbids the remote
// lookup.
func Resolve(repo, ref string, local bool) (string, error) {
	if ref == "" {
		ref = "HEAD"
	}
	if shaRE.MatchString(ref) {
		return ref, nil
	}
	if strings.HasPrefix(ref, "-") || strings.ContainsAny(ref, "\x00\n") {
		return "", fmt.Errorf("%q is not a ref", ref)
	}
	if local {
		out, err := runGit(repo, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
		if err != nil {
			return "", fmt.Errorf("resolve %s: %w", ref, err)
		}
		return strings.TrimSpace(string(out)), nil
	}
	if os.Getenv(OfflineEnv) == "1" {
		return "", fmt.Errorf("resolve %q: %w; give a full commit SHA", ref, ErrOffline)
	}
	dir, err := CacheDir(repo)
	if err != nil {
		return "", err
	}
	if err := initCache(dir); err != nil {
		return "", err
	}
	out, err := gitNet(dir, "ls-remote", "--", repo, ref, ref+"^{}")
	if err != nil {
		return "", fmt.Errorf("git ls-remote %s: %w", repo, err)
	}
	commits := map[string]string{}
	for line := range strings.SplitSeq(strings.TrimSpace(string(out)), "\n") {
		sha, name, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if tagged, peeled := strings.CutSuffix(name, "^{}"); peeled {
			commits[tagged] = sha
		} else if _, seen := commits[name]; !seen {
			commits[name] = sha
		}
	}
	wanted := []string{ref}
	if !strings.HasPrefix(ref, "refs/") && ref != "HEAD" {
		wanted = append(wanted, "refs/heads/"+ref, "refs/tags/"+ref)
	}
	var names []string
	shas := map[string]bool{}
	for _, name := range wanted {
		if sha, ok := commits[name]; ok {
			names = append(names, name)
			shas[sha] = true
		}
	}
	switch {
	case len(names) == 0:
		return "", fmt.Errorf("no ref %q in %s; give a full commit SHA, a branch or a tag", ref, repo)
	case len(shas) > 1:
		return "", fmt.Errorf("ref %q is ambiguous in %s: %s name different commits; spell the one you mean in full", ref, repo, strings.Join(names, " and "))
	}
	return commits[names[0]], nil
}

// treeFS is the tree of commit in the git repository at dir (a work tree
// or a bare cache), read lazily: each name opened is read with Snapshot,
// once, and served from memory after. A folder read once serves every
// file under it.
type treeFS struct {
	dir, commit string
	mem         project.MemFS
	read        []string // the names Snapshot has read
}

// Open opens name in the commit's tree.
func (t *treeFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if !slices.ContainsFunc(t.read, func(r string) bool { return r == "." || r == name || strings.HasPrefix(name, r+"/") }) {
		snap, err := Snapshot(t.dir, t.commit, []string{name})
		if err != nil {
			return nil, &fs.PathError{Op: "open", Path: name, Err: err}
		}
		if t.mem == nil {
			t.mem = project.MemFS{}
		}
		for k, v := range snap {
			t.mem[path.Clean(k)] = v
		}
		t.read = append(t.read, name)
	}
	return t.mem.Open(name)
}

// ExtendsDir is GANTRY_EXTENDS_DIR: the working tree read in place of the
// pin, "" when unset.
func ExtendsDir() string { return os.Getenv(ExtendsDirEnv) }
