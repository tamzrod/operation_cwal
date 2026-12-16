package v3

// U10 (V3-ROAD-001) controls: immutable input capture beside scope collection.
//
// Compare the actual private tree against expected changes including
// additions and deletions; verify the unrelated real index stays untouched
// and no publication writes occur; verify a changed path cannot silently
// enter the snapshot (unrelated, ambiguous or drifted states fail closed).

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// u10Git runs a git command inside the fixture repository.
func u10Git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// u10WriteFile writes content at rel under root, creating parent directories.
func u10WriteFile(t *testing.T, root, rel, content string, mode os.FileMode) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), mode); err != nil {
		t.Fatalf("write failed: %v", err)
	}
	if err := os.Chmod(full, mode); err != nil {
		t.Fatalf("chmod failed: %v", err)
	}
}

// u10Fixture creates a committed baseline repository and returns its root.
func u10Fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	u10Git(t, root, "init", "-q")
	u10Git(t, root, "config", "user.name", "Test User")
	u10Git(t, root, "config", "user.email", "test@example.com")
	u10WriteFile(t, root, "a.txt", "original a\n", 0o644)
	u10WriteFile(t, root, "exec.sh", "#!/bin/sh\nexit 0\n", 0o755)
	u10WriteFile(t, root, "gone.txt", "to be deleted\n", 0o644)
	u10Git(t, root, "add", "-A")
	u10Git(t, root, "commit", "-q", "-m", "baseline")
	return root
}

// u10IndexBytes returns the raw bytes of the real index file.
func u10IndexBytes(t *testing.T, root string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, ".git", "index"))
	if err != nil {
		t.Fatalf("failed to read real index: %v", err)
	}
	return data
}

// u10BlobSHA returns the Git blob identity of a worktree file.
func u10BlobSHA(t *testing.T, root, rel string) string {
	t.Helper()
	return strings.TrimSpace(u10Git(t, root, "hash-object", rel))
}

