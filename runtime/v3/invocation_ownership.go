package v3

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// invocationLockName is the stable coordination lock file name inside the
// coordination directory. It is created once and never unlinked or replaced,
// so contention is detected by the kernel rather than by stale PID files.
const invocationLockName = "cwal-invocation.lock"

// InvocationOwnership is the OS-level invocation lock for one runtime
// invocation (U06). It anchors to a CommonDirHandle opened once on the
// coordination directory and holds a nonblocking exclusive flock on a stable
// coordination file inside it. The descriptors are process-local and never
// inherited by subprocesses (O_CLOEXEC); the kernel releases the lock when
// the owning process dies, so kill-and-reacquire needs no stale PID or
// timeout takeover. Callers release exactly once on every exit path; Release
// is idempotent and safe on a nil receiver.
type InvocationOwnership struct {
	dir      *CommonDirHandle
	lock     *CoordinationLock
	released bool
}

// AcquireInvocationOwnership resolves the coordination directory for root
// once and acquires the nonblocking exclusive invocation lock. A busy lock
// returns an error wrapping ErrLockBusy: an explicit BLOCKED outcome, never
// a wait, takeover or retry inside this primitive. On any failure no
// descriptor leaks.
func AcquireInvocationOwnership(root string) (*InvocationOwnership, error) {
	coordDir, err := resolveCoordinationDir(root)
	if err != nil {
		return nil, fmt.Errorf("invocation ownership: %w", err)
	}
	dir, err := OpenCommonDirHandle(coordDir)
	if err != nil {
		return nil, fmt.Errorf("invocation ownership: %w", err)
	}
	lock, err := AcquireCoordinationLock(dir, invocationLockName)
	if err != nil {
		_ = dir.Close()
		return nil, fmt.Errorf("invocation ownership: %w", err)
	}
	return &InvocationOwnership{dir: dir, lock: lock}, nil
}

// Held reports whether the ownership handle is live: acquired and not yet
// released. A nil receiver is never held. Store writes that carry an owner
// (U07) validate this before writing, so a released or missing owner blocks
// with no mutation.
func (o *InvocationOwnership) Held() bool { return o != nil && !o.released }

// Release unlocks the coordination file and closes the directory handle.
// Releasing twice is a no-op; every exit path releases exactly once.
func (o *InvocationOwnership) Release() error {
	if o == nil || o.released {
		return nil
	}
	o.released = true
	err := o.lock.Release()
	if cerr := o.dir.Close(); err == nil {
		err = cerr
	}
	return err
}

// resolveCoordinationDir resolves the coordination directory for root once.
// A normal checkout uses its Git common directory; a linked worktree follows
// its .git pointer file to the main repository's common directory. A root
// without any Git checkout (deterministic fixtures simulate Git through
// injected runners) anchors to the package evidence directory, which is
// gitignored by convention and never part of the published tree.
func resolveCoordinationDir(root string) (string, error) {
	dotGit := filepath.Join(root, ".git")
	info, err := os.Lstat(dotGit)
	switch {
	case err == nil && info.IsDir():
		return dotGit, nil
	case err == nil:
		return resolveWorktreeCommonDir(root, dotGit)
	case os.IsNotExist(err):
		evidence := filepath.Join(root, ".cwal")
		if err := os.MkdirAll(evidence, 0o755); err != nil {
			return "", fmt.Errorf("failed to create evidence coordination directory %s: %w", evidence, err)
		}
		return evidence, nil
	default:
		return "", fmt.Errorf("failed to inspect Git common directory %s: %w", dotGit, err)
	}
}

// resolveWorktreeCommonDir follows a linked worktree .git pointer file to the
// main repository's common directory. The pointer names
// <main>/.git/worktrees/<name>; the common directory is two levels up.
func resolveWorktreeCommonDir(root, dotGit string) (string, error) {
	data, err := os.ReadFile(dotGit)
	if err != nil {
		return "", fmt.Errorf("failed to read worktree gitdir pointer %s: %w", dotGit, err)
	}
	const prefix = "gitdir: "
	line := strings.TrimSpace(string(data))
	if !strings.HasPrefix(line, prefix) {
		return "", fmt.Errorf("unrecognized worktree gitdir pointer %s: %q", dotGit, line)
	}
	gitdir := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(root, gitdir)
	}
	if filepath.Base(filepath.Dir(gitdir)) == "worktrees" {
		gitdir = filepath.Dir(filepath.Dir(gitdir))
	}
	return gitdir, nil
}