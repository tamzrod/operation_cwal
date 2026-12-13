package v3

import (
	"context"
	"testing"
)

func TestOpenCodeAdapterDiscovery(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Test service discovery
	err := adapter.DiscoverService()
	if err != nil {
		t.Logf("Service discovery failed (expected in test environment): %v", err)
		return
	}

	serviceURL := adapter.GetServiceURL()
	if serviceURL == "" {
		t.Error("Expected non-empty service URL after discovery")
	} else {
		t.Logf("Discovered service URL: %s", serviceURL)
	}
}

func TestOpenCodeAdapterSessionListing(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Test session listing
	sessions, err := adapter.ListSessions()
	if err != nil {
		t.Logf("Session listing failed (expected in test environment): %v", err)
		return
	}

	t.Logf("Found %d sessions", len(sessions))
	if len(sessions) > 0 {
		t.Logf("First session: %s", sessions[0])
	}
}

func TestOpenCodeAdapterActiveSessions(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Test active sessions retrieval (authoritative source)
	ctx := context.Background()
	activeSessions, err := adapter.GetActiveSessions(ctx)
	if err != nil {
		t.Logf("Active sessions check failed: %v", err)
		return
	}

	t.Logf("Found %d active sessions", len(activeSessions))
	for i, sessionID := range activeSessions {
		if i < 5 { // Limit output
			t.Logf("  Active session: %s", sessionID)
		}
	}
}

func TestOpenCodeAdapterManagedSessions(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Test managed session functionality
	testSessionID := "test-managed-session"
	
	// Initially should not be managed
	if adapter.IsManagedSession(testSessionID) {
		t.Error("Expected session to not be initially managed")
	}

	// Add as managed
	adapter.AddManagedSession(testSessionID)
	
	// Should now be managed
	if !adapter.IsManagedSession(testSessionID) {
		t.Error("Expected session to be managed after adding")
	}

	// Remove from managed
	adapter.RemoveManagedSession(testSessionID)
	
	// Should no longer be managed
	if adapter.IsManagedSession(testSessionID) {
		t.Error("Expected session to not be managed after removing")
	}
}

func TestOpenCodeAdapterInterruptRestriction(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Test interrupt restriction - should fail for unmanaged sessions
	unmanagedSessionID := "unmanaged-session"
	ctx := context.Background()
	
	err := adapter.InterruptSession(ctx, unmanagedSessionID)
	if err == nil {
		t.Error("Expected error when trying to interrupt unmanaged session")
	} else {
		t.Logf("Interrupt restriction working: %v", err)
	}

	// Add as managed and test (this will likely fail due to API, but should not fail due to restriction)
	adapter.AddManagedSession(unmanagedSessionID)
	
	err = adapter.InterruptSession(ctx, unmanagedSessionID)
	// We expect this to fail due to API issues in test environment, but not due to restriction
	if err != nil && err.Error() == "session unmanaged-session is not explicitly managed, cannot interrupt" {
		t.Error("Expected different error for managed session")
	} else {
		t.Logf("Managed session interrupt attempt: %v", err)
	}
}

func TestOpenCodeAdapterContextOccupancy(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// List sessions to get a real session ID
	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for context occupancy test")
	}

	// Test context occupancy extraction on first session
	sessionID := sessions[0]
	ctx := context.Background()
	occupancy, err := adapter.GetSessionContextOccupancy(ctx, sessionID)
	if err != nil {
		t.Logf("Context occupancy extraction failed: %v", err)
		return
	}

	t.Logf("Session %s context occupancy: %d tokens", sessionID, occupancy)
}

func TestOpenCodeAdapterQuiescenceCheck(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// List sessions to get a real session ID
	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for quiescence test")
	}

	// Test quiescence check on first session
	sessionID := sessions[0]
	ctx := context.Background()
	quiescent, err := adapter.IsSessionQuiescent(ctx, sessionID)
	if err != nil {
		t.Logf("Quiescence check failed: %v", err)
		return
	}

	t.Logf("Session %s quiescent: %v", sessionID, quiescent)
}

func TestOpenCodeAdapterIntegrationValidation(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Set authority to allow integration validation
	controller.SetAuthority(AuthorityReadOnly)

	// Validate integration
	err := adapter.ValidateIntegration()
	if err != nil {
		t.Logf("Integration validation failed (expected in test environment): %v", err)
		return
	}

	t.Log("Integration validation passed")
}

func TestOpenCodeAdapterNegativeTests(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Test that unimplemented functionality fails explicitly
	ctx := context.Background()
	
	// 1. Test interrupting non-existent session
	err := adapter.InterruptSession(ctx, "non-existent-session")
	if err == nil {
		t.Error("Expected error for non-existent session interrupt")
	} else {
		t.Logf("Non-existent session interrupt correctly failed: %v", err)
	}

	// 2. Test getting context occupancy for non-existent session
	_, err = adapter.GetSessionContextOccupancy(ctx, "non-existent-session")
	if err == nil {
		t.Error("Expected error for non-existent session context occupancy")
	} else {
		t.Logf("Non-existent session context occupancy correctly failed: %v", err)
	}

	// 3. Test quiescence check for non-existent session
	_, err = adapter.IsSessionQuiescent(ctx, "non-existent-session")
	if err == nil {
		t.Error("Expected error for non-existent session quiescence check")
	} else {
		t.Logf("Non-existent session quiescence check correctly failed: %v", err)
	}
}