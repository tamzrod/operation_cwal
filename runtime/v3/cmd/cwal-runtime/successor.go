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
	// U13: the exact successor bytes come from the extracted renderer over the
	// captured inputs; this writer consumes them unchanged until U14 joins the
	// rendered outputs to the frozen tree. No other path may re-derive them.
	rendered, err := renderSuccessorOutputs(SuccessorRenderInputs{
		StateContent:     state,
		PriorTaskContent: data,
		CurrentTask:      current,
		NextTask:         next,
		HeadSHA:          head,
		CheckpointNumber: cp,
		PackageID:        r.snapshot.PackageID,
		Binding:          b,
	})
	if err != nil {
		return err
	}
	dir := filepath.Join(workflow, "checkpoints")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(dir); err != nil || real != dir {
		return fmt.Errorf("untrusted checkpoint directory")
	}
	cpPath := filepath.Join(dir, fmt.Sprintf("CP%d.md", cp))
	if _, err := os.Stat(cpPath); err == nil {
		// Refuse an existing checkpoint record before any intent persistence:
		// the sentinel survives and no publication record is created.
		return fmt.Errorf("checkpoint record CP%d already exists: refusing to overwrite", cp)
	}

	// U14: join the rendered outputs to the frozen tree, construct the
	// transition from the pre-advance key and the next checkpoint number, and
	// persist the PENDING intent before the first workflow output. A fault at
	// this persistence leaves the workflow unchanged; a kill after any later
	// file preserves the durable intent for reconciliation. No later path
	// reconstructs this intent from disk or post-advance state.
	seal, err := sealSuccessorPreparation(r, root, rendered, current, cp, head)
	if err != nil {
		return err
	}
	existing, err := v3.LoadPublicationIdentity(root, seal.TransitionKey)
	if err != nil {
		return fmt.Errorf("failed to load publication identity before successor materialization: %w", err)
	}
	switch {
	case existing == nil:
		if err := v3.PersistPublicationIdentity(root, seal.Record); err != nil {
			return fmt.Errorf("failed to persist pending publication intent before workflow writes: %w", err)
		}
	case sealedSuccessorMatchesRecord(seal, existing):
		// Idempotent re-preparation of this run's own durable intent (for
		// example after a kill between intent persistence and the first
		// workflow write): the record already carries exactly this identity.
	default:
		return fmt.Errorf("publication %s already recorded with a different identity; reconciliation required before successor materialization", seal.TransitionKey)
	}
	r.sealedSuccessor = seal

	f, err := os.OpenFile(cpPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(string(rendered.Checkpoint))
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := os.WriteFile(task, rendered.PriorTask, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(root, v3.ManifestStatePath), rendered.State, 0644); err != nil {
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
