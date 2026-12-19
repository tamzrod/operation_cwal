package v3

import (
	"strings"
	"testing"
	"time"
)

// mt05TestSourceSHA is a well-formed immutable source identity for tests.
const mt05TestSourceSHA = "9604c5374d0212ca413c4c175a674a4f529d730e"

// mt05TestPublicationSHA is a well-formed verified publication identity for tests.
const mt05TestPublicationSHA = "3f931e284194c7fa85d5757b51d84930fd81a7e7"

// newMT05Binding returns complete, well-formed, fresh and successful
// verification evidence. Tests mutate individual fields to exercise negative
// controls; every field is required for dispatch.
func newMT05Binding() *VerificationBinding {
	return &VerificationBinding{
		CommandIdentity:     "go test ./...",
		SourceFingerprint:   mt05TestSourceSHA,
		PublicationIdentity: mt05TestPublicationSHA,
		InputFingerprints: map[string]string{
			"workflow/v3/state.md": "a89a770123456789abcdef0123456789abcdef0123456789abcdef01234567",
			"runtime/v3/x.go":      "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
		ExitRecorded:      true,
		VerifiedAt:        time.Now().UnixMilli(),
	}
}

// TestVerificationBindingFingerprintDeterminism proves identical binding
// components produce identical fingerprints and any component change produces
// a different fingerprint.
func TestVerificationBindingFingerprintDeterminism(t *testing.T) {
	b1 := newMT05Binding()
	b2 := newMT05Binding()
	// Different insertion order must not change the fingerprint.
	b2.InputFingerprints = map[string]string{
		"runtime/v3/x.go":      "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
		"workflow/v3/state.md": "a89a770123456789abcdef0123456789abcdef0123456789abcdef01234567",
	}

	if b1.ComputeBindingFingerprint() != b2.ComputeBindingFingerprint() {
		t.Error("fingerprint must be order-independent over input fingerprints")
	}

	// Changed input fingerprint -> different binding.
	b3 := newMT05Binding()
	b3.InputFingerprints["workflow/v3/state.md"] = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	if b1.Matches(b3) {
		t.Error("changed input fingerprint must not match")
	}

	// Changed command identity -> different binding.
	bCmd := newMT05Binding()
	bCmd.CommandIdentity = "go vet ./..."
	if b1.Matches(bCmd) {
		t.Error("changed command identity must not match")
	}

	// Changed immutable source -> different binding.
	bSrc := newMT05Binding()
	bSrc.SourceFingerprint = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	if b1.Matches(bSrc) {
		t.Error("changed source fingerprint must not match")
	}

	// Changed publication identity -> different binding.
	bPub := newMT05Binding()
	bPub.PublicationIdentity = "dddddddddddddddddddddddddddddddddddddddddddddddd"
	if b1.Matches(bPub) {
		t.Error("changed publication identity must not match")
	}

	// Changed policy -> different binding.
	b4 := newMT05Binding()
	b4.EnvironmentPolicy = "READ_ONLY|20000|16000"
	if b1.Matches(b4) {
		t.Error("changed environment policy must not match")
	}

	// Non-zero exit status is never reusable.
	b5 := newMT05Binding()
	b5.ExitStatus = 1
	if b1.Matches(b5) {
		t.Error("failed verification (non-zero exit) must not match")
	}
	if b5.Matches(b1) {
		t.Error("failed verification must not match successful binding")
	}

	// Implicit zero exit is never reusable.
	bImp := newMT05Binding()
	bImp.ExitRecorded = false
	if b1.Matches(bImp) || bImp.Matches(b1) {
		t.Error("implicit zero exit must never match a verified binding")
	}

	// Empty fingerprints never match: unknown inputs require verification.
	b6 := newMT05Binding()
	b6.InputFingerprints = map[string]string{}
	if b1.Matches(b6) || b6.Matches(b1) {
		t.Error("unknown inputs must never match a verified binding")
	}
}

// TestVerificationBindingValidateCompleteness proves Validate accepts only
// complete, well-formed successful evidence and rejects every incomplete or
// malformed component with a specific reason.
func TestVerificationBindingValidateCompleteness(t *testing.T) {
	if err := newMT05Binding().Validate(); err != nil {
		t.Fatalf("complete successful evidence must validate, got %v", err)
	}

	cases := []struct {
		name    string
		mutate  func(*VerificationBinding)
		wantSub string
	}{
		{"blank command identity", func(b *VerificationBinding) { b.CommandIdentity = "   " }, "command identity missing"},
		{"blank source", func(b *VerificationBinding) { b.SourceFingerprint = "" }, "source fingerprint blank"},
		{"malformed source", func(b *VerificationBinding) { b.SourceFingerprint = "not-a-sha" }, "source fingerprint malformed"},
		{"odd-length source", func(b *VerificationBinding) { b.SourceFingerprint = "abc" }, "source fingerprint malformed"},
		{"blank publication identity", func(b *VerificationBinding) { b.PublicationIdentity = "" }, "publication identity missing"},
		{"blank policy", func(b *VerificationBinding) { b.EnvironmentPolicy = "" }, "environment policy missing"},
		{"missing inputs", func(b *VerificationBinding) { b.InputFingerprints = nil }, "input fingerprints missing"},
		{"malformed input value", func(b *VerificationBinding) { b.InputFingerprints["x.go"] = "zz" }, "malformed"},
		{"blank input name", func(b *VerificationBinding) { b.InputFingerprints["  "] = strings.Repeat("e", 64) }, "name blank"},
		{"implicit zero exit", func(b *VerificationBinding) { b.ExitRecorded = false }, "implicit zero"},
		{"failed exit", func(b *VerificationBinding) { b.ExitStatus = 2 }, "exit status 2"},
	}
	for _, tc := range cases {
		binding := newMT05Binding()
		tc.mutate(binding)
		err := binding.Validate()
		if err == nil {
			t.Errorf("%s: must be rejected", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantSub) {
			t.Errorf("%s: reason %q must mention %q", tc.name, err.Error(), tc.wantSub)
		}
	}

	var nilBinding *VerificationBinding
	if err := nilBinding.Validate(); err == nil {
		t.Error("nil binding must be rejected")
	}
}

// TestResolveTransitionAdvancesExactlyOnceUnderReplay proves the CP123
// regression: after a verified publication resolves and dispatches its next
// action once, replaying the same unchanged verification does not re-dispatch.
func TestResolveTransitionAdvancesExactlyOnceUnderReplay(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := newMT05Binding()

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

	binding := newMT05Binding()
	first := registry.ResolveTransition("CP126", binding, "next action")
	if !first.Advance {
		t.Fatalf("first resolution must advance, got %+v", first)
	}

	changed := newMT05Binding()
	changed.InputFingerprints["workflow/v3/state.md"] = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	second := registry.ResolveTransition("CP126", changed, "next action")
	if !second.Advance {
		t.Fatalf("changed inputs must require bounded verification and may advance, got %+v", second)
	}

	// Unknown inputs cannot dispatch execution; they stop with a precise reason.
	unknown := newMT05Binding()
	unknown.InputFingerprints = map[string]string{}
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

	failed := newMT05Binding()
	failed.ExitStatus = 1 // actual failing exit status
	decision := registry.ResolveTransition("CP127", failed, "next action")
	if decision.Advance {
		t.Fatalf("failed verification must not advance, got %+v", decision)
	}
	if !decision.Stop || decision.Reason == "" {
		t.Fatalf("failed verification must stop with concrete reason, got %+v", decision)
	}
	if !strings.Contains(decision.Reason, "exit status 1") {
		t.Fatalf("stop reason must preserve the actual exit status, got %q", decision.Reason)
	}
}

// TestResolveTransitionNoNextActionStopsExplicitly proves a verified
// publication with no next authorized action yields an explicit stop without
// consuming the replay key: a corrected valid request remains usable exactly
// once.
func TestResolveTransitionNoNextActionStopsExplicitly(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := newMT05Binding()
	decision := registry.ResolveTransition("CP128", binding, "")
	if decision.Advance {
		t.Fatalf("no next action must not advance, got %+v", decision)
	}
	if !decision.Stop || decision.Reason == "" {
		t.Fatalf("no next action must stop with concrete reason, got %+v", decision)
	}

	// The rejected empty-action request must not have consumed the replay key:
	// a corrected valid request advances exactly once.
	corrected := registry.ResolveTransition("CP128", binding, "corrected next action")
	if !corrected.Advance || corrected.Stop {
		t.Fatalf("corrected valid request must remain usable exactly once, got %+v", corrected)
	}

	// And its replay stops.
	replay := registry.ResolveTransition("CP128", binding, "corrected next action")
	if replay.Advance {
		t.Fatalf("replay after corrected dispatch must stop, got %+v", replay)
	}
}

// TestDetectRepeatedVerificationOnUnchangedProgress proves a repeating
// verification sequence on unchanged progress is detected even when the
// underlying command syntax varies (same binding fingerprint).
func TestDetectRepeatedVerificationOnUnchangedProgress(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := newMT05Binding()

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
	changed := newMT05Binding()
	changed.InputFingerprints["workflow/v3/state.md"] = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	registry2 := NewVerificationTransitionRegistry(10)
	registry2.RecordVerifiedPublication("CP130", binding)
	registry2.RecordVerifiedPublication("CP130", changed)
	if registry2.DetectRepeatedVerification() {
		t.Fatal("changed inputs must not be flagged as repeated verification")
	}
}

// TestRecordVerifiedPublicationRepeatSemantics proves the repeat flag is true
// only when an identical binding was already verified for the same key, and
// that incomplete, malformed or stale evidence is rejected without mutation.
func TestRecordVerifiedPublicationRepeatSemantics(t *testing.T) {
	registry := NewVerificationTransitionRegistry(10)

	binding := newMT05Binding()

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

	// Incomplete or malformed evidence is rejected without mutation.
	incomplete := newMT05Binding()
	incomplete.SourceFingerprint = ""
	if registry.RecordVerifiedPublication("CP134", incomplete) {
		t.Fatal("blank source must not record")
	}
	implicitZero := newMT05Binding()
	implicitZero.ExitRecorded = false
	if registry.RecordVerifiedPublication("CP134", implicitZero) {
		t.Fatal("implicit zero exit must not record")
	}
	failed := newMT05Binding()
	failed.ExitStatus = 1
	if registry.RecordVerifiedPublication("CP134", failed) {
		t.Fatal("failed verification must not record")
	}

	// Stale evidence is rejected without mutation.
	staleRegistry := NewVerificationTransitionRegistryWithPolicy(10, time.Minute, nil)
	stale := newMT05Binding()
	stale.VerifiedAt = time.Now().Add(-2 * time.Minute).UnixMilli()
	if staleRegistry.RecordVerifiedPublication("CP135", stale) {
		t.Fatal("stale evidence must not record")
	}
}