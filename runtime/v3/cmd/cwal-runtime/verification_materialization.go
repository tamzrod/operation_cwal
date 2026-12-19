package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// materializedTree is an isolated materialization of a captured implementation
// tree (U11). The worktree directory and the private index live in a temporary
// directory outside tracked files; the real repository index, worktree and HEAD
// are never mutated. Verification commands execute against this materialization
// with GIT_DIR/GIT_WORK_TREE/GIT_INDEX_FILE overrides, so they observe the
// frozen captured tree and the parent baseline instead of the live worktree.
type materializedTree struct {
	dir       string // isolated worktree directory holding the materialized tree
	indexFile string // private index seeded from the captured implementation tree
	gitDir    string // absolute real repository .git (read-only object/HEAD source)
	tmpRoot   string // temporary parent directory holding the index and worktree
}

// materializeCapturedTree materializes the captured implementation tree into an
// isolated directory outside tracked files. A private index is seeded from the
// captured tree with read-tree and the full tree is written out with
// checkout-index; only immutable Git objects are referenced, never rewritten.
// Any failure removes the temporary directory and fails closed.
func materializeCapturedTree(root string, captured *v3.CapturedInputs) (*materializedTree, error) {
	if captured == nil {
		return nil, fmt.Errorf("materialization requires captured inputs")
	}
	gitDirOut, err := runIsolatedGit(root, nil, "rev-parse", "--absolute-git-dir")
	if err != nil {
		return nil, fmt.Errorf("failed to resolve the repository git directory: %w", err)
	}
	gitDir := strings.TrimSpace(gitDirOut)
	if gitDir == "" {
		return nil, fmt.Errorf("failed to resolve the repository git directory: empty result")
	}

	tmpRoot, err := os.MkdirTemp("", "cwal-verification-")
	if err != nil {
		return nil, fmt.Errorf("failed to create isolated materialization directory: %w", err)
	}
	fail := func(err error) (*materializedTree, error) {
		_ = os.RemoveAll(tmpRoot)
		return nil, err
	}

	dir := filepath.Join(tmpRoot, "worktree")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fail(fmt.Errorf("failed to create materialization worktree directory: %w", err))
	}
	indexFile := filepath.Join(tmpRoot, "index")
	env := []string{"GIT_DIR=" + gitDir, "GIT_INDEX_FILE=" + indexFile}

	if _, err := runIsolatedGit(root, env, "read-tree", captured.TreeSHA); err != nil {
		return fail(fmt.Errorf("failed to seed private materialization index from the captured tree: %w", err))
	}

	cmd := exec.Command("git", "--no-optional-locks", "checkout-index", "-f", "-a")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fail(fmt.Errorf("failed to materialize the captured tree: %s: %w", strings.TrimSpace(string(out)), err))
	}

	return &materializedTree{
		dir:       dir,
		indexFile: indexFile,
		gitDir:    gitDir,
		tmpRoot:   tmpRoot,
	}, nil
}

// env returns the environment overrides that bind Git commands to this
// materialization: the real object database and HEAD (read-only), the isolated
// worktree directory and the private index seeded from the captured tree.
func (m *materializedTree) env() []string {
	return []string{
		"GIT_DIR=" + m.gitDir,
		"GIT_WORK_TREE=" + m.dir,
		"GIT_INDEX_FILE=" + m.indexFile,
	}
}

// fingerprint returns a deterministic content fingerprint of the materialized
// worktree: every regular file with its SHA-256 content hash, sorted by path.
// Any non-regular file or traversal error fails closed so changed inputs can
// never pass as unchanged.
func (m *materializedTree) fingerprint() (string, error) {
	var entries []string
	err := filepath.WalkDir(m.dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("non-regular file %s in materialized tree", path)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(m.dir, path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		entries = append(entries, filepath.ToSlash(rel)+"="+hex.EncodeToString(sum[:]))
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("failed to fingerprint materialized inputs: %w", err)
	}
	sort.Strings(entries)
	combined := strings.Join(entries, "\n")
	sum := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(sum[:]), nil
}

// cleanup removes the isolated materialization directory and private index.
func (m *materializedTree) cleanup() {
	if m == nil || m.tmpRoot == "" {
		return
	}
	_ = os.RemoveAll(m.tmpRoot)
}

// runIsolatedGit runs a read-only Git command at dir with optional extra
// environment assignments and returns trimmed stdout. --no-optional-locks
// guarantees the real index is never refreshed or written.
func runIsolatedGit(dir string, env []string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	if len(env) > 0 {
		cmd.Env = append(os.Environ(), env...)
	}
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s failed: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}