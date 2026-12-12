package v3

import (
	"testing"
)

func TestStateTransitions(t *testing.T) {
	tests := []struct {
		name         string
		from         State
		to           State
		authority    Authority
		expectSuccess bool
	}{
		{
			name:          "valid transition with sufficient authority",
			from:          StateReconcile,
			to:            StateLoadCurrent,
			authority:     AuthorityReadOnly,
			expectSuccess: true,
		},
		{
			name:          "valid transition to execute with armed authority",
			from:          StateCheckAuthority,
			to:            StateExecuteMicrotask,
			authority:     AuthorityArmedAutonomous,
			expectSuccess: true,
		},
		{
			name:          "invalid transition without sufficient authority",
			from:          StateCheckAuthority,
			to:            StateExecuteMicrotask,
			authority:     AuthorityReadOnly,
			expectSuccess: false,
		},
		{
			name:          "block transition with no authority",
			from:          StateCheckAuthority,
			to:            StateBlocked,
			authority:     AuthorityNone,
			expectSuccess: true,
		},
		{
			name:          "unblock requires owner authority",
			from:          StateBlocked,
			to:            StateReconcile,
			authority:     AuthorityArmedAutonomous,
			expectSuccess: false,
		},
		{
			name:          "unblock with owner authority succeeds",
			from:          StateBlocked,
			to:            StateReconcile,
			authority:     AuthorityOwnerAuthorized,
			expectSuccess: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ps := NewPackageState("TEST-PACKAGE")
			ps.State = tt.from
			ps.Authority = tt.authority

			err := ps.Transition(tt.to)
			if tt.expectSuccess && err != nil {
				t.Errorf("expected success but got error: %v", err)
			}
			if !tt.expectSuccess && err == nil {
				t.Errorf("expected error but transition succeeded")
			}
		})
	}
}

func TestAuthorityValidation(t *testing.T) {
	tests := []struct {
		name      string
		authority Authority
		expectErr bool
	}{
		{
			name:      "unknown authority fails closed",
			authority: AuthorityUnknown,
			expectErr: true,
		},
		{
			name:      "none authority blocks execution",
			authority: AuthorityNone,
			expectErr: false, // CheckAuthority succeeds but blocks transition to execute
		},
		{
			name:      "read-only authority allows read operations",
			authority: AuthorityReadOnly,
			expectErr: false,
		},
		{
			name:      "armed autonomous allows execution",
			authority: AuthorityArmedAutonomous,
			expectErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			controller := NewController("TEST-PACKAGE")
			
			// Set authority before transitions
			controller.SetAuthority(tt.authority)
			
			// Must transition through states properly
			err := controller.Reconcile()
			if err != nil {
				t.Fatalf("failed to reconcile: %v", err)
			}
			
			// For UNKNOWN and NONE authority, LoadCurrent should fail
			// This is expected behavior - they don't have READ_ONLY authority
			err = controller.LoadCurrent("TEST-TASK")
			if tt.authority == AuthorityUnknown || tt.authority == AuthorityNone {
				if err == nil {
					t.Errorf("expected error loading current with authority %s, but succeeded", tt.authority)
				}
				return // Test passes - correctly failed
			} else if err != nil {
				t.Fatalf("failed to load current: %v", err)
			}

			err = controller.CheckAuthority(tt.authority)
			if tt.expectErr && err == nil {
				t.Errorf("expected error for authority %s but got none", tt.authority)
			}
			if !tt.expectErr && err != nil {
				t.Errorf("unexpected error for authority %s: %v", tt.authority, err)
			}
		})
	}
}

func TestCP26BlockedRegression(t *testing.T) {
	// CP26 was blocked awaiting independent review
	// This test verifies that a blocked state prevents model launches
	
	controller := NewController("V3-P001")
	
	// Set authority before transitions
	controller.SetAuthority(AuthorityArmedAutonomous)
	
	// Simulate reaching blocked state through proper transitions
	err := controller.Reconcile()
	if err != nil {
		t.Fatalf("failed to reconcile: %v", err)
	}
	
	err = controller.LoadCurrent("V3-P001-RL-P1")
	if err != nil {
		t.Fatalf("failed to load current: %v", err)
	}
	
	err = controller.CheckAuthority(AuthorityArmedAutonomous)
	if err != nil {
		t.Fatalf("failed to check authority: %v", err)
	}
	
	// Block the package (simulating independent review gate)
	err = controller.Block("awaiting independent review of fixture design")
	if err != nil {
		t.Fatalf("failed to block package: %v", err)
	}
	
	// Verify state is blocked
	if controller.State().State != StateBlocked {
		t.Errorf("expected state BLOCKED, got %s", controller.State().State)
	}
	
	// Attempt to execute microtask should fail when blocked
	err = controller.ExecuteMicrotask()
	if err == nil {
		t.Error("expected error when executing microtask in blocked state, but succeeded")
	}
	
	// Verify no model launches would occur (state machine prevents transition)
	if controller.State().State != StateBlocked {
		t.Error("state changed from BLOCKED unexpectedly")
	}
}

