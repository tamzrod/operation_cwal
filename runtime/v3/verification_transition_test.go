package v3

import (
	"testing"
)

// TestVerificationBindingFingerprintDeterminism proves identical binding
// components produce identical fingerprints and any component change produces
// a different fingerprint.
func TestVerificationBindingFingerprintDeterminism(t *testing.T) {
	b1 := &VerificationBinding{
		InputFingerprints: map[string]string{
			"state.md": "abc123",
			"task.md":  "def456",
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
	}
	b2 := &VerificationBinding{
		InputFingerprints: map[string]string{
			"task.md":  "def456",
			"state.md": "abc123", // different insertion order
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
	}

	if b1.ComputeBindingFingerprint() != b2.ComputeBindingFingerprint() {
		t.Error("fingerprint must be order-independent over input fingerprints")
	}

	// Changed input fingerprint -> different binding.
	b3 := &VerificationBinding{
		InputFingerprints: map[string]string{
			"state.md": "CHANGED",
			"task.md":  "def456",
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
	}
	if b1.Matches(b3) {
		t.Error("changed input fingerprint must not match")
	}

	// Changed policy -> different binding.
	b4 := &VerificationBinding{
		InputFingerprints: map[string]string{
			"state.md": "abc123",
			"task.md":  "def456",
		},
		EnvironmentPolicy: "READ_ONLY|20000|16000",
		ExitStatus:        0,
	}
	if b1.Matches(b4) {
		t.Error("changed environment policy must not match")
	}

	// Non-zero exit status is never reusable.
	b5 := &VerificationBinding{
		InputFingerprints: map[string]string{
			"state.md": "abc123",
			"task.md":  "def456",
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        1,
	}
	if b1.Matches(b5) {
		t.Error("failed verification (non-zero exit) must not match")
	}
	if b5.Matches(b1) {
		t.Error("failed verification must not match successful binding")
	}

	// Empty fingerprints never match: unknown inputs require verification.
	b6 := &VerificationBinding{
		InputFingerprints: map[string]string{},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
	}
	if b1.Matches(b6) || b6.Matches(b1) {
		t.Error("unknown inputs must never match a verified binding")
	}
}

// TestResolveTransitionAdvancesExactlyOnceUnderReplay proves the CP123
// regression: after a verified publication resolves and dispatches its next
// action once, replaying the same unchanged verification does not re-dispatch.
func TestResolveTransitionAdvancesExactlyOnceUnderReplay(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := &VerificationBinding{
		InputFingerprints: map[string]string{
			"workflow/v3/state.md": "sha-of-state",
			"runtime/v3/x.go":      "sha-of-code",
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
	}

	// First resolution: verified publication advances exactly once.
	first := registry.ResolveTransition("CP125", binding, "begin next bounded migration slice")
	if !first.Advance || first.Stop {
		t.Fatalf("first resolution must advance exactly once, got %+v", first)
	}

	// Replay with unchanged inputs: no rerun, explicit stop with reason.
	replay := registry.ResolveTransition("CP125", binding, "begin next bounded migration slice")
	if replay.Advance {
		t.Fatalf("replayed verification must not re-dispatch, got %+v", replay)
	}
	if !replay.Stop || replay.Reason == "" {
		t.Fatalf("replayed verification must stop with concrete reason, got %+v", replay)
	}

	// A third identical replay also stops.
	replay2 := registry.ResolveTransition("CP125", binding, "begin next bounded migration slice")
	if replay2.Advance || !replay2.Stop {
		t.Fatalf("third identical verification must stop, got %+v", replay2)
	}
}

// TestResolveTransitionChangedInputsRequireVerification proves changed inputs
// are not silently reused: a changed fingerprint requires bounded verification
// and may advance again.
func TestResolveTransitionChangedInputsRequireVerification(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v1"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}
	first := registry.ResolveTransition("CP126", binding, "next action")
	if !first.Advance {
		t.Fatalf("first resolution must advance, got %+v", first)
	}

	changed := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v2"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}
	second := registry.ResolveTransition("CP126", changed, "next action")
	if !second.Advance {
		t.Fatalf("changed inputs must require bounded verification and may advance, got %+v", second)
	}

	// Unknown inputs cannot dispatch execution; they stop with a precise reason.
	unknown := &VerificationBinding{
		InputFingerprints: map[string]string{},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}
	third := registry.ResolveTransition("CP126", unknown, "next action")
	if third.Advance {
		t.Fatalf("unknown inputs must not advance, got %+v", third)
	}
	if !third.Stop || third.Reason == "" {
		t.Fatalf("unknown inputs must stop with concrete reason, got %+v", third)
	}
}

// TestResolveTransitionFailedVerificationStops proves the actual exit status is
// preserved: a failed verification never advances and never masks failure.
func TestResolveTransitionFailedVerificationStops(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	failed := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v1"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        1, // actual failing exit status
	}
	decision := registry.ResolveTransition("CP127", failed, "next action")
	if decision.Advance {
		t.Fatalf("failed verification must not advance, got %+v", decision)
	}
	if !decision.Stop || decision.Reason == "" {
		t.Fatalf("failed verification must stop with concrete reason, got %+v", decision)
	}
}

// TestResolveTransitionNoNextActionStopsExplicitly proves a verified
// publication with no next authorized action yields an explicit stop.
func TestResolveTransitionNoNextActionStopsExplicitly(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v1"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}
	decision := registry.ResolveTransition("CP128", binding, "")
	if decision.Advance {
		t.Fatalf("no next action must not advance, got %+v", decision)
	}
	if !decision.Stop || decision.Reason == "" {
		t.Fatalf("no next action must stop with concrete reason, got %+v", decision)
	}
}

// TestDetectRepeatedVerificationOnUnchangedProgress proves a repeating
// verification sequence on unchanged progress is detected even when the
// underlying command syntax varies (same binding fingerprint).
func TestDetectRepeatedVerificationOnUnchangedProgress(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v1"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}

	if registry.DetectRepeatedVerification() {
		t.Fatal("empty history must not detect repetition")
	}

	registry.RecordVerifiedPublication("CP129", binding)
	if registry.DetectRepeatedVerification() {
		t.Fatal("single verification must not detect repetition")
	}

	registry.RecordVerifiedPublication("CP129", binding)
	if !registry.DetectRepeatedVerification() {
		t.Fatal("repeated identical verification on unchanged progress must be detected")
	}

	// Changed inputs produce a different fingerprint: legitimate debugging with
	// changed inputs is not flagged as repetition.
	changed := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v2"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}
	registry2 := NewVerificationTransitionRegistry(10)
	registry2.RecordVerifiedPublication("CP130", binding)
	registry2.RecordVerifiedPublication("CP130", changed)
	if registry2.DetectRepeatedVerification() {
		t.Fatal("changed inputs must not be flagged as repeated verification")
	}
}

// TestRecordVerifiedPublicationRepeatSemantics proves the repeat flag is true
// only when an identical binding was already verified for the same key.
func TestRecordVerifiedPublicationRepeatSemantics(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v1"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}

	if registry.RecordVerifiedPublication("CP131", binding) {
		t.Fatal("first recording must not be a repeat")
	}
	if !registry.RecordVerifiedPublication("CP131", binding) {
		t.Fatal("identical re-recording must be a repeat")
	}

	// Different key is independent.
	if registry.RecordVerifiedPublication("CP132", binding) {
		t.Fatal("recording for a different key must not be a repeat")
	}

	// Invalid inputs are rejected without mutation.
	if registry.RecordVerifiedPublication("", binding) {
		t.Fatal("empty key must not record")
	}
	if registry.RecordVerifiedPublication("CP133", nil) {
		t.Fatal("nil binding must not record")
	}
}