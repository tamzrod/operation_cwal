package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// Materialize only the transition selected from the initialized queue.
// The worker owns implementation edits, never workflow control records.
func (r *Runtime) prepareSuccessor() error {
	b := r.pendingVerification
	if err := b.ValidateCapturedEvidence(); err != nil {
		return err
	}
	root := r.initialization.RepoRoot
	head, err := r.headSHA(root)
	if err != nil || head != r.initialization.HeadSHA || head != b.SourceFingerprint {
		return fmt.Errorf("verified baseline changed during execution")
	}
	if _, err := r.publicationImplementationPaths(root); err != nil {
		return err
	}
	check := exec.Command("git", "status", "--porcelain", "--", "workflow/v3")
	check.Dir = root
	if output, err := check.Output(); err != nil || len(output) != 0 {
		return fmt.Errorf("workflow changed during execution, preserving external edits")
	}
	next, _, err := r.controller.ResolveNextAction()
	if err != nil {
		return err
	}
	if next == "" {
		return fmt.Errorf("no eligible successor, see persisted planning action")
	}
	current := r.snapshot.CurrentTask
	cp := r.snapshot.Checkpoint + 1
	state := r.initialization.StateContent
	if sha256Hex([]byte(state)) != b.InputFingerprints[v3.ManifestStatePath] {
		return fmt.Errorf("verified state differs from initialization")
	}
	updated, err := advanceState(state, current, next, head, cp)
	if err != nil {
		return err
	}
	workflow := filepath.Join(root, "workflow", "v3")
	// Reject redirected control paths before any write, including a symlink
	// to an otherwise valid task record.
	for _, path := range []string{workflow, filepath.Join(workflow, "tasks", current+".md"), filepath.Join(root, v3.ManifestStatePath)} {
		real, err := filepath.EvalSymlinks(path)
		if err != nil || real != path {
			return fmt.Errorf("untrusted workflow path %s", path)
		}
	}
	task := filepath.Join(workflow, "tasks", current+".md")
	data, err := os.ReadFile(task)
	if err != nil {
		return err
	}
	lines := strings.Split(string(data), "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "Status:") {
			if found {
				return fmt.Errorf("ambiguous task status")
			}
			found = true
			lines[i] = "Status: COMPLETE"
		}
	}
	if !found {
		lines = append(lines, "Status: COMPLETE", "")
	}
	record := fmt.Sprintf("# CP%d — %s completed\n\nPackage: %s\nParent: %s\nSuccessor: %s\nVerification: %s\nExit: %d\nVerified Unix ms: %d\nEvidence SHA-256: %s\n", cp, current, r.snapshot.PackageID, head, next, b.CommandIdentity, b.ExitStatus, b.VerifiedAt, b.ComputeBindingFingerprint())
	dir := filepath.Join(workflow, "checkpoints")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
		return fmt.Errorf("untrusted checkpoint directory")
	}
	f, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("CP%d.md", cp)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(record)
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.WriteFile(task, []byte(strings.Join(lines, "\n")), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, v3.ManifestStatePath), []byte(updated), 0644); err != nil {
		return err
	}
	r.preparedNext = next
	return nil
}

// Keep independent gates, counters and later sections intact. Refuse
// unfamiliar CURRENT fields rather than carrying predecessor instructions.
func advanceState(state, current, next, rHead string, cp int) (string, error) {
	lines := strings.Split(state, "\n")
	in, seen, task, checkpoint := false, false, false, false
	for i, line := range lines {
		if strings.HasPrefix(line, "## ") {
			in = line == "## CURRENT"
			if in && seen {
				return "", fmt.Errorf("duplicate CURRENT")
			}
			seen = seen || in
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !in {
			switch key {
			case "Checkpoint":
				if checkpoint || line != fmt.Sprintf("Checkpoint: %d", cp-1) {
					return "", fmt.Errorf("ambiguous checkpoint")
				}
				checkpoint = true
				lines[i] = fmt.Sprintf("Checkpoint: %d", cp)
			case "Checkpoint record":
				lines[i] = fmt.Sprintf("Checkpoint record: workflow/v3/checkpoints/CP%d.md", cp)
			}
			continue
		}
		if !ok && strings.TrimSpace(line) == "" {
			continue
		}
		switch key {
		case "Task":
			if task || strings.TrimSpace(value) != current {
				return "", fmt.Errorf("ambiguous CURRENT task")
			}
			task = true
			lines[i] = "Task: " + next
		case "Status":
			lines[i] = "Status: IN_PROGRESS"
		case "Task record":
			lines[i] = "Task record: workflow/v3/tasks/" + next + ".md"
		case "Next action":
			lines[i] = "Next action: Register a fresh attempt for " + next + " before execution."
		case "Attempt":
			lines[i] = "Attempt: unregistered"
		case "Microtask":
			lines[i] = "Microtask: " + next
		case "HEAD":
			lines[i] = "HEAD: " + rHead
		case "Baseline meaning":
			lines[i] = "Baseline meaning: immutable parent of the current checkpoint."
		case "Role", "Adoption": // keep independent restrictions
		default:
			return "", fmt.Errorf("cannot safely advance CURRENT field %q", key)
		}
	}
	if !checkpoint || !task {
		return "", fmt.Errorf("missing checkpoint or CURRENT task")
	}
	return strings.Join(lines, "\n"), nil
}
