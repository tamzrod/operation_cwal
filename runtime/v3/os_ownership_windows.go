//go:build windows

package v3

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

// errLockWouldBlock is the platform-normalized "lock contended" signal. The
// shared primitive maps it to ErrLockBusy.
var errLockWouldBlock = errors.New("coordination lock would block")

var (
	kernel32         = syscall.NewLazyDLL("kernel32.dll")
	procLockFileEx   = kernel32.NewProc("LockFileEx")
	procUnlockFileEx = kernel32.NewProc("UnlockFileEx")
)

const (
	lockfileExclusiveLock   = 0x00000002 // LOCKFILE_EXCLUSIVE_LOCK
	lockfileFailImmediately = 0x00000001 // LOCKFILE_FAIL_IMMEDIATELY
	errorLockViolation      = syscall.Errno(33) // ERROR_LOCK_VIOLATION
)

// openCoordinationDir validates the coordination directory and returns -1:
// native Windows has no directory descriptor, so the handle anchors to the
// canonical absolute path only. The exclusive semantics come from LockFileEx
// on the lock file, not from a directory descriptor.
func openCoordinationDir(abs string) (int, error) {
	info, err := os.Stat(abs)
	if err != nil {
		return -1, err
	}
	if !info.IsDir() {
		return -1, fmt.Errorf("coordination path %s is not a directory", abs)
	}
	return -1, nil
}

// closeCoordinationDir releases the directory descriptor when one exists.
func closeCoordinationDir(h *CommonDirHandle) error {
	if h.dirFD < 0 {
		return nil
	}
	return syscall.CloseHandle(syscall.Handle(h.dirFD))
}

// openLockFile opens (creating if missing) the coordination lock file for
// read/write with full sharing and returns its handle as an int. Handles from
// CreateFile are non-inheritable by default, matching the O_CLOEXEC contract.
func openLockFile(path string) (int, error) {
	h, err := syscall.CreateFile(syscall.StringToUTF16Ptr(path),
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_ALWAYS, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return -1, err
	}
	return int(h), nil
}

// lockExclusively takes the nonblocking exclusive LockFileEx lock over the
// whole file on fd. Contention (ERROR_LOCK_VIOLATION) is normalized to
// errLockWouldBlock. The overlapped structure is stack-allocated because
// LOCKFILE_FAIL_IMMEDIATELY completes synchronously.
func lockExclusively(fd int) error {
	var overlapped syscall.Overlapped
	r1, _, err := procLockFileEx.Call(uintptr(syscall.Handle(fd)),
		uintptr(lockfileExclusiveLock|lockfileFailImmediately), 0,
		0, ^uintptr(0), uintptr(unsafe.Pointer(&overlapped)))
	if r1 == 0 {
		if errors.Is(err, errorLockViolation) {
			return errLockWouldBlock
		}
		return err
	}
	return nil
}

// unlockFile releases the LockFileEx lock on fd.
func unlockFile(fd int) error {
	var overlapped syscall.Overlapped
	r1, _, err := procUnlockFileEx.Call(uintptr(syscall.Handle(fd)), 0, 0, ^uintptr(0),
		uintptr(unsafe.Pointer(&overlapped)))
	if r1 == 0 {
		return err
	}
	return nil
}

// closeFD closes a coordination file handle.
func closeFD(fd int) error {
	return syscall.CloseHandle(syscall.Handle(fd))
}

// fsyncCoordinationDir is a no-op on native Windows: there is no directory
// fsync API, and the replacement content is already flushed to the temporary
// sibling (tmp.Sync) before the rename, so a crash exposes either the old or
// the new complete record, never a partial one.
func fsyncCoordinationDir(dir *CommonDirHandle) error {
	_ = dir
	return nil
}