// TestU10CaptureTreeMatchesExpectedChanges verifies the private tree against
// expected changes including additions and deletions, with exact modes and
// blobs, while the real index stays untouched and no publication writes occur.
func TestU10CaptureTreeMatchesExpectedChanges(t *testing.T) {
	root := u10Fixture(t)
	indexBefore := u10IndexBytes(t, root)

	// Authorized changes: modify a.txt, add new.txt, add executable tool.sh,
	// delete gone.txt. exec.sh stays untouched.
	u10WriteFile(t, root, "a.txt", "modified a\n", 0o644)
	u10WriteFile(t, root, "new.txt", "brand new\n", 0o644)
	u10WriteFile(t, root, "tool.sh", "#!/bin/sh\necho hi\n", 0o755)
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatalf("remove failed: %v", err)
	}

	captured, err := CaptureImplementationInputs(root, []string{"a.txt", "new.txt", "tool.sh", "gone.txt"})
	if err != nil {
		t.Fatalf("capture failed: %v", err)
	}

	parent := strings.TrimSpace(u10Git(t, root, "rev-parse", "HEAD"))
	if captured.Parent != parent {
		t.Fatalf("parent = %q, want baseline %q", captured.Parent, parent)
	}

	// Manifest rows: exact operations, modes and blobs.
	want := map[string]CapturedInputEntry{
		"a.txt":   {Path: "a.txt", Operation: InputOperationModify, Mode: "100644", Blob: u10BlobSHA(t, root, "a.txt")},
		"new.txt": {Path: "new.txt", Operation: InputOperationAdd, Mode: "100644", Blob: u10BlobSHA(t, root, "new.txt")},
		"tool.sh": {Path: "tool.sh", Operation: InputOperationAdd, Mode: "100755", Blob: u10BlobSHA(t, root, "tool.sh")},
		"gone.txt": {Path: "gone.txt", Operation: InputOperationDelete, Mode: "100644"},
	}
	if len(captured.Entries) != len(want) {
		t.Fatalf("captured %d entries, want %d: %+v", len(captured.Entries), len(want), captured.Entries)
	}
	for i, e := range captured.Entries {
		w, ok := want[e.Path]
		if !ok {
			t.Fatalf("unexpected entry %q silently entered the snapshot", e.Path)
		}
		if e != w {
			t.Fatalf("entry %d = %+v, want %+v", i, e, w)
		}
	}

	// Actual private tree compared against expected changes: additions and
	// deletions present with exact modes and blobs; untouched paths intact.
	tree := u10Git(t, root, "ls-tree", captured.TreeSHA)
	if !strings.Contains(tree, "\ta.txt\n") || !strings.Contains(tree, "\tnew.txt\n") ||
		!strings.Contains(tree, "\ttool.sh\n") || !strings.Contains(tree, "\texec.sh\n") {
		t.Fatalf("private tree missing expected paths:\n%s", tree)
	}
	if strings.Contains(tree, "\tgone.txt\n") {
		t.Fatalf("deleted path gone.txt silently entered the snapshot tree:\n%s", tree)
	}
	if !strings.Contains(tree, "100755 blob") || !strings.Contains(tree, "tool.sh") {
		t.Fatalf("private tree lost executable mode for tool.sh:\n%s", tree)
	}
	aLine := ""
	for _, line := range strings.Split(tree, "\n") {
		if strings.HasSuffix(line, "\ta.txt") {
			aLine = line
		}
	}
	if !strings.Contains(aLine, u10BlobSHA(t, root, "a.txt")) {
		t.Fatalf("private tree a.txt blob mismatch: %q", aLine)
	}

	// Unrelated real index stays untouched; no publication writes.
	indexAfter := u10IndexBytes(t, root)
	if string(indexBefore) != string(indexAfter) {
		t.Fatalf("real index mutated by capture")
	}
	status := u10Git(t, root, "status", "--porcelain")
	for _, line := range strings.Split(status, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		entry := strings.TrimSpace(line[3:])
		known := map[string]bool{"a.txt": true, "new.txt": true, "tool.sh": true, "gone.txt": true}
		if !known[entry] {
			t.Fatalf("capture produced unexpected worktree change %q", line)
		}
	}
	matches, _ := filepath.Glob(filepath.Join(root, "cwal-input-capture-*"))
	if len(matches) != 0 {
		t.Fatalf("private capture index leaked into the checkout: %v", matches)
	}

	// Immutability: identical inputs produce an identical fingerprint.
	again, err := CaptureImplementationInputs(root, []string{"a.txt", "new.txt", "tool.sh", "gone.txt"})
	if err != nil {
		t.Fatalf("second capture failed: %v", err)
	}
	if again.Fingerprint() != captured.Fingerprint() {
		t.Fatalf("fingerprint not immutable across identical captures")
	}
	if again.TreeSHA != captured.TreeSHA {
		t.Fatalf("tree identity not stable across identical captures")
	}
}

// TestU10CaptureRejectsUnrelatedChanges verifies that an unauthorized change
// blocks capture instead of silently entering the snapshot, and that the real
// index stays untouched.
func TestU10CaptureRejectsUnrelatedChanges(t *testing.T) {
	root := u10Fixture(t)
	indexBefore := u10IndexBytes(t, root)

	u10WriteFile(t, root, "a.txt", "modified a\n", 0o644)
	u10WriteFile(t, root, "unrelated.txt", "foreign bytes\n", 0o644)

	_, err := CaptureImplementationInputs(root, []string{"a.txt"})
	if err == nil || !strings.Contains(err.Error(), "unrelated") {
		t.Fatalf("capture error = %v, want unrelated-change rejection", err)
	}
	if string(indexBefore) != string(u10IndexBytes(t, root)) {
		t.Fatalf("real index mutated by rejected capture")
	}

	// Staged-only unrelated change is also rejected.
	u10WriteFile(t, root, "unrelated.txt", "foreign staged\n", 0o644)
	u10Git(t, root, "add", "unrelated.txt")
	if _, err := CaptureImplementationInputs(root, []string{"a.txt"}); err == nil ||
		!strings.Contains(err.Error(), "unrelated") {
		t.Fatalf("staged unrelated capture error = %v, want rejection", err)
	}
}

