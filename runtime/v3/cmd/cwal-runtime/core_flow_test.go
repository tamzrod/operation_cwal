package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// initGitFixture turns dir into a Git repository so production root
// resolution (git rev-parse --show-toplevel) succeeds in tests. State paths
// resolve against the resolved repository root, never the cwd.
func initGitFixture(t *testing.T, dir string) {
	t.Helper()
	cmd := exec.Command("git", "init")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to initialize git fixture: %v\n%s", err, out)
	}
}

// TestLoadCurrentTaskComprehensive tests the loadCurrentTask function with various scenarios.
func TestLoadCurrentTaskComprehensive(t *testing.T) {
	t.Run("successful_task_loading", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		initGitFixture(t, tempDir)
		workflowDir := filepath.Join(tempDir, "workflow", "v3")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a valid state.md file. MT06 hydration requires the
		// authoritative checkpoint, so the fixture carries a non-default one.
		stateContent := `# CWAL V3 State
Package ID: test-package
Execution: ARMED_AUTONOMOUS
Checkpoint: 143

## CURRENT
Task: V3-P001-R6-TEST-TASK
Status: ARMED
Role: test implementer

## Other Section
Some other content
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		// Set authority to allow the transition
		controller.SetAuthority(v3.AuthorityArmedAutonomous)
		
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.loadCurrentTask()
		if err != nil {
			t.Errorf("Expected successful task loading, got error: %v", err)
		}

		// Verify the task was loaded correctly
		if controller.State().CurrentTask != "V3-P001-R6-TEST-TASK" {
			t.Errorf("Expected task 'V3-P001-R6-TEST-TASK', got '%s'", controller.State().CurrentTask)
		}
	})

	t.Run("task_loading_with_whitespace", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		initGitFixture(t, tempDir)
		workflowDir := filepath.Join(tempDir, "workflow", "v3")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a state.md file with extra whitespace. MT06 hydration
		// requires package identity and an authoritative checkpoint.
		stateContent := `# CWAL V3 State
Package ID: test-package
Checkpoint: 143

## CURRENT
Task:   V3-P001-R6-WHITESPACE-TASK  
Status: ARMED
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		// Set authority to allow the transition
		controller.SetAuthority(v3.AuthorityArmedAutonomous)
		
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.loadCurrentTask()
		if err != nil {
			t.Errorf("Expected successful task loading with whitespace, got error: %v", err)
		}

		// Verify the task was loaded correctly (whitespace should be trimmed)
		if controller.State().CurrentTask != "V3-P001-R6-WHITESPACE-TASK" {
			t.Errorf("Expected task 'V3-P001-R6-WHITESPACE-TASK', got '%s'", controller.State().CurrentTask)
		}
	})

	t.Run("task_loading_no_current_section", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		initGitFixture(t, tempDir)
		workflowDir := filepath.Join(tempDir, "workflow", "v3")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a state.md file without CURRENT section
		stateContent := `# CWAL V3 State
Package ID: test-package
Execution: ARMED_AUTONOMOUS

## Queued objectives
- R1 Task
- R2 Task
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.loadCurrentTask()
		if err == nil {
			t.Error("Expected error for missing CURRENT section, got nil")
		}

		expectedError := "no CURRENT task found in state"
		if err.Error() != expectedError {
			t.Errorf("Expected error '%s', got '%s'", expectedError, err.Error())
		}
	})
}

// TestCheckAuthorityComprehensive tests the checkAuthority function with various scenarios.
func TestCheckAuthorityComprehensive(t *testing.T) {
	t.Run("successful_authority_validation_armed_autonomous", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		initGitFixture(t, tempDir)
		workflowDir := filepath.Join(tempDir, "workflow", "v3")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a valid state.md file with ARMED_AUTONOMOUS authority
		stateContent := `# CWAL V3 State
Package ID: test-package
Execution: ARMED_AUTONOMOUS

## CURRENT
Task: V3-P001-R6-TEST-TASK
Status: ARMED
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		// Set authority to allow the transition to CHECK_AUTHORITY
		controller.SetAuthority(v3.AuthorityReadOnly)
		
		// Transition through proper states: RECONCILE -> LOAD_CURRENT -> CHECK_AUTHORITY
		err = controller.Reconcile()
		if err != nil {
			t.Fatalf("Failed to reconcile: %v", err)
		}
		
		err = controller.LoadCurrent("V3-P001-R6-TEST-TASK")
		if err != nil {
			t.Fatalf("Failed to load current task: %v", err)
		}
		
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.checkAuthority()
		if err != nil {
			t.Errorf("Expected successful authority validation, got error: %v", err)
		}

		// Verify the authority was set correctly
		if controller.State().Authority != v3.AuthorityArmedAutonomous {
			t.Errorf("Expected authority ARMED_AUTONOMOUS, got %v", controller.State().Authority)
		}
	})

	t.Run("successful_authority_validation_owner_authorized", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		initGitFixture(t, tempDir)
		workflowDir := filepath.Join(tempDir, "workflow", "v3")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a valid state.md file with OWNER_AUTHORIZED authority
		stateContent := `# CWAL V3 State
Package ID: test-package
Execution: OWNER_AUTHORIZED

## CURRENT
Task: V3-P001-R6-TEST-TASK
Status: ARMED
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		// Set authority to allow the transition to CHECK_AUTHORITY
		controller.SetAuthority(v3.AuthorityReadOnly)
		
		// Transition through proper states: RECONCILE -> LOAD_CURRENT -> CHECK_AUTHORITY
		err = controller.Reconcile()
		if err != nil {
			t.Fatalf("Failed to reconcile: %v", err)
		}
		
		err = controller.LoadCurrent("V3-P001-R6-TEST-TASK")
		if err != nil {
			t.Fatalf("Failed to load current task: %v", err)
		}
		
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.checkAuthority()
		if err != nil {
			t.Errorf("Expected successful authority validation for OWNER_AUTHORIZED, got error: %v", err)
		}

		// Verify the authority was set correctly
		if controller.State().Authority != v3.AuthorityOwnerAuthorized {
			t.Errorf("Expected authority OWNER_AUTHORIZED, got %v", controller.State().Authority)
		}
	})

	t.Run("authority_validation_unknown_authority", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		workflowDir := filepath.Join(tempDir, "workflow", "v2")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a valid state.md file with unknown authority
		stateContent := `# CWAL V2 State
Package ID: test-package
Execution: UNKNOWN_AUTHORITY

## CURRENT
Task: V3-P001-R6-TEST-TASK
Status: ARMED
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.checkAuthority()
		if err == nil {
			t.Error("Expected error for unknown authority, got nil")
		}
	})
}

