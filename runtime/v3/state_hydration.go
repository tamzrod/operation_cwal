package v3

import (
	"fmt"
	"strconv"
	"strings"
)

// StateSnapshot is the authoritative identity parsed from validated state.md
// content (MT06). It carries the package identity, checkpoint, CURRENT task
// and execution authority that the controller must hydrate from instead of
// substituting defaults.
type StateSnapshot struct {
	// PackageID is the package identifier declared by the state file.
	PackageID string

	// Checkpoint is the authoritative checkpoint number. Zero means the state
	// file carries no valid checkpoint; hydration rejects it rather than
	// substituting a default.
	Checkpoint int

	// CurrentTask is the CURRENT task identifier from the state file.
	CurrentTask string

	// AuthorityRaw is the raw execution authority string as declared.
	AuthorityRaw string

	// Authority is the parsed authority level (AuthorityUnknown when the
	// declaration is missing or invalid).
	Authority Authority
}

// ParseStateSnapshot parses the authoritative identity fields from state
// content. It fails closed on malformed values: a non-numeric checkpoint is an
// error, never a silent zero. Presence of each field is enforced by
// HydrateControllerFromState so callers that only need partial identity (for
// example authority checks) can still parse incomplete state explicitly.
func ParseStateSnapshot(content string) (*StateSnapshot, error) {
	snapshot := &StateSnapshot{
		PackageID:    extractBootstrapPackageID(content),
		CurrentTask:  extractBootstrapCurrentTask(content),
		AuthorityRaw: extractBootstrapAuthority(content),
	}
	snapshot.Authority = parseBootstrapAuthority(snapshot.AuthorityRaw)

	for _, line := range strings.Split(content, "\n") {
		if !strings.HasPrefix(line, "Checkpoint:") {
			continue
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			continue
		}
		value := strings.TrimSpace(parts[1])
		checkpoint, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("malformed checkpoint %q in state: %w", value, err)
		}
		snapshot.Checkpoint = checkpoint
		break
	}

	return snapshot, nil
}

// HydrateControllerFromState validates the authoritative state against the
// controller's package identity and carries the non-default checkpoint,
// package and CURRENT through the controller lifecycle (MT06). Default
// checkpoint substitution is rejected: a missing or non-positive checkpoint in
// authoritative state is an explicit error, never a silent zero. The returned
// snapshot lets callers reuse the same validated identity for authority checks
// and attempt validation without re-reading state.
func HydrateControllerFromState(c *Controller, content string) (*StateSnapshot, error) {
	if c == nil {
		return nil, fmt.Errorf("controller is nil")
	}

	snapshot, err := ParseStateSnapshot(content)
	if err != nil {
		return nil, err
	}

	if snapshot.PackageID == "" {
		return nil, fmt.Errorf("no Package ID found in state")
	}
	if snapshot.PackageID != c.state.PackageID {
		return nil, fmt.Errorf("stale or foreign state: package %q does not match controller package %q",
			snapshot.PackageID, c.state.PackageID)
	}
	if strings.TrimSpace(snapshot.CurrentTask) == "" {
		return nil, fmt.Errorf("no CURRENT task found in state")
	}
	if snapshot.Checkpoint <= 0 {
		return nil, fmt.Errorf("authoritative state carries no valid checkpoint; default checkpoint substitution rejected")
	}

	c.state.Checkpoint = snapshot.Checkpoint
	c.state.CurrentTask = snapshot.CurrentTask
	c.hydratedCheckpoint = snapshot.Checkpoint
	return snapshot, nil
}