// TestU10CaptureRejectsAmbiguousStates verifies that ambiguous paths cannot
// silently enter the snapshot: divergent staged/worktree state, renames,
// duplicate or empty authorization and an empty change set all fail closed.
func TestU10CaptureRejectsAmbiguousStates(t *testing.T) {
	t.Run("divergent staged and worktree", func(t *testing.T) {
		root := u10Fixture(t)
		u10WriteFile(t, root, "a.txt", "staged a\n", 0o644)
		u10Git(t, root, "add", "a.txt")
		u10WriteFile(t, root, "a.txt", "worktree a\n", 0o644) // MM: ambiguous
		if _, err := CaptureImplementationInputs(root, []string{"a.txt"}); err == nil ||
			!strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("MM capture error = %v, want ambiguity rejection", err)
		}
	})

	t.Run("rename entry", func(t *testing.T) {
		root := u10Fixture(t)
		u10Git(t, root, "mv", "a.txt", "renamed.txt")
		if _, err := CaptureImplementationInputs(root, []string{"a.txt", "renamed.txt"}); err == nil ||
			!strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("rename capture error = %v, want ambiguity rejection", err)
		}
	})

	t.Run("duplicate authorization", func(t *testing.T) {
		root := u10Fixture(t)
		u10WriteFile(t, root, "a.txt", "modified a\n", 0o644)
		if _, err := CaptureImplementationInputs(root, []string{"a.txt", "a.txt"}); err == nil ||
			!strings.Contains(err.Error(), "ambiguous") {
			t.Fatalf("duplicate capture error = %v, want ambiguity rejection", err)
		}
	})

	t.Run("empty authorization", func(t *testing.T) {
		root := u10Fixture(t)
		if _, err := CaptureImplementationInputs(root, nil); err == nil {
			t.Fatalf("empty authorization must fail closed")
		}
	})

	t.Run("no changed paths", func(t *testing.T) {
		root := u10Fixture(t)
		if _, err := CaptureImplementationInputs(root, []string{"a.txt"}); err == nil ||
			!strings.Contains(err.Error(), "no authorized changed paths") {
			t.Fatalf("unchanged capture error = %v, want empty-set rejection", err)
		}
	})

	t.Run("staged deletion preserves parent mode", func(t *testing.T) {
		root := u10Fixture(t)
		u10WriteFile(t, root, "a.txt", "modified a\n", 0o644)
		u10Git(t, root, "rm", "--cached", "-q", "gone.txt")
		if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
			t.Fatalf("remove failed: %v", err)
		}
		// gone.txt is now staged-deleted; capture must record the deletion
		// row with the parent mode and an empty blob.
		captured, err := CaptureImplementationInputs(root, []string{"a.txt", "gone.txt"})
		if err != nil {
			t.Fatalf("capture failed: %v", err)
		}
		for _, e := range captured.Entries {
			if e.Path == "gone.txt" && (e.Operation != InputOperationDelete || e.Mode != "100644" || e.Blob != "") {
				t.Fatalf("deletion row = %+v, want parent-mode delete with empty blob", e)
			}
		}
	})
}

// TestU10CaptureDriftFailsClosed verifies that a path changed after capture
// cannot silently enter the snapshot: the captured fingerprint no longer
// matches the live worktree, and a fresh capture reflects the new content.
func TestU10CaptureDriftFailsClosed(t *testing.T) {
	root := u10Fixture(t)
	u10WriteFile(t, root, "a.txt", "modified a\n", 0o644)

	captured, err := CaptureImplementationInputs(root, []string{"a.txt"})
	if err != nil {
		t.Fatalf("capture failed: %v", err)
	}

	// Drift the authorized path after capture.
	u10WriteFile(t, root, "a.txt", "drifted a\n", 0o644)

	again, err := CaptureImplementationInputs(root, []string{"a.txt"})
	if err != nil {
		t.Fatalf("post-drift capture failed: %v", err)
	}
	if again.Fingerprint() == captured.Fingerprint() {
		t.Fatalf("drifted content silently reused the captured fingerprint")
	}
	for _, e := range again.Entries {
		if e.Path == "a.txt" && e.Blob != u10BlobSHA(t, root, "a.txt") {
			t.Fatalf("post-drift blob %q does not match live content", e.Blob)
		}
	}
}