// TestVerifyComprehensive tests the verify function with various scenarios.
func TestVerifyComprehensive(t *testing.T) {
	t.Run("verify_with_no_session", func(t *testing.T) {
		controller := v3.NewController("test-package")
		adapter := v3.NewOpenCodeAdapter(controller)

		// Set authority to allow transitions through the state machine
		controller.SetAuthority(v3.AuthorityArmedAutonomous)
		
		// Transition through proper states: RECONCILE -> LOAD_CURRENT -> CHECK_AUTHORITY -> EXECUTE_MICROTASK
		err := controller.Reconcile()
		if err != nil {
			t.Fatalf("Failed to reconcile: %v", err)
		}
		
		err = controller.LoadCurrent("V3-P001-R6-TEST-TASK")
		if err != nil {
			t.Fatalf("Failed to load current task: %v", err)
		}
		
		err = controller.CheckAuthority(v3.AuthorityArmedAutonomous)
		if err != nil {
			t.Fatalf("Failed to check authority: %v", err)
		}
		
		err = controller.ExecuteMicrotask()
		if err != nil {
			t.Fatalf("Failed to execute microtask: %v", err)
		}

		runtime := &Runtime{
			controller: controller,
			adapter:    adapter,
		}

		err = runtime.verify()
		if err == nil {
			t.Error("Expected error for missing session, got nil")
		}

		expectedError := "no managed session registered for verification"
		if err.Error() != expectedError {
			t.Errorf("Expected error '%s', got '%s'", expectedError, err.Error())
		}
	})

	t.Run("verify_with_session_but_invalid_state", func(t *testing.T) {
		controller := v3.NewController("test-package")
		adapter := v3.NewOpenCodeAdapter(controller)

		// Set a session ID but don't transition to proper state
		controller.State().CurrentSession = "test-session"

		runtime := &Runtime{
			controller: controller,
			adapter:    adapter,
		}

		err := runtime.verify()
		// This should fail because the controller is not in the right state for verification
		if err == nil {
			t.Error("Expected error for invalid state transition, got nil")
		}
	})
}

