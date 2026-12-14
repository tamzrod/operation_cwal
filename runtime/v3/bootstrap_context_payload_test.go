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
			t.Errorf("%s = %v, want %s", key, got, want)
		}
		if _, ok := payload[key+"_bytes"]; !ok {
			t.Errorf("missing measured size for %s", key)
		}
	}

	if len(payload) != len(wantPaths)*2 {
		t.Errorf("payload has %d entries, want %d (paths plus sizes only)",
			len(payload), len(wantPaths)*2)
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
	if !strings.Contains(err.Error(), "missing context reference task_record") {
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
