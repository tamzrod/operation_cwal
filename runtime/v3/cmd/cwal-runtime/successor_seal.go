package main

// U14 (V3-ROAD-001): join the rendered successor outputs to the frozen tree
// and persist the transition intent before any workflow write.
//
// sealSuccessorPreparation constructs the sealed successor expectation once,
// at preparation time, from captured inputs only: the exact rendered workflow
// bytes (U13) joined with the frozen implementation capture re-verified
// against the bound captured-inputs fingerprint. The transition identity is
// built from the pre-advance transition key and the successor checkpoint
// number as distinct fields — never reconstructed later from post-advance
// controller state or re-seeded from disk. The durable PENDING record is
// persisted before the first workflow output, so a fault at that persistence
// leaves the workflow unchanged and a kill after any later file preserves the
// intent for reconciliation.

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	v3 "github.com/tamzrod/operation_cwal/runtime/v3"
)

// SealedSuccessor is the sealed successor expectation constructed before any
// workflow write: the expected manifest over rendered workflow bytes joined
// with frozen implementation blobs, and the durable PENDING publication record
// carrying the transition identity.
type SealedSuccessor struct {
	// TransitionKey is the pre-advance hydrated authoritative identity key
	// (for example "CP152/MT14-PREV-TASK").
	TransitionKey string

	// CheckpointNumber is the successor checkpoint number (snapshot + 1), a
	// distinct field from the transition key's hydrated checkpoint.
	CheckpointNumber int

	// TaskID is the previous (completed) task identity carried by the record.
	TaskID string

	// PackageID is the package identity bound to the transition.
	PackageID string

	// ParentSHA is the verified baseline head before any publication commit.
	ParentSHA string

	// Manifest is the sealed publication manifest: expected fingerprints over
	// every required path, never re-read from disk after sealing.
	Manifest *v3.PublicationManifest

	// Record is the PENDING publication identity record persisted before the
	// first workflow output.
	Record *v3.PublicationIdentityRecord
}

// sealSuccessorPreparation joins the rendered successor outputs to the frozen
// implementation tree and constructs the transition identity from the
// pre-advance key and the next checkpoint number. The re-captured frozen input
// fingerprint must equal the fingerprint bound by verification evidence: any
// post-verification mutation of the implementation inputs fails closed with no
// partial seal. Deleted captured paths fail closed exactly as an omitted
// implementation blocks publication.
func sealSuccessorPreparation(r *Runtime, root string, rendered SuccessorRenderOutputs, current string, cp int, head string) (*SealedSuccessor, error) {
	b := r.pendingVerification
	if b == nil {
		return nil, fmt.Errorf("successor sealing requires captured verification evidence")
	}
	key, err := r.controller.TransitionKey()
	if err != nil {
		return nil, err
	}

	// Join the rendered workflow bytes to the frozen tree: re-capture the
	// immutable implementation inputs and require identity with the bound
	// captured-inputs fingerprint. A changed input after verification can
	// never enter the sealed expectation.
	captured, err := captureFrozenVerificationInputs(root)
	if err != nil {
		return nil, fmt.Errorf("frozen input capture for successor sealing failed: %w", err)
	}
	bound := b.InputFingerprints[capturedInputsFingerprintKey]
	if strings.TrimSpace(bound) == "" {
		return nil, fmt.Errorf("verification evidence does not bind a frozen input identity; successor sealing requires captured-inputs evidence")
	}
	if captured.Fingerprint() != bound {
		return nil, fmt.Errorf("frozen implementation inputs changed after verification; successor sealing blocked pending bounded re-verification")
	}

	expected := map[string][]byte{
		v3.ManifestStatePath:                             rendered.State,
		"workflow/v3/tasks/" + current + ".md":           rendered.PriorTask,
		fmt.Sprintf("workflow/v3/checkpoints/CP%d.md", cp): rendered.Checkpoint,
	}
	for _, entry := range captured.Entries {
		switch entry.Operation {
		case v3.InputOperationAdd, v3.InputOperationModify:
			content, err := gitCatFileBlob(root, entry.Blob)
			if err != nil {
				return nil, fmt.Errorf("failed to read frozen blob for sealed manifest path %s: %w", entry.Path, err)
			}
			expected[filepath.ToSlash(entry.Path)] = content
		case v3.InputOperationDelete:
			return nil, fmt.Errorf("omitted implementation blocks publication: deleted path %s cannot be sealed", entry.Path)
		default:
			return nil, fmt.Errorf("unknown captured input operation %q for %s", entry.Operation, entry.Path)
		}
	}

	manifest, err := v3.SealPublicationManifest(cp, current, expected)
	if err != nil {
		return nil, err
	}

	record := &v3.PublicationIdentityRecord{
		TransitionKey:       key,
		PackageID:           r.snapshot.PackageID,
		CheckpointNumber:    cp,
		TaskID:              current,
		ParentSHA:           head,
		Phase:               v3.PublicationPhasePending,
		ManifestFingerprint: manifest.Fingerprint(),
		PublishedAt:         time.Now().UTC(),
	}
	return &SealedSuccessor{
		TransitionKey:    key,
		CheckpointNumber: cp,
		TaskID:           current,
		PackageID:        r.snapshot.PackageID,
		ParentSHA:        head,
		Manifest:         manifest,
		Record:           record,
	}, nil
}

// sealedSuccessorMatchesRecord reports whether a durable publication record
// carries exactly the identity sealed by this run's preparation: the same
// pre-advance key, successor checkpoint number, task, package, parent and
// manifest fingerprint, still pending with no commit, remote or consumption
// identity. A matching record is this run's own durable intent (for example
// after a kill between intent persistence and the first workflow write) and
// may be continued idempotently; any other existing record requires explicit
// reconciliation.
func sealedSuccessorMatchesRecord(seal *SealedSuccessor, record *v3.PublicationIdentityRecord) bool {
	if seal == nil || record == nil {
		return false
	}
	return record.TransitionKey == seal.TransitionKey &&
		record.PackageID == seal.PackageID &&
		record.CheckpointNumber == seal.CheckpointNumber &&
		record.TaskID == seal.TaskID &&
		record.ParentSHA == seal.ParentSHA &&
		record.ManifestFingerprint == seal.Manifest.Fingerprint() &&
		record.Phase == v3.PublicationPhasePending &&
		strings.TrimSpace(record.LocalCommitSHA) == "" &&
		strings.TrimSpace(record.RemoteSHA) == "" &&
		strings.TrimSpace(record.ConsumedAction) == ""
}

// gitCatFileBlob reads the exact content of an immutable Git blob from the
// object store. Sealed expectations are bound to frozen captured blobs, never
// to mutable worktree content re-read after sealing.
func gitCatFileBlob(root, blob string) ([]byte, error) {
	if strings.TrimSpace(blob) == "" {
		return nil, fmt.Errorf("frozen capture entry carries no blob identity")
	}
	cmd := exec.Command("git", "--no-optional-locks", "cat-file", "blob", blob)
	cmd.Dir = root
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to read frozen blob %s: %w", blob, err)
	}
	return output, nil
}