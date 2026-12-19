package v3

import (
	"strings"
	"testing"
	"time"
)

// TestMT05RejectsStaleEvidence proves verification evidence older than the
// bounded freshness window never dispatches: it stops with a concrete stale
// reason and requires bounded re-verification. The clock is injected so the
// bound is exercised deterministically.
func TestMT05RejectsStaleEvidence(t *testing.T) {
	base := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	registry := NewVerificationTransitionRegistryWithPolicy(10, time.Hour, func() time.Time { return base })

	stale := newMT05Binding()
	stale.VerifiedAt = base.Add(-90 * time.Minute).UnixMilli()

	decision := registry.ResolveTransition("CP143", stale, "next action")
	if decision.Advance {
		t.Fatalf("stale evidence must not dispatch, got %+v", decision)
	}
	if !decision.Stop || !strings.Contains(decision.Reason, "stale") {
		t.Fatalf("stale evidence must stop with a concrete stale reason, got %+v", decision)
	}

	// Fresh evidence under the same bound still dispatches exactly once.
	fresh := newMT05Binding()
	fresh.VerifiedAt = base.Add(-30 * time.Minute).UnixMilli()
	first := registry.ResolveTransition("CP143", fresh, "next action")
	if !first.Advance || first.Stop {
		t.Fatalf("fresh evidence must advance exactly once, got %+v", first)
	}
	replay := registry.ResolveTransition("CP143", fresh, "next action")
	if replay.Advance {
		t.Fatalf("replay of fresh evidence must not re-dispatch, got %+v", replay)
	}
}

// TestMT05RejectsMissingOrFutureVerificationTime proves a missing verification
// time and a future timestamp are both rejected as incomplete/malformed
// evidence rather than treated as fresh success.
func TestMT05RejectsMissingOrFutureVerificationTime(t *testing.T) {
	base := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	registry := NewVerificationTransitionRegistryWithPolicy(10, time.Hour, func() time.Time { return base })

	missing := newMT05Binding()
	missing.VerifiedAt = 0
	decision := registry.ResolveTransition("CP143", missing, "next action")
	if decision.Advance || !decision.Stop || !strings.Contains(decision.Reason, "verification time missing") {
		t.Fatalf("missing verification time must stop with a concrete reason, got %+v", decision)
	}

	future := newMT05Binding()
	future.VerifiedAt = base.Add(10 * time.Minute).UnixMilli()
	futureDecision := registry.ResolveTransition("CP143", future, "next action")
	if futureDecision.Advance || !futureDecision.Stop || !strings.Contains(futureDecision.Reason, "future") {
		t.Fatalf("future verification time must stop with a concrete reason, got %+v", futureDecision)
	}
}

// TestMT05RejectsIncompleteEvidenceThroughController exercises the negative
// controls through the controller production path: implicit zero exit, blank
// source, malformed fingerprints, missing command/publication identity and
// failed evidence all stop with concrete reasons and never dispatch.
func TestMT05RejectsIncompleteEvidenceThroughController(t *testing.T) {
	controller := NewController("V3-P001")

	cases := []struct {
		name    string
		mutate  func(*VerificationBinding)
		wantSub string
	}{
		{"implicit zero exit", func(b *VerificationBinding) { b.ExitRecorded = false }, "implicit zero"},
		{"blank source", func(b *VerificationBinding) { b.SourceFingerprint = "" }, "source fingerprint blank"},
		{"malformed source", func(b *VerificationBinding) { b.SourceFingerprint = "not-a-sha" }, "malformed"},
		{"missing command identity", func(b *VerificationBinding) { b.CommandIdentity = "" }, "command identity missing"},
		{"missing publication identity", func(b *VerificationBinding) { b.PublicationIdentity = "" }, "publication identity missing"},
		{"missing policy", func(b *VerificationBinding) { b.EnvironmentPolicy = "" }, "environment policy missing"},
		{"malformed input fingerprint", func(b *VerificationBinding) { b.InputFingerprints["x.go"] = "zz" }, "malformed"},
		{"failed evidence", func(b *VerificationBinding) { b.ExitStatus = 3 }, "exit status 3"},
	}

	for _, tc := range cases {
		binding := newMT05Binding()
		tc.mutate(binding)
		decision := controller.ResolveTransition("CP143", binding, "next action")
		if decision.Advance {
			t.Errorf("%s: must not dispatch, got %+v", tc.name, decision)
			continue
		}
		if !decision.Stop || !strings.Contains(decision.Reason, tc.wantSub) {
			t.Errorf("%s: stop reason %q must mention %q", tc.name, decision.Reason, tc.wantSub)
		}
	}

	// Nil evidence is rejected too.
	nilDecision := controller.ResolveTransition("CP143", nil, "next action")
	if nilDecision.Advance || !nilDecision.Stop {
		t.Fatalf("nil evidence must not dispatch, got %+v", nilDecision)
	}
}

// TestMT05ControllerAdvancesExactlyOnceWithCompleteEvidence proves the
// positive path through the controller production path: complete matching
// successful evidence with a verified publication identity dispatches exactly
// one next action, replay stops explicitly, and an empty action neither
// dispatches nor consumes the replay key so a corrected valid request remains
// usable exactly once.
func TestMT05ControllerAdvancesExactlyOnceWithCompleteEvidence(t *testing.T) {
	controller := NewController("V3-P001")

	// Empty action first: explicit stop without consuming the replay key.
	binding := newMT05Binding()
	empty := controller.ResolveTransition("CP144", binding, "   ")
	if empty.Advance || !empty.Stop {
		t.Fatalf("empty next action must not dispatch, got %+v", empty)
	}

	// Corrected valid request remains usable exactly once.
	first := controller.ResolveTransition("CP144", binding, "execute MT06 successor")
	if !first.Advance || first.Stop {
		t.Fatalf("corrected valid request must advance exactly once, got %+v", first)
	}

	// Replay with unchanged complete evidence stops explicitly.
	replay := controller.ResolveTransition("CP144", binding, "execute MT06 successor")
	if replay.Advance || !replay.Stop {
		t.Fatalf("replay must not re-dispatch, got %+v", replay)
	}

	// Changed source under the same key is not silently reused: it requires
	// bounded re-verification and may advance once more.
	changed := newMT05Binding()
	changed.SourceFingerprint = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
	if binding.Matches(changed) {
		t.Fatal("changed source evidence must not match the original binding")
	}
	second := controller.ResolveTransition("CP144", changed, "execute MT06 successor after re-verification")
	if !second.Advance || second.Stop {
		t.Fatalf("changed evidence must require bounded verification and may advance once, got %+v", second)
	}
}