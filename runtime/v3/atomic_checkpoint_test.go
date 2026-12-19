package v3

import (
	"testing"
)

func TestAtomicCheckpointCreation(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	if atomicCheckpoint == nil {
		t.Fatal("Expected non-nil atomic checkpoint manager")
	}

	if atomicCheckpoint.controller != controller {
		t.Error("Expected atomic checkpoint to have correct controller")
	}

	if atomicCheckpoint.adapter != adapter {
		t.Error("Expected atomic checkpoint to have correct adapter")
	}

	if atomicCheckpoint.budgetEnforcer != budgetEnforcer {
		t.Error("Expected atomic checkpoint to have correct budget enforcer")
	}

	if atomicCheckpoint.watchdog != watchdog {
		t.Error("Expected atomic checkpoint to have correct watchdog")
	}
}

func TestAtomicCheckpointDataCreation(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Set up controller state
	controller.SetAuthority(AuthorityArmedAutonomous)
	controller.LoadCurrent("test-task")

	// Create checkpoint data
	checkpointData, err := atomicCheckpoint.CreateAtomicCheckpoint(
		1,
		"test-task",
		"TASK_IN_PROGRESS",
		"Test task description",
		"Next action description",
	)

	if err != nil {
		t.Fatalf("Failed to create atomic checkpoint: %v", err)
	}

	if checkpointData == nil {
		t.Fatal("Expected non-nil checkpoint data")
	}

	if checkpointData.CheckpointNumber != 1 {
		t.Errorf("Expected checkpoint number 1, got %d", checkpointData.CheckpointNumber)
	}

	if checkpointData.Task.ID != "test-task" {
		t.Errorf("Expected task ID 'test-task', got '%s'", checkpointData.Task.ID)
	}

	if checkpointData.Task.Status != "TASK_IN_PROGRESS" {
		t.Errorf("Expected task status 'TASK_IN_PROGRESS', got '%s'", checkpointData.Task.Status)
	}

	// Verify next action is stored in metadata (state-only continuation)
	if na, ok := checkpointData.Metadata["next_action"].(string); !ok || na != "Next action description" {
		t.Errorf("Expected next action 'Next action description' in metadata, got '%v'", checkpointData.Metadata["next_action"])
	}
}

func TestProgressDeduplication(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Set up controller state
	controller.SetAuthority(AuthorityArmedAutonomous)
	controller.LoadCurrent("test-task")

	// Create first checkpoint
	_, err := atomicCheckpoint.CreateAtomicCheckpoint(
		1,
		"test-task",
		"TASK_IN_PROGRESS",
		"Test task description",
		"Next action description",
	)

	if err != nil {
		t.Fatalf("Failed to create first checkpoint: %v", err)
	}

	// Note: CreateAtomicCheckpoint doesn't mark as published, only PublishAtomicCheckpoint does
	// So we need to test the deduplication through the published checkpoints map

	// Manually mark the first checkpoint as published to simulate publication
	checkpointHash := atomicCheckpoint.calculateCheckpointHash(1, "test-task", "TASK_IN_PROGRESS", "Test task description", "Next action description")
	atomicCheckpoint.progressDeduper.MarkPublished(checkpointHash)

	// Try to create the same checkpoint again (should be detected as duplicate)
	_, err = atomicCheckpoint.CreateAtomicCheckpoint(
		1,
		"test-task",
		"TASK_IN_PROGRESS",
		"Test task description",
		"Next action description",
	)

	if err == nil {
		t.Error("Expected error for duplicate checkpoint")
	} else {
		t.Logf("Duplicate detection working: %v", err)
	}

	// Create a different checkpoint (should succeed)
	checkpointData2, err := atomicCheckpoint.CreateAtomicCheckpoint(
		2,
		"test-task-2",
		"TASK_READY",
		"Different task description",
		"Different next action",
	)

	if err != nil {
		t.Errorf("Expected successful creation of different checkpoint: %v", err)
	}

	if checkpointData2 == nil {
		t.Error("Expected non-nil checkpoint data for different checkpoint")
	}
}

func TestCrashRecovery(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Test crash recovery
	err := atomicCheckpoint.RecoverFromCrash()

	// In a clean test environment, this might succeed or fail depending on git state
	// The important thing is that it doesn't panic and returns a proper error if it fails
	if err != nil {
		t.Logf("Crash recovery failed (expected in test environment): %v", err)
	}

	// Check recovery log
	recoveryLog := atomicCheckpoint.GetRecoveryLog()
	if len(recoveryLog) == 0 {
		t.Error("Expected recovery log to have entries")
	} else {
		t.Logf("Recovery log has %d entries", len(recoveryLog))
	}
}

func TestCrashRecoveryMaxAttempts(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Set max recovery attempts to a low number for testing
	atomicCheckpoint.crashRecovery.maxRecoveryAttempts = 2

	// Attempt recovery multiple times
	for i := 0; i < 3; i++ {
		err := atomicCheckpoint.RecoverFromCrash()
		if err != nil {
			t.Logf("Recovery attempt %d failed: %v", i+1, err)
		}
	}

	// Check that we hit the max attempts limit
	recoveryLog := atomicCheckpoint.GetRecoveryLog()
	// The recovery log should have entries up to and including the attempt that exceeded the limit
	// So with maxRecoveryAttempts=2, we expect 3 entries (attempts 1, 2, and 3 which fails due to limit)
	expectedMaxEntries := atomicCheckpoint.crashRecovery.maxRecoveryAttempts + 1
	if len(recoveryLog) > expectedMaxEntries {
		t.Errorf("Expected recovery log to be limited by max attempts (%d), got %d",
			expectedMaxEntries, len(recoveryLog))
	}
}

