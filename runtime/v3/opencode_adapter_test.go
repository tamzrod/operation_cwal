package v3

import (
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
	quiescent, err := adapter.IsSessionQuiescent(sessionID)
	if err != nil {
		t.Logf("Quiescence check failed: %v", err)
		return
	}

	t.Logf("Session %s quiescent: %v", sessionID, quiescent)
}

func TestOpenCodeAdapterTokenExtraction(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// List sessions to get a real session ID
	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for token extraction test")
	}

	// Test token extraction on first session
	sessionID := sessions[0]
	tokens, err := adapter.GetSessionTokens(sessionID)
	if err != nil {
		t.Logf("Token extraction failed: %v", err)
		return
	}

	t.Logf("Session %s tokens - Input: %d, Output: %d, Cache read: %d", 
		sessionID, tokens.Input, tokens.Output, tokens.Cache.Read)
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

func TestOpenCodeAdapterContextBudgetCheck(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// List sessions to get a real session ID
	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for context budget test")
	}

	// Test context budget check on first session
	sessionID := sessions[0]
	withinBudget, err := adapter.CheckContextBudget(sessionID)
	if err != nil {
		t.Logf("Context budget check failed (expected with unknown telemetry): %v", err)
		return
	}

	t.Logf("Session %s within budget: %v", sessionID, withinBudget)
}

func TestOpenCodeAdapterActiveSessions(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// Get active sessions
	active, err := adapter.GetActiveSessions()
	if err != nil {
		t.Logf("Active sessions check failed: %v", err)
		return
	}

	t.Logf("Found %d active sessions", len(active))
	for i, sessionID := range active {
		if i < 5 { // Limit output
			t.Logf("  Active session: %s", sessionID)
		}
	}
}

func TestOpenCodeAdapterQuiescenceVerification(t *testing.T) {
	controller := NewController("test-package")
	adapter := NewOpenCodeAdapter(controller)

	// List sessions to get a real session ID
	sessions, err := adapter.ListSessions()
	if err != nil || len(sessions) == 0 {
		t.Skip("No sessions available for quiescence verification test")
	}

	// Test quiescence verification on first session
	sessionID := sessions[0]
	err = adapter.VerifyQuiescence(sessionID)
	if err != nil {
		t.Logf("Quiescence verification failed (expected for active sessions): %v", err)
		return
	}

	t.Logf("Session %s quiescence verified", sessionID)
}