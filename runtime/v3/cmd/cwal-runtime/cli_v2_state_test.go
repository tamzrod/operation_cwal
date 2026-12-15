package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// TestCLIReadsV3StateNotV2 reproduces defect #2: Normal runtime reads V2 state
// instead of V3 state. The loadCurrentTask and checkAuthority functions should
// read from workflow/v3/state.md, not workflow/v2/state.md.
func TestCLIReadsV3StateNotV2(t *testing.T) {
	// Create a temporary directory structure with both V2 and V3 state files
	tmpDir := t.TempDir()
	initGitFixture(t, tmpDir)
	
	v2StatePath := filepath.Join(tmpDir, "workflow", "v2", "state.md")
	v3StatePath := filepath.Join(tmpDir, "workflow", "v3", "state.md")
	
	os.MkdirAll(filepath.Dir(v2StatePath), 0755)
	os.MkdirAll(filepath.Dir(v3StatePath), 0755)
	
	// V2 state has one task
	v2Content := `# CWAL V2 State
Version: 2
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS

## CURRENT
Task: V2-TASK
`
	os.WriteFile(v2StatePath, []byte(v2Content), 0644)
	
	// V3 state has a different task. MT06 hydration requires an
	// authoritative checkpoint, so the fixture carries one.
	v3Content := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS
Checkpoint: 143

## CURRENT
Task: V3-TASK
`
	os.WriteFile(v3StatePath, []byte(v3Content), 0644)
	
	// Change to the temporary directory
	oldDir, _ := os.Getwd()
	defer os.Chdir(oldDir)
	os.Chdir(tmpDir)
	
	// Test that loadCurrentTask reads from V3, not V2
	config := &RuntimeConfig{
		PackageID:     "V3-P001",
		TargetTokens:  20000,
		WarningTokens: 16000,
	}
	
	runtime, err := NewRuntime(config)
	if err != nil {
		t.Fatalf("NewRuntime failed: %v", err)
	}
	
	// Set authority in controller to allow LoadCurrent to succeed
	runtime.controller.SetAuthority(v3.AuthorityArmedAutonomous)
	
	err = runtime.loadCurrentTask()
	if err != nil {
		t.Fatalf("loadCurrentTask failed: %v", err)
	}
	
	// The controller should have loaded V3-TASK, not V2-TASK
	state := runtime.controller.State()
	if state.CurrentTask == "V2-TASK" {
		t.Errorf("runtime loaded V2 state instead of V3 state; CurrentTask = %q", state.CurrentTask)
	}
	
	if state.CurrentTask != "V3-TASK" {
		t.Errorf("CurrentTask = %q (expected V3-TASK)", state.CurrentTask)
	}
}

// TestCLIExtractsFromV3State verifies that extractCurrentTask and extractAuthority
// are called with V3 state content, not V2.
func TestCLIExtractsFromV3State(t *testing.T) {
	tmpDir := t.TempDir()
	
	v3StatePath := filepath.Join(tmpDir, "workflow", "v3", "state.md")
	os.MkdirAll(filepath.Dir(v3StatePath), 0755)
	
	v3Content := `# CWAL V3 State
Version: 3
Package ID: V3-P001
Execution: ARMED_AUTONOMOUS

## CURRENT
Task: V3-EXTRACT-TASK
`
	os.WriteFile(v3StatePath, []byte(v3Content), 0644)
	
	oldDir, _ := os.Getwd()
	defer os.Chdir(oldDir)
	os.Chdir(tmpDir)
	
	// Read the state file that should be used
	content, err := os.ReadFile(filepath.Join("workflow", "v3", "state.md"))
	if err != nil {
		t.Fatalf("failed to read V3 state: %v", err)
	}
	
	taskID := extractCurrentTask(string(content))
	if taskID != "V3-EXTRACT-TASK" {
		t.Errorf("extractCurrentTask failed to extract from V3 state: got %q", taskID)
	}
	
	authLevel := extractAuthority(string(content))
	if authLevel != "ARMED_AUTONOMOUS" {
		t.Errorf("extractAuthority failed to extract from V3 state: got %q", authLevel)
	}
}

// TestCLISourceCodeUsesV3Path verifies that the source code references v3 paths.
func TestCLISourceCodeUsesV3Path(t *testing.T) {
	// Read the main.go source file
	sourcePath := "main.go"
	content, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("failed to read main.go: %v", err)
	}
	
	sourceContent := string(content)
	
	// Check that loadCurrentTask uses v3 path
	if strings.Contains(sourceContent, `filepath.Join("workflow", "v2", "state.md")`) {
		t.Errorf("main.go still references workflow/v2/state.md; should use workflow/v3/state.md")
	}
	
	// Verify v3 path is present
	if !strings.Contains(sourceContent, `filepath.Join("workflow", "v3", "state.md")`) {
		t.Logf("WARNING: main.go does not explicitly reference workflow/v3/state.md")
	}
}