func TestSingleWriterEnforcement(t *testing.T) {
	controller := NewController("TEST-PACKAGE")
	
	// First writer acquires lock
	err := controller.AcquireWriter("writer-1")
	if err != nil {
		t.Fatalf("first writer failed to acquire lock: %v", err)
	}
	
	// Second writer should fail
	err = controller.AcquireWriter("writer-2")
	if err == nil {
		t.Error("second writer should not be able to acquire lock")
	}
	
	// First writer releases lock
	err = controller.ReleaseWriter("writer-1")
	if err != nil {
		t.Fatalf("first writer failed to release lock: %v", err)
	}
	
	// Second writer can now acquire lock
	err = controller.AcquireWriter("writer-2")
	if err != nil {
		t.Errorf("second writer should be able to acquire lock after first released: %v", err)
	}
	
	// Wrong writer cannot release
	err = controller.ReleaseWriter("writer-1")
	if err == nil {
		t.Error("writer-1 should not be able to release lock held by writer-2")
	}
	
	// Correct writer can release
	err = controller.ReleaseWriter("writer-2")
	if err != nil {
		t.Errorf("writer-2 should be able to release its own lock: %v", err)
	}
}

func TestContextBudgetInterface(t *testing.T) {
	budget := NewContextBudget()
	
	// Verify default targets
	if budget.TargetTokens != 20000 {
		t.Errorf("expected target tokens 20000, got %d", budget.TargetTokens)
	}
	
	if budget.WarningTokens != 16000 {
		t.Errorf("expected warning tokens 16000, got %d", budget.WarningTokens)
	}
	
	// Verify unknown telemetry fails closed
	err := budget.CanExecute()
	if err == nil {
		t.Error("expected error with unknown telemetry, but succeeded")
	}
	
	// Verify token update fails with unknown telemetry
	err = budget.UpdateTokens(1000)
	if err == nil {
		t.Error("expected error updating tokens with unknown telemetry, but succeeded")
	}
	
	// Verify remaining tokens returns -1 with unknown telemetry
	remaining := budget.RemainingTokens()
	if remaining != -1 {
		t.Errorf("expected -1 for remaining tokens with unknown telemetry, got %d", remaining)
	}
	
	// Verify utilization returns -1 with unknown telemetry
	utilization := budget.Utilization()
	if utilization != -1 {
		t.Errorf("expected -1 for utilization with unknown telemetry, got %d", utilization)
	}
}

func TestStateStringRepresentation(t *testing.T) {
	tests := []struct {
		state    State
		expected string
	}{
		{StateReconcile, "RECONCILE"},
		{StateLoadCurrent, "LOAD_CURRENT"},
		{StateCheckAuthority, "CHECK_AUTHORITY"},
		{StateExecuteMicrotask, "EXECUTE_MICROTASK"},
		{StateVerify, "VERIFY"},
		{StateCheckpointPublish, "CHECKPOINT_PUBLISH"},
		{StateResetContinue, "RESET_CONTINUE"},
		{StateBlocked, "BLOCKED"},
		{StateInterrupted, "INTERRUPTED"},
		{StateCompleted, "COMPLETED"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if tt.state.String() != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, tt.state.String())
			}
		})
	}
}

func TestAuthorityStringRepresentation(t *testing.T) {
	tests := []struct {
		authority Authority
		expected  string
	}{
		{AuthorityUnknown, "UNKNOWN"},
		{AuthorityNone, "NONE"},
		{AuthorityReadOnly, "READ_ONLY"},
		{AuthorityArmedAutonomous, "ARMED_AUTONOMOUS"},
		{AuthorityOwnerAuthorized, "OWNER_AUTHORIZED"},
	}

	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			if tt.authority.String() != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, tt.authority.String())
			}
		})
	}
}