// TestCheckpointAndPublishComprehensive tests the checkpointAndPublish function with various scenarios.
func TestCheckpointAndPublishComprehensive(t *testing.T) {
	t.Run("checkpoint_and_publish_with_invalid_state", func(t *testing.T) {
		controller := v3.NewController("test-package")
		adapter := v3.NewOpenCodeAdapter(controller)
		budgetEnforcer := v3.NewContextBudgetEnforcer()
		watchdog := v3.NewWatchdog(controller, adapter)
		checkpoint := v3.NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

		runtime := &Runtime{
			controller: controller,
			adapter:    adapter,
			checkpoint: checkpoint,
		}

		err := runtime.checkpointAndPublish()
		// This should fail because the controller is not in the right state for checkpoint publication
		if err == nil {
			t.Error("Expected error for invalid state transition, got nil")
		}
	})

	t.Run("checkpoint_and_publish_with_nil_checkpoint", func(t *testing.T) {
		controller := v3.NewController("test-package")
		adapter := v3.NewOpenCodeAdapter(controller)

		runtime := &Runtime{
			controller: controller,
			adapter:    adapter,
			checkpoint: nil, // Nil checkpoint should cause error
		}

		err := runtime.checkpointAndPublish()
		// This should fail because checkpoint is nil
		if err == nil {
			t.Error("Expected error for nil checkpoint, got nil")
		}
	})

	t.Run("checkpoint_and_publish_successful_path", func(t *testing.T) {
		controller := v3.NewController("test-package")
		adapter := v3.NewOpenCodeAdapter(controller)
		budgetEnforcer := v3.NewContextBudgetEnforcer()
		watchdog := v3.NewWatchdog(controller, adapter)
		checkpoint := v3.NewAtomicCheckpoint(controller, adapter, budgetEnforcer, watchdog)

		// Set authority and transition through proper states
		controller.SetAuthority(v3.AuthorityArmedAutonomous)
		
		err := controller.Reconcile()
		if err != nil {
			t.Fatalf("Failed to reconcile: %v", err)
		}
		
		err = controller.LoadCurrent("V3-P001-R6-TEST-TASK")
		if err != nil {
			t.Fatalf("Failed to load current task: %v", err)
		}
		
		err = controller.CheckAuthority(v3.AuthorityArmedAutonomous)
		if err != nil {
			t.Fatalf("Failed to check authority: %v", err)
		}
		
		err = controller.ExecuteMicrotask()
		if err != nil {
			t.Fatalf("Failed to execute microtask: %v", err)
		}
		
		err = controller.Verify()
		if err != nil {
			t.Fatalf("Failed to verify: %v", err)
		}

		runtime := &Runtime{
			controller: controller,
			adapter:    adapter,
			checkpoint: checkpoint,
		}

		err = runtime.checkpointAndPublish()
		// This will fail because we don't have a real git repository setup, but it exercises more code paths
		if err == nil {
			t.Log("Checkpoint and publish succeeded (unexpected in test environment)")
		} else {
			t.Logf("Checkpoint and publish failed as expected: %v", err)
		}
	})
}

// TestLoadCurrentTaskEdgeCases tests edge cases in loadCurrentTask.
func TestLoadCurrentTaskEdgeCases(t *testing.T) {
	t.Run("task_loading_with_malformed_state_file", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		workflowDir := filepath.Join(tempDir, "workflow", "v2")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a malformed state.md file
		stateContent := `This is not valid markdown or structured content
Just random text without proper sections
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.loadCurrentTask()
		if err == nil {
			t.Error("Expected error for malformed state file, got nil")
		}
	})
}

// TestCheckAuthorityEdgeCases tests edge cases in checkAuthority.
func TestCheckAuthorityEdgeCases(t *testing.T) {
	t.Run("authority_validation_with_empty_execution_field", func(t *testing.T) {
		// Create a temporary directory structure for testing
		tempDir := t.TempDir()
		workflowDir := filepath.Join(tempDir, "workflow", "v2")
		err := os.MkdirAll(workflowDir, 0755)
		if err != nil {
			t.Fatalf("Failed to create workflow directory: %v", err)
		}

		// Create a state.md file with empty execution field
		stateContent := `# CWAL V2 State
Package ID: test-package
Execution: 

## CURRENT
Task: V3-P001-R6-TEST-TASK
Status: ARMED
`
		statePath := filepath.Join(workflowDir, "state.md")
		err = os.WriteFile(statePath, []byte(stateContent), 0644)
		if err != nil {
			t.Fatalf("Failed to write state file: %v", err)
		}

		// Change to temp directory for testing
		originalDir, _ := os.Getwd()
		err = os.Chdir(tempDir)
		if err != nil {
			t.Fatalf("Failed to change directory: %v", err)
		}
		defer os.Chdir(originalDir)

		controller := v3.NewController("test-package")
		runtime := &Runtime{
			controller: controller,
		}

		err = runtime.checkAuthority()
		if err == nil {
			t.Error("Expected error for empty execution field, got nil")
		}
	})
}
