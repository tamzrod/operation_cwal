package main

import (
	"fmt"
	"strings"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// SuccessorRenderInputs are the captured inputs that deterministically produce
// the exact successor workflow bytes. U13 extracts the rendering out of
// prepareSuccessor so the expected bytes for the advanced state, the completed
// prior task record and the new checkpoint record can be compared against
// golden records and, in U14, joined to the frozen implementation tree without
// a second writer re-deriving them.
type SuccessorRenderInputs struct {
	// StateContent is the captured initialization state record. The caller
	// verifies it against the binding's state fingerprint before rendering.
	StateContent string

	// PriorTaskContent holds the captured prior task record bytes.
	PriorTaskContent []byte

	// CurrentTask is the CURRENT task identity at preparation time.
	CurrentTask string

	// NextTask is the selected eligible successor.
	NextTask string

	// HeadSHA is the verified baseline head identity.
	HeadSHA string

	// CheckpointNumber is the successor checkpoint number (snapshot + 1).
	CheckpointNumber int

	// PackageID is the package identity carried by the checkpoint record.
	PackageID string

	// Binding holds the captured verification evidence rendered into the
	// checkpoint record.
	Binding *v3.VerificationBinding
}

// SuccessorRenderOutputs are the exact expected bytes for the three successor
// workflow records produced from captured inputs.
type SuccessorRenderOutputs struct {
	// State is the advanced state record with CURRENT moved to the successor.
	State []byte

	// PriorTask is the prior task record with its status completed.
	PriorTask []byte

	// Checkpoint is the new checkpoint record.
	Checkpoint []byte
}

// renderSuccessorOutputs produces the exact successor workflow bytes from the
// captured inputs. Rendering is deterministic: identical inputs always yield
// identical bytes, and any refusal returns no partial outputs. The current
// writer (prepareSuccessor) consumes these bytes until U14 joins them to the
// frozen tree; nothing else may re-derive the rendering.
func renderSuccessorOutputs(in SuccessorRenderInputs) (SuccessorRenderOutputs, error) {
	var out SuccessorRenderOutputs
	if in.Binding == nil {
		return out, fmt.Errorf("successor rendering requires captured verification evidence")
	}
	if strings.TrimSpace(in.CurrentTask) == "" {
		return out, fmt.Errorf("successor rendering requires a CURRENT task identity")
	}
	if strings.TrimSpace(in.NextTask) == "" {
		return out, fmt.Errorf("successor rendering requires a selected successor")
	}
	if in.CheckpointNumber <= 0 {
		return out, fmt.Errorf("successor rendering requires a positive checkpoint number; default substitution rejected")
	}

	state, err := advanceState(in.StateContent, in.CurrentTask, in.NextTask, in.HeadSHA, in.CheckpointNumber)
	if err != nil {
		return out, err
	}
	out.State = []byte(state)

	prior, err := renderCompletedTaskRecord(in.PriorTaskContent)
	if err != nil {
		return out, err
	}
	out.PriorTask = prior

	out.Checkpoint = []byte(renderCheckpointRecord(in))
	return out, nil
}

// renderCompletedTaskRecord applies the exact prior-task completion rendering:
// every status line becomes Status: COMPLETE; a second status line is
// ambiguous and refused; a record without any status gains one.
func renderCompletedTaskRecord(data []byte) ([]byte, error) {
	lines := strings.Split(string(data), "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "Status:") {
			if found {
				return nil, fmt.Errorf("ambiguous task status")
			}
			found = true
			lines[i] = "Status: COMPLETE"
		}
	}
	if !found {
		lines = append(lines, "Status: COMPLETE", "")
	}
	return []byte(strings.Join(lines, "\n")), nil
}

// renderCheckpointRecord renders the exact checkpoint record bytes from the
// captured inputs. The verification time is part of the captured evidence and
// never re-derived.
func renderCheckpointRecord(in SuccessorRenderInputs) string {
	return fmt.Sprintf("# CP%d — %s completed\n\nPackage: %s\nParent: %s\nSuccessor: %s\nVerification: %s\nExit: %d\nVerified Unix ms: %d\nEvidence SHA-256: %s\n",
		in.CheckpointNumber, in.CurrentTask, in.PackageID, in.HeadSHA, in.NextTask,
		in.Binding.CommandIdentity, in.Binding.ExitStatus, in.Binding.VerifiedAt, in.Binding.ComputeBindingFingerprint())
}