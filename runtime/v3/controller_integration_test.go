package v3

import (
	"testing"
)

// TestController_VerificationTransitionIntegration validates that the controller
// integrates verification/transition helpers into its execution path with
// deterministic next-task selection.
func TestController_VerificationTransitionIntegration(t *testing.T) {
	controller := NewController("V3-P001")
	
	// Verify registry is initialized
	if controller.transitions == nil {
		t.Fatal("controller must initialize verification transition registry")
	}
	
	// Verify deterministic next-task selection is available
	if controller.nextTaskSelector == nil {
		t.Fatal("controller must initialize next-task selector")
	}
}

// TestController_ResolveNextActionAfterVerification validates that after a
// verified publication, the controller resolves exactly one next action.
func TestController_ResolveNextActionAfterVerification(t *testing.T) {
	controller := NewController("V3-P001")
	
	binding := &VerificationBinding{
		InputFingerprints: map[string]string{
			"workflow/v3/state.md": "sha-of-state",
			"runtime/v3/x.go":      "sha-of-code",
		},
		EnvironmentPolicy: "ARMED_AUTONOMOUS|20000|16000",
		ExitStatus:        0,
	}
	
	// First resolution advances exactly once
	first := controller.ResolveTransition("CP134", binding, "execute next microtask")
	if !first.Advance || first.Stop {
		t.Fatalf("first resolution must advance exactly once, got %+v", first)
	}
	
	// Replay with unchanged inputs stops explicitly
	replay := controller.ResolveTransition("CP134", binding, "execute next microtask")
	if replay.Advance {
		t.Fatalf("replayed verification must not re-dispatch, got %+v", replay)
	}
	if !replay.Stop || replay.Reason == "" {
		t.Fatalf("replayed verification must stop with concrete reason, got %+v", replay)
	}
}

// TestController_DeterministicNextTaskSelection validates that the controller
// provides deterministic next-task selection based on state and authority.
func TestController_DeterministicNextTaskSelection(t *testing.T) {
	controller := NewController("V3-P001")
	
	// Set up authority for execution
	controller.SetAuthority(AuthorityArmedAutonomous)
	
	// Set up a scenario with a current task
	if err := controller.LoadCurrent("V3-P001-TEST-TASK"); err != nil {
		t.Fatalf("failed to load current task: %v", err)
	}
	
	// Select next task deterministically
	nextTask, err := controller.SelectNextTask()
	if err != nil {
		t.Fatalf("next-task selection failed: %v", err)
	}
	
	// Deterministic selection should return a valid task identifier or empty
	// when no next task is available
	if nextTask == "" {
		// Empty is acceptable when no queued objectives exist
		return
	}
	
	// If a task is returned, it must be a valid identifier
	if !bootstrapTaskIDPattern.MatchString(nextTask) {
		t.Fatalf("selected next task %q is not a valid identifier", nextTask)
	}
}

// TestController_VerificationTransitionFailedStops validates that failed
// verification never advances and preserves the actual exit status.
func TestController_VerificationTransitionFailedStops(t *testing.T) {
	controller := NewController("V3-P001")
	
	failed := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v1"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        1, // actual failing exit status
	}
	
	decision := controller.ResolveTransition("CP135", failed, "next action")
	if decision.Advance {
		t.Fatalf("failed verification must not advance, got %+v", decision)
	}
	if !decision.Stop || decision.Reason == "" {
		t.Fatalf("failed verification must stop with concrete reason, got %+v", decision)
	}
}

// TestController_ChangedInputsRequireVerification validates that changed inputs
// are not silently reused and require bounded verification.
func TestController_ChangedInputsRequireVerification(t *testing.T) {
	controller := NewController("V3-P001")
	
	binding := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v1"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}
	
	first := controller.ResolveTransition("CP136", binding, "next action")
	if !first.Advance {
		t.Fatalf("first resolution must advance, got %+v", first)
	}
	
	changed := &VerificationBinding{
		InputFingerprints: map[string]string{"state.md": "v2"},
		EnvironmentPolicy: "ARMED_AUTONOMOUS",
		ExitStatus:        0,
	}
	
	second := controller.ResolveTransition("CP136", changed, "next action")
	if !second.Advance {
		t.Fatalf("changed inputs must require bounded verification and may advance, got %+v", second)
	}
}