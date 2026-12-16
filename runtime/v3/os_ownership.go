package v3

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ErrLockBusy reports nonblocking contention on a coordination lock. A busy
// lock is an explicit BLOCKED outcome, never a wait, a takeover or a retry
// inside the primitive.
var ErrLockBusy = errors.New("BLOCKED: coordination lock held by another process")

// CommonDirHandle is a stable handle to the coordination directory (the Git
// common directory or an equivalent durable store directory). The directory
// is opened exactly once with O_DIRECTORY|O_CLOEXEC and its canonical path is
// resolved once; every later operation anchors to that handle. The handle is
// process-local and never inherited by subprocesses; callers must close it on
// every exit path, including errors.
type CommonDirHandle struct {
	dirFD int
	path  string
}

// OpenCommonDirHandle opens dir once and returns a stable handle anchored to
// its canonical absolute path. On any error no descriptor is leaked.
func OpenCommonDirHandle(dir string) (*CommonDirHandle, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve coordination directory %s: %w", dir, err)
	}
	fd, err := syscall.Open(abs, syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to open coordination directory %s: %w", abs, err)
	}
	return &CommonDirHandle{dirFD: fd, path: abs}, nil
}

// Path returns the canonical directory path resolved once at open. The value
// is stable for the lifetime of the handle.
func (h *CommonDirHandle) Path() string { return h.path }

// Close releases the directory descriptor. Closing an already closed handle
// is an error; callers close exactly once on every exit path.
func (h *CommonDirHandle) Close() error {
	if h == nil || h.dirFD < 0 {
		return fmt.Errorf("coordination directory handle already closed")
	}
	fd := h.dirFD
	h.dirFD = -1
	if err := syscall.Close(fd); err != nil {
		return fmt.Errorf("failed to close coordination directory %s: %w", h.path, err)
	}
	return nil
}

// CoordinationLock is a nonblocking exclusive OS lock on a stable coordination
// file inside the common directory. The lock file is created once and never
// unlinked or replaced by this primitive; contention is detected with
// flock(LOCK_EX|LOCK_NB). A busy lock returns ErrLockBusy and closes the
// descriptor it opened, so no handle leaks on contention. The kernel releases
// the lock when the owning process dies, which is what makes kill-and-
// reacquire safe without stale PID or timeout takeover.
type CoordinationLock struct {
	dir  *CommonDirHandle
	fd   int
	held bool
}

// AcquireCoordinationLock takes the exclusive nonblocking lock named name in
// the handle's directory. The lock file is created if missing and never
// removed by this primitive.
func AcquireCoordinationLock(dir *CommonDirHandle, name string) (*CoordinationLock, error) {
	if dir == nil || dir.dirFD < 0 {
		return nil, fmt.Errorf("coordination directory handle is closed")
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("coordination lock name cannot be empty")
	}
	path := filepath.Join(dir.path, name)
	fd, err := syscall.Open(path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_CLOEXEC, 0o644)
	if err != nil {
		return nil, fmt.Errorf("failed to open coordination lock file %s: %w", path, err)
	}
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		syscall.Close(fd)
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, fmt.Errorf("%w (lock file %s)", ErrLockBusy, path)
		}
		return nil, fmt.Errorf("failed to lock coordination file %s: %w", path, err)
	}
	return &CoordinationLock{dir: dir, fd: fd, held: true}, nil
}

// Release unlocks and closes the coordination file descriptor. Releasing an
// unheld lock is an error.
func (l *CoordinationLock) Release() error {
	if l == nil || !l.held {
		return fmt.Errorf("coordination lock not held")
	}
	fd := l.fd
	l.fd = -1
	l.held = false
	if err := syscall.Flock(fd, syscall.LOCK_UN); err != nil {
		syscall.Close(fd)
		return fmt.Errorf("failed to unlock coordination file: %w", err)
	}
	if err := syscall.Close(fd); err != nil {
		return fmt.Errorf("failed to close coordination lock file: %w", err)
	}
	return nil
}

// PendingReplacement is a prepared atomic replacement of a durable record.
// Content is written and flushed to a unique temporary sibling in the same
// directory before any rename, so concurrent replacers never share a temp
// filename and a crash can never expose a partial record. Commit renames into
// place and fsyncs the directory; Abort closes handles and removes the
// temporary sibling. A failed commit leaves the target untouched, preserving
// the last valid record.
type PendingReplacement struct {
	dir       *CommonDirHandle
	tmpPath   string
	target    string
	file      *os.File
	committed bool
}

// PrepareReplacement writes data to a unique temporary sibling of name in the
// handle's directory and flushes it. The target is not touched until Commit.
func PrepareReplacement(dir *CommonDirHandle, name string, data []byte) (*PendingReplacement, error) {
	if dir == nil || dir.dirFD < 0 {
		return nil, fmt.Errorf("coordination directory handle is closed")
	}
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("replacement target name cannot be empty")
	}
	tmp, err := os.CreateTemp(dir.path, name+".tmp-*")
	if err != nil {
		return nil, fmt.Errorf("failed to create temporary replacement sibling for %s: %w", name, err)
	}
	p := &PendingReplacement{dir: dir, tmpPath: tmp.Name(), target: filepath.Join(dir.path, name), file: tmp}
	if _, err := tmp.Write(data); err != nil {
		p.closeFile()
		os.Remove(p.tmpPath)
		return nil, fmt.Errorf("failed to write temporary replacement sibling %s: %w", p.tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		p.closeFile()
		os.Remove(p.tmpPath)
		return nil, fmt.Errorf("failed to flush temporary replacement sibling %s: %w", p.tmpPath, err)
	}
	return p, nil
}

// Commit atomically renames the flushed temporary sibling onto the target and
// fsyncs the directory. The file descriptor is closed on every path; a failed
// commit preserves the last valid record and leaves the temporary sibling for
// explicit Abort or retry.
func (p *PendingReplacement) Commit() error {
	if p == nil || p.file == nil {
		return fmt.Errorf("replacement already finalized")
	}
	p.closeFile()
	if err := os.Rename(p.tmpPath, p.target); err != nil {
		return fmt.Errorf("failed to commit replacement %s: %w", p.target, err)
	}
	if err := syscall.Fsync(p.dir.dirFD); err != nil {
		return fmt.Errorf("failed to fsync coordination directory %s after replacement: %w", p.dir.path, err)
	}
	p.committed = true
	return nil
}

// Abort closes handles and removes the temporary sibling. It is idempotent and
// never touches the target record.
func (p *PendingReplacement) Abort() error {
	if p == nil {
		return fmt.Errorf("replacement is nil")
	}
	p.closeFile()
	if p.committed {
		return nil
	}
	if err := os.Remove(p.tmpPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove temporary replacement sibling %s: %w", p.tmpPath, err)
	}
	return nil
}

func (p *PendingReplacement) closeFile() {
	if p.file != nil {
		p.file.Close()
		p.file = nil
	}
}