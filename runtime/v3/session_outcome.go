package v3

// Verified OpenCode v2.2.5 terminal session outcomes. In the pinned schema
// (packages/schema/src/session.ts, Session.Info.outcome) the only terminal
// literals are "succeeded", "failed" and "interrupted". The outcome field is
// absent until a run reaches a terminal transition, so an empty or unknown
// value means the session is not proven terminal.
const (
	SessionOutcomeSucceeded   = "succeeded"
	SessionOutcomeFailed      = "failed"
	SessionOutcomeInterrupted = "interrupted"
)

// IsTerminalSessionOutcome reports whether outcome is one of the verified
// terminal literals. Absent, legacy ("completed"/"error") and unknown values
// are not terminal and must never be treated as successful completion.
func IsTerminalSessionOutcome(outcome string) bool {
	switch outcome {
	case SessionOutcomeSucceeded, SessionOutcomeFailed, SessionOutcomeInterrupted:
		return true
	default:
		return false
	}
}
