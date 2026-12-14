package v3

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testContextTask = "V3-P001-TEST-CONTEXT"

// writeContextFixture creates the four bounded context references under root.
func writeContextFixture(t *testing.T, root string, task string) {
	t.Helper()

	files := map[string]string{
		filepath.Join("workflow", "v2", "state.md"):              "# state\n",
		filepath.Join("workflow", "v2", "handoff.md"):            "# handoff\n",
		filepath.Join("workflow", "v2", "tasks", task+".md"):     "# task\n",
		filepath.Join("planning", "V3-RUNTIME-FIRST-ROADMAP.md"): "# roadmap\n",
	}

	for relPath, content := range files {
		fullPath := filepath.Join(root, relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(fullPath), err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", fullPath, err)
		}
	}
}

func TestAssembleBootstrapContextPayload_AllPresent(t *testing.T) {
	root := t.TempDir()
	writeContextFixture(t, root, testContextTask)
	t.Chdir(root)

	payload, err := assembleBootstrapContextPayload(testContextTask)
	if err != nil {
		t.Fatalf("assembleBootstrapContextPayload failed: %v", err)
	}

	wantPaths := map[string]string{
		"state_file":   "workflow/v2/state.md",
		"handoff_file": "workflow/v2/handoff.md",
		"task_record":  "workflow/v2/tasks/" + testContextTask + ".md",
		"roadmap":      "planning/V3-RUNTIME-FIRST-ROADMAP.md",
	}
	for key, want := range wantPaths {
		if got := payload[key]; got != want {
			t.Errorf("payload[%s] = %q, want %q", key, got, want)
		}
	}
}

// TestAssembleBootstrapContextPayload_WithoutHandoff verifies that bootstrap
// context assembly succeeds when handoff.md is absent (state-only continuation).
func TestAssembleBootstrapContextPayload_WithoutHandoff(t *testing.T) {
	root := t.TempDir()
	
	// Create all required files except handoff.md
	files := map[string]string{
		filepath.Join("workflow", "v2", "state.md"):              "# state\n",
		filepath.Join("workflow", "v2", "tasks", testContextTask+".md"): "# task\n",
		filepath.Join("planning", "V3-RUNTIME-FIRST-ROADMAP.md"): "# roadmap\n",
	}

	for relPath, content := range files {
		fullPath := filepath.Join(root, relPath)
		if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", filepath.Dir(fullPath), err)
		}
		if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", fullPath, err)
		}
	}
	
	t.Chdir(root)

	payload, err := assembleBootstrapContextPayload(testContextTask)
	if err != nil {
		t.Fatalf("assembleBootstrapContextPayload failed without handoff: %v", err)
	}

	// Verify required files are present
	requiredPaths := map[string]string{
		"state_file":  "workflow/v2/state.md",
		"task_record": "workflow/v2/tasks/" + testContextTask + ".md",
		"roadmap":     "planning/V3-RUNTIME-FIRST-ROADMAP.md",
	}
	for key, want := range requiredPaths {
		if got := payload[key]; got != want {
			t.Errorf("payload[%s] = %q, want %q", key, got, want)
		}
	}

	// Verify handoff is not present (optional)
	if _, exists := payload["handoff_file"]; exists {
		t.Error("handoff_file should not be present when handoff.md is absent")
	}
}

func TestAssembleBootstrapContextPayload_MissingReference(t *testing.T) {
	root := t.TempDir()
	writeContextFixture(t, root, testContextTask)
	t.Chdir(root)

	if err := os.Remove(filepath.Join("workflow", "v2", "tasks", testContextTask+".md")); err != nil {
		t.Fatalf("remove task record: %v", err)
	}

	_, err := assembleBootstrapContextPayload(testContextTask)
	if err == nil {
		t.Fatal("expected error for missing task record")
	}
	if !strings.Contains(err.Error(), "missing required context reference task_record") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssembleBootstrapContextPayload_EmptyReference(t *testing.T) {
	root := t.TempDir()
	writeContextFixture(t, root, testContextTask)
	t.Chdir(root)

	if err := os.WriteFile(filepath.Join("workflow", "v2", "handoff.md"), nil, 0o644); err != nil {
		t.Fatalf("truncate handoff: %v", err)
	}

	_, err := assembleBootstrapContextPayload(testContextTask)
	if err == nil {
		t.Fatal("expected error for empty handoff")
	}
	if !strings.Contains(err.Error(), "context reference handoff_file is empty") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssembleBootstrapContextPayload_DirectoryReference(t *testing.T) {
	root := t.TempDir()
	writeContextFixture(t, root, testContextTask)
	t.Chdir(root)

	statePath := filepath.Join("workflow", "v2", "state.md")
	if err := os.Remove(statePath); err != nil {
		t.Fatalf("remove state file: %v", err)
	}
	if err := os.Mkdir(statePath, 0o755); err != nil {
		t.Fatalf("mkdir state path: %v", err)
	}

	_, err := assembleBootstrapContextPayload(testContextTask)
	if err == nil {
		t.Fatal("expected error for directory reference")
	}
	if !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestAssembleBootstrapContextPayload_RejectsUnsafeTaskID(t *testing.T) {
	for _, task := range []string{"../escape", "a/b", "", ".", ".."} {
		if _, err := assembleBootstrapContextPayload(task); err == nil {
			t.Errorf("expected invalid task identifier error for %q", task)
		} else if !strings.Contains(err.Error(), "invalid CURRENT task identifier") {
			t.Errorf("task %q: unexpected error: %v", task, err)
		}
	}
}
