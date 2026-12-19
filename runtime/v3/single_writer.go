package v3

import (
	"fmt"
	"sync"
)

// SingleWriter enforces single writer constraint for package mutations.
type SingleWriter struct {
	mu       sync.Mutex
	writerID string
	locked   bool
}

// NewSingleWriter creates a new single writer enforcement mechanism.
func NewSingleWriter() *SingleWriter {
	return &SingleWriter{
		locked: false,
	}
}

// Acquire attempts to acquire the writer lock with the given ID.
// Returns an error if another writer already holds the lock.
func (sw *SingleWriter) Acquire(writerID string) error {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	if sw.locked && sw.writerID != writerID {
		return fmt.Errorf("writer lock held by %s, cannot acquire as %s", sw.writerID, writerID)
	}

	sw.writerID = writerID
	sw.locked = true
	return nil
}

// Release releases the writer lock if held by the given ID.
func (sw *SingleWriter) Release(writerID string) error {
	sw.mu.Lock()
	defer sw.mu.Unlock()

	if !sw.locked {
		return fmt.Errorf("no writer lock held")
	}

	if sw.writerID != writerID {
		return fmt.Errorf("writer lock held by %s, cannot release as %s", sw.writerID, writerID)
	}

	sw.locked = false
	sw.writerID = ""
	return nil
}

// IsLocked returns whether the writer lock is currently held.
func (sw *SingleWriter) IsLocked() bool {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	return sw.locked
}

// CurrentWriter returns the current writer ID, or empty string if not locked.
func (sw *SingleWriter) CurrentWriter() string {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if !sw.locked {
		return ""
	}
	return sw.writerID
}
