//go:build !windows

package v3

import (
	"errors"
	"syscall"
)

// errLockWouldBlock is the platform-normalized "lock contended" signal. The
// shared primitive maps it to ErrLockBusy; EWOULDBLOCK and EAGAIN are distinct
// values on some Unix platforms, so both are normalized here.
var errLockWouldBlock = errors.New("coordination lock would block")

// openCoordinationDir opens the coordination directory once with
// O_DIRECTORY|O_CLOEXEC and returns its descriptor.
func openCoordinationDir(abs string) (int, error) {
	return syscall.Open(abs, syscall.O_DIRECTORY|syscall.O_CLOEXEC, 0)
}

// closeCoordinationDir releases the directory descriptor.
func closeCoordinationDir(h *CommonDirHandle) error {
	return syscall.Close(h.dirFD)
}

// openLockFile opens (creating if missing) the coordination lock file with
// O_RDWR|O_CREAT|O_CLOEXEC and returns its descriptor.
func openLockFile(path string) (int, error) {
	return syscall.Open(path, syscall.O_RDWR|syscall.O_CREAT|syscall.O_CLOEXEC, 0o644)
}

// lockExclusively takes the nonblocking exclusive flock on fd. Contention is
// normalized to errLockWouldBlock.
func lockExclusively(fd int) error {
	err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return errLockWouldBlock
	}
	return err
}

// unlockFile releases the flock on fd.
func unlockFile(fd int) error {
	return syscall.Flock(fd, syscall.LOCK_UN)
}

// closeFD closes a coordination file descriptor.
func closeFD(fd int) error {
	return syscall.Close(fd)
}

// fsyncCoordinationDir fsyncs the directory descriptor so a committed rename
// survives a crash.
func fsyncCoordinationDir(dir *CommonDirHandle) error {
	return syscall.Fsync(dir.dirFD)
}