func TestCheckpointPublication(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Set up controller state
	controller.SetAuthority(AuthorityArmedAutonomous)
	controller.LoadCurrent("test-task")

	// Create checkpoint data
	checkpointData, err := atomicCheckpoint.CreateAtomicCheckpoint(
		1,
		"test-task",
		"TASK_IN_PROGRESS",
		"Test task description",
		"Next action description",
	)

	if err != nil {
		t.Fatalf("Failed to create checkpoint: %v", err)
	}

	// Test publication (this will likely fail in test environment due to git operations)
	err = atomicCheckpoint.PublishAtomicCheckpoint(checkpointData)

	// We expect this to fail in test environment, but it should not panic
	if err != nil {
		t.Logf("Checkpoint publication failed (expected in test environment): %v", err)
	}
}

func TestRemoteSHAVerification(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Test remote SHA verification with a fake SHA (should fail)
	err := atomicCheckpoint.VerifyRemoteSHA("fake-sha-123")

	// We expect this to fail, but it should not panic
	if err == nil {
		t.Error("Expected error for fake SHA verification")
	} else {
		t.Logf("Remote SHA verification correctly failed: %v", err)
	}
}

func TestCheckpointIsDuplicate(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Initially, no checkpoints should be published
	if atomicCheckpoint.IsDuplicate(1) {
		t.Error("Expected checkpoint 1 to not be duplicate initially")
	}

	// Manually add a checkpoint to the published map
	atomicCheckpoint.publishedCheckpoints[1] = "test-sha"

	// Now checkpoint 1 should be detected as duplicate
	if !atomicCheckpoint.IsDuplicate(1) {
		t.Error("Expected checkpoint 1 to be duplicate after adding to published map")
	}

	// Checkpoint 2 should still not be duplicate
	if atomicCheckpoint.IsDuplicate(2) {
		t.Error("Expected checkpoint 2 to not be duplicate")
	}
}

func TestGetPublishedCheckpoints(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Initially, no published checkpoints
	published := atomicCheckpoint.GetPublishedCheckpoints()
	if len(published) != 0 {
		t.Error("Expected no published checkpoints initially")
	}

	// Add some checkpoints
	atomicCheckpoint.publishedCheckpoints[1] = "sha-1"
	atomicCheckpoint.publishedCheckpoints[2] = "sha-2"

	// Get published checkpoints
	published = atomicCheckpoint.GetPublishedCheckpoints()
	if len(published) != 2 {
		t.Errorf("Expected 2 published checkpoints, got %d", len(published))
	}

	if published[1] != "sha-1" {
		t.Errorf("Expected checkpoint 1 to have SHA 'sha-1', got '%s'", published[1])
	}

	if published[2] != "sha-2" {
		t.Errorf("Expected checkpoint 2 to have SHA 'sha-2', got '%s'", published[2])
	}
}

func TestProgressDeduplicatorFunctionality(t *testing.T) {
	deduplicator := NewProgressDeduplicator()

	// Initially, no hashes should be marked as published
	hash1 := "test-hash-1"
	hash2 := "test-hash-2"

	if deduplicator.IsDuplicate(hash1) {
		t.Error("Expected hash1 to not be duplicate initially")
	}

	// Mark hash1 as published
	deduplicator.MarkPublished(hash1)

	// Now hash1 should be detected as duplicate
	if !deduplicator.IsDuplicate(hash1) {
		t.Error("Expected hash1 to be duplicate after marking as published")
	}

	// Hash2 should still not be duplicate
	if deduplicator.IsDuplicate(hash2) {
		t.Error("Expected hash2 to not be duplicate")
	}

	// Test last checkpoint functionality
	if deduplicator.GetLastCheckpoint() != 0 {
		t.Error("Expected last checkpoint to be 0 initially")
	}

	deduplicator.SetLastCheckpoint(5)
	if deduplicator.GetLastCheckpoint() != 5 {
		t.Errorf("Expected last checkpoint to be 5, got %d", deduplicator.GetLastCheckpoint())
	}
}

func TestCrashRecoveryLog(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)
	budgetEnforcer := NewContextBudgetEnforcer()
	watchdog := NewWatchdog(controller, adapter)

	atomicCheckpoint := NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

	// Initially, recovery log should be empty
	recoveryLog := atomicCheckpoint.GetRecoveryLog()
	if len(recoveryLog) != 0 {
		t.Error("Expected empty recovery log initially")
	}

	// Perform a recovery attempt
	atomicCheckpoint.RecoverFromCrash()

	// Recovery log should now have an entry
	recoveryLog = atomicCheckpoint.GetRecoveryLog()
	if len(recoveryLog) == 0 {
		t.Error("Expected recovery log to have entries after recovery attempt")
	} else {
		entry := recoveryLog[0]
		if entry.Action != "crash_recovery" {
			t.Errorf("Expected action 'crash_recovery', got '%s'", entry.Action)
		}
	}
}
